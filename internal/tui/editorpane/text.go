package editorpane

import (
	"fmt"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/tbxark/gvim/buffer"
	"github.com/tbxark/gvim/internal/tui/grid"
	"github.com/tbxark/gvim/syntax"
)

// defaultTabSize is the tab width in cells when Pane.TabSize is zero.
const defaultTabSize = 4

// cell is one painted rune of an expanded line, with the attributes it takes.
// A tab becomes one cell per blank it covers, and a control character becomes
// the four cells of its <XX> escape.
type cell struct {
	r     rune
	kind  syntax.Kind
	sel   bool      // inside the selection
	match matchKind // inside a search match or an occurrence
	ws    bool      // a visible whitespace mark or a line-end mark: whitespace color
	diag  int       // the severity of the most severe diagnostic here, or 0
	blank blankKind // what blank of the text the cell is, for the whitespace marks and guides
	mark  markKind  // an indent guide or a bracket color
	lvl   uint8     // the rainbow level of the mark
	pair  bool      // a bracket of the pair at the caret
	glue  bool      // joined to the next cell: a cell of a control escape but the last
	dec   uint16    // the look an overlay gives the cell: an index into overlayFX.looks plus one, or 0
	rep   uint16    // the text an overlay draws instead of the rune: repHidden, an index into overlayFX.reps plus two, or 0
}

// blankKind says whether a cell is a blank of the text: a space, the first cell of a
// tab, or a later cell of a tab.
type blankKind uint8

const (
	blankNone blankKind = iota
	blankSpace
	blankTab
	blankTabPad
)

// markKind is the decoration that sets the foreground of a cell.
type markKind uint8

const (
	markNone    markKind = iota
	markGuide            // an indent guide
	markBracket          // a bracket colored by its depth
)

// sameAttr reports whether two cells paint with the same attributes.
func (c cell) sameAttr(o cell) bool {
	return c.kind == o.kind && c.sel == o.sel && c.match == o.match && c.ws == o.ws && c.diag == o.diag &&
		c.mark == o.mark && c.lvl == o.lvl && c.pair == o.pair && c.dec == o.dec && c.rep == o.rep && c.rep < 2
}

// line is one buffer line laid out for painting. geom holds the expanded runes
// (tabs as blanks, control characters as escapes) that wrap and caret positions
// index. cells is the same sequence with paint attributes, followed by the cells
// that sit past the text (line-end marks, guides through a blank line), and it is
// set only when the line is laid out for painting. spans are the display rows of the
// line. indent is the width of the hanging indent of the rows after the first, and
// pad the cells that fill it.
//
// A long line of a large document is laid out as a window of its runes, from column
// off on (see window in large.go). Everything the line holds is then relative to the
// window, and long is set.
type line struct {
	geom   []rune
	cells  []cell
	spans  []span
	indent int
	pad    []cell
	off    int
	long   bool
	// raw is the runes of the line, or of its window.
	raw []rune
	// cont is set for a segment of a tall line that continues it, whose first row has the
	// hanging indent. cutEnd says that the window ends before its line does.
	cont, cutEnd bool
	// tail is the look of the row past the end of the text, when an overlay gives it one.
	tail    grid.Style
	hasTail bool
	// Page view mapping: srcToDisp maps a source rune column to the composed rune
	// column, and dispToSrc the reverse. They are nil outside the composed page view.
	srcToDisp []int
	dispToSrc []int
	// diffAdd and diffRemove say that the line is an added or removed line of a
	// unified diff. The whole row takes the matching theme background.
	diffAdd, diffRemove bool
	// Soft breaks (rows_extra.go): lead[k] is the added cells at the start of row k, and
	// prefix[k]/prefixStyle[k] are its prefix text and style.
	lead        []int
	prefix      []string
	prefixStyle []grid.Style
}

// layoutKey is what the layout of a line without paint attributes depends on besides
// the text of the line: the wrap geometry, tab stops, and active page compose/reveal state.
type layoutKey struct {
	line, wrapW, tab int
	wrap, hang       bool
	pageCompose      bool
	pageMeasure      int
	revealed         bool
	caretOnLine      bool
}

