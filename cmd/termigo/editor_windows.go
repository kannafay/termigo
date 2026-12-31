package main

import (
	"crypto/rand"
	"errors"
	"math"
	"net/url"
	"sync"
	"time"
	"unsafe"

	"github.com/kannafay/termigo/internal/config"
	"github.com/kannafay/termigo/internal/host"
	"github.com/kannafay/termigo/internal/session"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

const (
	editorWindowDefaultWidth  = 960
	editorWindowDefaultHeight = 700
	editorWindowMinWidth      = 520
	editorWindowMinHeight     = 360
	editorWindowCascadeStep   = 28
	editorWindowCascadeSlots  = 6

	liveDragTickInterval  = 8 * time.Millisecond
	liveDragHandoffMaxAge = 1500 * time.Millisecond
	liveDetachReenterMin  = 120 * time.Millisecond
	liveDetachReenterHold = 220 * time.Millisecond
	standbyMountTimeout   = 90 * time.Millisecond
	standbyReplenishDelay = 450 * time.Millisecond
	standbyStartupDelay   = 650 * time.Millisecond

	// Chrome-style tab-bar hit-test bands (in DIPs) with hysteresis so live
	// merge and live detach never oscillate on the boundary.
	tabMergeMinY         = -6.0
	tabMergeMaxY         = 48.0
	tabDockedMinY        = -44.0
	tabDockedMaxY        = 100.0
	tabDockedSideMargin  = 48.0
	tabWindowControlsGap = 132.0
	tabLeadingPad        = 46.0

	gwlExStyle      = ^uintptr(19) // GWL_EXSTYLE (-20)
	wsExTransparent = uintptr(0x00000020)
	gwChild         = uint32(5)
	gwHwndNext      = uint32(2)
	dwmwaCloaked    = w32.DWMWINDOWATTRIBUTE(14)

	smSwapButton = uintptr(23)
	vkLButton    = uintptr(0x01)
	vkRButton    = uintptr(0x02)
	vkEscape     = uintptr(0x1B)
)

var (
	user32DLL             = windows.NewLazySystemDLL("user32.dll")
	procGetWindowLongPtrW = user32DLL.NewProc("GetWindowLongPtrW")
	procGetClientRect     = user32DLL.NewProc("GetClientRect")
	procIsIconic          = user32DLL.NewProc("IsIconic")
	procGetAsyncKeyState  = user32DLL.NewProc("GetAsyncKeyState")
	procGetSystemMetrics  = user32DLL.NewProc("GetSystemMetrics")
)

func getClientRect(hwnd uintptr) (w32.RECT, bool) {
	var rect w32.RECT
	ret, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
	return rect, ret != 0
}

type liveDragPhase int

const (
	dragPhaseFloating liveDragPhase = iota
	dragPhaseDocked
	dragPhaseTransitioning
)

type activeLiveDrag struct {
	gen             uint64
	phase           liveDragPhase
	windowID        string
	windowHWND      uintptr
	tabGrabX        float64
	tabGrabY        float64
	offsetX         int
	offsetY         int
	origBounds      application.Rect
	origMaximised   bool
	transferred     bool
	canMerge        bool
	hiddenForMerge  bool
	releasePending  bool
	transitionStart time.Time
	sourceWindowID  string
	detachStartedAt time.Time
	leftSourceBand  bool
	lastCX          int
	lastCY          int
	lastDockedX     float64
	hasLastPos      bool
	hasLastDockedX  bool
}

type managedWindow struct {
	win       *application.WebviewWindow
	mu        sync.Mutex
	id        string
	token     string
	ready     bool
	mounted   bool
	mountedCh chan struct{}
}

func (w *managedWindow) currentID() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.id
}

func (w *managedWindow) setID(id string) {
	w.mu.Lock()
	w.id = id
	w.mu.Unlock()
}

func (w *managedWindow) markMounted() {
	w.mu.Lock()
	if !w.mounted {
		w.mounted = true
		close(w.mountedCh)
	}
	w.mu.Unlock()
}

func (w *managedWindow) isMounted() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.mounted
}

type editorWindowManager struct {
	app        *application.App
	mainWindow *application.WebviewWindow
	svc        *session.EditorWindows

	prewarmOnce sync.Once

	mu           sync.Mutex
	wins         map[string]*application.WebviewWindow
	slots        map[string]*managedWindow
	standby      *managedWindow
	standbyTimer *time.Timer
	cascade      int
	closingAll   bool
	drag         *activeLiveDrag
	dragGen      uint64
}

