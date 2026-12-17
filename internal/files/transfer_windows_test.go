//go:build integration

package files

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
)

func transferClient(t *testing.T) *sftp.Client {
	t.Helper()
	return fileClient(t, withModes(sftp.InMemHandler()))
}

func fileClient(t *testing.T, handlers sftp.Handlers) *sftp.Client {
	t.Helper()
	return fileClientWithTimeout(t, handlers, 20*time.Second)
}

func fileClientWithTimeout(t *testing.T, handlers sftp.Handlers, timeout time.Duration) *sftp.Client {
	t.Helper()
	a, b := net.Pipe()
	t.Cleanup(func() { a.Close(); b.Close() })
	if err := a.SetDeadline(time.Now().Add(timeout)); err != nil {
		t.Fatal(err)
	}
	server := sftp.NewRequestServer(b, handlers)
	go func() { defer server.Close(); _ = server.Serve() }()
	client, err := sftp.NewClientPipe(a, a)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

func send(t *testing.T, client *sftp.Client, req TransferRequest) TransferResult {
	t.Helper()
	result, err := Transfer(t.Context(), client, req, &Meter{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestTransferTree(t *testing.T) {
	t.Parallel()
	client := transferClient(t)
	src, dst := t.TempDir(), t.TempDir()
	req := TransferRequest{Local: src, Remote: "/", Name: "项目 v1.0", Upload: true}
	if err := os.MkdirAll(filepath.Join(src, req.Name, "子目录", "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte{0, 1, 255, 2, 0, 10, 13}, 1200001)
	files := map[string][]byte{".config": {}, "子目录/binary.bin": data}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(src, req.Name, name), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if got := send(t, client, req); got.Conflict || got.Name != req.Name {
		t.Fatal(got)
	}
	if got := send(t, client, req); !got.Conflict || got.CanReplace {
		t.Fatal(got)
	}
	req.Conflict = "keep"
	if got := send(t, client, req); got.Name != req.Name+" (1)" {
		t.Fatal(got)
	}
	req.Local, req.Upload, req.Conflict = dst, false, ""
	send(t, client, req)
	for name, want := range files {
		body, err := os.ReadFile(filepath.Join(dst, req.Name, name))
		if err != nil || !bytes.Equal(body, want) {
			t.Fatalf("round trip %s: %d bytes, %v", name, len(body), err)
		}
	}
	if items, err := os.ReadDir(filepath.Join(dst, req.Name, "子目录", "empty")); err != nil || len(items) != 0 {
		t.Fatal(items, err)
	}
	if got := send(t, client, req); !got.Conflict || got.CanReplace {
		t.Fatal(got)
	}
}

func TestTransferConflict(t *testing.T) {
	t.Parallel()
	client := transferClient(t)
	dir := t.TempDir()
	req := TransferRequest{Local: dir, Remote: "/", Name: "note.txt", Upload: true}
	file := filepath.Join(dir, req.Name)
	put := func(body string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name, want string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(b) != want {
			t.Fatalf("%s = %q, %v", name, b, err)
		}
	}
	put("first")
	send(t, client, req)
	put("second")
	if got := send(t, client, req); !got.Conflict || !got.CanReplace {
		t.Fatal(got)
	}
	req.Upload = false
	if got := send(t, client, req); !got.Conflict || !got.CanReplace {
		t.Fatal(got)
	}
	check(req.Name, "second")
	req.Conflict = "keep"
	for _, want := range []string{"note (1).txt", "note (2).txt"} {
		if got := send(t, client, req); got.Name != want {
			t.Fatal(got)
		}
		check(want, "first")
	}
	req.Upload, req.Conflict = true, "replace"
	send(t, client, req)
	put("third")
	req.Upload = false
	send(t, client, req)
	check(req.Name, "second")
}

func TestTransferCancelAndDisconnect(t *testing.T) {
	t.Parallel()
	client := transferClient(t)
	dir := t.TempDir()
	req := TransferRequest{Local: dir, Remote: "/", Name: "file.bin", Upload: true}
	file := filepath.Join(dir, req.Name)
	if err := os.WriteFile(file, make([]byte, 4<<20), 0600); err != nil {
		t.Fatal(err)
	}
	cancelMidCopy := func() {
		t.Helper()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		ticks := 0
		_, err := Transfer(ctx, client, req, &Meter{}, func() {
			ticks++
			if ticks == 6 {
				cancel()
			}
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel: %v", err)
		}
	}
	cancelMidCopy()
	if entries, err := client.ReadDir("/"); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	send(t, client, req)
	if err := os.WriteFile(file, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	req.Upload, req.Conflict = false, "replace"
	cancelMidCopy()
	ticks := 0
	_, err := Transfer(t.Context(), client, req, &Meter{}, func() {
		ticks++
		if ticks == 6 {
			client.Close()
		}
	})
	if err == nil {
		t.Fatal("disconnect must fail")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "original" {
		t.Fatal("lost destination", err)
	}
}

func TestTransferRejectsInvalidChildren(t *testing.T) {
	t.Parallel()
	client := transferClient(t)
	dir := t.TempDir()
	req := TransferRequest{Local: dir, Remote: "/", Name: "tree"}
	for _, name := range []string{"", ".", "..", "/", "../file", `..\file`, "C:system", "NUL.txt", "AUX", "name:stream", "file.", "file ", "a\n", "a*"} {
		if validName(name) {
			t.Errorf("accepted name %q", name)
		}
	}
	if err := client.Mkdir("/tree"); err != nil {
		t.Fatal(err)
	}
	if err := client.Mkdir("/tree/a"); err != nil {
		t.Fatal(err)
	}
	if err := client.Symlink("/tree", "/tree/loop"); err != nil {
		t.Fatal(err)
	}
	if _, err := Transfer(t.Context(), client, req, &Meter{}, func() {}); err == nil {
		t.Fatal("followed symlink")
	}
	if err := client.Remove("/tree/loop"); err != nil {
		t.Fatal(err)
	}
	if err := client.Mkdir("/tree/bad:stream"); err != nil {
		t.Fatal(err)
	}
	if _, err := Transfer(t.Context(), client, req, &Meter{}, func() {}); err == nil {
		t.Fatal("accepted a path component")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestTransferRechecksReplacement(t *testing.T) {
	for _, mode := range []string{"upload", "download", "chmod", "ignored"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			client := transferClient(t)
			if mode == "ignored" {
				// This server accepts chmod without changing the mode.
				client = fileClient(t, sftp.InMemHandler())
			}
			req := TransferRequest{Local: t.TempDir(), Remote: "/", Name: "note", Upload: mode != "download", Conflict: "replace"}
			local := filepath.Join(req.Local, req.Name)
			if err := os.WriteFile(local, []byte("local"), 0600); err != nil {
				t.Fatal(err)
			}
			putText(t, client, req.Name, "other")
			if err := client.Chmod("/note", 0600); err != nil {
				t.Fatal(err)
			}
			changed := false
			meter := &Meter{}
			_, err := Transfer(t.Context(), client, req, meter, func() {
				if changed || mode == "ignored" {
					return
				}
				if !req.Upload {
					parts, _ := filepath.Glob(filepath.Join(req.Local, "*.part"))
					if len(parts) == 0 {
						return
					}
					if err := os.WriteFile(local, []byte("newer"), 0600); err != nil {
						t.Fatal(err)
					}
				} else {
					items, err := client.ReadDir("/")
					if err != nil {
						t.Fatal(err)
					}
					if len(items) != 2 {
						return
					}
					for _, item := range items {
						if strings.HasSuffix(item.Name(), ".part") && item.Mode().Perm() != 0600 {
							t.Fatal("staging file was readable")
						}
					}
					if mode == "chmod" {
						if err := client.Chmod("/note", 0640); err != nil {
							t.Fatal(err)
						}
					} else {
						putText(t, client, req.Name, "newer")
					}
				}
				changed = true
			})
			if mode == "ignored" {
				if err == nil || meter.Snapshot().Bytes != 0 {
					t.Fatal("uploaded despite failed chmod", err)
				}
			} else if !changed || !errors.Is(err, errChanged) {
				t.Fatal("overwrote concurrent change", err)
			}
			remote, err := client.ReadDir("/")
			if err != nil || len(remote) != 1 || remote[0].Name() != req.Name {
				t.Fatal(remote, err)
			}
			if entries, err := os.ReadDir(req.Local); err != nil || len(entries) != 1 {
				t.Fatal(entries, err)
			}
			want := "other"
			if mode == "upload" {
				want = "newer"
			}
			if rawText(t, client, req.Name) != want || mode == "chmod" && remote[0].Mode().Perm() != 0640 {
				t.Fatal("changed remote target")
			}
			if data, err := os.ReadFile(local); err != nil || mode == "download" && string(data) != "newer" {
				t.Fatal("changed local target", err)
			}
		})
	}
}

func TestTransferDoesNotReplaceLateArrival(t *testing.T) {
	t.Parallel()
	client := transferClient(t)
	dir := t.TempDir()
	req := TransferRequest{Local: dir, Remote: "/", Name: "a.txt", Upload: true}
	name := filepath.Join(dir, req.Name)
	if err := os.WriteFile(name, []byte("remote"), 0600); err != nil {
		t.Fatal(err)
	}
	send(t, client, req)
	req.Local, req.Upload = t.TempDir(), false
	target := filepath.Join(req.Local, req.Name)
	_, err := Transfer(t.Context(), client, req, &Meter{}, func() {
		if files, _ := filepath.Glob(filepath.Join(req.Local, "*.part")); len(files) > 0 {
			if err := os.WriteFile(target, []byte("concurrent"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	})
	if err == nil {
		t.Fatal("overwrote a file created during the transfer")
	}
	if body, err := os.ReadFile(target); err != nil || string(body) != "concurrent" {
		t.Fatalf("late arrival: %q %v", body, err)
	}
}

func TestDownloadForExternalProgram(t *testing.T) {
	client := transferClient(t)
	source, dest := t.TempDir(), t.TempDir()
	const name = "文件 & demo.bin"
	raw := []byte{0, 255, 0, 1}
	if err := os.WriteFile(filepath.Join(source, name), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, name), []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	send(t, client, TransferRequest{Local: source, Remote: "/", Name: name, Upload: true})
	req := TransferRequest{Remote: "/", Name: name, Kind: "file", Local: dest, Conflict: "keep"}
	result := send(t, client, req)
	if result.Name != "文件 & demo (1).bin" {
		t.Fatalf("saved as %q", result.Name)
	}
	for filename, expected := range map[string][]byte{name: []byte("local"), result.Name: raw} {
		data, err := os.ReadFile(filepath.Join(dest, filename))
		if err != nil || !bytes.Equal(data, expected) {
			t.Fatalf("%s %q %v", filename, data, err)
		}
	}
	if err := client.Mkdir("/project"); err != nil {
		t.Fatal(err)
	}
	if err := client.Mkdir("/project/nested"); err != nil {
		t.Fatal(err)
	}
	req.Name = "project"
	_, err := Transfer(t.Context(), client, req, &Meter{}, func() {})
	if !errors.Is(err, errChanged) {
		t.Fatalf("file replaced with directory: %v", err)
	}
	req.Kind = "directory"
	folder := send(t, client, req)
	if info, err := os.Stat(filepath.Join(dest, folder.Name, "nested")); err != nil || !info.IsDir() {
		t.Fatal(err)
	}
}
