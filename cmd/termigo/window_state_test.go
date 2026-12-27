package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kannafay/termigo/internal/config"
)

func TestWindowStateTrackerPersistDropsStaleGeneration(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := config.New(config.Profile{Directory: dir}, nil)
	tracker := &windowStateTracker{
		cfg:     cfg,
		saveGen: 2,
	}

	stale := config.WindowState{Version: 1, HasBounds: true, X: 10, Y: 20, Width: 900, Height: 600}
	tracker.persist(1, stale)
	if _, err := os.Stat(filepath.Join(dir, "window.json")); !os.IsNotExist(err) {
		t.Fatalf("stale generation wrote window.json: err=%v", err)
	}

	fresh := config.WindowState{Version: 1, HasBounds: true, X: 100, Y: 80, Width: 1280, Height: 780}
	tracker.persist(2, fresh)
	got := cfg.LoadWindowState()
	if got != fresh {
		t.Fatalf("LoadWindowState() = %+v, want %+v", got, fresh)
	}

	// Resetting with tracker not yet ready still invalidates pending generations and removes window.json.
	cfg.SetWindowResetter(tracker.resetToDefault)
	if err := cfg.ResetWindowState(); err != nil {
		t.Fatalf("ResetWindowState: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "window.json")); !os.IsNotExist(err) {
		t.Fatalf("window.json remained after reset: err=%v", err)
	}
	// Previous generation 2 must now be stale and dropped.
	tracker.persist(2, fresh)
	if _, err := os.Stat(filepath.Join(dir, "window.json")); !os.IsNotExist(err) {
		t.Fatalf("post-reset stale generation recreated window.json: err=%v", err)
	}
}