func configureEditorWindows(app *application.App, mainWindow *application.WebviewWindow, sessions *session.Service) *session.EditorWindows {
	mgr := &editorWindowManager{
		app:        app,
		mainWindow: mainWindow,
		wins:       make(map[string]*application.WebviewWindow),
		slots:      make(map[string]*managedWindow),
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
		SendToWindow: mgr.sendToWindow,
		OpenSftpInMain: func(target host.Host, dir string) {
			if mainWindow != nil {
				mainWindow.EmitEvent("editor:open-sftp", map[string]any{
					"host": target,
					"path": dir,
				})
				showWindow(mainWindow)
			}
		},
		BeginWindowDrag:       mgr.beginWindowDrag,
		EnterDockedDrag:       mgr.enterDockedDrag,
		CancelDrag:            mgr.cancelDrag,
		StandbyReady:          mgr.standbyReady,
		ConfirmStandbyMounted: mgr.confirmStandbyMounted,
		OnCloseAll:            mgr.closeStandbyOnExit,
	})
	mgr.svc = svc
	if mainWindow != nil {
		mainWindow.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
			mgr.prewarmOnce.Do(func() {
				time.AfterFunc(standbyStartupDelay, mgr.ensureStandby)
			})
		})
	}
	return svc
}

func isPrimaryMouseDown() bool {
	vk := vkLButton
	if swapped, _, _ := procGetSystemMetrics.Call(smSwapButton); swapped != 0 {
		vk = vkRButton
	}
	state, _, _ := procGetAsyncKeyState.Call(vk)
	return state&0x8000 != 0
}

func isEscapeDown() bool {
	state, _, _ := procGetAsyncKeyState.Call(vkEscape)
	return state&0x8000 != 0
}

func isIconic(hwnd uintptr) bool {
	r, _, _ := procIsIconic.Call(hwnd)
	return r != 0
}

func isWindowCloaked(hwnd uintptr) bool {
	var cloaked uint32
	if w32.DwmGetWindowAttribute(hwnd, dwmwaCloaked, unsafe.Pointer(&cloaked), 4) != 0 {
		return false
	}
	return cloaked != 0
}

func clampGrab(x, y float64) (float64, float64) {
	if x <= 0 {
		x = 80
	} else {
		x = math.Max(20, math.Min(180, x))
	}
	if y <= 0 {
		y = 22
	} else {
		y = math.Max(6, math.Min(34, y))
	}
	return x, y
}

func (m *editorWindowManager) windowByID(id string) *application.WebviewWindow {
	if id == "main" {
		return m.mainWindow
	}
	m.mu.Lock()
	win := m.wins[id]
	m.mu.Unlock()
	return win
}

