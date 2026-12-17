package update

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestSwapCleanup(t *testing.T) {
	for _, tc := range []struct {
		name, running          string
		removeOld, removeStage bool
	}{
		{"successful replacement", "new", true, false},
		{"original relaunched", "original", false, true},
		{"unexpected running version", "other", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			write := func(name, value string) string {
				t.Helper()
				path := filepath.Join(root, name)
				if err := os.WriteFile(path, []byte(value), 0600); err != nil {
					t.Fatal(err)
				}
				return path
			}
			exe := write("Termigo.exe", tc.running)
			const stage = "wails-update-123"
			if err := os.Mkdir(filepath.Join(root, stage), 0700); err != nil {
				t.Fatal(err)
			}
			payload := write(filepath.Join(stage, "Termigo-1.2.3-windows-amd64-update.exe"), "new")
			extra := write(filepath.Join(stage, "unrelated.txt"), "keep")
			start := time.Now().Add(-time.Second).UnixNano()
			old := func(n int64, content string) string {
				return write("Termigo.exe.old."+strconv.FormatInt(n, 10), content)
			}
			previous := old(start+1, "original")
			unrelated := []string{exe, extra, old(start-1, "original"), old(start, "other"), write("Termigo.exe.old.manual", "original")}
			r := swapReceipt{Start: start, Previous: fileDigest(previous), Next: fileDigest(payload), Stage: stage, Version: "1.2.3"}
			r.clean(exe)
			for _, path := range append(unrelated, previous, payload) {
				_, err := os.Stat(path)
				wantRemoved := path == previous && tc.removeOld || path == payload && tc.removeStage
				if os.IsNotExist(err) != wantRemoved || err != nil && !os.IsNotExist(err) {
					t.Fatalf("%s: %v, want removed=%t", path, err, wantRemoved)
				}
			}
		})
	}
}
