package editor

import (
	"strings"
	"testing"
	"time"

	"github.com/tbxark/gvim/buffer"
	"github.com/tbxark/gvim/document"
)

func TestSaveKeepsMetadataChangedAfterPlanning(t *testing.T) {
	t.Parallel()
	for _, large := range []bool{false, true} {
		for _, change := range []struct {
			name   string
			action document.Action
			args   map[string]any
			label  string
		}{
			{"encoding", "set_encoding", map[string]any{"name": "utf-8-bom"}, "UTF-8 BOM"},
			{"line ending", "set_line_ending", map[string]any{"value": "crlf"}, "ASCII"},
		} {
			if large && change.name == "line ending" {
				continue // Explicit line-ending changes are refused in large mode.
			}
			name := "normal/" + change.name
			if large {
				name = "large/" + change.name
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				var e *Editor
				var d *document.Document
				if large {
					e, d = openIndexed(t, largeOptions(), lineText(150))
				} else {
					e, _ = openFixture(t, Options{}, "abc\n")
					d = e.Active()
				}
				d.Buffer.Insert(buffer.Pos{}, "x")
				want := d.Buffer.Text()
				p, err := e.PlanSave()
				if err != nil {
					t.Fatal(err)
				}
				results := p.Run()
				if r := e.Do(change.action, change.args); r.Err != nil {
					t.Fatal(r.Err)
				}
				if err := e.ApplySavePlan(p, results); err != nil {
					t.Fatal(err)
				}
				if !d.Modified() || !d.MetaDirty {
					t.Error("metadata changed after planning was marked saved")
				}
				if got := d.Encoding(); got != change.label {
					t.Errorf("encoding label = %q, want %q", got, change.label)
				}
				if got := readFile(t, d.Path); got != want {
					t.Fatalf("first save = %q, want planned text %q", got, want)
				}
				if err := e.Save(); err != nil {
					t.Fatal(err)
				}
				if change.name == "encoding" {
					want = "\xef\xbb\xbf" + want
				} else {
					want = strings.ReplaceAll(want, "\n", "\r\n")
				}
				if got := readFile(t, d.Path); got != want {
					t.Fatalf("second save = %q, want %q", got, want)
				}
				if d.Modified() {
					t.Fatal("metadata remains modified after second save")
				}
			})
		}
	}
}

func TestSaveRealignsMixedLineEndingsDespiteNewEncoding(t *testing.T) {
	t.Parallel()
	e, path := openFixture(t, Options{}, "a\r\nb\n")
	d := e.Active()
	d.Buffer.Insert(buffer.Pos{}, "x\n")
	p, err := e.PlanSave()
	if err != nil {
		t.Fatal(err)
	}
	results := p.Run()
	if r := e.Do("set_encoding", map[string]any{"name": "utf-8-bom"}); r.Err != nil {
		t.Fatal(r.Err)
	}
	if err := e.ApplySavePlan(p, results); err != nil {
		t.Fatal(err)
	}
	if !d.Modified() || d.Encoding() != "UTF-8 BOM" {
		t.Fatal("new encoding was lost when applying the save")
	}
	if got := readFile(t, path); got != "x\na\r\nb\n" {
		t.Fatalf("first save = %q, want planned mixed line endings", got)
	}
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != "\xef\xbb\xbfx\na\r\nb\n" {
		t.Fatalf("second save = %q, want BOM with unchanged mixed line endings", got)
	}
	if d.Modified() {
		t.Fatal("document remains modified after saving new encoding")
	}
}

func TestSaveKeepsMixedLineEndingNormalizationAfterPlanning(t *testing.T) {
	t.Parallel()
	e, path := openFixture(t, Options{}, "abc\r\ndef\n")
	p, err := e.PlanSave()
	if err != nil {
		t.Fatal(err)
	}
	results := p.Run()
	if r := e.Do("set_line_ending", map[string]any{"value": "lf"}); r.Err != nil {
		t.Fatal(r.Err)
	}
	if err := e.ApplySavePlan(p, results); err != nil {
		t.Fatal(err)
	}
	if !e.Active().Modified() {
		t.Error("mixed-ending normalization was marked saved")
	}
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != "abc\ndef\n" {
		t.Fatalf("normalized file = %q", got)
	}
}

