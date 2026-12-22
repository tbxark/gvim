package tui

import (
	"testing"

	"github.com/tbxark/gvim/internal/tui/frame"
	"github.com/tbxark/gvim/internal/tui/grid"
	"github.com/tbxark/gvim/internal/tui/style"
	"github.com/tbxark/gvim/theme"
)

// The paints below copy one role and swap in another role's color. The theme
// inspector reads the cell's key ids, so the swapped side must name the key of the
// color it shows, not the key of the role it was copied from.

func TestWelcomeTitleNamesTheAccentKey(t *testing.T) {
	th, err := theme.Load("dark")
	if err != nil {
		t.Fatal(err)
	}
	st := style.New(th)
	g := grid.New(20, 1)
	l := frame.Layout{Welcome: []frame.WelcomeLine{{Role: frame.WelcomeTitleRow, W: 20, Text: "gvim"}}}
	paintWelcome(g, st, l, -1)
	got := g.At(0, 0).Style
	if got.FG != st.Accent.BG || got.FGKey != st.Accent.BGKey || got.FGKey == 0 {
		t.Errorf("title ink = %v key %d, want the accent %v key %d", got.FG, got.FGKey, st.Accent.BG, st.Accent.BGKey)
	}
}

func TestSplitSeparatorNamesItsThemeKey(t *testing.T) {
	th, err := theme.Load("dark")
	if err != nil {
		t.Fatal(err)
	}
	m := newTestModel(t, newFakeEditor("hello"), newFakeTree(3), 80, 24)
	m.theme, m.styles = th, style.New(th)
	want := style.Color(th, "ui", "split_separator_fg")
	if want == nil {
		t.Fatal("dark has no ui.split_separator_fg")
	}
	if got := m.splitCell(); got.FG != want || got.FGKey != style.KeyIDFor("ui", "split_separator_fg") {
		t.Errorf("separator = %v key %d, want %v key %d", got.FG, got.FGKey, want, style.KeyIDFor("ui", "split_separator_fg"))
	}
}

func TestThemeEditorSwatchNamesItsKey(t *testing.T) {
	t.Parallel()
	_, page := editorWithCatalog(t, nil)
	page.sel = editorRowIndex(t, page, "editor.bg")
	page.keepVisible(len(page.rows))
	g := grid.New(100, 30)
	page.Draw(g)
	swatch := g.At(page.box.X+2, page.box.Y+1+(page.sel-page.top)).Style
	if want := style.KeyIDFor("editor", "bg"); swatch.FGKey != want {
		t.Errorf("editor.bg swatch key = %d, want %d", swatch.FGKey, want)
	}
}

func TestTerminalRestartNamesTheErrorKey(t *testing.T) {
	t.Parallel()
	m, _ := exitedDockModel(t, 4, true)
	th, err := theme.Load("dark")
	if err != nil {
		t.Fatal(err)
	}
	m.theme, m.styles = th, style.New(th)
	restart := restartSegment(t, m)
	if restart == nil {
		t.Fatalf("no restart segment: %+v", m.layout().Status)
	}
	cell := m.paint().At(restart.X, m.layout().StatusY).Style
	if cell.FG != m.styles.DiagError.FG || cell.FGKey != m.styles.DiagError.FGKey {
		t.Errorf("restart fg %v key %d, want the error %v key %d", cell.FG, cell.FGKey, m.styles.DiagError.FG, m.styles.DiagError.FGKey)
	}
}
