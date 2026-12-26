package main

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

const (
	dwmwaWindowCornerPreference w32.DWMWINDOWATTRIBUTE = 33
	dwmwcpRound                 int32                  = 2
)

// Wails v3 only extends the frameless DWM frame on WM_ACTIVATE. When a hidden
// frameless window is shown without winning foreground focus (e.g. background
// launch, dev reload, or tray restore), WM_ACTIVATE does not fire and Windows
// 11 renders square corners with no drop shadow until the user clicks inside.
func applyFramelessFrame(window *application.WebviewWindow) {
	if window == nil {
		return
	}
	application.InvokeSync(func() {
		hwnd := uintptr(window.NativeWindow())
		if hwnd == 0 {
			return
		}
		_ = w32.ExtendFrameIntoClientArea(hwnd, true)
		corner := dwmwcpRound
		w32.DwmSetWindowAttribute(hwnd, dwmwaWindowCornerPreference, unsafe.Pointer(&corner), unsafe.Sizeof(corner))
	})
}
