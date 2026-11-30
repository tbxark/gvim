package editor

import (
	"github.com/tbxark/gvim/document"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// openTemp writes content to a new file in a temp dir and opens it.
func openTemp(t *testing.T, content string) (*Editor, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "saved.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	e := New(Options{})
	if err := e.OpenFile(path); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	return e, path
}

// changedLines returns the lines of d whose text differs from the line of
// SavedLines at the same index, or nil when none does.
func changedLines(d *document.Document) []int {
	saved := d.SavedLines()
	var changed []int
	for i := range d.Buffer.Lines() {
		if i >= len(saved) || d.Buffer.Line(i) != saved[i] {
			changed = append(changed, i)
		}
	}
	return changed
}

func TestSavedLinesUnchangedAfterOpen(t *testing.T) {
	t.Parallel()
	e, _ := openTemp(t, "one\ntwo\nthree")
	d := e.Active()
	want := []string{"one", "two", "three"}
	if got := d.SavedLines(); !slices.Equal(got, want) {
		t.Fatalf("SavedLines() = %q, want %q", got, want)
	}
	if got := changedLines(d); got != nil {
		t.Fatalf("changedLines after open = %v, want nil", got)
	}
}

func TestSavedLinesTrailingNewlineKeepsFinalEmptyLine(t *testing.T) {
	t.Parallel()
	e, _ := openTemp(t, "a\nb\n")
	d := e.Active()
	want := []string{"a", "b", ""}
	if got := d.SavedLines(); !slices.Equal(got, want) {
		t.Fatalf("SavedLines() = %q, want %q", got, want)
	}
	if got := changedLines(d); got != nil {
		t.Fatalf("changedLines = %v, want nil", got)
	}
}

func TestSavedLinesChangedAfterEdit(t *testing.T) {
	t.Parallel()
	e, _ := openTemp(t, "one\ntwo\nthree")
	d := e.Active()
	run(t, e, "move_document_start", "move_line_end")
	typeText(t, e, "!")
	if got := changedLines(d); !slices.Equal(got, []int{0}) {
		t.Fatalf("changedLines after edit = %v, want [0]", got)
	}
	// The edit must not move the baseline: it is still the text at open.
	want := []string{"one", "two", "three"}
	if got := d.SavedLines(); !slices.Equal(got, want) {
		t.Fatalf("SavedLines() after edit = %q, want %q", got, want)
	}
}

func TestSavedLinesResetAfterSave(t *testing.T) {
	t.Parallel()
	e, path := openTemp(t, "one\ntwo")
	d := e.Active()
	run(t, e, "move_document_end")
	typeText(t, e, "x\ny")
	run(t, e, "save")
	want := []string{"one", "twox", "y"}
	if got := d.SavedLines(); !slices.Equal(got, want) {
		t.Fatalf("SavedLines() after save = %q, want %q", got, want)
	}
	if got := changedLines(d); got != nil {
		t.Fatalf("changedLines after save = %v, want nil", got)
	}
	// A later edit is measured against the new baseline, not the open text.
	run(t, e, "move_document_start")
	typeText(t, e, "1")
	if got := changedLines(d); !slices.Equal(got, []int{0}) {
		t.Fatalf("changedLines after post-save edit = %v, want [0]", got)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "one\ntwox\ny" {
		t.Fatalf("file = %q, %v; want the saved bytes", b, err)
	}
}

func TestSavedLinesReturnsCopy(t *testing.T) {
	t.Parallel()
	e, _ := openTemp(t, "one\ntwo")
	d := e.Active()
	got := d.SavedLines()
	got[0] = "changed by caller"
	if again := d.SavedLines(); again[0] != "one" {
		t.Fatalf("baseline changed through returned slice: %q", again)
	}
	if changed := changedLines(d); changed != nil {
		t.Fatalf("changedLines = %v, want nil", changed)
	}
}

func TestSavedLinesUnnamedBuffer(t *testing.T) {
	t.Parallel()
	e := New(Options{})
	d := e.Active()
	if got := d.SavedLines(); !slices.Equal(got, []string{""}) {
		t.Fatalf("SavedLines() of new unnamed buffer = %q, want [\"\"]", got)
	}
	typeText(t, e, "hi")
	if got := changedLines(d); !slices.Equal(got, []int{0}) {
		t.Fatalf("changedLines after typing = %v, want [0]", got)
	}
}

func TestSavedLinesClosedBufferDiscardsEdits(t *testing.T) {
	t.Parallel()
	e, path := openTemp(t, "one\ntwo")
	run(t, e, "move_document_start")
	typeText(t, e, "x")
	if err := e.CloseTab(0, true); err != nil {
		t.Fatalf("CloseTab force: %v", err)
	}
	// Reopening reads the file from disk, so the baseline is the on-disk text
	// and not the discarded edit.
	if err := e.OpenFile(path); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	d := e.Active()
	if want := []string{"one", "two"}; !slices.Equal(d.SavedLines(), want) {
		t.Fatalf("SavedLines() after reopen = %q, want %q", d.SavedLines(), want)
	}
	if got := changedLines(d); got != nil {
		t.Fatalf("changedLines after reopen = %v, want nil", got)
	}
}
