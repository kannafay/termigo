//go:build integration

package files

import (
	"context"
	"errors"
	"os"
	"path"
	"strings"
	"sync"
	"testing"

	"github.com/pkg/sftp"
)

// InMemHandler acknowledges permission changes without storing them. Model
// the mode bits at the server boundary, independent of Windows ACLs.
type modeServer struct {
	sftp.FileCmder
	sftp.LstatFileLister
	modes sync.Map
}

func withModes(h sftp.Handlers) sftp.Handlers {
	server := &modeServer{FileCmder: h.FileCmd, LstatFileLister: h.FileList.(sftp.LstatFileLister)}
	h.FileCmd, h.FileList = server, server
	return h
}

func (m *modeServer) Filecmd(r *sftp.Request) error {
	if r.Method != "Setstat" || !r.AttrFlags().Permissions {
		return m.FileCmder.Filecmd(r)
	}
	if path.Base(r.Filepath) == "locked" {
		return sftp.ErrSSHFxPermissionDenied
	}
	if path.Base(r.Filepath) != "ignored" {
		m.modes.Store(r.Filepath, r.Attributes().FileMode())
	}
	return nil
}

func (m *modeServer) PosixRename(r *sftp.Request) error {
	if path.Base(r.Target) == "locked" {
		return sftp.ErrSSHFxPermissionDenied
	}
	if err := m.FileCmder.(sftp.PosixRenameFileCmder).PosixRename(r); err != nil {
		return err
	}
	if mode, ok := m.modes.LoadAndDelete(r.Filepath); ok {
		m.modes.Store(r.Target, mode)
	}
	return nil
}

type modeList struct {
	sftp.ListerAt
	parent string
	modes  *sync.Map
}

func (m *modeServer) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	list, err := m.LstatFileLister.Filelist(r)
	parent := r.Filepath
	if r.Method != "List" {
		parent = path.Dir(parent)
	}
	return modeList{list, parent, &m.modes}, err
}

func (m *modeServer) Lstat(r *sftp.Request) (sftp.ListerAt, error) {
	list, err := m.LstatFileLister.Lstat(r)
	return modeList{list, path.Dir(r.Filepath), &m.modes}, err
}

type modeInfo struct {
	os.FileInfo
	mode os.FileMode
}

func (i modeInfo) Mode() os.FileMode { return i.mode | i.FileInfo.Mode().Type() }

func (l modeList) ListAt(items []os.FileInfo, offset int64) (int, error) {
	n, err := l.ListerAt.ListAt(items, offset)
	for i, item := range items[:n] {
		if mode, ok := l.modes.Load(path.Join(l.parent, item.Name())); ok {
			items[i] = modeInfo{item, mode.(os.FileMode)}
		}
	}
	return n, err
}

func TestRemotePermissions(t *testing.T) {
	t.Parallel()
	client := fileClient(t, withModes(sftp.InMemHandler()))
	ctx := t.Context()
	if err := client.Mkdir("/目录"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"run.sh", "目录/child", "locked", "ignored"} {
		f, err := client.Create("/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if err := client.Symlink("/run.sh", "/link"); err != nil {
		t.Fatal(err)
	}

	get := func(name string) Entry {
		t.Helper()
		parent, base := path.Split("/" + name)
		d, err := Remote(ctx, client, parent)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range d.Entries {
			if item.Name == base {
				return item
			}
		}
		t.Fatalf("missing %q", name)
		return Entry{}
	}
	change := func(mode string, items ...Entry) error {
		return ChangeRemote(ctx, client, Change{Action: "permissions", Path: "/", Permissions: mode, Items: items}, func() {})
	}
	file, dir, link := get("run.sh"), get("目录"), get("link")
	if file.Permissions != "644" || dir.Permissions != "755" || link.Kind != "link" {
		t.Fatal(file, dir, link)
	}
	apply := func(name, input, want string) {
		t.Helper()
		if err := change(input, get(name)); err != nil {
			t.Fatal(err)
		}
		if after := get(name); after.Permissions != want {
			t.Fatalf("got %+v, want %s", after, want)
		}
	}
	apply("run.sh", "000", "000")
	apply("run.sh", "4750", "4750")
	apply("run.sh", "700", "4700")
	apply("run.sh", "0755", "755")
	apply("目录", "3770", "3770")
	apply("目录", "705", "3705")
	if get("目录/child").Permissions != "644" {
		t.Fatal("changed child permissions")
	}
	for _, tc := range []struct {
		name, input string
		items       []Entry
		message     string
	}{
		{"stale", "600", []Entry{file}, "权限已变化"},
		{"link", "600", []Entry{link}, "普通文件"},
		{"empty", "600", nil, "请选择"},
		{"batch", "600", []Entry{get("run.sh"), get("目录")}, "请选择"},
		{"traversal", "600", []Entry{{Name: "../run.sh", Kind: "file", Permissions: "755"}}, "名称无效"},
		{"refused", "600", []Entry{get("locked")}, "没有权限"},
		{"not applied", "600", []Entry{get("ignored")}, "未应用"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := change(tc.input, tc.items...); err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("got %v, want %s", err, tc.message)
			}
		})
	}
	for _, mode := range []string{"", "6", "99", "77777", "888", "-01", "+77", " 644", "0x77"} {
		if err := change(mode, get("run.sh")); err == nil {
			t.Fatalf("accepted %q", mode)
		}
	}
	if get("run.sh").Permissions != "755" {
		t.Fatal("unexpected change to link target")
	}
}

func TestPermissionsRequireRemoteSession(t *testing.T) {
	t.Parallel()
	dir, err := Local(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := Change{Action: "permissions", Path: dir.Path, Permissions: "700", Items: []Entry{{Name: "x", Kind: "file", Permissions: "644"}}}
	if err := ChangeLocal(t.Context(), c); err == nil {
		t.Fatal("accepted local chmod")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := ChangeRemote(ctx, nil, c, func() {}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
