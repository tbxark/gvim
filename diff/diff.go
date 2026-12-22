package diff

import (
	"time"

	ulcs "github.com/aymanbagabas/go-udiff/lcs"
)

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
// The diff is a valid diff, but it may not be minimal: go-udiff's search (gopls'
// Myers) stops at a fixed depth, which leaves the middle of texts with many
// changes as one changed run. Lines compares such a run again, until it has no
// line in common or a time limit passes.
func Lines(a, b []string) []Hunk {
	deadline := time.Now().Add(timeLimit)
	var hunks []Hunk
	var compare func(x0, x1, y0, y1 int)
	compare = func(x0, x1, y0, y1 int) {
		for _, d := range ulcs.DiffLines(a[x0:x1], b[y0:y1]) {
			h := Hunk{OldStart: x0 + d.Start, OldLines: d.End - d.Start, NewStart: y0 + d.ReplStart, NewLines: d.ReplEnd - d.ReplStart}
			whole := h.OldLines == x1-x0 && h.NewLines == y1-y0
			if h.OldLines > 0 && h.NewLines > 0 && !whole && time.Now().Before(deadline) {
				compare(h.OldStart, h.OldStart+h.OldLines, h.NewStart, h.NewStart+h.NewLines)
				continue
			}
			hunks = append(hunks, withKind(h))
		}
	}
	compare(0, len(a), 0, len(b))
	return hunks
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