func (m *editorWindowManager) sendToWindow(windowID, event string, data any) {
	if win := m.windowByID(windowID); win != nil {
		win.EmitEvent(event, data)
	}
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

func (m *editorWindowManager) dropBounds(drop session.WindowDropPoint) (application.Rect, bool) {
	if m.app != nil && m.app.Screen != nil {
		screen := m.app.Screen.ScreenNearestPhysicalPoint(application.Point{X: drop.X, Y: drop.Y})
		if screen != nil && screen.WorkArea.Width > 0 && screen.WorkArea.Height > 0 {
			scale := float64(screen.ScaleFactor)
			if scale <= 0 {
				scale = 1
			}
			dipX := screen.Bounds.X + int(math.Round(float64(drop.X-screen.PhysicalBounds.X)/scale))
			dipY := screen.Bounds.Y + int(math.Round(float64(drop.Y-screen.PhysicalBounds.Y)/scale))
			area := config.WorkArea{
				X:      screen.WorkArea.X,
				Y:      screen.WorkArea.Y,
				Width:  screen.WorkArea.Width,
				Height: screen.WorkArea.Height,
			}
			return resolveDropBounds(area, dipX, dipY), true
		}
	}
	return m.nextBounds()
}

func (m *editorWindowManager) liveAnchorMetrics(cx, cy int, grabX, grabY float64) (winX, winY, winW, winH, offsetX, offsetY int) {
	wDip := editorWindowDefaultWidth
	hDip := editorWindowDefaultHeight
	scale := 1.0
	if m.app != nil && m.app.Screen != nil {
		if screen := m.app.Screen.ScreenNearestPhysicalPoint(application.Point{X: cx, Y: cy}); screen != nil {
			if screen.ScaleFactor > 0 {
				scale = float64(screen.ScaleFactor)
			}
			if screen.WorkArea.Width > 0 && screen.WorkArea.Height > 0 {
				wDip = min(editorWindowDefaultWidth, max(editorWindowMinWidth, screen.WorkArea.Width-80))
				hDip = min(editorWindowDefaultHeight, max(editorWindowMinHeight, screen.WorkArea.Height-80))
				if wDip > screen.WorkArea.Width {
					wDip = screen.WorkArea.Width
				}
				if hDip > screen.WorkArea.Height {
					hDip = screen.WorkArea.Height
				}
			}
		}
	}
	gx, gy := clampGrab(grabX, grabY)
	offsetX = int(math.Round((tabLeadingPad + gx) * scale))
	offsetY = int(math.Round(gy * scale))
	winW = int(math.Round(float64(wDip) * scale))
	winH = int(math.Round(float64(hDip) * scale))
	winX = cx - offsetX
	winY = cy - offsetY
	return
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

func resolveDropBounds(area config.WorkArea, dipX, dipY int) application.Rect {
	w := min(editorWindowDefaultWidth, max(editorWindowMinWidth, area.Width-80))
	h := min(editorWindowDefaultHeight, max(editorWindowMinHeight, area.Height-80))
	if w > area.Width && area.Width > 0 {
		w = area.Width
	}
	if h > area.Height && area.Height > 0 {
		h = area.Height
	}
	x := dipX - 110
	y := dipY - 24
	maxX := area.X + max(0, area.Width-w)
	maxY := area.Y + max(0, area.Height-h)
	x = max(area.X, min(x, maxX))
	y = max(area.Y, min(y, maxY))
	return application.Rect{X: x, Y: y, Width: w, Height: h}
}

func (m *editorWindowManager) attachWorkspaceWindowHooks(slot *managedWindow, win *application.WebviewWindow) {
	win.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		applyFramelessFrame(win)
	})
	win.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) {
		if id := slot.currentID(); id != "" {
			m.svc.OnWindowFocused(id)
		}
	})
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		target := event.Context().DropTargetDetails()
		if target != nil && len(target.ElementID) > len("sftp-drop-") && target.ElementID[:len("sftp-drop-")] == "sftp-drop-" {
			win.EmitEvent("sftp:drop", map[string]any{
				"target": target.ElementID,
				"files":  event.Context().DroppedFiles(),
			})
		}
	})
	win.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		id := slot.currentID()
		if id == "" {
			m.mu.Lock()
			if m.standby == slot {
				m.standby = nil
			}
			m.mu.Unlock()
			return
		}
		if m.svc.ShouldInterceptClose(id) {
			event.Cancel()
			win.EmitEvent("window:close-requested", id)
			return
		}
		m.mu.Lock()
		delete(m.wins, id)
		delete(m.slots, id)
		m.mu.Unlock()
		m.svc.OnWindowClosed(id)
	})
}

func (m *editorWindowManager) ensureStandby() {
	if m.app == nil {
		return
	}
	m.mu.Lock()
	m.standbyTimer = nil
	if m.closingAll || m.standby != nil || m.drag != nil {
		m.mu.Unlock()
		return
	}
	token := rand.Text()
	slot := &managedWindow{
		token:     token,
		mountedCh: make(chan struct{}),
	}
	m.standby = slot
	m.mu.Unlock()

	win := m.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       "standby-" + token,
		Title:                      "Termigo",
		URL:                        "/?standby=" + url.QueryEscape(token),
		Width:                      editorWindowDefaultWidth,
		Height:                     editorWindowDefaultHeight,
		MinWidth:                   editorWindowMinWidth,
		MinHeight:                  editorWindowMinHeight,
		Hidden:                     true,
		Frameless:                  true,
		Windows:                    application.WindowsWindow{NonClientRegionSupport: true},
		BackgroundColour:           application.NewRGB(255, 255, 255),
		DefaultContextMenuDisabled: true,
		EnableFileDrop:             true,
	})
	m.attachWorkspaceWindowHooks(slot, win)
	m.mu.Lock()
	if m.closingAll || m.standby != slot {
		m.mu.Unlock()
		win.Close()
		return
	}
	slot.win = win
	m.mu.Unlock()
}

func (m *editorWindowManager) scheduleStandbyLocked(delay time.Duration) {
	if m.closingAll || m.standby != nil || m.drag != nil {
		return
	}
	if m.standbyTimer != nil {
		m.standbyTimer.Reset(delay)
		return
	}
	m.standbyTimer = time.AfterFunc(delay, m.ensureStandby)
}

func (m *editorWindowManager) replenishStandbyAfter(delay time.Duration) {
	m.mu.Lock()
	m.scheduleStandbyLocked(delay)
	m.mu.Unlock()
}

