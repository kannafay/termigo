package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveBackup(t *testing.T) {
	t.Parallel()
	profile := Profile{Directory: t.TempDir()}
	var path string
	s := New(profile, func() (string, error) { return path, nil })
	const data = `{"format":"termigo","version":1}`
	if saved, err := s.SaveBackup(data); saved || err != nil {
		t.Fatalf("cancel: %v %v", saved, err)
	}
	path = filepath.Join(profile.Directory, "hosts.json")
	if saved, err := s.SaveBackup(data); saved || err == nil {
		t.Fatal("wrote into live profile")
	}
	path = filepath.Join(t.TempDir(), "backup.json")
	if saved, err := s.SaveBackup(data); !saved || err != nil {
		t.Fatalf("save: %v %v", saved, err)
	}
	if _, err := s.SaveBackup("invalid"); err == nil {
		t.Fatal("accepted malformed JSON")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != data {
		t.Fatalf("bad saved file: %v %v", got, err)
	}
}
