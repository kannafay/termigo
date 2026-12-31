package files

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalFileWatcherDetectsWriteAndAtomicSave(t *testing.T) {
	dir := t.TempDir()
	name := "index.html"
	full := filepath.Join(dir, name)
	if err := os.WriteFile(full, []byte("<h1>v1</h1>\n"), 0644); err != nil {
		t.Fatalf("write initial file: %v", err)
	}

	w := NewLocalFileWatcher()
	w.debounce = 20 * time.Millisecond
	t.Cleanup(w.Close)

	changed := make(chan struct{}, 4)
	id, err := w.Watch(dir, name, func(string) {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}

	// Direct write should fire a change notification.
	if err := os.WriteFile(full, []byte("<h1>v2</h1>\n"), 0644); err != nil {
		t.Fatalf("write v2: %v", err)
	}
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for direct write event")
	}

	// Unrelated sibling file should NOT fire a notification.
	if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("ignore"), 0644); err != nil {
		t.Fatalf("write other.txt: %v", err)
	}
	select {
	case <-changed:
		t.Fatal("unexpected notification for unrelated sibling file")
	case <-time.After(120 * time.Millisecond):
	}

	// Atomic SaveLocalText (temp file + MoveFileEx) should fire a notification.
	doc, err := ReadLocalText(t.Context(), dir, name)
	if err != nil {
		t.Fatalf("ReadLocalText: %v", err)
	}
	if _, err := SaveLocalText(t.Context(), TextEdit{
		Path:     dir,
		Name:     name,
		Revision: doc.Revision,
		Text:     "<h1>v3</h1>\n",
	}); err != nil {
		t.Fatalf("SaveLocalText: %v", err)
	}
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for atomic save event")
	}

	// After Unwatch, further edits must not fire notifications.
	w.Unwatch(id)
	if err := os.WriteFile(full, []byte("<h1>v4</h1>\n"), 0644); err != nil {
		t.Fatalf("write v4: %v", err)
	}
	select {
	case <-changed:
		t.Fatal("unexpected notification after Unwatch")
	case <-time.After(120 * time.Millisecond):
	}
}

func TestWatchDirKeyNormalizesWSLRootAndRemoteNames(t *testing.T) {
	a := watchDirKey(`\\wsl.localhost\Ubuntu`)
	b := watchDirKey(`\\wsl.localhost\Ubuntu\`)
	c := watchDirKey(`\\WSL.LOCALHOST\ubuntu`)
	if a != b || a != c {
		t.Fatalf("expected identical normalized WSL root keys, got %q %q %q", a, b, c)
	}
	// POSIX remote names like con.txt are valid on Linux even though Windows reserves them.
	if !(remoteFolder{}).valid("con.txt") {
		t.Fatal("expected POSIX remote name con.txt valid")
	}
	if (remoteFolder{}).valid("../escape") {
		t.Fatal("expected traversal remote name rejected")
	}
}
