// Package outline scans Markdown text for its headings: the data behind the
// Contents section of the sidebar. It is a TUI-free engine package: it does no
// IO and holds no display state, so it can be tested directly and read from a
// Bubble Tea update without importing the UI tree.
//
// The text is parsed as CommonMark by goldmark, so the outline lists the ATX
// ("# Title") and setext (a paragraph underlined with "===" or "---") headings
// a Markdown renderer shows, including those inside block quotes and list
// items, and none of the "#" lines in fenced or indented code, HTML blocks or
// comments. YAML front matter at the top of the document is skipped first.
package outline

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/parser"
)

// MaxScanBytes is the most Markdown one scan reads. A larger document is not
// scanned: the caller keeps the outline it last showed and says the file is too
// large for one. It is the same order as the editor's large-file threshold, so
// a document the editor treats as large does not cost the outline a full walk.
const MaxScanBytes = 1 << 20

// MaxTitleBytes is the most of a heading's own text a Heading keeps. A heading
// line can be arbitrarily long; the outline draws a few dozen cells of it at
// most, so the rest is cut at a rune boundary.
const MaxTitleBytes = 1024

// Lines is the view of a document a bounded scan reads: its line count and one
// line of text at a time. It is a port, so the scan stays TUI-free; the root
// model satisfies it with the active document.
type Lines interface {
	LineCount() int
	Line(i int) string
}

// Heading is one heading of a Markdown document.
type Heading struct {
	// Byte is the offset of the first byte of the heading's line. Two headings
	// never share it, so it identifies a heading across a rescan, and it keys
	// the tree's fold state.
	Byte int
	// Line is the zero-based line of the heading.
	Line int
	// Level is 1 for "#" or for a "===" setext line, 2 for "##" or a "---"
	// setext line, and up to 6 for the others.
	Level int
	// Title is the heading text without its markers, trimmed.
	Title string
	// HasChildren reports that the next heading is deeper than this one.
	HasChildren bool
	// EndLine is the last line of the heading's section: the line before the
	// next heading of the same or a higher level, or the document's last line.
	// A section is empty when EndLine equals Line.
	EndLine int
	// BodyStart is the offset of the first byte after the heading's own line,
	// and EndByte the offset just past the last byte of the section's last line.
	// Together they are the range a fold over the section hides.
	BodyStart int
	EndByte   int
}

// frontMatterLines bounds the search for the line that closes YAML front matter, as
// the syntax package's Markdown lexer does.
const frontMatterLines = 200

// frontMatterEnd returns the index of the line that closes the YAML front matter that
// opens lines ("---" ... "---" or "..."), or -1 when there is none.
func frontMatterEnd(lines []string) int {
	if len(lines) < 2 || strings.TrimRight(lines[0], " \t\r") != "---" {
		return -1
	}
	for i := 1; i < len(lines) && i <= frontMatterLines; i++ {
		if s := strings.TrimRight(lines[i], " \t\r"); s == "---" || s == "..." {
			return i
		}
	}
	return -1
}

// Scan returns the headings of lines, in line order, with their section extents
// and HasChildren from the same walk.
func Scan(lines []string) []Heading {
	heads := make([]Heading, 0, 8)
	starts, ends := make([]int, len(lines)), make([]int, len(lines))
	offset := 0
	for i, line := range lines {
		starts[i] = offset
		ends[i] = offset + len(line)
		offset = ends[i] + 1 // the newline a split consumed
	}

	if body := frontMatterEnd(lines) + 1; body < len(lines) {
		heads = parseHeadings(lines[body:], starts, body, heads)
	}

	for i := range heads {
		h := &heads[i]
		h.EndLine = len(lines) - 1
		for j := i + 1; j < len(heads); j++ {
			if heads[j].Level <= h.Level {
				h.EndLine = heads[j].Line - 1
				break
			}
		}
		h.EndByte = ends[h.EndLine]
		h.BodyStart = min(ends[h.Line]+1, h.EndByte)
		h.HasChildren = i+1 < len(heads) && heads[i+1].Level > h.Level
	}
	return heads
}

// ScanDoc scans doc, bounded to maxBytes of text (MaxScanBytes when maxBytes is
// zero or negative). complete is false when the document is larger than the
// bound; headings is nil then, and the caller keeps the outline it has.
func ScanDoc(doc Lines, maxBytes int) (headings []Heading, complete bool) {
	if maxBytes <= 0 {
		maxBytes = MaxScanBytes
	}
	n := max(doc.LineCount(), 0)
	if n > maxBytes {
		return nil, false
	}
	lines := make([]string, 0, min(n, 256))
	total := 0
	for i := range n {
		line := doc.Line(i)
		total += len(line) + 1
		if total > maxBytes {
			return nil, false
		}
		lines = append(lines, line)
	}
	return Scan(lines), true
}

// parseHeadings appends the headings goldmark finds in body, the lines from
// line first on, to heads. starts holds the byte offset of every line of the
// whole document. A heading without text is left out: it has nothing to list.
func parseHeadings(body []string, starts []int, first int, heads []Heading) []Heading {
	src := []byte(strings.Join(body, "\n"))
	base := starts[first]
	_ = ast.Walk(parser.New().Parse(src), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		h, ok := n.(*ast.Heading)
		if !ok || !entering {
			return ast.WalkContinue, nil
		}
		var parts []string
		for _, seg := range h.Source() {
			if s := strings.TrimSpace(string(src[seg.Start:seg.Stop])); s != "" {
				parts = append(parts, s)
			}
		}
		if len(parts) == 0 || h.Pos() < 0 {
			return ast.WalkSkipChildren, nil
		}
		// The line holding the heading's first byte: a setext heading starts at
		// the first line of its paragraph.
		line := sort.Search(len(starts), func(i int) bool { return starts[i] > base+h.Pos() }) - 1
		heads = append(heads, Heading{Byte: starts[line], Line: line, Level: h.Level, Title: clipTitle(strings.Join(parts, " "))})
		return ast.WalkSkipChildren, nil
	})
	return heads
}

// clipTitle cuts title to MaxTitleBytes at a rune boundary.
func clipTitle(title string) string {
	if len(title) <= MaxTitleBytes {
		return title
	}
	cut := MaxTitleBytes
	for cut > 0 && !utf8.RuneStart(title[cut]) {
		cut--
	}
	return title[:cut]
}