func (m *editorWindowManager) standbyReady(token string) {
	if token == "" {
		return
	}
	m.mu.Lock()
	if m.standby != nil && m.standby.token == token {
		m.standby.ready = true
	}
	m.mu.Unlock()
}

func (m *editorWindowManager) confirmStandbyMounted(windowID string) {
	if windowID == "" {
		return
	}
	m.mu.Lock()
	slot := m.slots[windowID]
	m.mu.Unlock()
	if slot != nil {
		slot.markMounted()
	}
}

func (m *editorWindowManager) closeStandbyOnExit() {
	m.mu.Lock()
	m.closingAll = true
	if m.standbyTimer != nil {
		m.standbyTimer.Stop()
		m.standbyTimer = nil
	}
	slot := m.standby
	m.standby = nil
	m.drag = nil
	m.dragGen++
	m.mu.Unlock()
	if slot != nil && slot.win != nil {
		slot.win.Close()
	}
}

func (m *editorWindowManager) takeReadyStandby() *managedWindow {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.standby != nil && m.standby.ready && m.standby.win != nil {
		slot := m.standby
		m.standby = nil
		return slot
	}
	return nil
}

func (m *editorWindowManager) openWindow(id, title string, light bool, drop *session.WindowDropPoint) error {
	bg := application.NewRGB(23, 23, 25)
	if light {
		bg = application.NewRGB(255, 255, 255)
	}
	liveDrag := drop != nil && drop.LiveDrag

	if slot := m.takeReadyStandby(); slot != nil {
		slot.setID(id)
		m.mu.Lock()
		m.wins[id] = slot.win
		m.slots[id] = slot
		m.mu.Unlock()
		m.replenishStandbyAfter(standbyReplenishDelay)

		tabs := m.svc.TakeInitialTabsForStandby(id)
		slot.win.SetTitle(title)
		slot.win.SetBackgroundColour(bg)
		slot.win.EmitEvent("window:activate-standby", map[string]any{
			"token":    slot.token,
			"windowId": id,
			"tabs":     tabs,
		})

		select {
		case <-slot.mountedCh:
		case <-time.After(standbyMountTimeout):
		}

		if liveDrag {
			m.showAndStartLiveFloat(id, slot.win, drop.TabGrabX, drop.TabGrabY, drop.SourceWindowID)
			return nil
		}
		var bounds application.Rect
		var hasPos bool
		if drop != nil {
			bounds, hasPos = m.dropBounds(*drop)
		} else {
			bounds, hasPos = m.nextBounds()
		}
		if hasPos {
			slot.win.SetBounds(bounds)
		} else {
			slot.win.Center()
		}
		showWindow(slot.win)
		return nil
	}

	// Fallback: cold-create a fresh window if the standby window hasn't finished
	// replenishing yet.
	var bounds application.Rect
	var hasPos bool
	if drop != nil && !liveDrag {
		bounds, hasPos = m.dropBounds(*drop)
	} else if !liveDrag {
		bounds, hasPos = m.nextBounds()
	}
	opts := application.WebviewWindowOptions{
		Name:                       "window-" + id,
		Title:                      title,
		URL:                        "/?window=" + url.QueryEscape(id),
		Width:                      max(editorWindowMinWidth, bounds.Width),
		Height:                     max(editorWindowMinHeight, bounds.Height),
		MinWidth:                   editorWindowMinWidth,
		MinHeight:                  editorWindowMinHeight,
		Hidden:                     true,
		Frameless:                  true,
		Windows:                    application.WindowsWindow{NonClientRegionSupport: true},
		BackgroundColour:           bg,
		DefaultContextMenuDisabled: true,
		EnableFileDrop:             true,
	}
	if opts.Width == editorWindowMinWidth && bounds.Width == 0 {
		opts.Width = editorWindowDefaultWidth
		opts.Height = editorWindowDefaultHeight
	}
	if hasPos {
		opts.InitialPosition = application.WindowXY
		opts.X = bounds.X
		opts.Y = bounds.Y
	}
	win := m.app.Window.NewWithOptions(opts)
	slot := &managedWindow{
		win:       win,
		id:        id,
		mountedCh: make(chan struct{}),
	}
	m.attachWorkspaceWindowHooks(slot, win)
	m.mu.Lock()
	if m.closingAll {
		m.mu.Unlock()
		win.Close()
		return errors.New("应用正在退出")
	}
	m.wins[id] = win
	m.slots[id] = slot
	m.mu.Unlock()
	m.replenishStandbyAfter(standbyReplenishDelay)

	if liveDrag {
		m.showAndStartLiveFloat(id, win, drop.TabGrabX, drop.TabGrabY, drop.SourceWindowID)
		return nil
	}
	if hasPos {
		win.SetBounds(bounds)
	} else {
		win.Center()
	}
	showWindow(win)
	return nil
}

