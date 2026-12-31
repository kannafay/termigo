package main

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/kannafay/termigo/internal/config"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

type windowStateTracker struct {
	app    *application.App
	window *application.WebviewWindow
	cfg    *config.Service

	ready         atomic.Bool
	suppressing   atomic.Bool
	suppressUntil atomic.Int64

	mu        sync.Mutex
	state     config.WindowState
	lastSaved config.WindowState
	dirty     bool
	timer     *time.Timer
	saveGen   uint64

	saveMu sync.Mutex
}

func screenWorkAreas(app *application.App) ([]config.WorkArea, int) {
	if app == nil || app.Screen == nil {
		return nil, 0
	}
	screens := app.Screen.GetAll()
	areas := make([]config.WorkArea, 0, len(screens))
	primary := 0
	for _, s := range screens {
		if s == nil {
			continue
		}
		if s.IsPrimary {
			primary = len(areas)
		}
		areas = append(areas, config.WorkArea{
			X:      s.WorkArea.X,
			Y:      s.WorkArea.Y,
			Width:  s.WorkArea.Width,
			Height: s.WorkArea.Height,
		})
	}
	return areas, primary
}

func attachWindowState(app *application.App, window *application.WebviewWindow, cfg *config.Service) func() {
	t := &windowStateTracker{
		app:    app,
		window: window,
		cfg:    cfg,
	}
	cfg.SetWindowResetter(t.resetToDefault)

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		t.applyInitial()
	})

	onGeometry := func(*application.WindowEvent) {
		t.capture(false)
	}
	window.OnWindowEvent(events.Common.WindowDidMove, onGeometry)
	window.OnWindowEvent(events.Common.WindowDidResize, onGeometry)
	window.OnWindowEvent(events.Common.WindowMaximise, onGeometry)
	window.OnWindowEvent(events.Common.WindowUnMaximise, onGeometry)
	window.OnWindowEvent(events.Common.WindowRestore, onGeometry)
	window.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		applyFramelessFrame(window)
	})
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		t.flush()
	})
	return t.flush
}

func (t *windowStateTracker) applyInitial() {
	if t.ready.Load() {
		return
	}
	t.suppressing.Store(true)
	defer t.suppressing.Store(false)

	saved := t.cfg.LoadWindowState()
	areas, primary := screenWorkAreas(t.app)
	resolved := config.ResolveWindowBounds(saved, areas, primary)

	if resolved.HasPos {
		t.window.SetBounds(application.Rect{
			X:      resolved.X,
			Y:      resolved.Y,
			Width:  resolved.Width,
			Height: resolved.Height,
		})
	} else {
		t.window.SetSize(resolved.Width, resolved.Height)
		t.window.Center()
	}

	// Apply DWM frame margins and Win11 rounded corners before showing so a
	// non-activated launch never renders with square corners and no shadow.
	applyFramelessFrame(t.window)
	// Show first so Wails marks the window/WebView active, then apply maximised state
	// on top of the saved normal restore bounds.
	t.window.Show()
	if resolved.Maximized {
		t.window.Maximise()
	}
	t.window.Focus()

	initial := config.WindowState{
		Version:   1,
		HasBounds: resolved.HasPos,
		X:         resolved.X,
		Y:         resolved.Y,
		Width:     resolved.Width,
		Height:    resolved.Height,
		Maximized: resolved.Maximized,
	}
	t.mu.Lock()
	t.state = initial
	t.lastSaved = initial
	t.dirty = false
	t.saveGen++
	t.mu.Unlock()
	t.suppressUntil.Store(time.Now().Add(150 * time.Millisecond).UnixNano())
	t.ready.Store(true)
}

func (t *windowStateTracker) persist(gen uint64, st config.WindowState) {
	t.saveMu.Lock()
	defer t.saveMu.Unlock()
	t.mu.Lock()
	if gen != t.saveGen {
		t.mu.Unlock()
		return
	}
	t.mu.Unlock()
	_ = t.cfg.SaveWindowState(st)
}

