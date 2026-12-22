package pluginpanel

import (
	"image/color"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/tbxark/gvim/internal/tui/grid"
	"github.com/tbxark/gvim/internal/tui/space"
	"github.com/tbxark/gvim/internal/tui/style"
	"github.com/tbxark/gvim/pluginapi"
)

// hitKind names what one interactive region of the last draw is.
type hitKind uint8

const (
	hitButton hitKind = iota
	hitToggle
	hitListRow
	hitTreeRow
	hitTreeDisclosure
	hitText
	hitNumber
	hitDropdown
	hitRadio
	hitDualRow
	hitOverlayItem
)

// hit is one interactive region of the last draw, in frame cells.
type hit struct {
	r          Rect
	kind       hitKind
	focusIdx   int    // index into the focus ring, -1 for a non-focusable region
	path       string // path of the widget the region belongs to
	index      int    // item row (list), node index (tree) or overlay row
	disabled   bool
	overlay    string // hitOverlayItem: "dropdown" or "completion"
	overlayKey string // hitOverlayItem: the widget key the overlay belongs to
}

// hitAt returns the hit under the cell, the last drawn region first.
func (p *Panel) hitAt(x, y int) (hit, bool) {
	for _, v := range slices.Backward(p.hits) {
		if v.r.Contains(x, y) {
			return v, true
		}
	}
	return hit{}, false
}

// Draw paints the panel into r on g and records its hit regions. A framed panel paints the
// shared overlay card and its body inside the border; an unframed one paints inside r
// directly (a sidebar section's body, or the pane of a virtual buffer).
func (p *Panel) Draw(g *grid.Grid, r Rect) {
	p.rect = r
	p.hits = p.hits[:0]
	p.overlays = p.overlays[:0]
	x, y, w, h := r.X, r.Y, r.W, r.H
	if p.framed {
		if w < 4 || h < 2 {
			p.rect = Rect{}
			return
		}
		p.chrome.PaintBox(g, r.X, r.Y, r.W, r.H, p.title)
		for row := r.Y + 1; row < r.Y+r.H-1; row++ {
			g.Fill(r.X+1, r.X+r.W-1, row, p.chrome.Box)
		}
		x, y, w, h = r.X+1+space.PadX, r.Y+1, r.W-2-2*space.PadX, r.H-2
	}
	if w <= 0 || h <= 0 {
		return
	}
	if p.page {
		p.drawPage(g, x, y, w, h)
		return
	}
	p.contentRows = h
	pt := &painter{g: g, p: p}
	pt.node(p.spec.Root, x, y, w, h)
	p.paintOverlays(g)
}

// drawPage paints the whole content into a scratch surface and copies the page window
// (pageTop..pageTop+h) into the panel: page mode scrolls the content as one surface, so a
// row is never half painted over the frame.
func (p *Panel) drawPage(g *grid.Grid, x, y, w, h int) {
	contentH := max(measureHeight(p.spec.Root), h)
	scratch := p.scratch
	if scratch == nil || scratch.Width() != w || scratch.Height() != contentH {
		scratch = grid.New(w, contentH)
		p.scratch = scratch
	} else {
		scratch.Reset()
	}
	pt := &painter{g: scratch, p: p}
	pt.node(p.spec.Root, 0, 0, w, contentH)
	p.contentRows = contentH
	p.pageTop = space.Clamp(p.pageTop, 0, max(contentH-h, 0))
	// Blit the visible window: runs of styled cells, wide graphemes kept whole.
	for row := range h {
		src := p.pageTop + row
		if src >= contentH {
			break
		}
		col := 0
		for col < w {
			cell := scratch.At(col, src)
			if cell.Text == "" {
				col++
				continue
			}
			var run strings.Builder
			run.WriteString(cell.Text)
			end := col + 1
			for end < w {
				next := scratch.At(end, src)
				if next.Text == "" || !sameCellStyle(next.Style, cell.Style) {
					break
				}
				run.WriteString(next.Text)
				end++
			}
			g.Put(x+col, y+row, x+w, run.String(), cell.Style)
			col = end
		}
	}
	// Hits and overlays move with the content and drop outside the page window.
	kept := p.hits[:0]
	for _, ht := range p.hits {
		ht.r.Y += y - p.pageTop
		ht.r.X += x
		if ht.r.Y >= y && ht.r.Y < y+h {
			kept = append(kept, ht)
		}
	}
	p.hits = kept
	for i := range p.overlays {
		p.overlays[i].rect.Y += y - p.pageTop
		p.overlays[i].rect.X += x
	}
	p.paintOverlays(g)
}

