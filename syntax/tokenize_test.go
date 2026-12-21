package syntax

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"ekesti.dev/limn"
)

func TestClassifyTokenTypes(t *testing.T) {
	for typ, want := range map[limn.TokenKind]Kind{
		limn.Plain: KindPlain, limn.Keyword: KindKeyword, limn.Type: KindType,
		limn.Constant: KindConstant, limn.Number: KindNumber, limn.String: KindString,
		limn.Escape: KindString, limn.Comment: KindComment, limn.Func: KindFunction,
		limn.Variable: KindVariable, limn.Property: KindVariable, limn.Operator: KindOperator,
		limn.Punctuation: KindPlain, limn.Section: KindKeyword, limn.Inserted: KindDiffAdd,
		limn.Deleted: KindDiffRemove, limn.Error: KindPlain,
	} {
		if got := Classify(typ); got != want {
			t.Errorf("Classify(%v) = %v, want %v", typ, got, want)
		}
	}
}

func TestKindThemeKeys(t *testing.T) {
	tests := map[Kind]string{
		KindPlain:      "",
		KindKeyword:    "keyword",
		KindString:     "string",
		KindComment:    "comment",
		KindFunction:   "function",
		KindType:       "type",
		KindVariable:   "variable",
		KindConstant:   "constant",
		KindOperator:   "operator",
		KindNumber:     "constant",
		KindDiffAdd:    "",
		KindDiffRemove: "",

		KindAttribute: "constant",
		KindBuiltin:   "variable_builtin",
		KindHeading:   "keyword",
		KindStrong:    "constant",
		KindEmphasis:  "variable",
		KindLink:      "function",
		KindQuote:     "comment",
		KindStrike:    "comment",
	}
	for k, want := range tests {
		if got := k.ThemeKey(); got != want {
			t.Errorf("%v.ThemeKey() = %q, want %q", k, got, want)
		}
	}
}

// reconstruct rebuilds each line from its spans. It fails the test when a line
// is not covered exactly once, in order.
func reconstruct(t *testing.T, text []string, spans [][]Span) {
	t.Helper()
	if len(spans) != len(text) {
		t.Fatalf("got %d span rows for %d lines", len(spans), len(text))
	}
	for i, line := range text {
		pos := 0
		var b strings.Builder
		for _, s := range spans[i] {
			if s.Start != pos || s.End <= s.Start || s.End > len(line) {
				t.Fatalf("line %d: bad span %+v after pos %d (len %d): %v", i, s, pos, len(line), spans[i])
			}
			b.WriteString(line[s.Start:s.End])
			pos = s.End
		}
		if pos != len(line) {
			t.Fatalf("line %d: spans end at %d, line length %d", i, pos, len(line))
		}
		if b.String() != line {
			t.Fatalf("line %d: reconstructed %q, want %q", i, b.String(), line)
		}
	}
}

func kindsOf(spans []Span) []Kind {
	out := make([]Kind, 0, len(spans))
	for _, s := range spans {
		out = append(out, s.Kind)
	}
	return out
}

func TestTokenizeGoLine(t *testing.T) {
	text := []string{`package main`, `// hi`, `func main() { x := "s" }`}
	spans, err := Tokenize(LexerByName("go"), text)
	if err != nil {
		t.Fatal(err)
	}
	reconstruct(t, text, spans)
	if got := spans[0]; len(got) != 2 || got[0] != (Span{0, 7, KindKeyword}) {
		t.Fatalf("package line spans = %+v", got)
	}
	if got := spans[1]; len(got) != 1 || got[0] != (Span{0, 5, KindComment}) {
		t.Fatalf("comment line spans = %+v", got)
	}
	// "func main() { x := "s" }": func=keyword, main=function, string at 24..27.
	var sawFunc, sawString bool
	for _, s := range spans[2] {
		if s.Kind == KindFunction && text[2][s.Start:s.End] == "main" {
			sawFunc = true
		}
		if s.Kind == KindString && text[2][s.Start:s.End] == `"s"` {
			sawString = true
		}
	}
	if !sawFunc || !sawString {
		t.Fatalf("func/string spans missing: %+v", spans[2])
	}
}