func (m *editorWindowManager) showAndStartLiveFloat(id string, win *application.WebviewWindow, grabX, grabY float64, sourceWindowID string) {
	gx, gy := clampGrab(grabX, grabY)
	var hwnd uintptr
	var offsetX, offsetY int
	var lastCX, lastCY int
	var ok bool

	application.InvokeSync(func() {
		cx, cy, got := w32.GetCursorPos()
		ok = got
		lastCX, lastCY = cx, cy
		hwnd = uintptr(win.NativeWindow())
		applyFramelessFrame(win)
		if got && hwnd != 0 {
			winX, winY, winW, winH, ox, oy := m.liveAnchorMetrics(cx, cy, gx, gy)
			offsetX, offsetY = ox, oy
			w32.SetWindowPos(hwnd, w32.HWND_TOP, winX, winY, winW, winH, w32.SWP_NOACTIVATE)
			win.Show()
			win.Focus()
			return
		}
		showWindow(win)
	})

	if !ok || hwnd == 0 || !isPrimaryMouseDown() {
		m.mu.Lock()
		m.drag = nil
		m.dragGen++
		m.scheduleStandbyLocked(standbyReplenishDelay)
		m.mu.Unlock()
		return
	}

	m.mu.Lock()
	m.dragGen++
	gen := m.dragGen
	m.drag = &activeLiveDrag{
		gen:             gen,
		phase:           dragPhaseFloating,
		windowID:        id,
		windowHWND:      hwnd,
		tabGrabX:        gx,
		tabGrabY:        gy,
		offsetX:         offsetX,
		offsetY:         offsetY,
		transferred:     true,
		canMerge:        true,
		sourceWindowID:  sourceWindowID,
		detachStartedAt: time.Now(),
		lastCX:          lastCX,
		lastCY:          lastCY,
		hasLastPos:      true,
	}
	m.mu.Unlock()

	go m.runDragLoop(gen)
}

func (m *editorWindowManager) focusWindow(id string) {
	if win := m.windowByID(id); win != nil {
		showWindow(win)
	}
}

func (m *editorWindowManager) setTitle(id, title string) {
	if win := m.windowByID(id); win != nil && id != "main" {
		win.SetTitle(title)
	}
}

func (m *editorWindowManager) closeWindow(id string) {
	if id == "main" {
		return
	}
	if win := m.windowByID(id); win != nil {
		win.Close()
	}
}

func (m *editorWindowManager) hitTestTabBarUIThread(cx, cy int, excludeID string, excludeHWND uintptr) (string, float64) {
	type candidate struct {
		id  string
		win *application.WebviewWindow
	}
	byHWND := make(map[uintptr]candidate)

	if excludeID != "main" && m.mainWindow != nil {
		if hwnd := uintptr(m.mainWindow.NativeWindow()); hwnd != 0 && hwnd != excludeHWND {
			byHWND[hwnd] = candidate{id: "main", win: m.mainWindow}
		}
	}
	m.mu.Lock()
	for id, win := range m.wins {
		if id == excludeID || win == nil {
			continue
		}
		if hwnd := uintptr(win.NativeWindow()); hwnd != 0 && hwnd != excludeHWND {
			byHWND[hwnd] = candidate{id: id, win: win}
		}
	}
	m.mu.Unlock()
	if len(byHWND) == 0 {
		return "", 0
	}

	for h := w32.GetWindow(w32.GetDesktopWindow(), gwChild); h != 0; h = w32.GetWindow(h, gwHwndNext) {
		if h == excludeHWND {
			continue
		}
		if !w32.IsWindowVisible(h) || isIconic(h) || isWindowCloaked(h) {
			continue
		}
		exStyle, _, _ := procGetWindowLongPtrW.Call(h, gwlExStyle)
		if exStyle&wsExTransparent != 0 {
			continue
		}
		rect := w32.GetWindowRect(h)
		if rect == nil || rect.Right <= rect.Left || rect.Bottom <= rect.Top {
			continue
		}
		if cx < int(rect.Left) || cx >= int(rect.Right) || cy < int(rect.Top) || cy >= int(rect.Bottom) {
			continue
		}
		cand, ok := byHWND[h]
		if !ok {
			// A non-Termigo window sits above our windows at this screen point.
			return "", 0
		}
		clientLeft, clientTop := w32.ClientToScreen(h, 0, 0)
		clientRect, ok := getClientRect(h)
		if !ok {
			return "", 0
		}
		dpi := w32.GetDpiForWindow(h)
		scale := float64(dpi) / 96.0
		if scale <= 0 {
			scale = 1
		}
		dipX := float64(cx-clientLeft) / scale
		dipY := float64(cy-clientTop) / scale
		clientW := float64(clientRect.Right-clientRect.Left) / scale
		if dipY >= tabMergeMinY && dipY <= tabMergeMaxY && dipX >= 0 && dipX <= max(140, clientW-tabWindowControlsGap) {
			return cand.id, dipX
		}
		return "", 0
	}
	return "", 0
}

