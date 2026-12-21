package syntax

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestIncrementalMatchesFreshScan(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		original, open, close string
	}{
		{"go", "var n = 1", "/*", "*/"},
		{"go", "const x = 1", "var s = `", "`"},
		{"py", "x=1", "s = \"\"\"", "\"\"\""},
		{"rs", "fn test() {}", "#[cfg(", " )]"},
		{"html", "<p>text</p>", "<script>", "</script>"},
		{"ts", "let n = 0", "const s = `", "`"},
		{"md", "hello", "```go", "```"},
		{"diff", "a", "@@ -1 +1 @@", "+added"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lex := LexerByName(tc.name)
			h := NewHighlighter(lex)
			lines := []string{"// α", "", tc.original, "var n = 1", "still here", tc.close, "return 42", "// end"}
			check := func(version int) {
				t.Helper()
				want, err := Tokenize(lex, lines)
				if err != nil {
					t.Fatal(err)
				}
				for _, got := range [][][]Span{h.Lines(version, lines), h.LinesWindow(version, 0, lines).Spans} {
					reconstruct(t, lines, got)
					for i := range lines {
						if !slices.Equal(got[i], want[i]) {
							t.Fatalf("edit %d line %d %q: incremental %v, fresh %v", version, i, lines[i], got[i], want[i])
						}
					}
				}
			}
			check(1)
			lines[2] = tc.open
			check(2)
			lines[3] = "  多字节 text"
			check(3)
			lines = slices.Insert(lines, 4, "new line", "")
			check(4)
			lines = slices.Delete(lines, 2, 5)
			check(5)
			lines = append(lines, "")
			check(6)
			lines = lines[:len(lines)-1]
			check(7)
			lines[0] = "changed"
			lines[3] = "changed again"
			check(8)
		})
	}
}

func TestScanReusesOnlyUnchangedRanges(t *testing.T) {
	h := NewHighlighter(LexerByName("go"))
	text := []string{"package x", "var a = 1", "var b = 2", "var c = 3", "var d = 4"}
	before := h.Lines(1, text)
	text[2] = "// changed"
	after := h.Lines(2, text)
	if &before[0][0] != &after[0][0] || &before[4][0] != &after[4][0] {
		t.Fatal("local edit rescanned unaffected rows")
	}
	if before[2][0].Kind != KindKeyword || after[2][0].Kind != KindComment {
		t.Fatal("changed spans or previously published rows are stale")
	}
	h.Invalidate()
	if fresh := h.Lines(2, text); &fresh[4][0] == &after[4][0] {
		t.Fatal("Invalidate kept old checkpoint spans")
	}
}

func BenchmarkIncrementalEdit(b *testing.B) {
	for _, n := range []int{64, 256} {
		line := "func add(x, y int) int { return x+y } // addition\n"
		text := strings.Split(strings.Repeat(line, n*1024/len(line)), "\n")
		h := NewHighlighter(LexerByName("go"))
		h.Lines(0, text)
		b.Run(fmt.Sprintf("%dKiB", n), func(b *testing.B) {
			b.ReportAllocs()
			for i := range b.N {
				text[len(text)/2] = []string{"return a", "return b"}[i%2]
				h.Lines(i+1, text)
			}
		})
	}
}

func TestIncrementalLanguages(t *testing.T) {
	for _, name := range Languages() {
		t.Run(name, func(t *testing.T) {
			lex := LexerByName(name)
			h := NewHighlighter(lex)
			lines := []string{"// head", "", "let x = 2", "foo()", "*/", "尾", ""}
			for i, edit := range []struct {
				row  int
				text string
			}{{2, "x = 1"}, {1, "/*"}, {3, "new"}, {1, ""}, {4, ""}, {6, "x"}, {0, "/*"}} {
				lines[edit.row] = edit.text
				got := h.Lines(i, lines)
				want, err := Tokenize(lex, lines)
				if err != nil {
					t.Fatal(err)
				}
				for j := range lines {
					if !slices.Equal(got[j], want[j]) {
						t.Fatalf("edit %d line %d: got %v, want %v", i, j, got[j], want[j])
					}
				}
			}
		})
	}
}