// Each registered grammar must return line-relative byte ranges, including
// across blank lines and multibyte text. The editor uses them to slice lines.
func TestLanguageSpansCoverUTF8Lines(t *testing.T) {
	lines := []string{"/* 中😀", "", "abc */", "x := \"α\" // hi", "", "💻", ""}
	for _, name := range Languages() {
		t.Run(name, func(t *testing.T) {
			spans, err := Tokenize(LexerByName(name), lines)
			if err != nil {
				t.Fatal(err)
			}
			reconstruct(t, lines, spans)
			for i, row := range spans {
				if lines[i] == "" && row != nil {
					t.Fatalf("empty line %d has spans %v", i, row)
				}
				for _, span := range row {
					if !utf8.ValidString(lines[i][span.Start:span.End]) {
						t.Fatalf("span %+v splits a rune on line %d", span, i)
					}
				}
			}
		})
	}
}

func TestTokenizeMultiLineComment(t *testing.T) {
	text := []string{"/* a", "   b */", "int x;"}
	spans, err := Tokenize(LexerByName("c"), text)
	if err != nil {
		t.Fatal(err)
	}
	reconstruct(t, text, spans)
	if len(spans[0]) == 0 || spans[0][0].Kind != KindComment {
		t.Fatalf("first line should start with a comment: %+v", spans[0])
	}
	if len(spans[1]) == 0 || spans[1][0].Kind != KindComment {
		t.Fatalf("second line should continue the comment: %+v", spans[1])
	}
}

func TestTokenizeEmptyAndCRLF(t *testing.T) {
	text := []string{"", "a = 1\r", "", "b"}
	spans, err := Tokenize(LexerByName("python"), text)
	if err != nil {
		t.Fatal(err)
	}
	reconstruct(t, text, spans)
	if spans[0] != nil || spans[2] != nil {
		t.Fatalf("empty lines should have nil spans: %+v %+v", spans[0], spans[2])
	}
}

func TestTokenizeNilLexerIsPlain(t *testing.T) {
	text := []string{"hello world", ""}
	spans, err := Tokenize(nil, text)
	if err != nil {
		t.Fatal(err)
	}
	reconstruct(t, text, spans)
	for _, s := range spans[0] {
		if s.Kind != KindPlain {
			t.Fatalf("fallback lexer produced %v", s.Kind)
		}
	}
}

func TestTokenizeDiffMarksEveryChangedLine(t *testing.T) {
	t.Parallel()
	text := []string{
		"diff --git a/a.go b/a.go",
		"index 111..222 100644",
		"--- a/a.go",
		"+++ b/a.go",
		"@@ -1,4 +1,4 @@",
		" package a",
		"-old",
		"+new",
		"+extra",
		"+++ not a file header",
		"--- not a file header",
		"---not a file header",
		"diff --git a/b.go b/b.go",
		"--- a/b.go",
		"+++ b/b.go",
		"@@ -1 +1 @@",
		"-old b",
		"+new b",
	}
	spans, err := Tokenize(LexerByName("diff"), text)
	if err != nil {
		t.Fatal(err)
	}
	reconstruct(t, text, spans)
	want := []Kind{
		KindKeyword, KindKeyword, KindPlain, KindPlain, KindKeyword,
		KindPlain, KindDiffRemove, KindDiffAdd, KindDiffAdd, KindDiffAdd,
		KindDiffRemove, KindDiffRemove, KindKeyword, KindPlain, KindPlain,
		KindKeyword, KindDiffRemove, KindDiffAdd,
	}
	for i, k := range want {
		if got := kindsOf(spans[i]); len(got) != 1 || got[0] != k {
			t.Errorf("line %d kinds = %v, want [%v]", i, got, k)
		}
	}
}

