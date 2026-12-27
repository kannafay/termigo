package main

import (
	"testing"

	"github.com/kannafay/termigo/internal/config"
)

func TestResolveEditorBoundsClampsAndCascades(t *testing.T) {
	area := config.WorkArea{X: 100, Y: 50, Width: 1920, Height: 1040}
	first := resolveEditorBounds(area, 0)
	second := resolveEditorBounds(area, 1)

	if first.Width != editorWindowDefaultWidth || first.Height != editorWindowDefaultHeight {
		t.Fatalf("unexpected default size: %+v", first)
	}
	if second.X != first.X+editorWindowCascadeStep || second.Y != first.Y+editorWindowCascadeStep {
		t.Fatalf("expected cascade offset %d, got first=%+v second=%+v", editorWindowCascadeStep, first, second)
	}

	small := config.WorkArea{X: 0, Y: 0, Width: 800, Height: 600}
	clamped := resolveEditorBounds(small, 5)
	if clamped.X < small.X || clamped.Y < small.Y || clamped.X+clamped.Width > small.Width || clamped.Y+clamped.Height > small.Height {
		t.Fatalf("editor window escaped work area: %+v in %+v", clamped, small)
	}
}