// sameCellStyle compares two grid styles, colors included.
func sameCellStyle(a, b grid.Style) bool {
	if a.Bold != b.Bold || a.Faint != b.Faint || a.Italic != b.Italic ||
		a.Underline != b.Underline || a.Strike != b.Strike || a.Reverse != b.Reverse {
		return false
	}
	return sameCellColor(a.FG, b.FG) && sameCellColor(a.BG, b.BG)
}

func sameCellColor(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

// painter paints one subtree and numbers the focusable widgets in depth-first order, the
// same order Panel.collect built the focus ring in.
type painter struct {
	g  *grid.Grid
	p  *Panel
	fi int
}

// node paints one widget in the rectangle.
func (pt *painter) node(w pluginapi.Widget, x, y, wd, h int) {
	if wd <= 0 || h <= 0 {
		return
	}
	switch w.Kind {
	case pluginapi.WidgetRow:
		pt.row(w, x, y, wd, h)
	case pluginapi.WidgetCol:
		pt.col(w, x, y, wd, h)
	case pluginapi.WidgetLabel:
		pt.label(w, x, y, wd)
	case pluginapi.WidgetText:
		pt.textField(w, x, y, wd, h)
	case pluginapi.WidgetRaw:
		pt.raw(w, x, y, wd, h)
	case pluginapi.WidgetHintBar:
		pt.hintBar(w, x, y, wd)
	case pluginapi.WidgetSpacer:
		// Blank: the panel fill already shows.
	case pluginapi.WidgetDivider:
		pt.divider(w, x, y, wd)
	case pluginapi.WidgetButton:
		pt.button(w, x, y, wd)
	case pluginapi.WidgetToggle:
		pt.toggle(w, x, y, wd)
	case pluginapi.WidgetList:
		pt.list(w, x, y, wd, h)
	case pluginapi.WidgetTree:
		pt.tree(w, x, y, wd, h)
	case pluginapi.WidgetDropdown:
		pt.dropdown(w, x, y, wd)
	case pluginapi.WidgetNumber:
		pt.numberField(w, x, y, wd)
	case pluginapi.WidgetRadio:
		pt.radio(w, x, y, wd, h)
	case pluginapi.WidgetDualList:
		pt.dualList(w, x, y, wd, h)
	case pluginapi.WidgetLabeledSection:
		pt.labeledSection(w, x, y, wd, h)
	case pluginapi.WidgetComponent, pluginapi.WidgetOverlay:
		if len(w.Children) > 0 {
			pt.node(w.Children[0], x, y, wd, h)
		}
	case pluginapi.WidgetPopup:
		pt.paintPopup(w, x, y, wd, h)
	case pluginapi.WidgetWindowEmbed:
		pt.paintWindowEmbed(w, x, y, wd, h)
	}
}

// ---- containers ----

// isBlock reports whether a widget lays out as a block inside a row (a column, a text
// block, a list or a tree). The other kinds are inline and take their natural width.
func isBlock(k pluginapi.WidgetKind) bool {
	switch k {
	case pluginapi.WidgetCol, pluginapi.WidgetText, pluginapi.WidgetRaw, pluginapi.WidgetList, pluginapi.WidgetTree,
		pluginapi.WidgetLabeledSection, pluginapi.WidgetComponent, pluginapi.WidgetOverlay,
		pluginapi.WidgetPopup, pluginapi.WidgetWindowEmbed, pluginapi.WidgetRadio:
		return true
	}
	return false
}

// isFlex reports whether a widget takes a share of the free width of a row: a block child
// or a flexible spacer.
func isFlex(w pluginapi.Widget) bool {
	return isBlock(w.Kind) || (w.Kind == pluginapi.WidgetSpacer && w.Flex)
}

// rowWidths returns the cell width of every child of a row layout.
func rowWidths(children []pluginapi.Widget, avail int) []int {
	widths := make([]int, len(children))
	fixed, flex := 0, 0
	for i, c := range children {
		if isFlex(c) {
			flex++
			continue
		}
		widths[i] = measureWidth(c)
		fixed += widths[i]
	}
	rest := max(avail-fixed, 0)
	if flex == 0 {
		return widths
	}
	share := rest / flex
	last := -1
	for i, c := range children {
		if !isFlex(c) {
			continue
		}
		widths[i] = share
		last = i
	}
	if last >= 0 {
		widths[last] += rest - share*flex
	}
	return widths
}

func (pt *painter) row(w pluginapi.Widget, x, y, availW, availH int) {
	if len(w.Children) == 0 {
		return
	}
	widths := rowWidths(w.Children, availW)
	cx := x
	for i, c := range w.Children {
		if widths[i] <= 0 {
			continue
		}
		cw := widths[i]
		if left := x + availW - cx; cw > left {
			cw = left
		}
		if cw <= 0 {
			break
		}
		pt.node(c, cx, y, cw, availH)
		cx += cw
	}
}

// colHeights returns the height every child of a column layout gets. Fixed children take
// their natural height; a list/tree with no visible_rows shares what is left.
func colHeights(children []pluginapi.Widget, avail int) []int {
	heights := make([]int, len(children))
	fixed, flex := 0, 0
	for i, c := range children {
		if autoHeight(c) {
			flex++
			continue
		}
		heights[i] = measureHeight(c)
		fixed += heights[i]
	}
	if flex == 0 {
		return heights
	}
	rest := max(avail-fixed, flex)
	share := rest / flex
	last := -1
	for i, c := range children {
		if !autoHeight(c) {
			continue
		}
		heights[i] = share
		last = i
	}
	if last >= 0 {
		heights[last] += rest - share*flex
	}
	return heights
}

func (pt *painter) col(w pluginapi.Widget, x, y, availW, availH int) {
	if len(w.Children) == 0 {
		return
	}
	heights := colHeights(w.Children, availH)
	cy := y
	for i, c := range w.Children {
		ch := heights[i]
		if left := y + availH - cy; ch > left {
			ch = left
		}
		if ch <= 0 {
			break
		}
		pt.node(c, x, cy, availW, ch)
		cy += ch
	}
}

// autoHeight reports whether a widget shares the height left by its siblings.
func autoHeight(w pluginapi.Widget) bool {
	return (w.Kind == pluginapi.WidgetList || w.Kind == pluginapi.WidgetTree) && w.VisibleRows <= 0
}

// ---- measure ----

// measureWidth is the natural cell width of a widget.
func measureWidth(w pluginapi.Widget) int {
	switch w.Kind {
	case pluginapi.WidgetRow:
		n := 0
		for _, c := range w.Children {
			if isFlex(c) {
				n++
				continue
			}
			n += measureWidth(c)
		}
		return n
	case pluginapi.WidgetCol:
		n := 0
		for _, c := range w.Children {
			n = max(n, measureWidth(c))
		}
		return n
	case pluginapi.WidgetLabel:
		if len(w.Runs) > 0 {
			n := 0
			for _, r := range w.Runs {
				n += ansi.StringWidth(Sanitize(r.Text))
			}
			return n
		}
		return ansi.StringWidth(Sanitize(w.Text))
	case pluginapi.WidgetText:
		n := 0
		for line := range strings.SplitSeq(w.Text, "\n") {
			n = max(n, ansi.StringWidth(Sanitize(line)))
		}
		return n
	case pluginapi.WidgetRaw:
		n := 0
		for _, r := range w.Runs {
			n = max(n, ansi.StringWidth(Sanitize(r.Text)))
		}
		return n
	case pluginapi.WidgetHintBar:
		n := 0
		for i, r := range w.Runs {
			if i > 0 {
				n += 3
			}
			n += ansi.StringWidth(Sanitize(r.Text))
		}
		return n
	case pluginapi.WidgetSpacer:
		return max(w.Columns, 1)
	case pluginapi.WidgetDivider:
		return 1
	case pluginapi.WidgetButton:
		return ansi.StringWidth(Sanitize(w.Label)) + 2
	case pluginapi.WidgetToggle:
		return 4 + ansi.StringWidth(Sanitize(w.Label))
	case pluginapi.WidgetList:
		n := 0
		for _, it := range w.Items {
			line := ansi.StringWidth(Sanitize(it.Text))
			if it.Detail != "" {
				line += 2 + ansi.StringWidth(Sanitize(it.Detail))
			}
			n = max(n, line)
		}
		return n
	case pluginapi.WidgetDropdown:
		n := 0
		for _, o := range w.Options {
			n = max(n, ansi.StringWidth(Sanitize(o)))
		}
		return max(n+6, 10)
	case pluginapi.WidgetNumber:
		return ansi.StringWidth(Sanitize(w.Label)) + 8
	case pluginapi.WidgetRadio, pluginapi.WidgetDualList:
		n := 0
		for _, o := range w.Options {
			n = max(n, ansi.StringWidth(Sanitize(o))+5)
		}
		return n
	case pluginapi.WidgetLabeledSection, pluginapi.WidgetComponent, pluginapi.WidgetOverlay,
		pluginapi.WidgetPopup:
		n := 0
		if len(w.Children) > 0 {
			n = measureWidth(w.Children[0])
		}
		switch w.Kind {
		case pluginapi.WidgetLabeledSection, pluginapi.WidgetPopup:
			return n + 2
		}
		return n
	case pluginapi.WidgetWindowEmbed:
		return 20
	case pluginapi.WidgetTree:
		n := 0
		for _, nd := range w.Nodes {
			line := nd.Depth*2 + ansi.StringWidth(Sanitize(nd.Text)) + 2
			if w.Checkable {
				line += 4
			}
			if nd.Detail != "" {
				line += 2 + ansi.StringWidth(Sanitize(nd.Detail))
			}
			n = max(n, line)
		}
		return n
	}
	return 0
}

// measureHeight is the natural row height of a widget.
func measureHeight(w pluginapi.Widget) int {
	switch w.Kind {
	case pluginapi.WidgetRow:
		n := 1
		for _, c := range w.Children {
			n = max(n, measureHeight(c))
		}
		return n
	case pluginapi.WidgetCol:
		n := 0
		for _, c := range w.Children {
			n += measureHeight(c)
		}
		return max(n, 1)
	case pluginapi.WidgetText:
		lines := lineCount(w.Text)
		switch {
		case w.MaxRows > 0:
			return min(max(lines, max(w.MinRows, 1)), max(w.MaxRows, 1))
		case w.Rows > 1:
			return max(w.Rows, 1)
		}
		return max(lines, 1)
	case pluginapi.WidgetRaw:
		return max(len(w.Runs), 1)
	case pluginapi.WidgetList:
		if w.VisibleRows > 0 {
			return min(w.VisibleRows, max(len(w.Items), 1))
		}
		return min(max(len(w.Items), 1), DefaultVisibleRows)
	case pluginapi.WidgetTree:
		if w.VisibleRows > 0 {
			return min(w.VisibleRows, max(len(w.Nodes), 1))
		}
		return min(max(len(w.Nodes), 1), DefaultVisibleRows)
	case pluginapi.WidgetDropdown, pluginapi.WidgetNumber:
		return 1
	case pluginapi.WidgetRadio, pluginapi.WidgetDualList:
		return max(len(w.Options), 1)
	case pluginapi.WidgetLabeledSection, pluginapi.WidgetPopup:
		return measureHeight(wrapperChild(w)) + 2
	case pluginapi.WidgetComponent, pluginapi.WidgetOverlay:
		return measureHeight(wrapperChild(w))
	case pluginapi.WidgetWindowEmbed:
		return max(w.Rows, 3)
	}
	return 1
}

// wrapperChild returns the wrapped widget of a wrapper node (a zero row when empty).
func wrapperChild(w pluginapi.Widget) pluginapi.Widget {
	if len(w.Children) > 0 {
		return w.Children[0]
	}
	return pluginapi.Widget{Kind: pluginapi.WidgetRow}
}

// ---- styles ----

// colorOf resolves a plugin color. A nil resolver, or a color that resolves to nothing,
// keeps def.
func (p *Panel) colorOf(c pluginapi.Color, def color.Color, defKey uint16) (color.Color, uint16) {
	if p.resolve == nil {
		return def, defKey
	}
	if col := p.resolve(c); col != nil {
		return col, style.KeyID(c.Key)
	}
	return def, defKey
}

// styleOf returns the base style of a widget: the box style with the widget's own colors
// and attributes.
func (p *Panel) styleOf(w pluginapi.Widget) grid.Style {
	st := p.chrome.Box
	if w.Style.FG.Key != "" || w.Style.FG.Set {
		st.FG, st.FGKey = p.colorOf(w.Style.FG, st.FG, st.FGKey)
	}
	if w.Style.BG.Key != "" || w.Style.BG.Set {
		st.BG, st.BGKey = p.colorOf(w.Style.BG, st.BG, st.BGKey)
	}
	st.Bold = st.Bold || w.Style.Bold
	st.Italic = st.Italic || w.Style.Italic
	st.Underline = st.Underline || w.Style.Underline
	st.Strike = st.Strike || w.Style.Strike
	st.Reverse = st.Reverse || w.Style.Reverse
	return st
}

// runStyle is the style of one styled run over base.
func (p *Panel) runStyle(base grid.Style, st pluginapi.Style) grid.Style {
	if st.FG.Key != "" || st.FG.Set {
		base.FG, base.FGKey = p.colorOf(st.FG, base.FG, base.FGKey)
	}
	if st.BG.Key != "" || st.BG.Set {
		base.BG, base.BGKey = p.colorOf(st.BG, base.BG, base.BGKey)
	}
	base.Bold = base.Bold || st.Bold
	base.Italic = base.Italic || st.Italic
	base.Underline = base.Underline || st.Underline
	base.Strike = base.Strike || st.Strike
	base.Reverse = base.Reverse || st.Reverse
	return base
}

// focusedStyle is the look of the focused control.
func (p *Panel) focusedStyle(base grid.Style) grid.Style {
	st := p.chrome.Focus
	if base.BG != nil && st.BG == nil {
		st.BG, st.BGKey = base.BG, base.BGKey
	}
	return st
}

// ---- leaves ----

func (pt *painter) label(node pluginapi.Widget, x, y, wd int) {
	base := pt.p.styleOf(node)
	if len(node.Runs) > 0 {
		cx := x
		for _, r := range node.Runs {
			if cx >= x+wd {
				break
			}
			text := space.End(Sanitize(r.Text), x+wd-cx)
			cx += pt.g.Put(cx, y, x+wd, text, pt.p.runStyle(base, r.Style))
		}
		return
	}
	pt.g.Put(x, y, x+wd, space.End(Sanitize(pt.p.value(node)), wd), base)
}

func (pt *painter) raw(node pluginapi.Widget, x, y, wd, h int) {
	for i, r := range pt.p.rawRuns(node) {
		if i >= h {
			break
		}
		base := pt.p.styleOf(node)
		pt.g.Put(x, y+i, x+wd, space.End(Sanitize(r.Text), wd), pt.p.runStyle(base, r.Style))
	}
}

func (pt *painter) hintBar(node pluginapi.Widget, x, y, wd int) {
	base := pt.p.styleOf(node)
	if base.BG == nil {
		base.BG, base.BGKey = pt.p.chrome.Box.BG, pt.p.chrome.Box.BGKey
	}
	cx := x
	for i, r := range node.Runs {
		if cx >= x+wd {
			break
		}
		if i > 0 {
			cx += pt.g.Put(cx, y, x+wd, "  ", base)
		}
		cx += pt.g.Put(cx, y, x+wd, space.End(Sanitize(r.Text), x+wd-cx), pt.p.runStyle(base, r.Style))
	}
}

func (pt *painter) divider(node pluginapi.Widget, x, y, wd int) {
	base := pt.p.chrome.Muted
	if base.BG == nil {
		base.BG, base.BGKey = pt.p.chrome.Box.BG, pt.p.chrome.Box.BGKey
	}
	ch := Sanitize(node.Text)
	if ch == "" || ansi.StringWidth(ch) != 1 {
		ch = "─"
	}
	for cx := x; cx < x+wd; cx++ {
		pt.g.Set(cx, y, ch, base)
	}
}

func (pt *painter) button(node pluginapi.Widget, x, y, wd int) {
	fi := -1
	focused := false
	if pt.p.acceptsFocus(node) {
		fi = pt.fi
		focused = fi == pt.p.focus && pt.p.focused
		pt.fi++
	}
	base := pt.p.styleOf(node)
	if node.Disabled {
		base.Faint = true
	}
	if focused {
		base = pt.p.focusedStyle(base)
	}
	text := "[" + Sanitize(node.Label) + "]"
	pt.g.Put(x, y, x+wd, space.End(text, wd), base)
	if !node.Disabled {
		pt.p.hits = append(pt.p.hits, hit{r: Rect{X: x, Y: y, W: min(measureWidth(node), wd), H: 1}, kind: hitButton, focusIdx: fi})
	}
}

func (pt *painter) toggle(node pluginapi.Widget, x, y, wd int) {
	fi := -1
	focused := false
	if pt.p.acceptsFocus(node) {
		fi = pt.fi
		focused = fi == pt.p.focus && pt.p.focused
		pt.fi++
	}
	chip := "[ ]"
	switch {
	case node.Indeterminate:
		chip = "[-]"
	case pt.p.checked(node):
		chip = "[x]"
	}
	base := pt.p.styleOf(node)
	if focused {
		base = pt.p.focusedStyle(base)
	}
	text := chip
	if node.Label != "" {
		text += " " + Sanitize(node.Label)
	}
	pt.g.Put(x, y, x+wd, space.End(text, wd), base)
	pt.p.hits = append(pt.p.hits, hit{r: Rect{X: x, Y: y, W: min(measureWidth(node), wd), H: 1}, kind: hitToggle, focusIdx: fi})
}

func (pt *painter) list(node pluginapi.Widget, x, y, wd, h int) {
	fi := -1
	focused := false
	if pt.p.acceptsFocus(node) {
		fi = pt.fi
		focused = fi == pt.p.focus && pt.p.focused
		pt.fi++
	}
	base := pt.p.styleOf(node)
	items := pt.p.listItems(node)
	rows := min(len(items), max(h, 0))
	if node.VisibleRows > 0 {
		rows = min(rows, node.VisibleRows)
	}
	sel := pt.p.selected(node)
	if sel < 0 && len(items) > 0 {
		sel = 0
	}
	top := windowTop(sel, rows, len(items))
	pt.p.setWindowRows(fi, rows)
	if len(items) == 0 {
		pt.g.Put(x, y, x+wd, space.End("(empty)", wd), pt.p.chrome.Muted)
		return
	}
	for k := range rows {
		i := top + k
		if i >= len(items) {
			break
		}
		it := items[i]
		st := base
		switch {
		case i == sel && focused:
			st = pt.p.focusedStyle(base)
		case i == sel:
			st = pt.p.chrome.Selected
		case it.Checked:
			st = pt.p.chrome.Selected
			st.Faint = false
		}
		if it.Disabled {
			st.Faint = true
		}
		pt.g.Fill(x, x+wd, y+k, st)
		text := Sanitize(it.Text)
		if it.Checked {
			text = "[x] " + text
		}
		cx := x + pt.g.Put(x, y+k, x+wd, space.End(text, wd), st)
		if it.Detail != "" && cx < x+wd {
			detail := pt.p.chrome.Muted
			if i == sel {
				detail = st
				detail.Faint = true
			}
			pt.g.Put(cx+2, y+k, x+wd, space.End(Sanitize(it.Detail), x+wd-cx-2), detail)
		}
		pt.p.hits = append(pt.p.hits, hit{r: Rect{X: x, Y: y + k, W: wd, H: 1}, kind: hitListRow, focusIdx: fi, index: i, disabled: it.Disabled, path: widgetPath(pt.p, fi)})
	}
}

// setWindowRows records the window height of the list or tree with focus index fi, for
// its page moves.
func (p *Panel) setWindowRows(fi, rows int) {
	if fi >= 0 && fi < len(p.focusables) {
		p.focusables[fi].rows = max(rows, 1)
	}
}

// widgetPath returns the spec path of the focusable with index fi, "" when fi is -1.
func widgetPath(p *Panel, fi int) string {
	if fi < 0 || fi >= len(p.focusables) {
		return ""
	}
	return p.focusables[fi].path
}

// windowTop returns the first visible row of a window of rows items with the selection at
// sel inside it.
func windowTop(sel, rows, n int) int {
	if rows <= 0 || n <= rows {
		return 0
	}
	if sel < 0 {
		return 0
	}
	top := min(max(sel-rows/2, 0), n-rows)
	return top
}

// visNode is one tree node drawn, with its index in the spec's node list.
type visNode struct {
	node     pluginapi.WidgetNode
	index    int
	children bool
	expanded bool
}

func (pt *painter) tree(node pluginapi.Widget, x, y, wd, h int) {
	fi := -1
	focused := false
	if pt.p.acceptsFocus(node) {
		fi = pt.fi
		focused = fi == pt.p.focus && pt.p.focused
		pt.fi++
	}
	base := pt.p.styleOf(node)
	vis := pt.p.visible(node)
	vis, _ = pt.p.previewOrder(node, vis)
	rows := min(len(vis), max(h, 0))
	if node.VisibleRows > 0 {
		rows = min(rows, node.VisibleRows)
	}
	pt.p.setWindowRows(fi, rows)
	if len(vis) == 0 {
		pt.g.Put(x, y, x+wd, space.End("(empty)", wd), pt.p.chrome.Muted)
		return
	}
	sel := pt.p.selected(node)
	selPos := -1
	for i, vn := range vis {
		if vn.index == sel {
			selPos = i
			break
		}
	}
	top := 0
	if selPos >= 0 {
		top = windowTop(selPos, rows, len(vis))
	}
	for k := range rows {
		pos := top + k
		if pos >= len(vis) {
			break
		}
		vn := vis[pos]
		st := base
		switch {
		case vn.index == sel && focused:
			st = pt.p.focusedStyle(base)
		case vn.index == sel:
			st = pt.p.chrome.Selected
		}
		pt.g.Fill(x, x+wd, y+k, st)
		indent := x + vn.node.Depth*2
		if indent >= x+wd {
			indent = x
		}
		disclosure := "  "
		if vn.children {
			switch {
			case vn.expanded:
				disclosure = "▾ "
			default:
				disclosure = "▸ "
			}
		}
		cx := indent
		cx += pt.g.Put(cx, y+k, x+wd, disclosure, pt.p.chrome.Muted)
		if node.Checkable {
			chip := "[ ]"
			if pt.p.treeChecked(node, vn.node) {
				chip = "[x]"
			}
			cx += pt.g.Put(cx, y+k, x+wd, chip+" ", st)
		}
		cx += pt.g.Put(cx, y+k, x+wd, space.End(Sanitize(vn.node.Text), x+wd-cx), st)
		if vn.node.Detail != "" && cx < x+wd {
			detail := pt.p.chrome.Muted
			if vn.index == sel {
				detail = st
				detail.Faint = true
			}
			pt.g.Put(cx+2, y+k, x+wd, space.End(Sanitize(vn.node.Detail), x+wd-cx-2), detail)
		}
		pt.p.hits = append(pt.p.hits, hit{r: Rect{X: x, Y: y + k, W: wd, H: 1}, kind: hitTreeRow, focusIdx: fi, index: vn.index, path: widgetPath(pt.p, fi)})
		if vn.children {
			pt.p.hits = append(pt.p.hits, hit{r: Rect{X: indent, Y: y + k, W: 2, H: 1}, kind: hitTreeDisclosure, focusIdx: fi, index: vn.index, path: widgetPath(pt.p, fi)})
		}
	}
}

// acceptsFocus reports whether a widget joins the focus ring, the same rule collect uses.
func (p *Panel) acceptsFocus(w pluginapi.Widget) bool {
	return isFocusable(w.Kind) && (w.Kind != pluginapi.WidgetButton || !w.Disabled)
}

// visible returns the tree nodes drawn with the current expanded state. A node is a parent
// when the following node is deeper (unless it says Leaf); its children are drawn only
// while it is expanded.
func (p *Panel) visible(w pluginapi.Widget) []visNode {
	nodes := p.treeNodes(w)
	out := make([]visNode, 0, len(nodes))
	var stack []bool
	for i, nd := range nodes {
		for len(stack) > nd.Depth {
			stack = stack[:len(stack)-1]
		}
		hidden := false
		for _, open := range stack {
			if !open {
				hidden = true
				break
			}
		}
		children := !nd.Leaf && i+1 < len(nodes) && nodes[i+1].Depth > nd.Depth
		if !hidden {
			out = append(out, visNode{node: nd, index: i, children: children, expanded: children && p.expanded(w, nd)})
		}
		if children {
			for len(stack) < nd.Depth {
				stack = append(stack, true)
			}
			if len(stack) == nd.Depth {
				stack = append(stack, p.expanded(w, nd))
			} else {
				stack[nd.Depth] = p.expanded(w, nd)
			}
		}
	}
	return out
}
