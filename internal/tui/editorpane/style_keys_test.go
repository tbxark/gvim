package editorpane

import (
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tbxark/gvim/internal/tui/grid"
)

// TestStyleHelpersCarryTheKeyOfTheColor checks the helpers that lay one role's color
// over a cell: the cell names the key of the color it shows, so the theme inspector
// does not report the key of the style it started from.
func TestStyleHelpersCarryTheKeyOfTheColor(t *testing.T) {
	t.Parallel()
	text := grid.Style{FG: ansi.BasicColor(7), BG: ansi.BasicColor(0), FGKey: 1, BGKey: 2}
	band := grid.Style{BG: ansi.BasicColor(8), BGKey: 9}
	if got := withBackground(text, band); got.BG != band.BG || got.BGKey != 9 || got.FGKey != 1 {
		t.Errorf("withBackground = %+v, want bg %v key 9 and the text's fg key", got, band.BG)
	}
	patch := grid.Style{FG: ansi.BasicColor(3), FGKey: 4}
	if got := PatchStyle(text, patch); got.FG != patch.FG || got.FGKey != 4 || got.BGKey != 2 {
		t.Errorf("PatchStyle = %+v, want fg %v key 4 and the base's bg key", got, patch.FG)
	}
}
