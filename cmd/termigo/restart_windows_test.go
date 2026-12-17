package main

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kannafay/termigo/internal/config"
	"github.com/kannafay/termigo/internal/update"
)

func TestRestartPreservesProfile(t *testing.T) {
	for _, tc := range []struct {
		name       string
		handoff    string
		args       []string
		standalone bool
		portable   bool
	}{
		{name: "after update", handoff: "1", portable: true},
		{name: "explicit", args: []string{"--portable"}, portable: true},
		{name: "standalone", standalone: true, portable: true},
		{name: "installed"},
		{name: "explicit standard", standalone: true, args: []string{"--portable=false"}},
		{name: "after standard update", standalone: true, handoff: "0"},
		{name: "explicit override", handoff: "1", args: []string{"--portable=false"}},
		{name: "positional argument", args: []string{"--", "--portable"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("APPDATA", t.TempDir())
			t.Setenv("TERMIGO_UPDATE_PORTABLE", tc.handoff)
			dir := t.TempDir()
			exe := filepath.Join(dir, "Termigo.exe")
			want := filepath.Join(os.Getenv("APPDATA"), "Termigo")
			if tc.portable {
				want = filepath.Join(dir, "data")
			}
			args := tc.args
			for launch := range 3 {
				flags := flag.NewFlagSet("Termigo", flag.ContinueOnError)
				portable := flags.Bool("portable", update.TakePortable(tc.standalone), "")
				if err := flags.Parse(args); err != nil {
					t.Fatal(err)
				}
				profile, err := config.Resolve(exe, *portable)
				if err != nil || profile.Portable != tc.portable || profile.Directory != want {
					t.Fatalf("launch %d with %q: %+v, %v", launch, args, profile, err)
				}
				next := restartArgs(profile.Portable, flags.Args())
				if launch > 0 && !slices.Equal(next, args) {
					t.Fatalf("restart arguments changed: %q -> %q", args, next)
				}
				args = next
			}
			if _, err := os.Stat(filepath.Join(dir, "portable.flag")); !os.IsNotExist(err) {
				t.Fatal("restart created a portable marker")
			}
		})
	}
}