func (m *editorWindowManager) beginWindowDrag(req session.BeginWindowDragRequest) error {
	if req.WindowID == "" || req.WindowID == "main" {
		return nil
	}
	win := m.windowByID(req.WindowID)
	if win == nil {
		return nil
	}
	if !isPrimaryMouseDown() {
		m.sendToWindow(req.WindowID, "tab-drag:ended", map[string]any{"windowId": req.WindowID})
		return nil
	}

	gx, gy := clampGrab(req.TabGrabX, req.TabGrabY)
	var hwnd uintptr
	var offsetX, offsetY int
	var origBounds application.Rect
	var origMax bool
	var lastCX, lastCY int
	var ok bool

	application.InvokeSync(func() {
		cx, cy, got := w32.GetCursorPos()
		ok = got
		lastCX, lastCY = cx, cy
		if !got {
			return
		}
		hwnd = uintptr(win.NativeWindow())
		if hwnd == 0 {
			return
		}
		origMax = win.IsMaximised()
		origBounds = win.PhysicalBounds()
		if origMax {
			dpi := w32.GetDpiForWindow(hwnd)
			scale := float64(dpi) / 96.0
			if scale <= 0 {
				scale = 1
			}
			win.UnMaximise()
			offsetX = int(math.Round((tabLeadingPad + gx) * scale))
			offsetY = int(math.Round(gy * scale))
			w32.SetWindowPos(hwnd, 0, cx-offsetX, cy-offsetY, 0, 0,
				w32.SWP_NOSIZE|w32.SWP_NOZORDER|w32.SWP_NOACTIVATE)
		} else if rect := w32.GetWindowRect(hwnd); rect != nil {
			offsetX = cx - int(rect.Left)
			offsetY = cy - int(rect.Top)
		}
	})

	if !ok || hwnd == 0 {
		m.sendToWindow(req.WindowID, "tab-drag:ended", map[string]any{"windowId": req.WindowID})
		return nil
	}

	m.mu.Lock()
	m.dragGen++
	gen := m.dragGen
	m.drag = &activeLiveDrag{
		gen:           gen,
		phase:         dragPhaseFloating,
		windowID:      req.WindowID,
		windowHWND:    hwnd,
		tabGrabX:      gx,
		tabGrabY:      gy,
		offsetX:       offsetX,
		offsetY:       offsetY,
		origBounds:    origBounds,
		origMaximised: origMax,
		canMerge:      req.CanMerge,
		lastCX:        lastCX,
		lastCY:        lastCY,
		hasLastPos:    true,
	}
	m.mu.Unlock()

	go m.runDragLoop(gen)
	return nil
}

func (m *editorWindowManager) enterDockedDrag(windowID string, tabGrabX, tabGrabY float64) {
	win := m.windowByID(windowID)
	if win == nil {
		return
	}
	var hwnd uintptr
	application.InvokeSync(func() {
		hwnd = uintptr(win.NativeWindow())
	})
	if hwnd == 0 {
		return
	}

	gx, gy := clampGrab(tabGrabX, tabGrabY)

	m.mu.Lock()
	releaseAlready := !isPrimaryMouseDown()
	if m.drag != nil && m.drag.releasePending {
		releaseAlready = true
	}
	if releaseAlready {
		m.drag = nil
		m.dragGen++
		m.scheduleStandbyLocked(standbyReplenishDelay)
		m.mu.Unlock()
		m.sendToWindow(windowID, "tab-drag:docked-end", map[string]any{
			"windowId": windowID,
			"commit":   true,
		})
		return
	}
	m.dragGen++
	gen := m.dragGen
	m.drag = &activeLiveDrag{
		gen:         gen,
		phase:       dragPhaseDocked,
		windowID:    windowID,
		windowHWND:  hwnd,
		tabGrabX:    gx,
		tabGrabY:    gy,
		transferred: true,
	}
	m.mu.Unlock()

	go m.runDragLoop(gen)
}