// LayoutMemo is implemented by a Document that keeps values until its text changes, as
// *editor.Document does. The pane keeps the layout of a line there, so a key press that
// asks about the caret, the rows and the hit map in several frames lays out a long
// line once. MemoValue returns the value kept for key, or stores and returns what
// compute makes.
type LayoutMemo interface {
	MemoValue(key any, compute func() any) any
}

// layoutLine lays out buffer line i. styled also resolves the syntax kinds and
// the selection per cell, which needs the line's spans, so the hit and caret
// paths pass false and skip the lexer. Ordinary lines can reuse immutable
// geometry across frames and edits. A composed page uses its document memo.
func (f frame) layoutLine(i int, styled bool) line {
	if f.isLong(i) {
		return f.withSoftBreaks(i, f.layout(i, styled))
	}
	if cache := f.lineLayouts(); cache != nil {
		return f.withSoftBreaks(i, f.cachedLayout(cache, i, styled))
	}
	if styled {
		return f.withSoftBreaks(i, f.layout(i, true))
	}
	if ln, ok := f.fx.plain[i]; ok {
		return ln
	}
	var ln line
	if lm, ok := f.doc.(LayoutMemo); ok && !isLarge(f.doc) {
		ln = f.memoLayout(lm, i)
	} else {
		ln = f.layout(i, false)
	}
	ln = f.withSoftBreaks(i, ln)
	if f.fx.plain == nil {
		f.fx.plain = make(map[int]line)
	}
	f.fx.plain[i] = ln
	return ln
}

// memoLayout is the layout of line i without paint attributes, kept in the document's
// memo. It is apart from layoutLine because the compute closure takes the frame to the
// heap: only a line the frame has not laid out yet pays for that copy.
func (f frame) memoLayout(lm LayoutMemo, i int) line {
	pageCompose := f.pageOn && f.pageMarkdown
	pageMeasure := 0
	revealed, caretOnLine := false, false
	if pageCompose {
		pageMeasure = f.pageMeasure
		if !f.noPageReveal {
			revealed = f.revealed(i)
			caretOnLine = f.caret.Line == i
		}
	}
	key := layoutKey{
		line: i, wrapW: f.wrapW, tab: f.tab, wrap: f.wrap, hang: f.fx.hang,
		pageCompose: pageCompose, pageMeasure: pageMeasure, revealed: revealed, caretOnLine: caretOnLine,
	}
	return lm.MemoValue(key, func() any { return f.layout(i, false) }).(line)
}

// layout is layoutLine without the memo.
func (f frame) layout(i int, styled bool) line {
	if f.pageOn && f.pageMarkdown {
		return f.layoutCompose(i, styled)
	}
	var text string
	var off int
	long := f.isLong(i)
	if long {
		w := f.window(i)
		text, off = w.text, w.off
	} else {
		text = f.doc.Line(i)
	}
	return f.layoutText(i, text, off, long, nil, styled)
}

// layoutText lays out text, the runes of line i from column off on. A window of a long line
// is long. A segment of a tall line, which has its own rows, is described by seg.
func (f frame) layoutText(i int, text string, off int, long bool, seg *segInfo, styled bool) line {
	raw := []rune(text)
	geom, glue := expandedGeom(raw, f.tab)
	ln := line{geom: geom, raw: raw, spans: []span{{0, len(geom)}}, off: off, long: long}
	switch {
	case seg != nil:
		ln.spans = wrapRowsFrom(geom, f.wrapW, seg.indent, glue, seg.cont)
		ln.indent, ln.cont = seg.indent, seg.cont
	case f.wrap:
		ln.spans, ln.indent = wrapHanging(geom, f.wrapW, f.fx.hang, glue)
	}
	cut := long && len(raw) >= longWindow
	if seg != nil {
		cut = seg.cut
	}
	ln.cutEnd = cut
	if styled {
		return f.styleLine(i, text, ln)
	}
	return ln
}