func (t *windowStateTracker) resetToDefault() {
	t.suppressing.Store(true)
	defer t.suppressing.Store(false)

	t.mu.Lock()
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	t.dirty = false
	t.saveGen++
	t.mu.Unlock()

	// Wait for any in-flight debounced save to finish so it cannot recreate window.json.
	t.saveMu.Lock()
	t.saveMu.Unlock()

	if !t.ready.Load() {
		return
	}

	areas, primary := screenWorkAreas(t.app)
	resolved := config.ResolveWindowBounds(config.WindowState{}, areas, primary)
	if t.window.IsMaximised() {
		t.window.UnMaximise()
	}
	if resolved.HasPos {
		t.window.SetBounds(application.Rect{
			X:      resolved.X,
			Y:      resolved.Y,
			Width:  resolved.Width,
			Height: resolved.Height,
		})
	} else {
		t.window.SetSize(resolved.Width, resolved.Height)
		t.window.Center()
	}

	baseline := config.WindowState{
		Version:   1,
		HasBounds: resolved.HasPos,
		X:         resolved.X,
		Y:         resolved.Y,
		Width:     resolved.Width,
		Height:    resolved.Height,
		Maximized: false,
	}
	if actual := t.window.Bounds(); actual.Width >= config.MinWindowWidth && actual.Height >= config.MinWindowHeight {
		baseline.HasBounds = true
		baseline.X = actual.X
		baseline.Y = actual.Y
		baseline.Width = actual.Width
		baseline.Height = actual.Height
	}
	t.mu.Lock()
	t.state = baseline
	t.lastSaved = baseline
	t.dirty = false
	t.saveGen++
	t.mu.Unlock()
	t.suppressUntil.Store(time.Now().Add(150 * time.Millisecond).UnixNano())
}

func (t *windowStateTracker) capture(immediate bool) {
	if !t.ready.Load() || t.suppressing.Load() || (!immediate && time.Now().UnixNano() < t.suppressUntil.Load()) {
		return
	}
	if !t.window.IsVisible() || t.window.IsMinimised() {
		return
	}
	maxed := t.window.IsMaximised()
	var bounds application.Rect
	if !maxed {
		bounds = t.window.Bounds()
	}

	t.mu.Lock()
	next := t.state
	next.Version = 1
	if maxed {
		next.Maximized = true
	} else if bounds.Width >= config.MinWindowWidth && bounds.Height >= config.MinWindowHeight {
		next.HasBounds = true
		next.X = bounds.X
		next.Y = bounds.Y
		next.Width = bounds.Width
		next.Height = bounds.Height
		next.Maximized = false
	}
	if next == t.state && !immediate {
		t.mu.Unlock()
		return
	}
	t.state = next
	if next == t.lastSaved {
		t.dirty = false
		if t.timer != nil {
			t.timer.Stop()
			t.timer = nil
		}
		t.mu.Unlock()
		return
	}
	t.dirty = true
	if immediate {
		if t.timer != nil {
			t.timer.Stop()
			t.timer = nil
		}
		toSave := t.state
		t.lastSaved = toSave
		t.dirty = false
		t.saveGen++
		gen := t.saveGen
		t.mu.Unlock()
		t.persist(gen, toSave)
		return
	}
	if t.timer != nil {
		t.timer.Stop()
	}
	t.timer = time.AfterFunc(300*time.Millisecond, t.saveDebounced)
	t.mu.Unlock()
}

func (t *windowStateTracker) saveDebounced() {
	t.mu.Lock()
	t.timer = nil
	if !t.dirty {
		t.mu.Unlock()
		return
	}
	toSave := t.state
	t.lastSaved = toSave
	t.dirty = false
	t.saveGen++
	gen := t.saveGen
	t.mu.Unlock()
	t.persist(gen, toSave)
}

func (t *windowStateTracker) flush() {
	if !t.ready.Load() {
		return
	}
	t.capture(true)
	t.mu.Lock()
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	if !t.dirty {
		t.mu.Unlock()
		// Ensure any already-running debounced save finishes before process exit.
		t.saveMu.Lock()
		t.saveMu.Unlock()
		return
	}
	toSave := t.state
	t.lastSaved = toSave
	t.dirty = false
	t.saveGen++
	gen := t.saveGen
	t.mu.Unlock()
	t.persist(gen, toSave)
}
