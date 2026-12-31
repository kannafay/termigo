package files

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenWith(t *testing.T) {
	dir := t.TempDir()
	name := "项目 & 记录 (1).txt"
	target := filepath.Join(dir, name)
	application := filepath.Join(dir, "my editor.EXE")
	for _, file := range []string{target, application} {
		if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0700); err != nil {
		t.Fatal(err)
	}
	var launches int
	var app, argument string
	pick := application
	o := NewOpener(func(bool) (string, error) { return pick, nil }, func(file string) (bool, error) {
		if file != target {
			t.Fatalf("unexpected system picker target: %q", file)
		}
		return false, nil
	})
	o.start = func(exe, file string) error {
		launches++
		app, argument = exe, file
		return nil
	}
	if ok, err := o.Open(dir, name, "file", "windows"); err != nil || ok {
		t.Fatalf("system picker cancel: %v %v", ok, err)
	}
	program, err := o.PickProgram(false)
	if err != nil || program.ID == "" || program.Path != application {
		t.Fatal(program, err)
	}
	pick = ""
	if cancelled, err := o.PickProgram(false); err != nil || cancelled.ID != "" {
		t.Fatal(cancelled, err)
	}
	for _, tt := range []struct{ name, kind, id, exe string }{
		{name, "file", program.ID, application},
		{"folder", "directory", program.ID, application},
		{name, "file", "notepad", "notepad.exe"},
		{"folder", "directory", "explorer", "explorer.exe"},
	} {
		old := launches
		ok, err := o.Open(dir, tt.name, tt.kind, tt.id)
		if err != nil || !ok || launches != old+1 || !filepath.IsAbs(app) ||
			(filepath.Base(app) != tt.exe && app != tt.exe) || argument != filepath.Join(dir, tt.name) {
			t.Fatalf("open %+v: %s %q %v", tt, app, argument, err)
		}
	}
	if err := os.WriteFile(application, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Open(dir, name, "file", program.ID); err == nil || launches != 4 {
		t.Fatal("launched a changed program")
	}
	o.start = func(string, string) error { return errors.New("test") }
	if ok, err := o.Open(dir, name, "file", "notepad"); err == nil || ok {
		t.Fatal("missing launch error")
	}
}

func TestRejectUnexpectedProgramOrTarget(t *testing.T) {
	dir := t.TempDir()
	name := "test.exe"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	pick := path
	o := NewOpener(func(bool) (string, error) { return pick, nil }, nil)
	o.start = func(string, string) error { t.Fatal("unexpected launch"); return nil }
	program, err := o.PickProgram(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"editor.exe", filepath.Join(dir, "file.cmd"), path + ":x.exe", `\\server\apps\editor.exe`, dir} {
		pick = bad
		if _, err := o.PickProgram(false); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	for _, tt := range []struct{ dir, name, kind, id string }{
		{dir, name, "file", path},
		{dir, name, "file", program.ID},
		{dir, name, "file", "explorer"},
		{dir, name, "link", "notepad"},
		{dir, name, "directory", "explorer"},
		{dir, name + ":stream", "file", "notepad"},
		{dir, "..", "directory", "explorer"},
		{dir, `..\escape`, "file", "notepad"},
		{dir, "missing", "file", "notepad"},
		{"relative", name, "file", "notepad"},
		{`\\server\share`, name, "file", "notepad"},
	} {
		if ok, err := o.Open(tt.dir, tt.name, tt.kind, tt.id); err == nil || ok {
			t.Errorf("accepted %+v", tt)
		}
	}
}

func TestOpenFolder(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	file := filepath.Join(dir, "index.html")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("<html/>"), 0600); err != nil {
		t.Fatal(err)
	}

	var opened, revealed string
	o := NewOpener(nil, nil)
	o.start = func(exe, target string) error {
		if filepath.Base(exe) != "explorer.exe" {
			t.Fatalf("unexpected exe: %q", exe)
		}
		opened = target
		return nil
	}
	o.reveal = func(exe, target string) error {
		if filepath.Base(exe) != "explorer.exe" {
			t.Fatalf("unexpected exe: %q", exe)
		}
		revealed = target
		return nil
	}

	if err := o.OpenFolder(dir, ""); err != nil || opened != dir {
		t.Fatalf("open current dir: err=%v opened=%q", err, opened)
	}
	if err := o.OpenFolder(dir, "sub"); err != nil || opened != sub {
		t.Fatalf("open child dir: err=%v opened=%q", err, opened)
	}
	if err := o.OpenFolder(dir, "index.html"); err != nil || revealed != file {
		t.Fatalf("reveal child file: err=%v revealed=%q", err, revealed)
	}
	for _, bad := range []struct{ dir, name string }{
		{"relative", ""},
		{dir, ".."},
		{dir, `..\escape`},
		{dir, "missing.txt"},
		{`\\server\share`, ""},
	} {
		if err := o.OpenFolder(bad.dir, bad.name); err == nil {
			t.Errorf("accepted bad OpenFolder(%q, %q)", bad.dir, bad.name)
		}
	}
}
