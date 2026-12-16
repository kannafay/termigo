package main

import (
	"errors"
	"unsafe"

	"github.com/kannafay/termigo/internal/files"
	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

var openWith = windows.NewLazySystemDLL("shell32.dll").NewProc("SHOpenWithDialog")

func newOpener(window *application.WebviewWindow) *files.Opener {
	pick := func(english bool) (string, error) {
		title, filter := "选择打开程序", "应用程序"
		if english {
			title, filter = "Choose an application", "Applications"
		}
		return application.Get().Dialog.OpenFile().AttachToWindow(window).
			SetTitle(title).CanChooseFiles(true).CanChooseDirectories(false).
			AddFilter(filter, "*.exe").PromptForSingleSelection()
	}
	system := func(target string) (bool, error) {
		filename, err := windows.UTF16PtrFromString(target)
		if err != nil {
			return false, err
		}
		const oaifExec = 0x04
		info := struct {
			file, class *uint16
			flags       uint32
		}{file: filename, flags: oaifExec}
		var result uintptr
		// SHOpenWithDialog needs the main window's COM apartment and owner HWND.
		application.InvokeSync(func() {
			result, _, _ = openWith.Call(uintptr(window.NativeWindow()), uintptr(unsafe.Pointer(&info)))
		})
		switch uint32(result) {
		case 0:
			return true, nil
		case 1, 0x800704c7, 0x80004004: // S_FALSE, ERROR_CANCELLED, E_ABORT
			return false, nil
		default:
			return false, errors.New("无法打开 Windows 应用选择窗口，请选择其他程序")
		}
	}
	return files.NewOpener(pick, system)
}
