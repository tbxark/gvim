package highlight

import (
	"github.com/tbxark/gvim/document"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/tbxark/gvim/buffer"
	"github.com/tbxark/gvim/syntax"
)

// stringReach is how many lines above and below a queried position the lexer reads.
// Typing a quote asks for the context on the UI goroutine, so the lexing must not
// grow with the document: a window of this reach costs a few tens of milliseconds
// however large the file is.
const stringReach = 300

// stringMaxBytes bounds the text of a windowed remote large file that a StringContext
// query lexes. The window is read from already-loaded remote windows and typed quotes
// are handled on the UI goroutine, so the window must stay small even though one line
// may be up to maxLexedLineBytes.
const stringMaxBytes = 64 << 10

// stringCache answers the editor's question whether a position lies inside a string
// literal, which decides if a typed quote is paired. It lexes with the lexer that
// colors the document, so a string that spans lines counts. Only a window of lines
// around the position is lexed, and it starts at a blank line when one is near, where
// a string or comment seldom begins. A document of at most 2*stringReach lines is
// lexed whole, so its answer is exact. The last window is kept while the text is
// unchanged, so the carets of one keystroke share one lexing. A position at the end
// of a line, in a window with no lexer, or in a window too large to lex, is not in a
// string. A document in large file mode is read only from the lines that are loaded
// and short enough to lex, within stringMaxBytes (largeStringWindow); any other
// position is not in a string. The editor calls it on the UI goroutine only.
type stringCache struct {
	doc          *document.Document
	version      document.Version
	paint        *Cache
	headDetected bool
	// gen is the remote window-arrival generation the window was lexed at, or zero
	// for a local document. A window arrival changes no text version, so it must be
	// part of the cache key or the spans of unloaded blank lines would be served.
	gen   uint64
	lang  string
	path  string
	hl    *syntax.Highlighter
	plain bool

	valid      bool
	start, end int // the lines [start, end) that spans cover
	lines      []string
	spans      [][]syntax.Span
	lexed      int // how many windows were lexed, for tests
}

// NewContextPair returns paired StringContext and NonCodeContext hooks backed by
// one shared window cache so queries on the same version and window reuse one lex.
func NewContextPair() (document.StringContext, document.NonCodeContext) {
	return (*Cache)(nil).ContextPair()
}

// ContextPair shares the current paint spans with quote pairing and indent
// rules. A query outside a painted region uses a separate bounded window.
func (paint *Cache) ContextPair() (document.StringContext, document.NonCodeContext) {
	c := &stringCache{paint: paint}
	return c.inString, c.nonCode
}

// stringWindow returns the lines [start, end) to lex for a query on line of a document
// of n lines. blank tells whether a line holds only blanks.
func stringWindow(n, line int, blank func(int) bool) (start, end int) {
	end = min(n, line+stringReach+1)
	start = max(0, line-stringReach)
	if start > 0 {
		for i := start; i > start-stringReach && i >= 0; i-- {
			if blank(i) {
				start = i
				break
			}
		}
	}
	return start, end
}

// refresh makes the window cover line of doc, and lexes it again when the text, the
// document, its language or a remote window arrival changed. It reports false when
// the line cannot be read safely (an unloaded remote window, a line too big to lex,
// or a window of a large document that cannot be built, see largeStringWindow).
func (c *stringCache) refresh(doc *document.Document, line int) bool {
	b := doc.Buffer
	gen := b.WindowGeneration()
	if c.doc != doc || c.version.Gen != doc.Gen() || c.lang != doc.Language() || c.path != doc.Path || !c.headDetected && doc.LineLoaded(0) {
		c.doc, c.lang, c.path = doc, doc.Language(), doc.Path
		lexer, head := documentLexer(doc)
		c.headDetected = head
		c.version = doc.Version()
		c.plain = syntax.IsPlain(lexer.Name())
		c.hl = nil
		if !c.plain {
			c.hl = syntax.NewHighlighter(lexer)
		}
		c.valid = false
	}
	if c.plain {
		return false
	}
	if c.valid && c.version == doc.Version() && c.gen == gen && line >= c.start && line < c.end {
		return true
	}
	var (
		start int
		lines []string
		ok    bool
	)
	if doc.Large() {
		start, lines, ok = c.largeStringWindow(doc, b, line)
	} else {
		start, lines, ok = c.localStringWindow(b, line)
	}
	if !ok {
		c.valid = false
		return false
	}
	c.lines = lines
	c.lexed++
	c.spans = c.hl.Lines(c.lexed, c.lines)
	c.start, c.end, c.version, c.gen, c.valid = start, start+len(lines), doc.Version(), gen, true
	return true
}

