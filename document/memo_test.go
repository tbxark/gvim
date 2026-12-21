package document

import (
	"strings"
	"testing"

	"github.com/tbxark/gvim/buffer"
)

func TestMemoValueKeepsValuesUntilTheTextChanges(t *testing.T) {
	t.Parallel()
	d := NewDocument("", "abc")
	calls := 0
	compute := func() any { calls++; return calls }
	if got := d.MemoValue("k", compute); got != 1 {
		t.Fatalf("first value = %v, want 1", got)
	}
	if got := d.MemoValue("k", compute); got != 1 || calls != 1 {
		t.Fatalf("second value = %v after %d calls, want the kept 1", got, calls)
	}
	if got := d.MemoValue("other", compute); got != 2 {
		t.Fatalf("another key = %v, want 2", got)
	}
	d.Cursor = buffer.Pos{Line: 0, Col: 3}
	if got := d.MemoValue("k", compute); got != 1 || calls != 2 {
		t.Fatalf("a caret move dropped the value: %v after %d calls", got, calls)
	}
	calls = 0
	d.Buffer.Insert(d.Cursor, "x")
	if got := d.MemoValue("k", compute); got != 1 {
		t.Fatalf("value after an edit = %v, want a new one", got)
	}
}

func TestMemoValueCapacityKeepsHotKeys(t *testing.T) {
	t.Parallel()
	d := NewDocument("", "abc")
	hotCalls := 0
	if got := d.MemoValue("hot", func() any { hotCalls++; return "keep" }); got != "keep" || hotCalls != 1 {
		t.Fatalf("hot = %v (calls=%d), want keep (1 call)", got, hotCalls)
	}
	for i := range 1023 {
		d.MemoValue(i, func() any { return i })
	}
	if len(d.valueMemo.Vals) != 1024 {
		t.Fatalf("memo size at cap = %d, want 1024", len(d.valueMemo.Vals))
	}
	// Existing key lookup at full capacity must return cached value without wiping the map.
	if got := d.MemoValue("hot", func() any { hotCalls++; return "recomputed" }); got != "keep" || hotCalls != 1 {
		t.Fatalf("hot lookup at full capacity = %v (calls=%d), want keep (1 call)", got, hotCalls)
	}
	// Adding a 1025th key evicts a single entry rather than clearing all entries.
	d.MemoValue("extra", func() any { return "v" })
	if len(d.valueMemo.Vals) != 1024 {
		t.Fatalf("memo size after single eviction = %d, want 1024", len(d.valueMemo.Vals))
	}
}

func TestHasLongLine(t *testing.T) {
	t.Parallel()
	d := NewDocument("", strings.Repeat("é", 11)+"\nshort")
	if !d.HasLongLine(10) {
		t.Error("a line of 11 runes is not longer than 10")
	}
	if d.HasLongLine(11) {
		t.Error("a line of 11 runes is longer than 11")
	}
	// The answer follows the text.
	d.Buffer.Delete(buffer.Pos{}, d.Buffer.End())
	if d.HasLongLine(10) {
		t.Error("an emptied document has a long line")
	}
}

func TestLongLineAfterEditsAndReload(t *testing.T) {
	t.Parallel()
	d := NewDocument("", "abc\ndef\nghi")
	check := func(want bool) {
		t.Helper()
		if d.HasLongLine(3) != want {
			t.Fatalf("HasLongLine(3) for %q, want %v", d.Buffer.Text(), want)
		}
	}
	check(false)
	d.Buffer.Insert(buffer.Pos{Line: 1}, "é")
	check(true)
	d.Buffer.Insert(buffer.Pos{}, "a")
	d.Buffer.Delete(buffer.Pos{Line: 1}, buffer.Pos{Line: 1, Col: 1})
	check(true)
	d.Buffer.Break()
	d.Buffer.Insert(buffer.Pos{Col: 2}, "\n")
	check(false)
	d.Buffer.Undo()
	check(true)
	d.SetBuffer(buffer.New("abc"))
	check(false)
	d.SetBuffer(buffer.New("abcd"))
	check(true)
}
