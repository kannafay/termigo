package main

import (
	"net/url"
	"sync"

	"github.com/kannafay/termigo/internal/config"
	"github.com/kannafay/termigo/internal/host"
	"github.com/kannafay/termigo/internal/session"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	editorWindowDefaultWidth  = 960
	editorWindowDefaultHeight = 700
	editorWindowMinWidth      = 520
	editorWindowMinHeight     = 360
	editorWindowCascadeStep   = 28
	editorWindowCascadeSlots  = 6
)

type editorWindowManager struct {
	app        *application.App
	mainWindow *application.WebviewWindow
	svc        *session.EditorWindows

	mu      sync.Mutex
	wins    map[string]*application.WebviewWindow
	cascade int
}

func configureEditorWindows(app *application.App, mainWindow *application.WebviewWindow, sessions *session.Service) *session.EditorWindows {
	mgr := &editorWindowManager{
		app:        app,
		mainWindow: mainWindow,
		wins:       make(map[string]*application.WebviewWindow),
	}
	svc := session.NewEditorWindows(sessions, session.EditorWindowHooks{
		OpenWindow:  mgr.openWindow,
		FocusWindow: mgr.focusWindow,
		SetTitle:    mgr.setTitle,
		CloseWindow: mgr.closeWindow,
		NotifySummary: func(summary session.EditorWindowSummary) {
			if mainWindow != nil {
				mainWindow.EmitEvent("editor-windows:changed", summary)
			}
		},
		DockToMain: func(req session.OpenEditorRequest) {
			if mainWindow != nil {
				mainWindow.EmitEvent("editor:dock-to-main", req)
				showWindow(mainWindow)
			}
		},
		OpenSftpInMain: func(target host.Host, dir string) {
			if mainWindow != nil {
				mainWindow.EmitEvent("editor:open-sftp", map[string]any{
					"host": target,
					"path": dir,
				})
				showWindow(mainWindow)
			}
		},
	})
	mgr.svc = svc
	return svc
}

func (m *editorWindowManager) nextBounds() (application.Rect, bool) {
	areas, primary := screenWorkAreas(m.app)
	if len(areas) == 0 {
		return application.Rect{Width: editorWindowDefaultWidth, Height: editorWindowDefaultHeight}, false
	}
	area := areas[primary]
	if m.mainWindow != nil && m.mainWindow.IsVisible() && !m.mainWindow.IsMinimised() {
		mb := m.mainWindow.Bounds()
		cx, cy := mb.X+mb.Width/2, mb.Y+mb.Height/2
		for _, candidate := range areas {
			if cx >= candidate.X && cx < candidate.X+candidate.Width && cy >= candidate.Y && cy < candidate.Y+candidate.Height {
				area = candidate
				break
			}
		}
	}
	return resolveEditorBounds(area, m.nextCascadeSlot()), true
}

func (m *editorWindowManager) nextCascadeSlot() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.wins) == 0 {
		m.cascade = 0
		return 0
	}
	m.cascade = (m.cascade + 1) % editorWindowCascadeSlots
	return m.cascade
}

func resolveEditorBounds(area config.WorkArea, slot int) application.Rect {
	w := min(editorWindowDefaultWidth, max(editorWindowMinWidth, area.Width-80))
	h := min(editorWindowDefaultHeight, max(editorWindowMinHeight, area.Height-80))
	if w > area.Width && area.Width > 0 {
		w = area.Width
	}
	if h > area.Height && area.Height > 0 {
		h = area.Height
	}
	offset := (slot % editorWindowCascadeSlots) * editorWindowCascadeStep
	x := area.X + max(0, (area.Width-w)/2) + offset
	y := area.Y + max(0, (area.Height-h)/2) + offset
	maxX := area.X + max(0, area.Width-w)
	maxY := area.Y + max(0, area.Height-h)
	x = max(area.X, min(x, maxX))
	y = max(area.Y, min(y, maxY))
	return application.Rect{X: x, Y: y, Width: w, Height: h}
}

func (m *editorWindowManager) openWindow(id, title string, light bool) error {
	bounds, hasPos := m.nextBounds()
	bg := application.NewRGB(23, 23, 25)
	if light {
		bg = application.NewRGB(255, 255, 255)
	}
	opts := application.WebviewWindowOptions{
		Name:                       "editor-" + id,
		Title:                      title,
		URL:                        "/?editor=" + url.QueryEscape(id),
		Width:                      bounds.Width,
		Height:                     bounds.Height,
		MinWidth:                   editorWindowMinWidth,
		MinHeight:                  editorWindowMinHeight,
		Hidden:                     true,
		Frameless:                  true,
		Windows:                    application.WindowsWindow{NonClientRegionSupport: true},
		BackgroundColour:           bg,
		DefaultContextMenuDisabled: true,
	}
	if hasPos {
		opts.InitialPosition = application.WindowXY
		opts.X = bounds.X
		opts.Y = bounds.Y
	}
	win := m.app.Window.NewWithOptions(opts)

	m.mu.Lock()
	m.wins[id] = win
	m.mu.Unlock()

	win.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		applyFramelessFrame(win)
	})
	win.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if m.svc.ShouldInterceptClose(id) {
			event.Cancel()
			win.EmitEvent("editor:close-requested", id)
			return
		}
		m.mu.Lock()
		delete(m.wins, id)
		m.mu.Unlock()
		m.svc.OnWindowClosed(id)
	})

	if hasPos {
		win.SetBounds(bounds)
	} else {
		win.Center()
	}
	showWindow(win)
	return nil
}

func (m *editorWindowManager) focusWindow(id string) {
	m.mu.Lock()
	win := m.wins[id]
	m.mu.Unlock()
	if win != nil {
		showWindow(win)
	}
}

func (m *editorWindowManager) setTitle(id, title string) {
	m.mu.Lock()
	win := m.wins[id]
	m.mu.Unlock()
	if win != nil {
		win.SetTitle(title)
	}
}

func (m *editorWindowManager) closeWindow(id string) {
	m.mu.Lock()
	win := m.wins[id]
	m.mu.Unlock()
	if win != nil {
		win.Close()
	}
}
