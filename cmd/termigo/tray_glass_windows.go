package main

import (
	"math"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The WebView can blur its own content, but not the windows behind it. Place
// a Windows.UI.Composition sprite below the WebView, inside the menu border.
// All calls, including teardown, run on the Wails UI thread.
type trayGlass struct {
	objects             compositionObjects
	visual, compositor7 *ole.IUnknown
	bounds              application.Rect
	attempted           bool
}

func (g *trayGlass) prepare(hwnd uintptr, bounds application.Rect, scale float32) bool {
	g.fade(0)
	if hwnd == 0 || runtime.GOARCH != "amd64" || !w32.SupportsBackdropTypes() || !trayTransparencyEnabled() {
		return false
	}
	if !g.attempted {
		g.attempted = true
		if !g.attach(hwnd) {
			g.close()
			return false
		}
	}
	if g.visual == nil {
		return false
	}
	if g.bounds.Width == bounds.Width && g.bounds.Height == bounds.Height {
		return true
	}

	// CreateRectangleClipWithSidesAndRadius. Keep the CSS shadow outside the clip.
	var temp compositionObjects
	defer temp.release()
	inset := float32(math.Round(float64(trayInset)*float64(scale))) + scale
	radius := vector2(9*scale, 9*scale) // 10px radius less the 1px border.
	width, height := float32(bounds.Width), float32(bounds.Height)
	clip := temp.create(g.compositor7, 10, scalar(inset), scalar(inset), scalar(width-inset), scalar(height-inset), radius, radius, radius, radius)
	base := temp.query(clip, "{1CCD2A52-CFC7-4ACE-9983-146BB8EB6A3C}") // ICompositionClip
	if base == nil ||
		!compositionCall(g.visual, 15, comPtr(base)) || // IVisual.put_Clip
		!compositionCall(g.visual, 36, vector2(width, height)) || // IVisual.put_Size
		!visualVector(g.visual, 13, width/2, height/2, 0) { // IVisual.put_CenterPoint
		return false
	}
	g.bounds = bounds
	return true
}

func trayTransparencyEnabled() bool {
	if w32.IsCurrentlyHighContrastMode() {
		return false
	}
	if key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE); err == nil {
		value, _, err := key.GetIntegerValue("EnableTransparency")
		key.Close()
		if err == nil && value == 0 {
			return false
		}
	}
	return true
}

func (g *trayGlass) attach(hwnd uintptr) bool {
	const useHostBackdropBrush = 17 // DWMWA_USE_HOSTBACKDROPBRUSH
	enabled := int32(1)
	if w32.DwmSetWindowAttribute(hwnd, useHostBackdropBrush, unsafe.Pointer(&enabled), 4) != 0 {
		return false
	}
	// A compositor needs a DispatcherQueue on the current STA thread.
	var queue *ole.IUnknown
	options := [3]uint32{12, 2, 2} // DispatcherQueueOptions, DQTYPE_THREAD_CURRENT, DQTAT_COM_STA
	createQueue := windows.NewLazySystemDLL("CoreMessaging.dll").NewProc("CreateDispatcherQueueController")
	if createQueue.Find() != nil {
		return false
	}
	// The UI thread may already have a queue. In that case reuse it.
	createQueue.Call(uintptr(unsafe.Pointer(&options)), uintptr(unsafe.Pointer(&queue)))
	refs := &g.objects
	if queue != nil {
		refs.keep(queue)
	}
	instance, err := ole.RoActivateInstance("Windows.UI.Composition.Compositor")
	if err != nil {
		return false
	}
	comp := refs.keep(&instance.IUnknown)                                   // The default interface is ICompositor.
	interop := refs.query(comp, "{29E691FA-4567-4DCA-B319-D0F207EB6807}")   // ICompositorDesktopInterop
	desktop := refs.create(interop, 3, hwnd, 0)                             // CreateDesktopWindowTarget below child HWNDs
	target := refs.query(desktop, "{A1BEA8BA-D726-4663-8129-6B5E7927FFA6}") // ICompositionTarget
	c3 := refs.query(comp, "{C9DD8EF0-6EB1-4E3C-A658-675D9C64D4AB}")        // ICompositor3
	g.compositor7 = refs.query(comp, "{D3483FAD-9A12-53BA-BFC8-88B7FF7977C6}")
	sprite := refs.create(comp, 22)                                         // ICompositor.CreateSpriteVisual
	g.visual = refs.query(sprite, "{117E202D-A859-4C89-873B-C2AA566788E3}") // IVisual
	host := refs.create(c3, 6)                                              // CreateHostBackdropBrush
	brush := refs.query(host, "{AB0D7608-30C0-40E9-B568-B60A6BD1FB46}")     // ICompositionBrush
	return g.compositor7 != nil && brush != nil && g.visual != nil && target != nil &&
		compositionCall(sprite, 7, comPtr(brush)) && // ISpriteVisual.put_Brush
		compositionCall(g.visual, 23, 0) && // IVisual.put_Opacity
		compositionCall(target, 7, comPtr(g.visual)) // ICompositionTarget.put_Root
}

