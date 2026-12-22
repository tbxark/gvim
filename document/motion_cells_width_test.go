package document

import (
	"testing"

	"github.com/tbxark/gvim/buffer"
)

// TestCellColumnMatchesTheRenderer checks the clusters where the two Unicode width
// tables disagree: the caret column must be the column the cell grid paints the next
// character at, which is the width x/ansi gives the cluster.
func TestCellColumnMatchesTheRenderer(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		line []rune
		col  int // the rune column of the "x"
		want int
	}{
		{"keycap", []rune{'1', 0xFE0F, 0x20E3, 'x'}, 3, 2},
		{"thai sara am", []rune{0x0E01, 0x0E33, 'x'}, 2, 1},
		{"cjk", []rune{0x4E2D, 'x'}, 1, 2},
		{"combining accent", []rune{'e', 0x0301, 'x'}, 2, 1},
	}
	for _, c := range cases {
		b := buffer.New(string(c.line))
		if got := CellColumn(b, buffer.Pos{Line: 0, Col: c.col}, 4); got != c.want {
			t.Errorf("%s: cell column of x = %d, want %d", c.name, got, c.want)
		}
	}
}
