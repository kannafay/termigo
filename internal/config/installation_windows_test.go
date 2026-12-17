package config

import (
	"path/filepath"
	"testing"
)

func TestMatchesInstallation(t *testing.T) {
	const dir = `C:\Users\测试用户\AppData\Local\Programs\Termigo`
	for _, tc := range []struct {
		exe, location string
		installed     bool
	}{
		{dir + `\Termigo.exe`, dir, true},
		{dir + `\TERMIGO.EXE`, dir + `\`, true},
		{`E:\Termigo\Termigo.exe`, dir, false},
		{dir + `\copy\Termigo.exe`, dir, false},
		{dir + `\copy.exe`, dir, false},
		{dir + `\Termigo.exe`, "", false},
		{"Termigo.exe", ".", false},
	} {
		if got := matchesInstallation(tc.exe, tc.location); got != tc.installed {
			t.Errorf("matchesInstallation(%q, %q) = %v", tc.exe, tc.location, got)
		}
	}
}

func TestStandaloneDefaultsToPortable(t *testing.T) {
	home := t.TempDir()
	t.Setenv("APPDATA", home)
	dir := t.TempDir()
	exe := filepath.Join(dir, "Termigo.exe")
	for range 2 {
		profile, err := Resolve(exe, DefaultPortable(exe))
		if err != nil || !profile.Portable || profile.Directory != filepath.Join(dir, "data") {
			t.Fatalf("standalone profile: %+v %v", profile, err)
		}
	}
}
