package editorpane

import (
	"testing"

	"github.com/tbxark/gvim/syntax"
)

type cachedDoc struct {
	*fakeDoc
	cache LineLayouts
}

func (d *cachedDoc) LineLayouts() *LineLayouts { return &d.cache }

func TestGeometrySurvivesEditsWithoutRetainingStyles(t *testing.T) {
	d := &cachedDoc{fakeDoc: newDoc("before", "\tlong 行 with wrapped text")}
	p := Pane{Doc: d, Wrap: true}
	frameFor := func(width int) frame {
		f, ok := p.newFrame(width, 6)
		if !ok {
			t.Fatal("no frame")
		}
		return f
	}
	d.spans = map[int][]syntax.Span{1: {{Start: 0, End: 5, Kind: syntax.KindString}}}
	old := frameFor(16).layoutLine(1, true)
	d.lines = []string{"inserted", "edited", d.lines[1]}
	d.spans = map[int][]syntax.Span{2: {{Start: 0, End: 5, Kind: syntax.KindComment}}}
	shifted := frameFor(16).layoutLine(2, true)
	if &old.geom[0] != &shifted.geom[0] {
		t.Fatal("unchanged line was laid out again after insertion")
	}
	if old.cells[0].kind != syntax.KindString || shifted.cells[0].kind != syntax.KindComment {
		t.Fatal("paint attributes leaked between frames")
	}
	if got := frameFor(16).layoutLine(1, false); string(got.raw) != "edited" {
		t.Fatalf("stale line: %q", string(got.raw))
	}
	if got := frameFor(80).layoutLine(2, false); len(got.spans) >= len(shifted.spans) {
		t.Fatal("wrap width change reused stale rows")
	}
	d.lines = d.lines[1:]
	if got := frameFor(16).layoutLine(1, false); &got.geom[0] != &old.geom[0] {
		t.Fatal("lost layout after deletion")
	}
}
