package dock

import (
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tbxark/gvim/internal/terminal"
	"github.com/tbxark/gvim/internal/tui/grid"
)

// TestShellStyleNamesOnlyThemeColors checks a shell cell's provenance: a color the
// shell left unset takes the base role and its key, and a color the shell chose names
// no theme key.
func TestShellStyleNamesOnlyThemeColors(t *testing.T) {
	t.Parallel()
	base := grid.Style{FG: ansi.BasicColor(7), BG: ansi.BasicColor(0), FGKey: 1, BGKey: 2}
	if got := shellStyle(terminal.Style{}, base); got.FGKey != 1 || got.BGKey != 2 {
		t.Errorf("unset colors keys = %d/%d, want the base's 1/2", got.FGKey, got.BGKey)
	}
	if got := shellStyle(terminal.Style{Fg: ansi.BasicColor(2)}, base); got.FGKey != 0 || got.BGKey != 2 {
		t.Errorf("shell fg keys = %d/%d, want 0 for the shell's color and the base's bg key", got.FGKey, got.BGKey)
	}
}