func TestDiffWindowInsideAHunkKeepsChangedLines(t *testing.T) {
	t.Parallel()
	text := []string{
		" context",
		"-old",
		"+new",
		"diff --git a/b.go b/b.go",
		"--- a/b.go",
		"+++ b/b.go",
		"@@ -1 +1 @@",
		"-old b",
		"+new b",
	}
	spans, err := tokenize(LexerByName("diff"), text, true)
	if err != nil {
		t.Fatal(err)
	}
	reconstruct(t, text, spans)
	want := []Kind{
		KindPlain, KindDiffRemove, KindDiffAdd, KindKeyword, KindPlain,
		KindPlain, KindKeyword, KindDiffRemove, KindDiffAdd,
	}
	for i, k := range want {
		if got := kindsOf(spans[i]); len(got) != 1 || got[0] != k {
			t.Errorf("line %d kinds = %v, want [%v]", i, got, k)
		}
	}
}

func TestTokenizeDiffBlankContextLineCountsTowardTheHunk(t *testing.T) {
	t.Parallel()
	// Tools that strip trailing whitespace write a blank context line as "".
	text := []string{
		"--- a.txt",
		"+++ a.txt",
		"@@ -1,3 +1,3 @@",
		" a",
		"",
		" c",
		"--- b.txt",
		"+++ b.txt",
		"@@ -1 +1 @@",
		"-x",
		"+y",
	}
	spans, err := Tokenize(LexerByName("diff"), text)
	if err != nil {
		t.Fatal(err)
	}
	reconstruct(t, text, spans)
	want := [][]Kind{
		{KindPlain}, {KindPlain}, {KindKeyword}, {KindPlain}, nil, {KindPlain},
		{KindPlain}, {KindPlain}, {KindKeyword}, {KindDiffRemove}, {KindDiffAdd},
	}
	for i, wantKinds := range want {
		if got := kindsOf(spans[i]); !slices.Equal(got, wantKinds) {
			t.Errorf("line %d kinds = %v, want %v", i, got, wantKinds)
		}
	}
}

func TestTokenizeTruncatedHunkStopsAtTheNextFile(t *testing.T) {
	t.Parallel()
	text := []string{
		"@@ -1,3 +1,3 @@",
		"-old",
		"+new",
		"",
		"+still a hunk line",
		"diff --git a/b.go b/b.go",
		"--- a/b.go",
		"+++ b/b.go",
		"@@ -1 +1 @@",
		"-old b",
		"+new b",
	}
	spans, err := Tokenize(LexerByName("diff"), text)
	if err != nil {
		t.Fatal(err)
	}
	reconstruct(t, text, spans)
	want := [][]Kind{
		{KindKeyword}, {KindDiffRemove}, {KindDiffAdd}, nil, {KindDiffAdd},
		{KindKeyword}, {KindPlain}, {KindPlain}, {KindKeyword}, {KindDiffRemove}, {KindDiffAdd},
	}
	for i, wantKinds := range want {
		if got := kindsOf(spans[i]); !slices.Equal(got, wantKinds) {
			t.Errorf("line %d kinds = %v, want %v", i, got, wantKinds)
		}
	}
}

func TestTokenizeKindsForPython(t *testing.T) {
	text := []string{"def f(x):", `    return "hi" + 42`}
	spans, err := Tokenize(LexerByName("python"), text)
	if err != nil {
		t.Fatal(err)
	}
	reconstruct(t, text, spans)
	kinds := kindsOf(spans[1])
	if !containsKind(kinds, KindKeyword) || !containsKind(kinds, KindString) || !containsKind(kinds, KindNumber) {
		t.Fatalf("python line 2 kinds = %v", kinds)
	}
}

func containsKind(kinds []Kind, want Kind) bool {
	return slices.Contains(kinds, want)
}

// Count actual scans to verify cache hits, eviction and size guards.
func countingLexer(calls *int) *Lexer {
	return &Lexer{name: "counting", grammar: limn.NewGrammar("counting", func(src string, e *limn.Emitter) {
		*calls++
		e.Emit(0, len(src), limn.Keyword)
	})}
}

