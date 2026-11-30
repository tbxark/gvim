package document

import (
	"slices"
	"testing"

	"github.com/tbxark/gvim/buffer"
)

// The collapsed folds move with the edits that add or take out lines above them, so
// the fold that was collapsed stays collapsed and no other one is.
func TestFoldedLinesFollowEdits(t *testing.T) {
	t.Parallel()
	const text = "x\nf\n  g\n    h\n  i\n"
	p := func(line, col int) buffer.Pos { return buffer.Pos{Line: line, Col: col} }
	tests := []struct {
		Name   string
		edit   func(b *buffer.Buffer)
		Folded []int
	}{
		{"no edit", func(*buffer.Buffer) {}, []int{1, 2}},
		{"newline at the end of a line above", func(b *buffer.Buffer) { b.Insert(p(0, 1), "\n") }, []int{2, 3}},
		{"newline at the start of the fold line", func(b *buffer.Buffer) { b.Insert(p(1, 0), "\n") }, []int{2, 3}},
		{"newline at the end of the fold line", func(b *buffer.Buffer) { b.Insert(p(1, 1), "\n") }, []int{1, 3}},
		{"two lines pasted above", func(b *buffer.Buffer) { b.Insert(p(0, 0), "a\nb\n") }, []int{3, 4}},
		{"whole line above deleted", func(b *buffer.Buffer) { b.Delete(p(0, 0), p(1, 0)) }, []int{0, 1}},
		{"fold line deleted", func(b *buffer.Buffer) { b.Delete(p(1, 0), p(2, 0)) }, []int{1}},
		{"fold line joined to the line above", func(b *buffer.Buffer) { b.Delete(p(0, 1), p(1, 0)) }, []int{1}},
		{"edit below", func(b *buffer.Buffer) { b.Insert(p(4, 3), "\n\n") }, []int{1, 2}},
		{"typing does not move", func(b *buffer.Buffer) { b.Insert(p(0, 0), "abc") }, []int{1, 2}},
		{"newline undone", func(b *buffer.Buffer) {
			b.Insert(p(0, 1), "\n")
			b.Undo()
		}, []int{1, 2}},
		{"too many edits to follow", func(b *buffer.Buffer) {
			for range 300 {
				b.Insert(p(4, 3), "\n")
			}
		}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			d := NewDocument("", text)
			d.SetFoldedLines(map[int]bool{1: true, 2: true})
			tc.edit(d.Buffer)
			var got []int
			for line := range d.Buffer.Lines() {
				if d.Folded(line) {
					got = append(got, line)
				}
			}
			if !slices.Equal(got, tc.Folded) {
				t.Fatalf("folded = %v, want %v", got, tc.Folded)
			}
		})
	}
}
