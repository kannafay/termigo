package main

import (
	"math"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// Leave transparent space for the shadow on all sides of the animated menu.
const (
	trayInset      = 12
	trayMenuWidth  = 152
	trayMenuHeight = 3*32 + 9 + 2*(5+1) // Rows, separator, padding and border.
	trayWidth      = trayMenuWidth + 2*trayInset
	trayHeight     = trayMenuHeight + 2*trayInset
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
		MinimiseButtonState:        application.ButtonHidden,
		MaximiseButtonState:        application.ButtonHidden,
		CloseButtonState:           application.ButtonHidden,
		BackgroundType:             application.BackgroundTypeTransparent,
		DefaultContextMenuDisabled: true,
		Windows: application.WindowsWindow{
			HiddenOnTaskbar:                   true,
			DisableFramelessWindowDecorations: true,
		},
	})

	var glass trayGlass
	app.OnShutdown(glass.close)
	// The taskbar is also topmost. Keep the fading popup above it without
	// activating it again or swallowing the user's click on the taskbar.
	popup.OnWindowEvent(events.Windows.WindowInactive, func(_ *application.WindowEvent) {
		application.InvokeSync(func() {
			hwnd := uintptr(popup.NativeWindow())
			if hwnd != 0 && w32.IsWindowVisible(hwnd) {
				w32.SetWindowPos(hwnd, w32.HWND_TOPMOST, 0, 0, 0, 0,
					w32.SWP_NOMOVE|w32.SWP_NOSIZE|w32.SWP_NOACTIVATE|w32.SWP_NOOWNERZORDER)
			}
		})
	})
	app.Event.On("tray:material", func(event *application.CustomEvent) {
		if event.Sender != popup.Name() {
			return
		}
		opacity, ok := event.Data.(float64)
		if ok && opacity >= 0 && opacity <= 1 {
			application.InvokeSync(func() { glass.fade(opacity) })
		}
	})

	tray.OnRightClick(func() {
		enabled := false
		// The icon can be inside the overflow flyout, far from the taskbar edge.
		if x, y, ok := w32.GetCursorPos(); ok {
			point := application.Point{X: x, Y: y}
			screen := app.Screen.ScreenNearestPhysicalPoint(point)
			bounds := trayMenuBounds(point, screen)
			popup.SetPhysicalBounds(bounds)
			application.InvokeSync(func() {
				enabled = glass.prepare(uintptr(popup.NativeWindow()), bounds, screen.ScaleFactor)
			})
		} else if err := tray.PositionWindow(popup, 0); err != nil {
			popup.Center()
		}
		popup.Show().Focus()
		popup.EmitEvent("tray:open", enabled)
	})
	app.Event.On("tray:show", func(event *application.CustomEvent) {
		if event.Sender == popup.Name() || event.Sender == window.Name() {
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

func trayMenuBounds(point application.Point, screen *application.Screen) application.Rect {
	// Keep the pointer in physical pixels, including when it is over the taskbar.
	bounds := screen.PhysicalBounds
	px := func(dip int) int { return int(math.Round(float64(dip) * float64(screen.ScaleFactor))) }
	width, height, inset := px(trayMenuWidth), px(trayMenuHeight), px(trayInset)
	right, bottom := bounds.X+bounds.Width, bounds.Y+bounds.Height
	y := point.Y
	if y+height > bottom {
		y -= height
	}
	// Only the visible menu needs to fit. Add the shadow after placing it.
	return application.Rect{
		X:      max(bounds.X, min(point.X, right-width)) - inset,
		Y:      max(bounds.Y, min(y, bottom-height)) - inset,
		Width:  width + 2*inset,
		Height: height + 2*inset,
	}
}
