//go:build integration

package files

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeleteRechecksEachTarget(t *testing.T) {
	client := transferClient(t)
	req := Change{Path: "/", Action: "delete"}
	for _, name := range []string{"first", "second"} {
		putText(t, client, name, "original")
		info, err := client.Lstat("/" + name)
		if err != nil {
			t.Fatal(err)
		}
		req.Items = append(req.Items, entry(info))
	}
	err := ChangeRemote(t.Context(), client, req, func() {
		if _, err := client.Lstat("/first"); errors.Is(err, os.ErrNotExist) {
			putText(t, client, "second", "changed")
		}
	})
	if !errors.Is(err, errChanged) || !strings.Contains(err.Error(), "已删除 1 项") || rawText(t, client, "second") != "changed" {
		t.Fatal("did not stop after a concurrent edit", err)
	}
}

func TestDirectoryChanges(t *testing.T) {
	for _, side := range []string{"local", "remote"} {
		t.Run(side, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			root, sep := t.TempDir(), `\`
			change := func(c Change) error { return ChangeLocal(ctx, c) }
			read := func(name string) (Directory, error) { return Local(ctx, name) }
			if side == "remote" {
				client := transferClient(t)
				root, sep = "/data", "/"
				if err := client.Mkdir(root); err != nil {
					t.Fatal(err)
				}
				change = func(c Change) error { return ChangeRemote(ctx, client, c, func() {}) }
				read = func(name string) (Directory, error) { return Remote(ctx, client, name) }
			}
			get := func(name string) Entry {
				t.Helper()
				d, err := read(root)
				if err != nil {
					t.Fatal(err)
				}
				for _, it := range d.Entries {
					if it.Name == name {
						return it
					}
				}
				t.Fatalf("missing %s", name)
				return Entry{}
			}
			apply := func(action, name string, items ...Entry) {
				t.Helper()
				if err := change(Change{Path: root, Action: action, Name: name, Items: items}); err != nil {
					t.Fatalf("%s %s: %v", action, name, err)
				}
			}

			for _, name := range []string{"", " ", ".", "..", "../sibling", `..\sibling`, "/absolute", "a\x00b", "a\nb"} {
				if err := change(Change{Path: root, Action: "file", Name: name}); err == nil {
					t.Errorf("accepted %q", name)
				}
			}
			apply("file", "示例.txt")
			file := get("示例.txt")
			if file.Kind != "file" || file.Size != 0 {
				t.Fatal(file)
			}
			apply("directory", "项目 1")
			for _, c := range []Change{
				{Path: root, Action: "file", Name: file.Name},
				{Path: root, Action: "directory", Name: "项目 1"},
				{Path: root, Action: "rename", Name: "项目 1", Items: []Entry{file}},
			} {
				if err := change(c); !errors.Is(err, errDuplicate) {
					t.Errorf("duplicate: %v", err)
				}
			}
			apply("rename", ".env", file)
			if err := change(Change{Path: root + sep + "项目 1", Action: "file", Name: "inside"}); err != nil {
				t.Fatal(err)
			}
			apply("rename", "new", get("项目 1"))
			if d, err := read(root + sep + "new"); err != nil || len(d.Entries) != 1 || d.Entries[0].Name != "inside" {
				t.Fatal(d, err)
			}

			valid := get(".env")
			stale := get("new")
			stale.Kind = "file"
			for _, items := range [][]Entry{nil, {valid, stale}, {valid, file}, {valid, valid}, {{Name: "..", Kind: "directory"}}} {
				if err := change(Change{Path: root, Action: "delete", Items: items}); err == nil {
					t.Fatal("accepted invalid selection", items)
				}
				get(".env")
			}
			apply("delete", "", valid, get("new"))
			if d, err := read(root); err != nil || len(d.Entries) != 0 {
				t.Fatal(d, err)
			}
		})
	}
}

func TestRemoveRemoteTreeLeavesLinkTargets(t *testing.T) {
	client := transferClient(t)
	for _, name := range []string{"/keep", "/keep/child", "/remove", "/remove/nested"} {
		if err := client.Mkdir(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := client.Symlink("/keep", "/remove/nested/link"); err != nil {
		t.Fatal(err)
	}
	info, err := client.Lstat("/remove")
	if err != nil {
		t.Fatal(err)
	}
	c := Change{Path: "/", Action: "delete", Items: []Entry{entry(info)}}
	if err := ChangeRemote(t.Context(), client, c, func() {}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Lstat("/keep/child"); err != nil {
		t.Fatal("link target removed", err)
	}
}

func TestLocalChangeRejectsInvalidAndStaleRequests(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []Change{
		{Path: computer, Action: "file", Name: "file.txt"},
		{Path: dir, Action: "file", Name: "Aux.txt"},
		{Path: dir, Action: "file", Name: "notes:stream"},
		{Path: dir, Action: "file", Name: "notes."},
		{Path: dir, Action: "rename", Name: "test"},
		{Path: dir, Action: "other", Name: "test"},
	} {
		if err := ChangeLocal(t.Context(), c); err == nil {
			t.Fatal("accepted invalid change", c)
		}
	}
	file := filepath.Join(dir, "important.txt")
	if err := os.WriteFile(file, []byte("keep me"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	c := Change{Path: dir, Action: "delete", Items: []Entry{entry(info)}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := ChangeLocal(ctx, c); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	c.Items[0].Size = 0
	if err := ChangeLocal(t.Context(), c); !errors.Is(err, errChanged) {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "keep me" {
		t.Fatal(string(b), err)
	}
}