func (g *trayGlass) fade(opacity float64) {
	if g.visual != nil {
		// The menu's opacity and 96%-to-100% scale use the same CSS easing.
		scale := float32(0.96 + 0.04*opacity)
		visualVector(g.visual, 34, scale, scale, 1)             // IVisual.put_Scale
		compositionCall(g.visual, 23, scalar(float32(opacity))) // IVisual.put_Opacity
	}
}

func (g *trayGlass) close() {
	g.objects.release()
	g.visual, g.compositor7 = nil, nil
}

// Minimal Windows SDK ABI for windows.ui.composition.idl. Go's Windows x64
// syscall passes a two-float Vector2 by value in one machine word.
type compositionObjects []*ole.IUnknown

func scalar(v float32) uintptr       { return uintptr(math.Float32bits(v)) }
func vector2(x, y float32) uintptr   { return scalar(x) | scalar(y)<<32 }
func comPtr(o *ole.IUnknown) uintptr { return uintptr(unsafe.Pointer(o)) }

func visualVector(o *ole.IUnknown, slot int, x, y, z float32) bool {
	value := [3]float32{x, y, z}
	table := unsafe.Slice((*uintptr)(unsafe.Pointer(o.RawVTable)), slot+1)
	hr, _, _ := syscall.SyscallN(table[slot], comPtr(o), uintptr(unsafe.Pointer(&value)))
	return int32(hr) >= 0
}

func compositionCall(o *ole.IUnknown, slot int, args ...uintptr) bool {
	if o == nil {
		return false
	}
	table := unsafe.Slice((*uintptr)(unsafe.Pointer(o.RawVTable)), slot+1)
	hr, _, _ := syscall.SyscallN(table[slot], append([]uintptr{comPtr(o)}, args...)...)
	return int32(hr) >= 0
}

func (c *compositionObjects) keep(v *ole.IUnknown) *ole.IUnknown {
	if v != nil {
		*c = append(*c, v)
	}
	return v
}

func (c *compositionObjects) query(o *ole.IUnknown, iid string) *ole.IUnknown {
	var v *ole.IUnknown
	if o == nil || o.PutQueryInterface(ole.NewGUID(iid), &v) != nil {
		return nil
	}
	return c.keep(v)
}

func (c *compositionObjects) create(o *ole.IUnknown, slot int, args ...uintptr) *ole.IUnknown {
	var v *ole.IUnknown
	// The output address travels through the variadic argument slice.
	var pin runtime.Pinner
	pin.Pin(&v)
	defer pin.Unpin()
	if !compositionCall(o, slot, append(args, uintptr(unsafe.Pointer(&v)))...) || v == nil {
		return nil
	}
	return c.keep(v)
}

func (c *compositionObjects) release() {
	for i := len(*c) - 1; i >= 0; i-- {
		(*c)[i].Release()
	}
	*c = nil
}