// styleLine adds frame-local cells without modifying the shared geometry.
func (f frame) styleLine(i int, text string, ln line) line {
	raw, off, cut, long := ln.raw, ln.off, ln.cutEnd, ln.long
	// The spans of the syntax are byte offsets into the whole line, so a window or a
	// segment of it has none of those. The document may lex its text from the text around it.
	var spans []syntax.Span
	if !f.opts.HideSyntax {
		if long {
			spans = f.segmentSpans(i, off, text)
		} else {
			spans = f.doc.LineSpans(i)
		}
	}
	kinds := kindsPerRune(text, spans)
	ln.diffAdd, ln.diffRemove = diffLineKind(kinds)
	// The helpers below read the window's offset from the frame.
	f.off, f.cut = off, cut
	var cells []cell
	if !long {
		cells = f.cellBuf
	}
	ln.cells = expandCellsInto(cells, raw, kinds, f.selectedIn(i), f.tab)
	if ln.diffAdd || ln.diffRemove {
		// The whole diff line is one run, so a long line does not need one
		// spanless cell per blank to paint its background.
		ln.tail = f.diffStyle(ln)
		ln.hasTail = true
	}
	f.markOccurrences(i, raw, ln.cells)
	f.markMatches(i, raw, ln.cells)
	f.markDiagnostics(i, raw, ln.cells)
	f.markOverlays(i, raw, &ln)
	f.decorate(i, raw, kinds, &ln)
	f.markConceals(i, raw, &ln)
	return ln
}

const hexDigits = "0123456789ABCDEF"

// expandedGeom is the runes of raw as they are laid out, tabs as blanks and control
// characters as escapes, and glue[i], which joins rune i to the next one.
func expandedGeom(raw []rune, tab int) (geom []rune, glue []bool) {
	hasSpecial := false
	for _, r := range raw {
		if r == '\t' || controlRune(r) {
			hasSpecial = true
			break
		}
	}
	if !hasSpecial {
		return raw, nil
	}
	geom = make([]rune, 0, len(raw))
	col := 0
	for _, r := range raw {
		switch {
		case r == '\t':
			n := tab - col%tab
			for range n {
				geom = append(geom, ' ')
			}
			if glue != nil {
				for range n {
					glue = append(glue, false)
				}
			}
			col += n
		case controlRune(r):
			if glue == nil {
				glue = make([]bool, len(geom), max(len(geom), len(raw))+controlWidth)
			}
			geom = append(geom, '<', rune(hexDigits[r>>4]), rune(hexDigits[r&0xF]), '>')
			glue = append(glue, true, true, true, false)
			col += controlWidth
		default:
			geom = append(geom, r)
			if glue != nil {
				glue = append(glue, false)
			}
			col += cellAdvance(col, r, tab)
		}
	}
	return geom, glue
}

// diffLineKind reports whether the kinds of a line mark it as an added or a
// removed line of a unified diff. A line has one role; the first non-plain kind
// decides it.
func diffLineKind(kinds []syntax.Kind) (add, remove bool) {
	for _, k := range kinds {
		switch k {
		case syntax.KindDiffAdd:
			return true, false
		case syntax.KindDiffRemove:
			return false, true
		case syntax.KindPlain:
		default:
			return false, false
		}
	}
	return false, false
}

// diffStyle is the background of a diff row. A theme without the key has none,
// and keeps the editor background.
func (f frame) diffStyle(ln line) grid.Style {
	if ln.diffAdd {
		return f.styles.DiffAdd
	}
	return f.styles.DiffRemove
}

// SpanWindower is implemented by a Document that lexes a piece of a very long line. The pane
// asks for the syntax spans of the text of a segment of a tall line, which is runes [col, ...)
// of line i. The spans are byte offsets into text. A document without it paints such a line
// without syntax colors.
type SpanWindower interface {
	LineSpansIn(i, col int, text string) []syntax.Span
}

// segmentSpans returns the syntax spans of the text of a segment of line i, which starts at
// rune column col.
func (f frame) segmentSpans(i, col int, text string) []syntax.Span {
	if sw, ok := f.doc.(SpanWindower); ok {
		return sw.LineSpansIn(i, col, text)
	}
	return nil
}

// selectedIn returns the test for a rune of line i being in the selection, or
// nil when there is no selection.
func (f frame) selectedIn(i int) func(col int) bool {
	if len(f.sels) == 0 {
		return nil
	}
	// Only the selections that reach line i can hold a rune of it. With thousands of
	// carets that is a few, and each rune is tested against those only.
	var here []buffer.Selection
	for _, s := range f.sels {
		if from, to := s.Ordered(); from.Line <= i && i <= to.Line {
			here = append(here, s)
		}
	}
	if len(here) == 0 {
		return nil
	}
	off := f.off // the closure keeps the column, not the frame
	return func(col int) bool {
		p := buffer.Pos{Line: i, Col: col + off}
		for _, s := range here {
			from, to := s.Ordered()
			if !p.Less(from) && p.Less(to) {
				return true
			}
		}
		return false
	}
}

