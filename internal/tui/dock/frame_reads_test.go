package dock

import (
	"testing"

	"github.com/tbxark/gvim/internal/terminal"
	"github.com/tbxark/gvim/internal/tui/frame"
)

// TestPerFrameReadsDoNotCopyTheScreen: the caret and the exit-marker row are read
// every frame and need only the cursor and the screen size, so they must not ask
// the session for a full copy of the screen's cells.
func TestPerFrameReadsDoNotCopyTheScreen(t *testing.T) {
	t.Parallel()
	term := newFakeTerm()
	term.screen = terminal.NewScreen(3, 10, nil)
	term.screen.Cursor = terminal.Cursor{Row: 1, Col: 2, Visible: true}
	p := newTestPanel(t, &fakeStarter{term: term})
	term.screenCalls.Store(0)

	l := frame.Layout{DockOn: true, W: 80, DockX: 4, DockY: 5, DockH: 6, EditorW: 40}
	if x, y, ok := p.Caret(l); !ok || x != 6 || y != 7 {
		t.Fatalf("Caret = %d, %d, %v; want 6, 7, true", x, y, ok)
	}
	p.exited, p.exitMarker = true, true
	p.scroll.screenRows = 5
	if got, want := p.exitMarkerRow(), len(p.prior)+p.scroll.total+3; got != want {
		t.Fatalf("exitMarkerRow = %d, want %d (the screen's 3 rows)", got, want)
	}
	if n := term.screenCalls.Load(); n != 0 {
		t.Fatalf("Screen copies = %d, want 0", n)
	}
}
