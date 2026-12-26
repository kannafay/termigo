//go:build integration

package files

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/pkg/sftp"
)

func putText(t *testing.T, client *sftp.Client, name, text string) {
	t.Helper()
	f, err := client.Create("/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(f, text); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func rawText(t *testing.T, client *sftp.Client, name string) string {
	t.Helper()
	f, err := client.Open("/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRemoteText(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, raw, ending string
		withBOM           bool
	}{
		{"empty", "", "LF", false}, {"LF", "a\nb\n", "LF", false}, {"CRLF", bom + "中文\r\n第二行", "CRLF", true}, {"mixed", "\n\r\n\r", "混合换行", false}, {"CR", "a\rb", "CR", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := fileClient(t, withModes(sftp.InMemHandler()))
			const name = "配置 文件.txt"
			putText(t, client, name, tc.raw)
			if err := client.Chmod("/"+name, 0750); err != nil {
				t.Fatal(err)
			}
			doc, err := ReadText(t.Context(), client, "/", name, func() {})
			if err != nil || doc.Revision == "" || doc.BOM != tc.withBOM || doc.Ending != tc.ending || doc.ReadOnly != "" || strings.Contains(doc.Text, "\r") || strings.HasPrefix(doc.Text, bom) {
				t.Fatal(doc, err)
			}
			edit := TextEdit{Path: "/", Name: name, Revision: doc.Revision, Text: doc.Text + "修改"}
			for range 2 {
				next, err := SaveText(t.Context(), client, edit, func() {})
				if err != nil || next == edit.Revision {
					t.Fatal(next, err)
				}
				edit.Revision = next
				edit.Text += "修改"
			}
			if got := rawText(t, client, name); got != tc.raw+"修改修改" {
				t.Fatalf("unexpected content %q", got)
			}
			info, err := client.Lstat("/" + name)
			if err != nil || info.Mode().Perm() != 0750 {
				t.Fatal(info, err)
			}
		})
	}
}

func TestRemoteTextRejectsUnsafeFiles(t *testing.T) {
	t.Parallel()
	client := transferClient(t)
	read := func(name string) error { _, err := ReadText(t.Context(), client, "/", name, func() {}); return err }
	putText(t, client, "data", "test")
	if err := client.Symlink("/data", "/link"); err != nil {
		t.Fatal(err)
	}
	if err := client.Mkdir("/dir"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "dir", "link", "..", "./data", "../data", "/data"} {
		if err := read(name); err == nil {
			t.Fatalf("opened unsupported path %q", name)
		}
	}
	for _, raw := range []string{"a\x00b", "\xff\xfe", "\x01binary"} {
		putText(t, client, "data", raw)
		if !errors.Is(read("data"), errTextEncoding) {
			t.Fatal("accepted binary")
		}
	}
	putText(t, client, "data", strings.Repeat("a", maxTextSize+1))
	if !errors.Is(read("data"), errTextTooLarge) {
		t.Fatal("accepted oversized file")
	}
	putText(t, client, "elfbin", "\x7fELF"+strings.Repeat("\x00", maxTextSize))
	if !errors.Is(read("elfbin"), errTextEncoding) {
		t.Fatal("expected binary error for oversized ELF binary")
	}
}

func TestRemoteSaveDetectsConcurrentChange(t *testing.T) {
	t.Parallel()
	client := fileClient(t, withModes(sftp.InMemHandler()))
	putText(t, client, "config", "orig")
	doc, err := ReadText(t.Context(), client, "/", "config", func() {})
	if err != nil {
		t.Fatal(err)
	}
	edit := TextEdit{Path: "/", Name: "config", Revision: doc.Revision, Text: "mine"}
	// Change the original after the first check, while the staged file exists.
	_, err = SaveText(t.Context(), client, edit, func() {
		entries, err := client.ReadDir("/")
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) > 1 {
			putText(t, client, "config", "peer")
		}
	})
	if !errors.Is(err, errTextConflict) || rawText(t, client, "config") != "peer" {
		t.Fatal("lost a concurrent change", err)
	}
	entries, err := client.ReadDir("/")
	if err != nil || len(entries) != 1 {
		t.Fatal("staging file left behind", err)
	}
}

func TestRemoteSavePreservesOriginal(t *testing.T) {
	t.Parallel()
	client := fileClient(t, withModes(sftp.InMemHandler()))
	putText(t, client, "locked", "orig")
	doc, err := ReadText(t.Context(), client, "/", "locked", func() {})
	if err != nil {
		t.Fatal(err)
	}
	edit := TextEdit{Path: "/", Name: "locked", Revision: doc.Revision, Text: "mine"}
	if _, err := SaveText(t.Context(), client, edit, func() {}); err == nil {
		t.Fatal("rename should fail")
	}
	if got := rawText(t, client, "locked"); got != "orig" {
		t.Fatal(got)
	}
	putText(t, client, "locked", "peer")
	if _, err := SaveText(t.Context(), client, edit, func() {}); !errors.Is(err, errTextConflict) {
		t.Fatal(err)
	}
	if got := rawText(t, client, "locked"); got != "peer" {
		t.Fatal(got)
	}
	entries, err := client.ReadDir("/")
	if err != nil || len(entries) != 1 {
		t.Fatal("staging files left behind", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := SaveText(ctx, client, edit, func() {}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestEncodedSizeLimit(t *testing.T) {
	src := textSource{data: []byte(bom + "a\r\n")}
	if _, err := src.encode(strings.Repeat("a", maxTextSize-4) + "\n"); !errors.Is(err, errTextTooLarge) {
		t.Fatal(err)
	}
	if _, err := src.encode(string(bytes.Repeat([]byte{0}, 10))); !errors.Is(err, errTextEncoding) {
		t.Fatal(err)
	}
}
