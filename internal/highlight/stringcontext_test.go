package highlight

import (
	"github.com/tbxark/gvim/document"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tbxark/gvim/buffer"
	"github.com/tbxark/gvim/editor"
	"github.com/tbxark/gvim/internal/apptest"
)

// openText writes text to name in a temporary folder and opens it in a new editor.
func openText(t *testing.T, name, text string) *editor.Editor {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	apptest.Must(t, os.WriteFile(path, []byte(text), 0o644))
	ed := editor.New(editor.Options{})
	apptest.Must(t, ed.OpenFile(path))
	t.Cleanup(ed.Close)
	return ed
}

func TestStringContext(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		file string
		text string
		at   buffer.Pos
		want bool
	}{
		{"inside a string", "a.go", "x := \"hello\"\n", buffer.Pos{Col: 7}, true},
		{"on the opening quote", "a.go", "x := \"hello\"\n", buffer.Pos{Col: 5}, true},
		{"on the closing quote", "a.go", "x := \"hello\"\n", buffer.Pos{Col: 11}, true},
		{"outside the string", "a.go", "x := \"hello\"\n", buffer.Pos{Col: 1}, false},
		{"after the string", "a.go", "x := \"hello\" + y\n", buffer.Pos{Col: 14}, false},
		{"at the end of the line", "a.go", "x := \"hello\"\n", buffer.Pos{Col: 12}, false},
		{"a comment is not a string", "a.go", "// \"hello\"\n", buffer.Pos{Col: 4}, false},
		{"a raw string spans lines", "a.go", "x := `a\nb\nc`\n", buffer.Pos{Line: 1, Col: 0}, true},
		{"after wide runes", "a.go", "x := \"héllo\" + y\n", buffer.Pos{Col: 14}, false},
		{"wide runes inside the string", "a.go", "x := \"héllo\"\n", buffer.Pos{Col: 9}, true},
		{"a document with no lexer", "a.zzz", "\"hello\"\n", buffer.Pos{Col: 2}, false},
		{"a python docstring spans lines", "a.py", "\"\"\"doc\nmore\"\"\"\n", buffer.Pos{Line: 1, Col: 1}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ed := openText(t, tt.file, tt.text)
			if got := (&stringCache{}).inString(ed.Active(), tt.at); got != tt.want {
				t.Fatalf("stringContext(%+v) = %v, want %v", tt.at, got, tt.want)
			}
		})
	}
}

func TestStringContextOnALargeDocumentLexesABoundedWindow(t *testing.T) {
	t.Parallel()
	const n = 20000
	text := strings.Repeat("func f(a int) string { return \"hello\" + fmt.Sprint(a) } // c\n", n)
	ed := openText(t, "a.go", text)
	doc := ed.Active()
	c := &stringCache{}
	tests := []struct {
		name string
		at   buffer.Pos
		want bool
	}{
		{"inside a string far from the start", buffer.Pos{Line: 10000, Col: 30}, true},
		{"outside a string far from the start", buffer.Pos{Line: 10000, Col: 5}, false},
		{"inside a string on the last line", buffer.Pos{Line: n - 1, Col: 30}, true},
		{"inside a string on the first line", buffer.Pos{Col: 30}, true},
	}
	for _, tt := range tests {
		if got := c.inString(doc, tt.at); got != tt.want {
			t.Errorf("%s: inString(%+v) = %v, want %v", tt.name, tt.at, got, tt.want)
		}
		if got := c.end - c.start; got > 3*stringReach {
			t.Errorf("%s: lexed %d lines, want a bounded window", tt.name, got)
		}
	}
}

func TestStringContextReusesTheWindowUntilTheTextChanges(t *testing.T) {
	t.Parallel()
	ed := openText(t, "a.go", "x := \"a\"\ny := \"b\"\n")
	doc := ed.Active()
	c := &stringCache{}
	for _, p := range []buffer.Pos{{Col: 7}, {Line: 1, Col: 7}, {Col: 1}} {
		c.inString(doc, p)
	}
	if c.lexed != 1 {
		t.Fatalf("lexed %d windows for carets of one text, want 1", c.lexed)
	}
	doc.Buffer.Insert(buffer.Pos{}, "z")
	if !c.inString(doc, buffer.Pos{Col: 8}) {
		t.Fatalf("a position inside the string after the edit is not in a string")
	}
	if c.lexed != 2 {
		t.Fatalf("lexed %d windows after an edit, want 2", c.lexed)
	}
}

