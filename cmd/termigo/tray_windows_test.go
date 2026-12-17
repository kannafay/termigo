package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func TestClosePreservesWindow(t *testing.T) {
	app := application.New(application.Options{Name: "Termigo tray test"})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{Hidden: true})
	menu := configureTray(app, window, nil)
	if _, ok := app.Window.GetByName("tray"); ok {
		t.Fatal("tray allocated a WebView at startup")
	}
	menu.open()
	if menu.pending == nil {
		t.Fatal("first right-click did not wait for the menu to mount")
	}
	shown := 0
	menu.pending = func() { shown++ }
	menu.mounted()
	menu.mounted()
	if shown != 1 || menu.pending != nil || !menu.ready {
		t.Fatal("first click must be consumed exactly once")
	}
	menu.preload()

	popup, ok := app.Window.GetByName("tray")
	if !ok || popup == window || popup != menu.popup {
		t.Fatal("expected a separate tray popup")
	}
	for _, target := range []application.Window{window, popup} {
		// A second hook must never see a close that the tray handler has cancelled.
		target.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
			event.Cancel()
			t.Errorf("close reached the destruction path for %q", target.Name())
		})
		for range 3 {
			target.HandleWindowEvent(uint(events.Common.WindowClosing))
			if current, ok := app.Window.GetByID(target.ID()); !ok || current != target {
				t.Fatalf("close removed %q", target.Name())
			}
		}
	}
}

func TestTrayMenuBounds(t *testing.T) {
	screen := &application.Screen{
		ScaleFactor:    1,
		PhysicalBounds: application.Rect{X: -1280, Y: 40, Width: 1280, Height: 760},
	}
	tests := []struct {
		name  string
		point application.Point
		want  application.Point
	}{
		{
			name:  "overflow flyout",
			point: application.Point{X: -320, Y: 620},
			want:  application.Point{X: -320, Y: 620},
		},
		{
			name:  "exact fit below without shadow",
			point: application.Point{X: -320, Y: 800 - trayMenuHeight},
			want:  application.Point{X: -320, Y: 800 - trayMenuHeight},
		},
		{
			name:  "one pixel short below",
			point: application.Point{X: -320, Y: 801 - trayMenuHeight},
			want:  application.Point{X: -320, Y: 801 - 2*trayMenuHeight},
		},
		{
			name:  "bottom taskbar near right edge",
			point: application.Point{X: -16, Y: 780},
			want:  application.Point{X: -trayMenuWidth, Y: 780 - trayMenuHeight},
		},
		{
			name:  "top taskbar near left edge",
			point: application.Point{X: -1270, Y: 45},
			want:  application.Point{X: -1270, Y: 45},
		},
		{
			name:  "left taskbar",
			point: application.Point{X: -1280, Y: 300},
			want:  application.Point{X: -1280, Y: 300},
		},
		{
			name:  "right taskbar",
			point: application.Point{X: -10, Y: 90},
			want:  application.Point{X: -trayMenuWidth, Y: 90},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			popup := trayMenuBounds(tc.point, screen)
			got := application.Rect{
				X:      popup.X + trayInset,
				Y:      popup.Y + trayInset,
				Width:  popup.Width - 2*trayInset,
				Height: popup.Height - 2*trayInset,
			}
			if got.Origin() != tc.want || got.Intersect(screen.PhysicalBounds) != got {
				t.Fatalf("menu bounds %+v, expected origin %+v inside %+v", got, tc.want, screen.PhysicalBounds)
			}
		})
	}
}

func TestTrayMenuOnTaskbarAt125Percent(t *testing.T) {
	screen := &application.Screen{
		ScaleFactor:      1.25,
		PhysicalBounds:   application.Rect{Width: 2560, Height: 1440},
		PhysicalWorkArea: application.Rect{Width: 2560, Height: 1380},
	}
	point := application.Point{X: 1939, Y: 1410}
	popup := trayMenuBounds(point, screen)
	// The 15px shadow is outside the visible 190x146 menu.
	want := application.Rect{X: point.X - 15, Y: point.Y - 146 - 15, Width: 220, Height: 176}
	if popup != want {
		t.Fatalf("popup bounds %+v, want %+v", popup, want)
	}
}

func TestTrayMenuMixedDPI(t *testing.T) {
	// The secondary display starts above the primary and uses its own scale.
	const right, bottom = 1920, -40
	for _, tc := range []struct {
		name                 string
		scale                float32
		width, height, inset int
	}{
		{"100%", 1, 152, 117, 12},
		{"125%", 1.25, 190, 146, 15},
		{"150%", 1.5, 228, 176, 18},
		{"175%", 1.75, 266, 205, 21},
		{"200%", 2, 304, 234, 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen := &application.Screen{
				ScaleFactor:    tc.scale,
				PhysicalBounds: application.Rect{X: 0, Y: bottom - 1080, Width: right, Height: 1080},
			}
			click := application.Point{X: right - 1, Y: bottom - 1}
			got := trayMenuBounds(click, screen)
			want := application.Rect{
				X: right - tc.width - tc.inset, Y: click.Y - tc.height - tc.inset,
				Width: tc.width + 2*tc.inset, Height: tc.height + 2*tc.inset,
			}
			if got != want {
				t.Fatalf("popup bounds %+v, want %+v", got, want)
			}
		})
	}
}
