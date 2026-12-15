package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// Logical pixels, including the transparent area around the menu's shadow.
const (
	trayWidth  = 208
	trayHeight = 122
)

func configureTray(app *application.App, window *application.WebviewWindow, icon []byte) {
	tray := app.SystemTray.New()
	if len(icon) > 0 {
		tray.SetIcon(icon)
	}
	tray.SetTooltip("Termigo")
	tray.OnClick(func() { showWindow(window) })

	popup := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       "tray",
		Title:                      "Termigo 托盘菜单",
		URL:                        "/?tray",
		Width:                      trayWidth,
		Height:                     trayHeight,
		Hidden:                     true,
		Frameless:                  true,
		DisableResize:              true,
		AlwaysOnTop:                true,
		BackgroundType:             application.BackgroundTypeTransparent,
		DefaultContextMenuDisabled: true,
		Windows: application.WindowsWindow{
			HiddenOnTaskbar:                   true,
			DisableFramelessWindowDecorations: true,
		},
	})

	tray.OnRightClick(func() {
		// The icon can be inside the overflow flyout, far from the taskbar edge.
		if x, y, ok := w32.GetCursorPos(); ok {
			point := app.Screen.PhysicalToDipPoint(application.Point{X: x, Y: y})
			screen := app.Screen.ScreenNearestDipPoint(point)
			popup.SetBounds(trayMenuBounds(point, screen.WorkArea))
		} else if err := tray.PositionWindow(popup, 0); err != nil {
			popup.Center()
		}
		popup.Show().Focus()
		popup.EmitEvent("tray:open")
	})
	app.Event.On("tray:show", func(event *application.CustomEvent) {
		if event.Sender == popup.Name() {
			showWindow(window)
		}
	})

	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		event.Cancel()
		hideToTray(window)
	})
	popup.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		event.Cancel()
		popup.Hide()
	})
}

// The main WebView is a child HWND. Hide its parent without clearing the
// controller's frame, so showing it again cannot expose the bare host window.
func hideToTray(window *application.WebviewWindow) {
	if window.NativeWindow() == nil {
		window.Hide()
		return
	}
	application.InvokeSync(func() {
		w32.ShowWindow(uintptr(window.NativeWindow()), w32.SW_HIDE)
	})
}

func trayMenuBounds(point application.Point, work application.Rect) application.Rect {
	x := point.X - trayWidth/2
	y := point.Y - trayHeight
	if y < work.Y {
		y = point.Y
	}
	return application.Rect{
		X:      max(work.X, min(x, work.X+work.Width-trayWidth)),
		Y:      max(work.Y, min(y, work.Y+work.Height-trayHeight)),
		Width:  trayWidth,
		Height: trayHeight,
	}
}
