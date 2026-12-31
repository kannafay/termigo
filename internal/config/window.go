package config

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/kannafay/termigo/internal/storage"
)

const (
	DefaultWindowWidth  = 1280
	DefaultWindowHeight = 780
	MinWindowWidth      = 860
	MinWindowHeight     = 560
)

// WorkArea represents a monitor's usable desktop area in DIP coordinates
// (excluding the Windows taskbar and docked appbars).
type WorkArea struct {
	X      int
	Y      int
	Width  int
	Height int
}

// WindowState stores the user's normal (unmaximized) DIP window bounds and
// whether the window was maximized.
type WindowState struct {
	Version   int  `json:"version"`
	HasBounds bool `json:"hasBounds,omitempty"`
	X         int  `json:"x,omitempty"`
	Y         int  `json:"y,omitempty"`
	Width     int  `json:"width,omitempty"`
	Height    int  `json:"height,omitempty"`
	Maximized bool `json:"maximized,omitempty"`
}

// ResolvedWindowBounds is the concrete, screen-safe DIP placement to apply to
// the main window on startup or reset.
type ResolvedWindowBounds struct {
	X         int
	Y         int
	Width     int
	Height    int
	Maximized bool
	HasPos    bool
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		return hi
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func overlapArea(ax, ay, aw, ah int, b WorkArea) int64 {
	left := max(ax, b.X)
	top := max(ay, b.Y)
	right := min(ax+aw, b.X+b.Width)
	bottom := min(ay+ah, b.Y+b.Height)
	if right <= left || bottom <= top {
		return 0
	}
	return int64(right-left) * int64(bottom-top)
}

func defaultBoundsForArea(area WorkArea) (x, y, width, height int) {
	maxW := area.Width
	if area.Width > MinWindowWidth+32 {
		maxW = area.Width - 32
	}
	maxH := area.Height
	if area.Height > MinWindowHeight+24 {
		maxH = area.Height - 24
	}
	minW := min(MinWindowWidth, area.Width)
	minH := min(MinWindowHeight, area.Height)
	width = clampInt(DefaultWindowWidth, minW, maxW)
	height = clampInt(DefaultWindowHeight, minH, maxH)
	x = area.X + (area.Width-width)/2
	y = area.Y + (area.Height-height)/2
	return x, y, width, height
}

// ResolveWindowBounds computes screen-safe DIP bounds from a saved WindowState
// and the currently attached monitors' work areas.
func ResolveWindowBounds(saved WindowState, areas []WorkArea, primary int) ResolvedWindowBounds {
	validAreas := make([]WorkArea, 0, len(areas))
	mappedPrimary := -1
	for i, area := range areas {
		if area.Width <= 0 || area.Height <= 0 {
			continue
		}
		if i == primary {
			mappedPrimary = len(validAreas)
		}
		validAreas = append(validAreas, area)
	}
	areas = validAreas
	if len(areas) == 0 {
		w := DefaultWindowWidth
		h := DefaultWindowHeight
		if saved.HasBounds && saved.Width >= MinWindowWidth && saved.Height >= MinWindowHeight {
			w, h = saved.Width, saved.Height
		}
		return ResolvedWindowBounds{
			Width:     w,
			Height:    h,
			Maximized: saved.Maximized,
		}
	}
	if mappedPrimary >= 0 {
		primary = mappedPrimary
	} else {
		primary = 0
	}
	primaryArea := areas[primary]
	if !saved.HasBounds || saved.Width <= 0 || saved.Height <= 0 {
		x, y, w, h := defaultBoundsForArea(primaryArea)
		return ResolvedWindowBounds{
			X:         x,
			Y:         y,
			Width:     w,
			Height:    h,
			Maximized: saved.Maximized,
			HasPos:    true,
		}
	}

	// Pick the monitor with the largest overlap with the saved window rect.
	bestIdx := -1
	var bestOverlap int64
	for i, area := range areas {
		if area.Width <= 0 || area.Height <= 0 {
			continue
		}
		if ov := overlapArea(saved.X, saved.Y, saved.Width, saved.Height, area); ov > bestOverlap {
			bestOverlap = ov
			bestIdx = i
		}
	}

	// If the saved window is mostly or completely off-screen (e.g. an external
	// display was unplugged), keep the saved size (clamped) and center on primary.
	const minVisibleOverlap = 120 * 60
	if bestIdx < 0 || bestOverlap < minVisibleOverlap {
		minW := min(MinWindowWidth, primaryArea.Width)
		minH := min(MinWindowHeight, primaryArea.Height)
		w := clampInt(saved.Width, minW, primaryArea.Width)
		h := clampInt(saved.Height, minH, primaryArea.Height)
		return ResolvedWindowBounds{
			X:         primaryArea.X + (primaryArea.Width-w)/2,
			Y:         primaryArea.Y + (primaryArea.Height-h)/2,
			Width:     w,
			Height:    h,
			Maximized: saved.Maximized,
			HasPos:    true,
		}
	}

	area := areas[bestIdx]
	minW := min(MinWindowWidth, area.Width)
	minH := min(MinWindowHeight, area.Height)
	w := clampInt(saved.Width, minW, area.Width)
	h := clampInt(saved.Height, minH, area.Height)
	x := clampInt(saved.X, area.X, area.X+area.Width-w)
	y := clampInt(saved.Y, area.Y, area.Y+area.Height-h)
	return ResolvedWindowBounds{
		X:         x,
		Y:         y,
		Width:     w,
		Height:    h,
		Maximized: saved.Maximized,
		HasPos:    true,
	}
}

func (s *Service) windowStatePath() string {
	return filepath.Join(s.profile.Directory, "window.json")
}

// SetWindowResetter registers a hook invoked when the user resets app preferences.
//
//wails:ignore
func (s *Service) SetWindowResetter(fn func()) {
	s.windowMu.Lock()
	s.resetWindow = fn
	s.windowMu.Unlock()
}

// LoadWindowState reads window.json, returning an empty WindowState if missing or invalid.
//
//wails:ignore
func (s *Service) LoadWindowState() WindowState {
	s.windowMu.Lock()
	defer s.windowMu.Unlock()
	data, err := os.ReadFile(s.windowStatePath())
	if err != nil {
		return WindowState{}
	}
	var state WindowState
	if json.Unmarshal(data, &state) != nil {
		return WindowState{}
	}
	if state.Width <= 0 || state.Height <= 0 {
		state.HasBounds = false
	}
	return state
}

// SaveWindowState atomically writes the current window bounds to window.json.
//
//wails:ignore
func (s *Service) SaveWindowState(state WindowState) error {
	s.windowMu.Lock()
	defer s.windowMu.Unlock()
	state.Version = 1
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return storage.Replace(s.windowStatePath(), "window-*.tmp", func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// ResetWindowState removes saved window bounds and restores the default centered window size.
func (s *Service) ResetWindowState() error {
	s.windowMu.Lock()
	fn := s.resetWindow
	s.windowMu.Unlock()
	if fn != nil {
		// Stop and drain any in-flight debounced save before removing window.json.
		fn()
	}
	s.windowMu.Lock()
	err := os.Remove(s.windowStatePath())
	s.windowMu.Unlock()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("重置窗口配置失败")
	}
	return nil
}