// A key typed while the write is in flight is not in the file, so the status must not
// say "Saved" over a buffer that is modified again.
func TestSavedStatusDoesNotSurviveAnEditThatRacedTheWrite(t *testing.T) {
	t.Parallel()
	e, _ := openFixture(t, Options{}, "abc\n")
	typeText(t, e, "x")
	p, err := e.PlanSave()
	if err != nil {
		t.Fatalf("PlanSave = %v", err)
	}
	results := p.Run()
	typeText(t, e, "Z")
	if err := e.ApplySavePlan(p, results); err != nil {
		t.Fatalf("ApplySavePlan = %v", err)
	}
	if !e.Active().Modified() {
		t.Fatal("setup: the edit did not leave the buffer modified")
	}
	if got := e.Status(); got == "Saved" {
		t.Errorf("status = %q over a modified buffer, want none", got)
	}
}

// Without an edit in between, the save still says "Saved".
func TestSavedStatusAfterACleanWrite(t *testing.T) {
	t.Parallel()
	e, _ := openFixture(t, Options{}, "abc\n")
	typeText(t, e, "x")
	p, err := e.PlanSave()
	if err != nil {
		t.Fatalf("PlanSave = %v", err)
	}
	if err := e.ApplySavePlan(p, p.Run()); err != nil {
		t.Fatalf("ApplySavePlan = %v", err)
	}
	if got := e.Status(); got != "Saved" {
		t.Errorf("status = %q, want Saved", got)
	}
}

func TestUndoWhileSavingTracksTheWrittenVersion(t *testing.T) {
	for _, mode := range []string{"memory", "large"} {
		t.Run(mode, func(t *testing.T) {
			var e *Editor
			if mode == "large" {
				e, _ = openIndexed(t, largeOptions(), lineText(150))
			} else {
				e, _ = openFixture(t, Options{}, "abc\n")
			}
			d := e.Active()
			before := d.Buffer.Text()
			d.Buffer.Insert(buffer.Pos{}, "x")
			plan, err := e.PlanSave()
			if err != nil {
				t.Fatal(err)
			}
			results := plan.Run()
			if _, ok := d.Buffer.Undo(); !ok || d.Buffer.Text() != before {
				t.Fatal("undo did not restore the original text")
			}
			if err := e.ApplySavePlan(plan, results); err != nil {
				t.Fatal(err)
			}
			if readFile(t, d.Path) != "x"+before || !d.Modified() || e.Status() == "Saved" {
				t.Errorf("disk and buffer differ, modified %v, status %q", d.Modified(), e.Status())
			}
			if _, ok := d.Buffer.Redo(); !ok || d.Modified() || d.Buffer.Text() != readFile(t, d.Path) {
				t.Errorf("redo should return to the saved version, modified %v", d.Modified())
			}
		})
	}
}

func TestTypingDuringSaveCanUndoToWrittenText(t *testing.T) {
	e, path := openFixture(t, Options{}, "abc\n")
	d := e.Active()
	d.Buffer.SetClock(func() time.Time { return time.Unix(100, 0) })
	at := d.Buffer.Insert(buffer.Pos{}, "x")
	plan, err := e.PlanSave()
	if err != nil {
		t.Fatal(err)
	}
	d.Buffer.Insert(at, "y")
	if err := e.ApplySavePlan(plan, plan.Run()); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.Buffer.Undo(); !ok || d.Buffer.Text() != readFile(t, path) || d.Modified() {
		t.Fatalf("undo = %q, modified %v, want written text %q", d.Buffer.Text(), d.Modified(), readFile(t, path))
	}
}