// localStringWindow returns the bounded, contiguous lines around line of a non-large
// document, using zero-alloc blank detection and enforcing maxLexedLineBytes and
// stringMaxBytes.
func (c *stringCache) localStringWindow(b *buffer.Buffer, line int) (start int, lines []string, ok bool) {
	if line < 0 || line >= b.Lines() || lineSize(b, line) > maxLexedLineBytes {
		return 0, nil, false
	}
	text := b.Line(line)
	if len(text) > maxLexedLineBytes {
		return 0, nil, false
	}
	winStart, winEnd := stringWindow(b.Lines(), line, func(i int) bool {
		_, blank := b.LineIndent(i, 1)
		return blank
	})
	used := len(text)
	back := make([]string, 0, line-winStart)
	start = line
	for i := line - 1; i >= winStart; i-- {
		s := ""
		if lineSize(b, i) <= maxLexedLineBytes {
			s = b.Line(i)
			if len(s) > maxLexedLineBytes {
				s = ""
			}
		}
		if used+len(s) > stringMaxBytes {
			break
		}
		back = append(back, s)
		used += len(s)
		start = i
	}
	forward := make([]string, 0, max(winEnd-line-1, 0))
	for i := line + 1; i < winEnd; i++ {
		s := ""
		if lineSize(b, i) <= maxLexedLineBytes {
			s = b.Line(i)
			if len(s) > maxLexedLineBytes {
				s = ""
			}
		}
		if used+len(s) > stringMaxBytes {
			break
		}
		forward = append(forward, s)
		used += len(s)
	}
	lines = make([]string, 0, len(back)+1+len(forward))
	for _, b := range slices.Backward(back) {
		lines = append(lines, b)
	}
	lines = append(lines, text)
	lines = append(lines, forward...)
	return start, lines, true
}

// largeStringWindow returns the bounded, contiguous lines around line of a large
// document. It never reads a line whose remote window is not loaded (LineLoaded is
// always true for a local large document, whose page cache serves the read): the
// backward walk stops at the first unloaded or too-large line, the forward walk does
// the same, and a line too big for the lexer bounds the window. The query line must be
// readable and lexable. The budget is stringMaxBytes, so a burst of long lines cannot
// make typing a quote lex megabytes on the UI goroutine.
func (c *stringCache) largeStringWindow(doc *document.Document, b *buffer.Buffer, line int) (start int, lines []string, ok bool) {
	if line < 0 || line >= b.Lines() || !doc.LineLoaded(line) || lineTooBig(b, line) {
		return 0, nil, false
	}
	text := b.Line(line)
	if !doc.LineLoaded(line) {
		return 0, nil, false
	}
	used := len(text)
	back := make([]string, 0, stringReach)
	start = line
	for i := line - 1; i >= 0 && line-i <= stringReach; i-- {
		if !doc.LineLoaded(i) || lineTooBig(b, i) {
			break
		}
		s := b.Line(i)
		if !doc.LineLoaded(i) {
			return 0, nil, false
		}
		if used+len(s) > stringMaxBytes {
			break
		}
		back = append(back, s)
		used += len(s)
		start = i
		if strings.TrimSpace(s) == "" {
			break
		}
	}
	forward := make([]string, 0, stringReach)
	for i := line + 1; i < b.Lines() && i-line <= stringReach; i++ {
		if !doc.LineLoaded(i) || lineTooBig(b, i) {
			break
		}
		s := b.Line(i)
		if !doc.LineLoaded(i) {
			return 0, nil, false
		}
		if used+len(s) > stringMaxBytes {
			break
		}
		forward = append(forward, s)
		used += len(s)
	}
	lines = make([]string, 0, len(back)+1+len(forward))
	for _, b := range slices.Backward(back) {
		lines = append(lines, b)
	}
	lines = append(lines, text)
	lines = append(lines, forward...)
	return start, lines, true
}

