package tui

import (
	"testing"

	"github.com/tbxark/gvim/pluginapi"
	"github.com/tbxark/gvim/search"
	"github.com/tbxark/gvim/theme"
)

// idDoc is a fakeDoc with a buffer id and a text version, as the app adapter's
// documents have.
type idDoc struct {
	*fakeDoc
	id      pluginapi.BufferID
	version uint64
}

func (d *idDoc) BufferID() pluginapi.BufferID { return d.id }
func (d *idDoc) Version() uint64              { return d.version }

// searchCountEditor is a fake editor whose search counts the searches it runs.
type searchCountEditor struct {
	*fakeEditor
	finds int
}

func (e *searchCountEditor) FindMatches(search.Query) ([]search.Match, error) {
	e.finds++
	return nil, nil
}
func (e *searchCountEditor) ReplaceMatch(search.Query, string, search.Match) (string, error) {
	return "", nil
}
func (e *searchCountEditor) ReplaceMatches(search.Query, string) (int, error) { return 0, nil }

// TestActiveDocumentKeyFollowsTheBufferID is the regression test for the state keyed by
// the tab index and the file name: a preview tab replaced by another file of the same
// name, at the same text version, was taken for the same document. Its occurrence pause
// and its find matches carried over to the new file.
func TestActiveDocumentKeyFollowsTheBufferID(t *testing.T) {
	a := &idDoc{fakeDoc: &fakeDoc{lines: []string{"x"}}, id: 1}
	b := &idDoc{fakeDoc: &fakeDoc{lines: []string{"x"}}, id: 2}
	ed := &searchCountEditor{fakeEditor: newFakeEditor("x")}
	ed.docAlt = a
	m := New(Deps{Editor: ed, Keys: testKeys(), Theme: theme.Theme{}, Clock: testClock})

	cases := []struct {
		name string
		run  func(t *testing.T)
	}{
		{"occurrence pause", func(t *testing.T) {
			m.trackOccurrences()
			a.version++ // an edit pauses the highlight for a
			m.trackOccurrences()
			if !m.occurrencesOff(a) {
				t.Fatal("the edit did not pause the highlight")
			}
			ed.docAlt = b // the preview tab now shows b, at version 0
			m.trackOccurrences()
			if m.occurrencesOff(b) {
				t.Fatal("the pause of a carried over to b")
			}
		}},
		{"find matches", func(t *testing.T) {
			ed.docAlt = a
			a.version = 0
			q := search.Query{Text: "x"}
			h := findHost{m: m}
			_, _ = m.cachedFindMatches(h, a, q)
			_, _ = m.cachedFindMatches(h, a, q)
			if ed.finds != 1 {
				t.Fatalf("%d searches for the same document, want 1", ed.finds)
			}
			ed.docAlt = b
			_, _ = m.cachedFindMatches(h, b, q)
			if ed.finds != 2 {
				t.Fatalf("%d searches after the document changed, want 2: the matches of a were reused", ed.finds)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, c.run)
	}
}