// expandCells expands raw runes into cells. A tab becomes
// the blanks up to the next tab stop of tab cells, and a control character
// becomes its <XX> escape. kinds and sel may be nil.
func expandCells(raw []rune, kinds []syntax.Kind, sel func(col int) bool, tab int) []cell {
	return expandCellsInto(nil, raw, kinds, sel, tab)
}

func expandCellsInto(scratch []cell, raw []rune, kinds []syntax.Kind, sel func(col int) bool, tab int) []cell {
	out := scratch[:0]
	if cap(out) < len(raw) {
		out = make([]cell, 0, len(raw)+1) // leave room for a line-end mark
	}
	col := 0
	for j, r := range raw {
		k := syntax.KindPlain
		if j < len(kinds) {
			k = kinds[j]
		}
		selected := sel != nil && sel(j)
		switch {
		case r == '\t':
			n := cellAdvance(col, r, tab)
			for q := range n {
				b := blankTabPad
				if q == 0 {
					b = blankTab
				}
				out = append(out, cell{r: ' ', kind: k, sel: selected, blank: b})
			}
			col += n
		case controlRune(r):
			esc := controlEscape(r)
			for q, e := range esc {
				out = append(out, cell{r: e, kind: k, sel: selected, glue: q < len(esc)-1})
			}
			col += controlWidth
		default:
			c := cell{r: r, kind: k, sel: selected}
			if r == ' ' {
				c.blank = blankSpace
			}
			out = append(out, c)
			col += cellAdvance(col, r, tab)
		}
	}
	return out
}

// cellAdvance is how many cells rune r takes when it starts at display column
// col. A tab runs to the next stop of tab cells, a control character takes the
// width of its <XX> escape, and any other rune takes its display width.
func cellAdvance(col int, r rune, tab int) int {
	switch {
	case r == '\t':
		return tab - col%tab
	case controlRune(r):
		return controlWidth
	}
	return runeWidth(r)
}

func runeWidth(r rune) int {
	if r >= ' ' && r < 0x7f {
		return 1
	}
	return ansi.StringWidth(string(r))
}

// controlWidth is the width of the <XX> escape of a control character.
const controlWidth = 4

// controlRune reports whether r is drawn as an <XX> escape: the C0 controls except
// the tab and the line feed, and DEL. Fresh lets ESC through for ANSI text, but gvim
// has no interpreter for escapes in the document, so ESC is escaped as well.
func controlRune(r rune) bool {
	return (r < 0x20 && r != '\t' && r != '\n') || r == 0x7f
}

// controlEscape is the text a control character is drawn as, such as "<00>".
func controlEscape(r rune) string {
	return fmt.Sprintf("<%02X>", r)
}

// isZeroWidth reports whether r takes no cell of its own, such as a combining
// mark. It attaches to the cell before it.
func isZeroWidth(r rune) bool {
	return runeWidth(r) == 0
}

// expandedIndex maps rune index col of raw to its index in the expanded runes.
// A tab is one index per blank it covers, and a control character four.
func expandedIndex(raw []rune, col, tab int) int {
	out, cells := 0, 0
	for i, r := range raw {
		if i >= col {
			break
		}
		n := cellAdvance(cells, r, tab)
		cells += n
		switch {
		case r == '\t' || controlRune(r):
			out += n
		default:
			out++
		}
	}
	return out
}

// expandedTable returns expandedIndex(raw, col, tab) for every col of 0..len(raw), in one
// pass over raw, for a caller that asks about many columns of one line.
func expandedTable(raw []rune, tab int) []int {
	out := make([]int, len(raw)+1)
	n, cells := 0, 0
	for i, r := range raw {
		out[i] = n
		adv := cellAdvance(cells, r, tab)
		cells += adv
		if r == '\t' || controlRune(r) {
			n += adv
		} else {
			n++
		}
	}
	out[len(raw)] = n
	return out
}

// lookup is expandedIndex(raw, col, tab) read from a table made by expandedTable.
func lookup(table []int, col int) int {
	return table[min(max(col, 0), len(table)-1)]
}