// lineTooBig reports whether line is longer than the largest line the syntax lexer
// handles (see maxLexedLineBytes). The length comes from the index; the line must
// already be loaded.
func lineTooBig(b *buffer.Buffer, line int) bool {
	return b.LineBytes(line) > maxLexedLineBytes
}

// contextLine checks the source before reading even one line. A cache
// miss must never schedule a remote window load or evict another pane.
func (c *stringCache) contextLine(doc *document.Document, line int) (string, []syntax.Span) {
	b := doc.Buffer
	if line < 0 || line >= b.Lines() || !doc.LineLoaded(line) || lineSize(b, line) > maxLexedLineBytes {
		return "", nil
	}
	if spans := c.paint.paintedLine(doc, line); len(spans) > 0 {
		text := b.Line(line)
		if len(text) > maxLexedLineBytes {
			return "", nil
		}
		return text, spans
	}
	if !c.refresh(doc, line) {
		return "", nil
	}
	i := line - c.start
	return c.lines[i], c.spans[i]
}

func (c *Cache) paintedLine(doc *document.Document, line int) []syntax.Span {
	if c == nil || c.doc != doc || c.docGen != doc.Gen() || c.lang != doc.Language() || c.path != doc.Path || c.plain || !c.headDetected && doc.LineLoaded(0) {
		return nil
	}
	if c.valid && c.lexedV == doc.Version() && line < len(c.spans) {
		return c.spans[line]
	}
	b := doc.Buffer
	if c.large.buf == b && c.large.version == b.Version() && c.large.gen == b.WindowGeneration() {
		for _, w := range c.large.wins {
			// A window cut close to the query might miss an earlier string opener.
			if !w.gap && line >= w.served && line <= w.last && (w.first == 0 || line-w.first >= stringReach) {
				return w.spans[line-w.first]
			}
		}
	}
	return nil
}

// inString is the editor.StringContext: whether the rune at p is inside a string literal.
func (c *stringCache) inString(doc *document.Document, p buffer.Pos) bool {
	text, spans := c.contextLine(doc, p.Line)
	// Spans hold byte offsets, and p holds a rune column.
	offset, ok := runeByteOffset(text, p.Col)
	if !ok {
		return false
	}
	for _, s := range spans {
		if s.Start <= offset && offset < s.End {
			return s.Kind == syntax.KindString
		}
	}
	return false
}

// runeByteOffset returns the UTF-8 byte offset of rune column col within s, or false
// when col is negative or past the end of s.
func runeByteOffset(s string, col int) (int, bool) {
	if col < 0 {
		return 0, false
	}
	n := 0
	for off := range s {
		if n == col {
			return off, true
		}
		n++
	}
	return 0, false
}

// nonCode is the editor.NonCodeContext: for each rune column of the line, whether the
// character is in a comment or a string. It is nil when the line has none.
func (c *stringCache) nonCode(doc *document.Document, line int) []bool {
	lineText, spans := c.contextLine(doc, line)
	if len(spans) == 0 {
		return nil
	}
	var mask []bool
	k := 0 // the first span that may cover offset
	col := 0
	for offset := range lineText {
		for k < len(spans) && spans[k].End <= offset {
			k++
		}
		if k < len(spans) && spans[k].Start <= offset {
			if kind := spans[k].Kind; kind == syntax.KindString || kind == syntax.KindComment {
				if mask == nil {
					mask = make([]bool, utf8.RuneCountInString(lineText))
				}
				mask[col] = true
			}
		}
		col++
	}
	return mask
}
