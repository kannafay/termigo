package files

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsValidLocalDir(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{
		`C:\`,
		`C:\Users\kanna`,
		`\\wsl.localhost\Ubuntu`,
		`\\wsl.localhost\Ubuntu\root`,
		`\\wsl$\Ubuntu-24.04\home\dev`,
	} {
		if !isValidLocalDir(ok) {
			t.Fatalf("expected valid local dir: %q", ok)
		}
	}
	for _, bad := range []string{
		"",
		"relative\\path",
		`\\other-server\share`,
		`\\wsl.localhost\`,
		"C:\\bad\x00dir",
	} {
		if isValidLocalDir(bad) {
			t.Fatalf("expected invalid local dir: %q", bad)
		}
	}
}

func TestReadAndSaveLocalText(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	raw := bom + "第一行\r\n第二行\r\n"
	filePath := filepath.Join(dir, "demo.txt")
	if err := os.WriteFile(filePath, []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}

	doc, err := ReadLocalText(t.Context(), dir, "demo.txt")
	if err != nil {
		t.Fatalf("ReadLocalText: %v", err)
	}
	if !doc.BOM || doc.Ending != "CRLF" || doc.Text != "第一行\n第二行\n" || doc.Revision == "" {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	rev, err := SaveLocalText(t.Context(), TextEdit{
		Path:     dir,
		Name:     "demo.txt",
		Revision: doc.Revision,
		Text:     "第一行\n已修改\n",
	})
	if err != nil || rev == "" || rev == doc.Revision {
		t.Fatalf("SaveLocalText: rev=%q err=%v", rev, err)
	}
	got, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != bom+"第一行\r\n已修改\r\n" {
		t.Fatalf("unexpected saved bytes: %q", string(got))
	}

	// Stale revision must be rejected without overwriting.
	if _, err := SaveLocalText(t.Context(), TextEdit{
		Path:     dir,
		Name:     "demo.txt",
		Revision: doc.Revision,
		Text:     "stale",
	}); !errors.Is(err, errTextConflict) {
		t.Fatalf("expected errTextConflict, got %v", err)
	}

	// Oversized ELF binary reports encoding error instead of size error.
	binPath := filepath.Join(dir, "goecs")
	if err := os.WriteFile(binPath, append([]byte("\x7fELF\x02\x01\x01\x00"), make([]byte, maxTextSize)...), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLocalText(t.Context(), dir, "goecs"); !errors.Is(err, errLocalTextEncoding) {
		t.Fatalf("expected errLocalTextEncoding for oversized ELF, got %v", err)
	}

	// Oversized UTF-8 text reports size error.
	bigPath := filepath.Join(dir, "big.log")
	if err := os.WriteFile(bigPath, []byte(strings.Repeat("a", maxTextSize+1)), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLocalText(t.Context(), dir, "big.log"); !errors.Is(err, errTextTooLarge) {
		t.Fatalf("expected errTextTooLarge for oversized text, got %v", err)
	}
}

func TestSaveLocalTextReadOnlyDoesNotLeakTemp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	filePath := filepath.Join(dir, "readonly.txt")
	if err := os.WriteFile(filePath, []byte("locked\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filePath, 0444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filePath, 0644) })

	doc, err := ReadLocalText(t.Context(), dir, "readonly.txt")
	if err != nil {
		t.Fatalf("ReadLocalText: %v", err)
	}
	if _, err := SaveLocalText(t.Context(), TextEdit{
		Path:     dir,
		Name:     "readonly.txt",
		Revision: doc.Revision,
		Text:     "changed\n",
	}); err == nil {
		t.Fatal("expected SaveLocalText to fail on read-only Windows file")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "readonly.txt" {
		names := make([]string, len(entries))
		for i, e := range entries {
			names[i] = e.Name()
		}
		t.Fatalf("expected no leaked temp files, found: %v", names)
	}
}