// runeIndexAt returns the rune index of the character that covers display
// column col of raw. A column past the end gives the rune count.
func runeIndexAt(raw []rune, col, tab int) int {
	width := 0
	for i, r := range raw {
		w := cellAdvance(width, r, tab)
		if width+w > col {
			return i
		}
		width += w
	}
	return len(raw)
}

// kindsPerRune gives the syntax kind of each rune of text, from its spans. Spans
// use byte offsets, so each rune is matched by its starting byte. A rune no span
// covers is plain.
func kindsPerRune(text string, spans []syntax.Span) []syntax.Kind {
	kinds := make([]syntax.Kind, 0, utf8.RuneCountInString(text))
	si := 0
	for off := range text {
		for si < len(spans) && spans[si].End <= off {
			si++
		}
		k := syntax.KindPlain
		if si < len(spans) && spans[si].Start <= off {
			k = spans[si].Kind
		}
		kinds = append(kinds, k)
	}
	return kinds
}

// displayRow is the display row a body row maps to: its buffer line, the line's
// geometry, and the span of the row within it.
type displayRow struct {
	line  int
	ln    line
	span  span
	k     int  // the row's index among its line's layout rows
	extra int  // +1 above the line, -1 below, 0 a text row
	first bool // the row is the first row of its line
	last  bool // the row is the last row of its line
	valid bool // the row is inside the document
	// filler says the row is a filler row of the line, and not one of its text rows.
	// span is then the line's first span, and last is true.
	filler filler
}

// startCells is the display column of the row's first cell, measured from the
// start of the line, or of its segment when the line is tall.
func (r displayRow) startCells() int {
	return ansi.StringWidth(string(r.ln.geom[:r.span.from]))
}

// endCells is the display column just past the row's last cell.
func (r displayRow) endCells() int {
	return ansi.StringWidth(string(r.ln.geom[:r.span.to]))
}

// displayOf is the display row of rd, a row of line i.
func displayOf(i int, rd rowDesc, valid bool) displayRow {
	return displayRow{line: i, ln: rd.ln, span: rd.sp, k: rd.k, first: rd.first, last: rd.last, valid: valid}
}

// lastRowOf is the last display row of line i.
func (f frame) lastRowOf(i int) rowDesc {
	if f.isTall(i) {
		rows := f.tallRows(i, false, f.runeLen(i), 1)
		return rows[0]
	}
	ln := f.layoutLine(i, false)
	k := len(ln.spans) - 1
	return rowDesc{ln: ln, k: k, sp: ln.spans[k], first: k == 0, last: true}
}

// rowAt maps the given body row (0 is the top body row) to the display row shown there.
// Rows count from the top line through the wrapped lines. A row above the body
// maps to a line above the window, and a row past the document maps to the last
// row of the last line with valid false.
func (f frame) rowAt(row int) displayRow {
	if f.fill != nil {
		return f.rowAtFilled(row)
	}
	last := f.lines - 1
	if row < 0 && (f.isTall(f.top) || f.topRow+row < 0) {
		i := min(max(f.top+row, 0), last)
		return displayOf(i, f.lastRowOf(i), true)
	}
	k := row
	if !f.isTall(f.top) {
		k += f.topRow
	}
	for i := f.top; i < f.lines; i = f.next(i) {
		if f.isTall(i) {
			anchor := 0
			if i == f.top {
				anchor = f.topRow
			}
			rows := f.lineRows(nil, i, false, anchor, k+1)
			if k < len(rows) {
				return displayOf(i, rows[k], true)
			}
			k -= len(rows)
			continue
		}
		ln := f.layoutLine(i, false)
		n := f.rowsIn(i, ln)
		above := f.aboveCount(i)
		if k < above {
			return displayRow{line: i, ln: ln, span: ln.spans[0], extra: 1, first: true, valid: true}
		}
		if r := k - above; r < len(ln.spans) {
			return displayRow{line: i, ln: ln, span: ln.spans[r], k: r, first: r == 0, last: r == len(ln.spans)-1, valid: true}
		}
		if k < n {
			// One of the rows below the line.
			return displayRow{line: i, ln: ln, span: ln.spans[len(ln.spans)-1], k: len(ln.spans) - 1, extra: -1, last: true, valid: true}
		}
		k -= n
	}
	return displayOf(last, f.lastRowOf(last), false)
}