// A virtual buffer whose text is replaced gets a new Buffer; the cache must not serve the
// lines of the old one for it (S18-3).
func TestStringContextSeesReplacedVirtualText(t *testing.T) {
	ed := editor.New(editor.Options{})
	t.Cleanup(ed.Close)
	id := ed.NewVirtual(document.VirtualOptions{Name: "v", Language: "go", Text: "x := \"a\""})
	doc, _, _ := ed.DocByID(id)
	c := &stringCache{}
	if !c.inString(doc, buffer.Pos{Col: 7}) {
		t.Fatal("a position inside the string is not in a string")
	}
	apptest.Must(t, ed.SetVirtualText(id, "x := ab"))
	if c.inString(doc, buffer.Pos{Col: 7}) {
		t.Fatal("the cache served the lines of the replaced text")
	}
}

func TestNonCodeContextMasksCommentsAndStrings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		file string
		text string
		line int
		want string // one character per rune: "c" for code, "x" for a comment or string
	}{
		{"string and comment", "a.go", "x := \"hi\" // c\n", 0, "cccccxxxxcxxxx"},
		{"all code", "a.go", "x := 1\n", 0, ""},
		{"wide runes keep their column", "a.go", "é := \"é\" + y\n", 0, "cccccxxxcccc"},
		{"a raw string spans lines", "a.go", "x := `a\nb\nc`\n", 1, "x"},
		{"a python comment", "a.py", "if x: # else:\n", 0, "ccccccxxxxxxx"},
		{"a document with no lexer", "a.zzz", "\"hello\"\n", 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ed := openText(t, tt.file, tt.text)
			mask := (&stringCache{}).nonCode(ed.Active(), tt.line)
			var got strings.Builder
			for _, m := range mask {
				if m {
					got.WriteByte('x')
				} else {
					got.WriteByte('c')
				}
			}
			if got.String() != tt.want {
				t.Fatalf("mask = %q, want %q", got.String(), tt.want)
			}
		})
	}
}

func TestStringWindow(t *testing.T) {
	t.Parallel()
	never := func(int) bool { return false }
	tests := []struct {
		name         string
		n, line      int
		blank        func(int) bool
		wantS, wantE int
	}{
		{"a small document is whole", 100, 50, never, 0, 100},
		{"near the start", 10000, 100, never, 0, 100 + stringReach + 1},
		{"far from the ends without a blank line", 10000, 5000, never, 5000 - stringReach, 5000 + stringReach + 1},
		{"starts at a blank line above", 10000, 5000, func(i int) bool { return i == 4600 }, 4600, 5000 + stringReach + 1},
		{"ignores a blank line that is too far", 10000, 5000, func(i int) bool { return i == 4000 }, 5000 - stringReach, 5000 + stringReach + 1},
		{"stops at the last line", 10000, 9999, never, 9999 - stringReach, 10000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s, e := stringWindow(tt.n, tt.line, tt.blank)
			if s != tt.wantS || e != tt.wantE {
				t.Fatalf("stringWindow = [%d, %d), want [%d, %d)", s, e, tt.wantS, tt.wantE)
			}
		})
	}
}

func TestContextPairSharesWindowLex(t *testing.T) {
	t.Parallel()
	ed := openText(t, "a.go", "package main\nfunc f() { s := \"hi\" // c\n}\n")
	doc := ed.Active()
	var c stringCache
	if !c.inString(doc, buffer.Pos{Line: 1, Col: 18}) {
		t.Fatal("expected inside string")
	}
	if mask := c.nonCode(doc, 1); len(mask) == 0 || !mask[18] {
		t.Fatalf("nonCode mask = %v, expected masked string col", mask)
	}
	if c.lexed != 1 {
		t.Fatalf("c.lexed = %d, want 1 shared lex across inString+nonCode", c.lexed)
	}
}

