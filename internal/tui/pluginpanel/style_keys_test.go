package pluginpanel

import (
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tbxark/gvim/internal/tui/style"
	"github.com/tbxark/gvim/pluginapi"
)

// TestColorOfNamesTheThemeKeyItResolved checks a widget color's provenance: a theme
// key reference names that key, a literal color names none, and an unresolved color
// keeps the fallback's key.
func TestColorOfNamesTheThemeKeyItResolved(t *testing.T) {
	t.Parallel()
	p := &Panel{resolve: func(c pluginapi.Color) color.Color {
		if c.Key == "" && !c.Set {
			return nil
		}
		return ansi.BasicColor(1)
	}}
	def := ansi.BasicColor(7)
	if _, key := p.colorOf(pluginapi.Color{Key: "ui.accent_bg"}, def, 5); key != style.KeyIDFor("ui", "accent_bg") {
		t.Errorf("theme key reference key = %d, want ui.accent_bg", key)
	}
	if _, key := p.colorOf(pluginapi.Color{R: 1, Set: true}, def, 5); key != 0 {
		t.Errorf("literal color key = %d, want 0", key)
	}
	if c, key := p.colorOf(pluginapi.Color{}, def, 5); c != def || key != 5 {
		t.Errorf("unresolved color = %v key %d, want the fallback %v key 5", c, key, def)
	}
}
