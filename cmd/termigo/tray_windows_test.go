package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func TestClosePreservesWindow(t *testing.T) {
	app := application.New(application.Options{Name: "Termigo tray test"})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{Hidden: true})
	configureTray(app, window, nil)

	popup, ok := app.Window.GetByName("tray")
	if !ok || popup == window {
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
	work := application.Rect{X: -1280, Y: 40, Width: 1280, Height: 760}
	tests := []struct {
		name  string
		point application.Point
		want  application.Point
	}{
		{
			name:  "overflow flyout",
			point: application.Point{X: -320, Y: 620},
			want:  application.Point{X: -320 - trayWidth/2, Y: 620 - trayHeight},
		},
		{
			name:  "bottom taskbar near right edge",
			point: application.Point{X: -16, Y: 820},
			want:  application.Point{X: -trayWidth, Y: 800 - trayHeight},
		},
		{
			name:  "top taskbar near left edge",
			point: application.Point{X: -1270, Y: 16},
			want:  application.Point{X: -1280, Y: 40},
		},
		{
			name:  "left taskbar",
			point: application.Point{X: -1300, Y: 300},
			want:  application.Point{X: -1280, Y: 300 - trayHeight},
		},
		{
			name:  "right taskbar",
			point: application.Point{X: 10, Y: 90},
			want:  application.Point{X: -trayWidth, Y: 90},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := trayMenuBounds(tc.point, work)
			if got.Origin() != tc.want || got.Intersect(work) != got {
				t.Fatalf("menu bounds %+v, expected origin %+v inside %+v", got, tc.want, work)
			}
		})
	}
}