func TestHighlighterCacheInvalidation(t *testing.T) {
	calls := 0
	h := NewHighlighter(countingLexer(&calls))
	text := []string{"package main", "var x = 1"}

	first := h.Lines(1, text)
	if calls != 1 {
		t.Fatalf("first Lines lexed %d times, want 1", calls)
	}
	reconstruct(t, text, first)

	again := h.Lines(1, text)
	if calls != 1 {
		t.Fatalf("same version re-lexed (calls=%d)", calls)
	}
	if &again[0][0] != &first[0][0] {
		t.Fatal("cached result should be the same slice")
	}

	edited := []string{"package main", "var y = 2"}
	h.Lines(2, edited)
	if calls != 2 {
		t.Fatalf("new version should re-lex (calls=%d)", calls)
	}

	h.Lines(2, edited)
	if calls != 2 {
		t.Fatalf("repeat of version 2 should be cached (calls=%d)", calls)
	}

	h.Invalidate()
	h.Lines(2, edited)
	if calls != 3 {
		t.Fatalf("Invalidate should force a re-lex (calls=%d)", calls)
	}

	h.Lines(2, []string{"package main", "var y = 2", "var z = 3"})
	if calls != 4 {
		t.Fatalf("line count change should re-lex (calls=%d)", calls)
	}
}

func TestHighlighterLanguage(t *testing.T) {
	h := NewHighlighter(nil)
	if got := h.Language(); got != "fallback" {
		t.Fatalf("nil lexer language = %q, want fallback", got)
	}
	h = NewHighlighter(Detect("main.go", nil))
	if got := h.Language(); got != "Go" {
		t.Fatalf("language = %q, want Go", got)
	}
}

func TestNumberBoundaries(t *testing.T) {
	for _, literal := range []string{"0x1F", "1_2_3_4_5_6_7_8_9_10", "0x" + strings.Repeat("a", 128)} {
		line := "var n = " + literal + " // tail"
		spans, err := Tokenize(LexerByName("go"), []string{line})
		if err != nil {
			t.Fatal(err)
		}
		reconstruct(t, []string{line}, spans)
		if !slices.Contains(spans[0], Span{Start: 8, End: 8 + len(literal), Kind: KindNumber}) || spans[0][len(spans[0])-1].Kind != KindComment {
			t.Errorf("wrong number boundary in %q: %v", line, spans[0])
		}
	}
}

func TestFillGapsPreservesAndNormalizes(t *testing.T) {
	t.Parallel()
	contiguous := []Span{{Start: 0, End: 3, Kind: KindKeyword}, {Start: 3, End: 6, Kind: KindPlain}}
	got := fillGaps(contiguous, 6)
	if len(got) != 2 || &got[0] != &contiguous[0] {
		t.Fatalf("contiguous non-adjacent spans should be returned directly: %+v", got)
	}
	adjacent := []Span{{Start: 0, End: 3, Kind: KindKeyword}, {Start: 3, End: 6, Kind: KindKeyword}}
	merged := fillGaps(adjacent, 6)
	if len(merged) != 1 || merged[0] != (Span{Start: 0, End: 6, Kind: KindKeyword}) {
		t.Fatalf("adjacent same-kind spans = %+v, want single merged span", merged)
	}
	gapped := []Span{{Start: 2, End: 4, Kind: KindString}}
	filled := fillGaps(gapped, 6)
	want := []Span{{0, 2, KindPlain}, {2, 4, KindString}, {4, 6, KindPlain}}
	if !slices.Equal(filled, want) {
		t.Fatalf("gapped fill = %+v, want %+v", filled, want)
	}
	if fillGaps(contiguous, 0) != nil {
		t.Fatal("zero-length line must return nil")
	}
}

func TestMarkdownInlineMarkersMultibyteColumns(t *testing.T) {
	t.Parallel()
	// "é" is 2 bytes, "日" is 3 bytes, "😀" is 4 bytes; markers must report rune columns.
	line := "é **日😀** [a日](https://x/y) `b`"
	got := MarkdownInlineMarkers(line)
	want := []InlineMarker{
		{Start: 2, End: 4, Kind: MarkerStrong},
		{Start: 6, End: 8, Kind: MarkerStrong},
		{Start: 9, End: 10, Kind: MarkerLink},
		{Start: 12, End: 26, Kind: MarkerLink},
		{Start: 27, End: 28, Kind: MarkerCode},
		{Start: 29, End: 30, Kind: MarkerCode},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("MarkdownInlineMarkers = %+v, want %+v", got, want)
	}
}
