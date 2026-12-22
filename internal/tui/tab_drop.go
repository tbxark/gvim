package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/tbxark/gvim/internal/tui/frame"
	"github.com/tbxark/gvim/internal/tui/grid"
	"github.com/tbxark/gvim/internal/tui/space"
	"github.com/tbxark/gvim/internal/tui/split"
)

// dropEdge is the part of a pane a dragged tab is over, as Fresh's tab drop zones: an
// edge makes a new pane on that side that shows the tab, and the centre shows the tab in
// that pane.
type dropEdge int

const (
	dropNone dropEdge = iota
	dropLeft
	dropRight
	dropTop
	dropBottom
	dropCenter
)

// dropThreshold is how many cells the pointer must travel from the press before a tab
// drag has drop zones, so a click that wobbles does not split a pane.
const dropThreshold = 3

// tabZone is where a dragged tab would land: pane is the index of the pane in reading
// order, and area the part of it to tint.
type tabZone struct {
	pane int
	edge dropEdge
	area space.Rect
}

// dropEdges returns the edge of r that cell (x, y) is on and the part of r it tints.
// Each edge takes a quarter of the extent, at least 3 columns or 2 rows, as Fresh does.
// Edges come before the centre, and the left and right before the top and bottom.
func dropEdges(r space.Rect, x, y int) (dropEdge, space.Rect) {
	tx, ty := max(r.W/4, 3), max(r.H/4, 2)
	rx, ry := x-r.X, y-r.Y
	switch {
	case rx < tx:
		return dropLeft, space.Rect{X: r.X, Y: r.Y, W: min(tx, r.W), H: r.H}
	case rx >= r.W-tx:
		return dropRight, space.Rect{X: r.X + max(r.W-tx, 0), Y: r.Y, W: min(tx, r.W), H: r.H}
	case ry < ty:
		return dropTop, space.Rect{X: r.X, Y: r.Y, W: r.W, H: min(ty, r.H)}
	case ry >= r.H-ty:
		return dropBottom, space.Rect{X: r.X, Y: r.Y + max(r.H-ty, 0), W: r.W, H: min(ty, r.H)}
	}
	return dropCenter, r
}

// dragTabZone finds the drop zone under the pointer while a tab is dragged off the
// strip. The pointer on the strip, or within dropThreshold of the press, has none.
func (m *Model) dragTabZone(l frame.Layout, mo tea.Mouse) {
	td := m.drag.tab
	td.zone = nil
	if abs(mo.X-td.startX) <= dropThreshold && abs(mo.Y-td.startY) <= dropThreshold {
		return
	}
	for i, p := range l.Panes {
		if !p.Contains(mo.X, mo.Y) {
			continue
		}
		edge, area := dropEdges(p.Rect, mo.X, mo.Y)
		if edge == dropCenter && p.Tab == td.index {
			return // the tab is already shown in that pane
		}
		td.zone = &tabZone{pane: i, edge: edge, area: area}
		return
	}
}

func abs(n int) int { return max(n, -n) }

// dropTab drops the dragged tab where the release found its zone. An edge splits the pane
// and the new pane, on that side, shows the tab and takes the focus. The centre shows the
// tab in the pane.
func (m *Model) dropTab(td *tabDrag) {
	z := td.zone
	if z == nil || m.ed.Active() == nil {
		return
	}
	m.noteTab()
	defer m.noteTab()
	// The press that began the drag made the tab the active one, so the pane it was
	// pressed in shows it. A split then keeps the tab that pane showed before.
	prev := m.splits.prevTab
	leaves := m.splits.Root.Leaves()
	pressedIn := z.pane >= 0 && z.pane < len(leaves) && leaves[z.pane] == m.splits.Focus
	m.focusPane(z.pane)
	if z.edge != dropCenter {
		dir := split.SideBySide
		if z.edge == dropTop || z.edge == dropBottom {
			dir = split.Stacked
		}
		if msg := m.trySplit(dir); msg != "" {
			m.notice = msg
			return
		}
		if z.edge == dropLeft || z.edge == dropTop {
			n := m.splits.Root.ParentOf(m.splits.Focus)
			n.A, n.B = n.B, n.A
		}
		if parent := m.splits.Root.ParentOf(m.splits.Focus); pressedIn && parent != nil && prev >= 0 && prev != td.index && prev < len(m.ed.Tabs()) {
			old := parent.A
			if old == m.splits.Focus {
				old = parent.B
			}
			old.Tab, old.Top = prev, 0
		}
	}
	m.focusEditor()
	m.activateTab(td.index)
	m.syncViewport()
}

// paintDropZone tints the part of the pane the dragged tab would land on, keeping the
// text under it.
func (m *Model) paintDropZone(g *grid.Grid) {
	if m.drag.tab == nil || m.drag.tab.zone == nil {
		return
	}
	a := m.drag.tab.zone.area
	bg := m.styles.Overlay.Selected.BG
	for y := a.Y; y < a.Y+a.H; y++ {
		for x := a.X; x < a.X+a.W; x++ {
			c := g.At(x, y)
			if c.Text == "" {
				continue
			}
			c.Style.BG, c.Style.BGKey = bg, m.styles.Overlay.Selected.BGKey
			g.Set(x, y, c.Text, c.Style)
		}
	}
}
