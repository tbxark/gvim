package diff

import "time"

// Kind is the kind of a Hunk.
type Kind int

const (
	Insert Kind = iota // new lines only
	Delete             // old lines only
	Change             // old lines replaced by new lines
)

// Hunk is a run of changed lines. Line indexes are zero-based. OldStart and
// NewStart are the first line of the run on each side. For Insert, OldLines is
// 0 and OldStart is the old line the new lines go before. For Delete, NewLines
// is 0 and NewStart is the new line the old lines were removed before.
type Hunk struct {
	Kind     Kind
	OldStart int
	OldLines int
	NewStart int
	NewLines int
}

// timeLimit bounds the search for a minimal diff. Past it, each part of the texts
// that is still to be compared is taken as changed whole.
const timeLimit = time.Second

// Lines returns the line hunks that turn a into b, in order. Lines are compared
// as whole strings, so a line that differs only in its indentation is changed.
// The diff is a valid diff, but on very large inputs it may not be minimal,
// because the search for it stops after a time limit.
func Lines(a, b []string) []Hunk {
	ids := make(map[string]int)
	d := differ{
		x:        symbols(a, ids),
		y:        symbols(b, ids),
		keepX:    make([]bool, len(a)),
		keepY:    make([]bool, len(b)),
		deadline: time.Now().Add(timeLimit),
	}
	d.compare(0, len(a), 0, len(b))

	var hunks []Hunk
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		if i < len(a) && j < len(b) && d.keepX[i] && d.keepY[j] {
			i++
			j++
			continue
		}
		h := Hunk{OldStart: i, NewStart: j}
		for i < len(a) && !d.keepX[i] {
			i++
		}
		for j < len(b) && !d.keepY[j] {
			j++
		}
		h.OldLines, h.NewLines = i-h.OldStart, j-h.NewStart
		hunks = append(hunks, withKind(h))
	}
	return hunks
}

// symbols maps each line to an int, assigning new ints to new lines through
// ids, so that equal lines get equal ints in both texts.
func symbols(lines []string, ids map[string]int) []int {
	out := make([]int, len(lines))
	for i, line := range lines {
		id, ok := ids[line]
		if !ok {
			id = len(ids)
			ids[line] = id
		}
		out[i] = id
	}
	return out
}

// differ finds the lines that a and b keep: keepX and keepY mark the lines of x
// and y that are in a longest common subsequence of the two, in Myers' linear
// space algorithm.
type differ struct {
	x, y         []int
	keepX, keepY []bool
	deadline     time.Time
}

// compare marks the kept lines of x[x0:x1] against y[y0:y1].
func (d *differ) compare(x0, x1, y0, y1 int) {
	for x0 < x1 && y0 < y1 && d.x[x0] == d.y[y0] {
		d.keepX[x0], d.keepY[y0] = true, true
		x0++
		y0++
	}
	for x0 < x1 && y0 < y1 && d.x[x1-1] == d.y[y1-1] {
		x1--
		y1--
		d.keepX[x1], d.keepY[y1] = true, true
	}
	if x0 == x1 || y0 == y1 {
		return
	}
	if sx, sy, ok := d.split(x0, x1, y0, y1); ok {
		d.compare(x0, sx, y0, sy)
		d.compare(sx, x1, sy, y1)
	}
}

// split finds where a shortest edit path of x[x0:x1] into y[y0:y1] crosses the
// middle snake, searching from both ends at once. ok is false when the texts
// have no line in common, or the time limit passed: then every line is changed.
// The ranges must not start or end with a common line.
func (d *differ) split(x0, x1, y0, y1 int) (sx, sy int, ok bool) {
	n, m := x1-x0, y1-y0
	maxD := (n + m + 1) / 2
	off := maxD
	// A diagonal k is at off+k, and the search reads diagonals -maxD to maxD.
	v1 := make([]int, 2*maxD+1)
	v2 := make([]int, 2*maxD+1)
	for i := range v1 {
		v1[i], v2[i] = -1, -1
	}
	v1[off+1], v2[off+1] = 0, 0
	delta := n - m
	// With an odd delta the forward path meets the reverse one, otherwise the
	// reverse path meets the forward one.
	front := delta%2 != 0
	// k1start, k1end, k2start and k2end trim the diagonals that ran off the grid.
	k1start, k1end, k2start, k2end := 0, 0, 0, 0
	for e := range maxD {
		if time.Now().After(d.deadline) {
			return 0, 0, false
		}
		for k1 := -e + k1start; k1 <= e-k1end; k1 += 2 {
			i := off + k1
			var px int
			if k1 == -e || (k1 != e && v1[i-1] < v1[i+1]) {
				px = v1[i+1]
			} else {
				px = v1[i-1] + 1
			}
			py := px - k1
			for px < n && py < m && d.x[x0+px] == d.y[y0+py] {
				px++
				py++
			}
			v1[i] = px
			switch {
			case px > n:
				k1end += 2
			case py > m:
				k1start += 2
			case front:
				if j := off + delta - k1; j >= 0 && j < len(v2) && v2[j] != -1 && px >= n-v2[j] {
					return x0 + px, y0 + py, true
				}
			}
		}
		for k2 := -e + k2start; k2 <= e-k2end; k2 += 2 {
			j := off + k2
			var qx int
			if k2 == -e || (k2 != e && v2[j-1] < v2[j+1]) {
				qx = v2[j+1]
			} else {
				qx = v2[j-1] + 1
			}
			qy := qx - k2
			for qx < n && qy < m && d.x[x1-qx-1] == d.y[y1-qy-1] {
				qx++
				qy++
			}
			v2[j] = qx
			switch {
			case qx > n:
				k2end += 2
			case qy > m:
				k2start += 2
			case !front:
				if i := off + delta - k2; i >= 0 && i < len(v1) && v1[i] != -1 && v1[i] >= n-qx {
					px := v1[i]
					return x0 + px, y0 + px - (i - off), true
				}
			}
		}
	}
	return 0, 0, false
}

// withKind sets the Kind of h from the number of lines on each side.
func withKind(h Hunk) Hunk {
	switch {
	case h.OldLines > 0 && h.NewLines > 0:
		h.Kind = Change
	case h.OldLines > 0:
		h.Kind = Delete
	default:
		h.Kind = Insert
	}
	return h
}
