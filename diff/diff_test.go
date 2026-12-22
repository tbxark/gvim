package diff

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
)

func TestLines(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		a, b []string
		want []Hunk
	}{
		{"both empty", nil, nil, nil},
		{"equal texts", []string{"x", "y"}, []string{"x", "y"}, nil},
		{"insert into empty", nil, []string{"x"},
			[]Hunk{{Kind: Insert, OldStart: 0, OldLines: 0, NewStart: 0, NewLines: 1}}},
		{"insert at end", []string{"x"}, []string{"x", "y"},
			[]Hunk{{Kind: Insert, OldStart: 1, OldLines: 0, NewStart: 1, NewLines: 1}}},
		{"delete everything", []string{"x", "y"}, nil,
			[]Hunk{{Kind: Delete, OldStart: 0, OldLines: 2, NewStart: 0, NewLines: 0}}},
		{"delete from middle", []string{"a", "b", "c"}, []string{"a", "c"},
			[]Hunk{{Kind: Delete, OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 0}}},
		{"insert into middle", []string{"a", "c"}, []string{"a", "b", "c"},
			[]Hunk{{Kind: Insert, OldStart: 1, OldLines: 0, NewStart: 1, NewLines: 1}}},
		{"change one line", []string{"a", "b", "c"}, []string{"a", "X", "c"},
			[]Hunk{{Kind: Change, OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1}}},
		{"change two lines", []string{"a", "b", "c", "d"}, []string{"a", "X", "Y", "d"},
			[]Hunk{{Kind: Change, OldStart: 1, OldLines: 2, NewStart: 1, NewLines: 2}}},
		{"two lines replaced by one", []string{"A", "B"}, []string{"C"},
			[]Hunk{{Kind: Change, OldStart: 0, OldLines: 2, NewStart: 0, NewLines: 1}}},
		{"two separate hunks", []string{"1", "2", "3", "4", "5"}, []string{"1", "X", "3", "4", "Y"},
			[]Hunk{
				{Kind: Change, OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1},
				{Kind: Change, OldStart: 4, OldLines: 1, NewStart: 4, NewLines: 1},
			}},
		{"empty line is a line", []string{"", "x"}, []string{"x"},
			[]Hunk{{Kind: Delete, OldStart: 0, OldLines: 1, NewStart: 0, NewLines: 0}}},
		{"empty line against no line", []string{""}, nil,
			[]Hunk{{Kind: Delete, OldStart: 0, OldLines: 1, NewStart: 0, NewLines: 0}}},
		{"no line against empty line", nil, []string{""},
			[]Hunk{{Kind: Insert, OldStart: 0, OldLines: 0, NewStart: 0, NewLines: 1}}},
		{"tab and spaces differ", []string{"\tx"}, []string{"    x"},
			[]Hunk{{Kind: Change, OldStart: 0, OldLines: 1, NewStart: 0, NewLines: 1}}},
		{"multi-byte change", []string{"café", "日本"}, []string{"café", "日本語"},
			[]Hunk{{Kind: Change, OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1}}},
		{"duplicate lines delete the last one", []string{"x", "y", "x"}, []string{"x", "y"},
			[]Hunk{{Kind: Delete, OldStart: 2, OldLines: 1, NewStart: 2, NewLines: 0}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := Lines(tc.a, tc.b)
			if !slices.Equal(got, tc.want) {
				t.Errorf("Lines(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

// Lines finds a shortest diff: the hunks turn a into b, and change no more lines
// than the longest common subsequence leaves.
func TestLinesIsMinimal(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(1, 2))
	text := func() []string {
		out := make([]string, rng.IntN(12))
		for i := range out {
			out[i] = string(rune('a' + rng.IntN(4)))
		}
		return out
	}
	for range 2000 {
		a, b := text(), text()
		hunks := Lines(a, b)
		var got []string
		changed, at := 0, 0
		for _, h := range hunks {
			got = append(got, a[at:h.OldStart]...)
			got = append(got, b[h.NewStart:h.NewStart+h.NewLines]...)
			at = h.OldStart + h.OldLines
			changed += h.OldLines + h.NewLines
		}
		got = append(got, a[at:]...)
		if !slices.Equal(got, b) {
			t.Fatalf("Lines(%q, %q) = %v does not turn a into b", a, b, hunks)
		}
		if want := len(a) + len(b) - 2*lcs(a, b); changed != want {
			t.Fatalf("Lines(%q, %q) = %v changes %d lines, want %d", a, b, hunks, changed, want)
		}
	}
}

// lcs is the length of a longest common subsequence of a and b.
func lcs(a, b []string) int {
	dp := make([][]int, len(a)+1)
	for i := range dp {
		dp[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	return dp[0][0]
}

// Changes past the depth of go-udiff's search stay separate hunks: Lines compares
// the run the search leaves in the middle again.
func TestLinesManyScatteredChanges(t *testing.T) {
	t.Parallel()
	const n = 2000
	a := make([]string, n)
	for i := range a {
		a[i] = strconv.Itoa(i)
	}
	b := slices.Clone(a)
	var want []Hunk
	for i := 0; i < n; i += 10 {
		b[i] = "changed " + a[i]
		want = append(want, Hunk{Kind: Change, OldStart: i, OldLines: 1, NewStart: i, NewLines: 1})
	}
	if got := Lines(a, b); !slices.Equal(got, want) {
		t.Fatalf("Lines = %d hunks %v, want %d one-line changes", len(got), got, len(want))
	}
}

// Lines past the first 1.1 million distinct ones are compared as well.
func TestLinesManyDistinctLines(t *testing.T) {
	t.Parallel()
	const n = 1_200_000
	a := make([]string, n)
	for i := range a {
		a[i] = strconv.Itoa(i)
	}
	b := slices.Clone(a)
	b[n-10] = "changed"
	want := []Hunk{{Kind: Change, OldStart: n - 10, OldLines: 1, NewStart: n - 10, NewLines: 1}}
	if got := Lines(a, b); !slices.Equal(got, want) {
		t.Fatalf("Lines = %v, want %v", got, want)
	}
}
