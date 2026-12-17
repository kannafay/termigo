package config

import (
	"path/filepath"
	"testing"
)

func TestProfileLocations(t *testing.T) {
	home := t.TempDir()
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	exe := filepath.Join(t.TempDir(), "Termigo.exe")
	standard, err := Resolve(exe, false)
	if err != nil || standard.Portable || standard.Directory != filepath.Join(home, "Termigo") {
		t.Fatalf("standard profile: %+v %v", standard, err)
	}
	portable, err := Resolve(exe, true)
	if err != nil || !portable.Portable || portable.Directory != filepath.Join(filepath.Dir(exe), "data") {
		t.Fatalf("explicit portable profile: %+v %v", portable, err)
	}
}