func (m *editorWindowManager) cancelDrag(windowID string) {
	m.mu.Lock()
	d := m.drag
	if d == nil || (windowID != "" && d.windowID != windowID) {
		m.mu.Unlock()
		return
	}
	restoreHidden := d.hiddenForMerge
	win := m.wins[d.windowID]
	m.drag = nil
	m.dragGen++
	m.scheduleStandbyLocked(standbyReplenishDelay)
	m.mu.Unlock()
	if restoreHidden && win != nil {
		application.InvokeSync(func() {
			showWindow(win)
		})
	}
}

func (m *editorWindowManager) runDragLoop(gen uint64) {
	ticker := time.NewTicker(liveDragTickInterval)
	defer ticker.Stop()

	for range ticker.C {
		m.mu.Lock()
		d := m.drag
		if d == nil || d.gen != gen {
			m.mu.Unlock()
			return
		}
		phase := d.phase
		windowID := d.windowID
		hwnd := d.windowHWND
		offsetX, offsetY := d.offsetX, d.offsetY
		grabX, grabY := d.tabGrabX, d.tabGrabY
		transferred := d.transferred
		canMerge := d.canMerge
		origMax := d.origMaximised
		origBounds := d.origBounds
		hasLastPos := d.hasLastPos
		lastCX, lastCY := d.lastCX, d.lastCY
		hasLastDockedX := d.hasLastDockedX
		lastDockedX := d.lastDockedX
		transitionStart := d.transitionStart
		sourceWindowID := d.sourceWindowID
		detachStartedAt := d.detachStartedAt
		leftSourceBand := d.leftSourceBand
		m.mu.Unlock()

		down := isPrimaryMouseDown()
		esc := isEscapeDown()

		switch phase {
		case dragPhaseTransitioning:
			if !down {
				m.mu.Lock()
				if m.drag != nil && m.drag.gen == gen {
					m.drag.releasePending = true
				}
				m.mu.Unlock()
			}
			if time.Since(transitionStart) > liveDragHandoffMaxAge {
				var restoreWin *application.WebviewWindow
				m.mu.Lock()
				if m.drag != nil && m.drag.gen == gen {
					if m.drag.hiddenForMerge {
						restoreWin = m.wins[m.drag.windowID]
					}
					m.drag = nil
					m.scheduleStandbyLocked(standbyReplenishDelay)
				}
				m.mu.Unlock()
				// Never leave a floating window stranded invisible if a merge handoff timed out.
				if restoreWin != nil {
					application.InvokeSync(func() {
						showWindow(restoreWin)
					})
				}
				return
			}
			continue

		case dragPhaseFloating:
			if !down || esc {
				m.mu.Lock()
				if m.drag != nil && m.drag.gen == gen {
					m.drag = nil
					m.scheduleStandbyLocked(standbyReplenishDelay)
				}
				m.mu.Unlock()
				if esc && !transferred {
					if src := m.windowByID(windowID); src != nil {
						application.InvokeSync(func() {
							if origMax {
								src.Maximise()
							} else if origBounds.Width > 0 && origBounds.Height > 0 {
								src.SetPhysicalBounds(origBounds)
							}
						})
					}
				}
				m.sendToWindow(windowID, "tab-drag:ended", map[string]any{"windowId": windowID})
				return
			}

			cx, cy, ok := w32.GetCursorPos()
			if !ok {
				continue
			}
			if hasLastPos && cx == lastCX && cy == lastCY {
				continue
			}

			var targetID string
			var localX float64
			var slotMounted = true
			m.mu.Lock()
			if slot := m.slots[windowID]; slot != nil {
				slotMounted = slot.isMounted()
			}
			m.mu.Unlock()

			application.InvokeSync(func() {
				w32.SetWindowPos(hwnd, 0, cx-offsetX, cy-offsetY, 0, 0,
					w32.SWP_NOSIZE|w32.SWP_NOZORDER|w32.SWP_NOACTIVATE)
				if canMerge {
					targetID, localX = m.hitTestTabBarUIThread(cx, cy, windowID, hwnd)
				}
			})

			nextLeftSourceBand := leftSourceBand
			if sourceWindowID != "" {
				if targetID != sourceWindowID {
					nextLeftSourceBand = true
				} else {
					elapsed := time.Since(detachStartedAt)
					if (!leftSourceBand && elapsed < liveDetachReenterHold) || elapsed < liveDetachReenterMin {
						targetID = ""
					}
				}
			}

			directMerge := false
			if targetID != "" && !slotMounted {
				// Window has not confirmed frontend mount yet: if it still owns
				// only its queued initial tab, merge atomically in Go so zero
				// tabs are dropped; otherwise wait one tick for mount.
				if m.svc.CanMergePendingSingleTab(windowID) {
					directMerge = true
				} else {
					targetID = ""
				}
			}

			m.mu.Lock()
			if m.drag == nil || m.drag.gen != gen {
				m.mu.Unlock()
				return
			}
			m.drag.lastCX = cx
			m.drag.lastCY = cy
			m.drag.hasLastPos = true
			m.drag.leftSourceBand = nextLeftSourceBand
			if targetID != "" {
				m.drag.phase = dragPhaseTransitioning
				m.drag.transferred = true
				m.drag.hiddenForMerge = true
				m.drag.transitionStart = time.Now()
			}
			m.mu.Unlock()

			if targetID != "" {
				application.InvokeSync(func() {
					// Immediately vanish the floating single-tab window so it
					// snaps cleanly into the target tab bar with zero ghosting.
					w32.ShowWindow(hwnd, w32.SW_HIDE)
					if targetWin := m.windowByID(targetID); targetWin != nil {
						showWindow(targetWin)
					}
				})
				m.mu.Lock()
				canceled := m.drag == nil || m.drag.gen != gen
				win := m.wins[windowID]
				m.mu.Unlock()
				if canceled {
					if win != nil {
						showWindow(win)
					}
					return
				}
			}

			if directMerge {
				merged, err := m.svc.MergePendingSingleTab(windowID, targetID, localX, grabX, grabY)
				if err != nil || !merged {
					m.cancelDrag(windowID)
				}
			} else if targetID != "" {
				m.sendToWindow(windowID, "tab-drag:live-merge", map[string]any{
					"windowId":       windowID,
					"targetWindowId": targetID,
					"localX":         localX,
					"tabGrabX":       grabX,
					"tabGrabY":       grabY,
				})
			}

		case dragPhaseDocked:
			if !down || esc {
				m.mu.Lock()
				if m.drag != nil && m.drag.gen == gen {
					m.drag = nil
					m.scheduleStandbyLocked(standbyReplenishDelay)
				}
				m.mu.Unlock()
				m.sendToWindow(windowID, "tab-drag:docked-end", map[string]any{
					"windowId": windowID,
					"commit":   true,
				})
				return
			}

			cx, cy, ok := w32.GetCursorPos()
			if !ok {
				continue
			}
			if hasLastPos && cx == lastCX && cy == lastCY {
				continue
			}

			clientLeft, clientTop := w32.ClientToScreen(hwnd, 0, 0)
			clientRect, rectOK := getClientRect(hwnd)
			if !rectOK {
				m.mu.Lock()
				if m.drag != nil && m.drag.gen == gen {
					m.drag = nil
					m.scheduleStandbyLocked(standbyReplenishDelay)
				}
				m.mu.Unlock()
				m.sendToWindow(windowID, "tab-drag:docked-end", map[string]any{
					"windowId": windowID,
					"commit":   true,
				})
				return
			}
			dpi := w32.GetDpiForWindow(hwnd)
			scale := float64(dpi) / 96.0
			if scale <= 0 {
				scale = 1
			}
			dipX := float64(cx-clientLeft) / scale
			dipY := float64(cy-clientTop) / scale
			clientW := float64(clientRect.Right-clientRect.Left) / scale
			inside := dipY >= tabDockedMinY && dipY <= tabDockedMaxY &&
				dipX >= -tabDockedSideMargin && dipX <= clientW+tabDockedSideMargin

			m.mu.Lock()
			if m.drag == nil || m.drag.gen != gen {
				m.mu.Unlock()
				return
			}
			m.drag.lastCX = cx
			m.drag.lastCY = cy
			m.drag.hasLastPos = true
			if !inside {
				m.drag.phase = dragPhaseTransitioning
				m.drag.transferred = true
				m.drag.transitionStart = time.Now()
				m.mu.Unlock()
				m.sendToWindow(windowID, "tab-drag:docked-detach", map[string]any{
					"windowId": windowID,
					"tabGrabX": grabX,
					"tabGrabY": grabY,
				})
				continue
			}
			emitMove := !hasLastDockedX || math.Abs(dipX-lastDockedX) >= 0.75
			if emitMove {
				m.drag.lastDockedX = dipX
				m.drag.hasLastDockedX = true
			}
			m.mu.Unlock()

			if emitMove {
				m.sendToWindow(windowID, "tab-drag:docked-move", map[string]any{
					"windowId": windowID,
					"localX":   dipX,
				})
			}
		}
	}
}
