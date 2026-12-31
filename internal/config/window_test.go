package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveWindowBoundsDefaultsAcrossScreens(t *testing.T) {
	// 1) 1920x1080 @ 125% (work area 1536x816): exact 1280x780 centered.
	r := ResolveWindowBounds(WindowState{}, []WorkArea{{X: 0, Y: 0, Width: 1536, Height: 816}}, 0)
	if !r.HasPos || r.Width != 1280 || r.Height != 780 || r.X != 128 || r.Y != 18 || r.Maximized {
		t.Fatalf("1080p@125%% default: %+v", r)
	}

	// 2) 1920x1080 @ 150% (work area 1280x672): clamped inside work area above taskbar.
	r = ResolveWindowBounds(WindowState{}, []WorkArea{{X: 0, Y: 0, Width: 1280, Height: 672}}, 0)
	if !r.HasPos || r.Width != 1248 || r.Height != 648 || r.X != 16 || r.Y != 12 {
		t.Fatalf("1080p@150%% default: %+v", r)
	}

	// 3) 1366x768 @ 100% (work area 1366x720): height clamped cleanly above taskbar.
	r = ResolveWindowBounds(WindowState{}, []WorkArea{{X: 0, Y: 0, Width: 1366, Height: 720}}, 0)
	if !r.HasPos || r.Width != 1280 || r.Height != 696 || r.X != 43 || r.Y != 12 {
		t.Fatalf("1366x768 default: %+v", r)
	}

	// 4) No monitors reported: fallback without position.
	r = ResolveWindowBounds(WindowState{Maximized: true}, nil, 0)
	if r.HasPos || r.Width != DefaultWindowWidth || r.Height != DefaultWindowHeight || !r.Maximized {
		t.Fatalf("empty screens fallback: %+v", r)
	}
}

func TestResolveWindowBoundsMultiMonitorAndClamping(t *testing.T) {
	areas := []WorkArea{
		{X: 0, Y: 0, Width: 1536, Height: 816},
		{X: 1536, Y: 0, Width: 1920, Height: 1032},
	}

	// 1) Restores exact saved bounds on secondary monitor + maximized flag.
	saved := WindowState{HasBounds: true, X: 1700, Y: 80, Width: 1400, Height: 860, Maximized: true}
	r := ResolveWindowBounds(saved, areas, 0)
	if !r.HasPos || r.X != 1700 || r.Y != 80 || r.Width != 1400 || r.Height != 860 || !r.Maximized {
		t.Fatalf("secondary monitor restore: %+v", r)
	}

	// 2) Secondary monitor unplugged: clamps size to primary work area and re-centers.
	r = ResolveWindowBounds(saved, areas[:1], 0)
	if !r.HasPos || r.Width != 1400 || r.Height != 816 || r.X != 68 || r.Y != 0 || !r.Maximized {
		t.Fatalf("unplugged monitor fallback: %+v", r)
	}

	// 3) Window dragged partially off-screen is pulled cleanly back inside work area.
	drifted := WindowState{HasBounds: true, X: 1200, Y: -40, Width: 1100, Height: 700}
	r = ResolveWindowBounds(drifted, areas[:1], 0)
	if !r.HasPos || r.X != 436 || r.Y != 0 || r.Width != 1100 || r.Height != 700 {
		t.Fatalf("off-screen clamping: %+v", r)
	}

	// 4) Undersized saved dimensions respect MinWindowWidth / MinWindowHeight.
	tiny := WindowState{HasBounds: true, X: 100, Y: 100, Width: 400, Height: 300}
	r = ResolveWindowBounds(tiny, areas[:1], 0)
	if r.Width != MinWindowWidth || r.Height != MinWindowHeight {
		t.Fatalf("min size clamping: %+v", r)
	}
}

func TestWindowStatePersistenceAndReset(t *testing.T) {
	dir := t.TempDir()
	svc := New(Profile{Directory: dir}, nil)

	if got := svc.LoadWindowState(); got.HasBounds || got.Maximized {
		t.Fatalf("expected empty initial window state: %+v", got)
	}

	want := WindowState{HasBounds: true, X: 120, Y: 48, Width: 1320, Height: 820, Maximized: true}
	if err := svc.SaveWindowState(want); err != nil {
		t.Fatal(err)
	}

	got := New(Profile{Directory: dir}, nil).LoadWindowState()
	want.Version = 1
	if got != want {
		t.Fatalf("reloaded window state mismatch: got %+v want %+v", got, want)
	}

	// Corrupt window.json falls back cleanly without failing.
	if err := os.WriteFile(filepath.Join(dir, "window.json"), []byte("{bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := svc.LoadWindowState(); got.HasBounds || got.Maximized {
		t.Fatalf("expected corrupt file fallback: %+v", got)
	}

	// ResetWindowState deletes window.json and invokes the reset hook.
	if err := svc.SaveWindowState(want); err != nil {
		t.Fatal(err)
	}
	resetCalled := false
	svc.SetWindowResetter(func() { resetCalled = true })
	if err := svc.ResetWindowState(); err != nil {
		t.Fatal(err)
	}
	if !resetCalled {
		t.Fatal("expected reset hook to be invoked")
	}
	if _, err := os.Stat(filepath.Join(dir, "window.json")); !os.IsNotExist(err) {
		t.Fatalf("expected window.json removed, got %v", err)
	}
}

func TestResolveWindowBoundsSkipsInvalidWorkAreas(t *testing.T) {
	// Leading 0x0 monitor must be filtered so the valid monitor is used cleanly.
	r := ResolveWindowBounds(WindowState{}, []WorkArea{
		{X: 0, Y: 0, Width: 0, Height: 0},
		{X: 100, Y: 0, Width: 1536, Height: 816},
	}, 0)
	if !r.HasPos || r.Width != 1280 || r.Height != 780 || r.X != 228 || r.Y != 18 {
		t.Fatalf("expected valid secondary work area, got %+v", r)
	}

	// All invalid work areas fall back cleanly without setting position.
	fallback := ResolveWindowBounds(WindowState{}, []WorkArea{{Width: 0, Height: 0}}, 0)
	if fallback.HasPos || fallback.Width != DefaultWindowWidth || fallback.Height != DefaultWindowHeight {
		t.Fatalf("expected default fallback on all-zero areas, got %+v", fallback)
	}
}
