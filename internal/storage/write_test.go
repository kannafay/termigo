package storage

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestReplace(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "document.json")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("got %q, %v, want %q", got, err, want)
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 1 {
			t.Fatalf("expected only the destination, got %v, %v", files, err)
		}
	}

	failed := errors.New("write interrupted")
	err := Replace(path, ".test-*", func(w io.Writer) error {
		if _, err := io.WriteString(w, "partial"); err != nil {
			return err
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != "old" {
			t.Fatalf("destination changed during write: %q, %v", got, err)
		}
		return failed
	})
	if !errors.Is(err, failed) {
		t.Fatalf("lost write error: %v", err)
	}
	check("old")

	if err := Replace(path, ".test-*", func(w io.Writer) error {
		_, err := io.WriteString(w, "new")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	check("new")
}

func TestFailedRenameCleansUp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "existing")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := Replace(path, ".test-*", func(io.Writer) error { return nil }); err == nil {
		t.Fatal("replaced a directory")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || !files[0].IsDir() {
		t.Fatalf("unexpected contents after rename failure: %v, %v", files, err)
	}
}

func TestWriteAndClose(t *testing.T) {
	t.Parallel()
	f, err := os.CreateTemp(t.TempDir(), "exclusive-*")
	if err != nil {
		t.Fatal(err)
	}
	failed := errors.New("encode failed")
	if err := WriteAndClose(f, func(io.Writer) error { return failed }); !errors.Is(err, failed) {
		t.Fatalf("got %v, want original write error", err)
	}
	if err := f.Close(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("file was not closed after failure: %v", err)
	}
	if err := WriteAndClose(f, func(io.Writer) error { return nil }); err == nil {
		t.Fatalf("ignored sync or close failure: %v", err)
	}
}