func TestStringContextLocalGuardsLongLinesAndByteBudget(t *testing.T) {
	t.Parallel()
	// A non-large file with a line over maxLexedLineBytes skips that line and still
	// answers accurately for neighboring lines; querying the long line itself returns false/nil.
	huge := "var huge = \"" + strings.Repeat("x", maxLexedLineBytes+500) + "\""
	src := "package main\n" + huge + "\nvar ok = \"hello\" // c\n"
	ed := openText(t, "a.go", src)
	doc := ed.Active()
	if doc.Large() {
		t.Fatal("expected non-large document")
	}
	c := &stringCache{}
	if c.inString(doc, buffer.Pos{Line: 1, Col: 15}) {
		t.Fatal("long line over maxLexedLineBytes must not report inString")
	}
	if c.nonCode(doc, 1) != nil {
		t.Fatal("long line over maxLexedLineBytes must not return nonCode mask")
	}
	if c.lexed != 0 {
		t.Fatalf("long line query triggered %d lexes, want 0", c.lexed)
	}
	if !c.inString(doc, buffer.Pos{Line: 2, Col: 11}) {
		t.Fatal("normal line after long line lost string context")
	}
	if c.lines[1] != "" {
		t.Fatalf("long neighbor line was materialized into window: len=%d", len(c.lines[1]))
	}
	if mask := c.nonCode(doc, 2); len(mask) == 0 || !mask[11] || !mask[19] {
		t.Fatalf("normal line after long line nonCode mask = %v", mask)
	}

	// Many longish lines within maxLexedLineBytes still stay bounded by stringMaxBytes.
	line := "var s = \"" + strings.Repeat("a", 1000) + "\"\n"
	bigEd := openText(t, "big.go", strings.Repeat(line, 200))
	bigDoc := bigEd.Active()
	if bigDoc.Large() {
		t.Fatal("expected non-large document")
	}
	c2 := &stringCache{}
	if !c2.inString(bigDoc, buffer.Pos{Line: 100, Col: 15}) {
		t.Fatal("line 100 inside string was not detected")
	}
	var totalBytes int
	for _, l := range c2.lines {
		totalBytes += len(l)
	}
	if totalBytes > stringMaxBytes {
		t.Fatalf("collected window = %d bytes, want <= %d", totalBytes, stringMaxBytes)
	}
	if 100 < c2.start || 100 >= c2.end {
		t.Fatalf("target line 100 outside window [%d, %d)", c2.start, c2.end)
	}
}

func TestStringContextSameLineCountEditInvalidatesHighlighter(t *testing.T) {
	t.Parallel()
	ed := openText(t, "a.go", "x := \"hello\"\n")
	doc := ed.Active()
	c := &stringCache{}
	if !c.inString(doc, buffer.Pos{Line: 0, Col: 7}) {
		t.Fatal("expected inside string before edit")
	}
	hl := c.hl
	doc.Buffer.Delete(buffer.Pos{Line: 0, Col: 5}, buffer.Pos{Line: 0, Col: 12})
	doc.Buffer.Insert(buffer.Pos{Line: 0, Col: 5}, "abcdefg")
	if c.inString(doc, buffer.Pos{Line: 0, Col: 7}) {
		t.Fatal("stale highlighter spans served after same-line-count edit")
	}
	if c.hl != hl {
		t.Fatal("expected c.hl to be reused across edits on the same document/lexer")
	}
}

func TestContextReusesCurrentPaintOnly(t *testing.T) {
	for _, tail := range []string{"", strings.Repeat("var x = 42\n", 10000)} {
		doc := openText(t, "x.go", "x := \"中\"\n// comment\n"+tail).Active()
		paint := New()
		c := &stringCache{paint: paint}
		paint.LineSpans(doc, 0)
		p := buffer.Pos{Col: 6}
		if !c.inString(doc, p) || c.nonCode(doc, 1) == nil || c.lexed != 0 {
			t.Fatalf("paint not shared, windowed=%v, extra scans=%d", paint.Windowed(doc), c.lexed)
		}
		doc.Buffer.Insert(buffer.Pos{}, "//")
		if c.inString(doc, p) || c.lexed != 1 {
			t.Fatal("used stale paint after edit")
		}
		doc.SetBuffer(buffer.New("var a = 42\n"))
		if c.inString(doc, p) || c.nonCode(doc, 0) != nil {
			t.Fatal("used stale spans after reload")
		}
		doc.SetBuffer(buffer.New("x := \"中\"\n"))
		paint.LineSpans(doc, 0)
		if !c.inString(doc, p) || c.lexed != 2 {
			t.Fatal("did not share refreshed spans")
		}
	}
}
