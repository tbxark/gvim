package editor

import (
	"github.com/tbxark/gvim/document"
	"os"
	"path/filepath"
	"testing"
)

// openFixture writes content to a new file in a temp dir and opens it in an
// editor built from opts. It returns the editor and the file path.
func openFixture(t *testing.T, opts Options, content string) (*Editor, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "doc.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	e := New(opts)
	if err := e.OpenFile(path); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	return e, path
}

// setTabs replaces the tabs of e with docs. They are added as the editor adds a
// tab, and the MRU history is left empty, so no tab counts as used.
func setTabs(e *Editor, docs ...*document.Document) {
	e.docs = nil
	for _, d := range docs {
		e.addDoc(d)
	}
	e.recent = nil
}

// docWith returns an editor built from opts whose only tab holds text, with
// the caret at the start. Nothing is read from disk.
func docWith(opts Options, text string) *Editor {
	e := New(opts)
	setTabs(e, document.NewDocument("", text))
	e.switchTo(0)
	return e
}
