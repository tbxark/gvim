package tui

import (
	"github.com/tbxark/gvim/document"
	"os"
	"path/filepath"
	"strings"
	"testing"

	expanel "github.com/tbxark/gvim/internal/tui/explorer"
)

// asyncOpenEditor is a large editor with the ports that read a file off the update loop.
type asyncOpenEditor struct {
	*largeEditor
	opened int // synchronous OpenFile calls
	loads  int // reads started by LoadFunc
}

func (e *asyncOpenEditor) OpenFile(path string) error {
	e.opened++
	return e.largeEditor.OpenFile(path)
}
func (e *asyncOpenEditor) IsLargePath(path string) bool    { return e.ed.IsLargePath(path) }
func (e *asyncOpenEditor) NeedsAsyncLoad(path string) bool { return e.ed.NeedsAsyncLoad(path) }
func (e *asyncOpenEditor) LoadFunc(path string) func() (*document.Document, error) {
	e.loads++
	return e.ed.LoadFunc(path)
}

func TestOpeningALargeFileReadsItInACommand(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big.txt")
	small := filepath.Join(dir, "small.txt")
	if err := os.WriteFile(big, []byte(strings.Repeat("some line\n", 400)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(small, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	le := newLargeEditor(t)
	ae := &asyncOpenEditor{largeEditor: le}
	m := New(Deps{Editor: ae, Keys: testKeys(), Clock: testClock})
	start(m)

	_, cmd := m.Update(expanel.OpenFileMsg{Path: big})
	if ae.opened != 0 || len(ae.Tabs()) != 0 {
		t.Fatalf("the large file was opened in Update: %d OpenFile calls, %d tabs", ae.opened, len(ae.Tabs()))
	}
	drain(t, m, cmd)
	tabs := ae.Tabs()
	if ae.loads != 1 || len(tabs) != 1 || tabs[0].Path != big {
		t.Fatalf("loads %d, tabs %+v: want the file opened from the command", ae.loads, tabs)
	}

	// A small file still opens in Update, and so does a preview.
	m.Update(expanel.OpenFileMsg{Path: small})
	if ae.opened != 1 || len(ae.Tabs()) != 2 {
		t.Errorf("small file: %d OpenFile calls, %d tabs", ae.opened, len(ae.Tabs()))
	}
}

func TestAFailedAsyncOpenOfALargeFileShowsTheNotice(t *testing.T) {
	dir := t.TempDir()
	latin := filepath.Join(dir, "latin.txt")
	if err := os.WriteFile(latin, []byte(strings.Repeat("caf\xe9\n", 400)), 0o644); err != nil {
		t.Fatal(err)
	}
	ae := &asyncOpenEditor{largeEditor: newLargeEditor(t)}
	m := New(Deps{Editor: ae, Keys: testKeys(), Clock: testClock})
	start(m)
	_, cmd := m.Update(expanel.OpenFileMsg{Path: latin})
	drain(t, m, cmd)
	if !strings.Contains(m.notice, "requires full load") || len(ae.Tabs()) != 0 {
		t.Errorf("notice %q, %d tabs: want the full-load question", m.notice, len(ae.Tabs()))
	}
}

// TestBackgroundOpensActivateOnlyTheNewest is the regression test for reads that end out of
// order: the last file asked for stays the active tab when an older read ends after it, and
// a read that ends after the focus moved does not take the focus back.
func TestBackgroundOpensActivateOnlyTheNewest(t *testing.T) {
	dir := t.TempDir()
	first, second := filepath.Join(dir, "first.txt"), filepath.Join(dir, "second.txt")
	for _, p := range []string{first, second} {
		if err := os.WriteFile(p, []byte(strings.Repeat("some line\n", 400)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ae := &asyncOpenEditor{largeEditor: newLargeEditor(t)}
	m := New(Deps{Editor: ae, Keys: testKeys(), Clock: testClock})
	start(m)

	cmdFirst := m.openFileCmd(first, false, 0, 0)
	cmdSecond := m.openFileCmd(second, false, 0, 0)
	if cmdFirst == nil || cmdSecond == nil {
		t.Fatal("the large files were not read in commands")
	}
	m.explorerFocus = true // the focus moves while the files are read
	m.Update(cmdSecond())
	m.Update(cmdFirst())
	tabs := ae.Tabs()
	if len(tabs) != 2 {
		t.Fatalf("tabs = %+v, want both files open", tabs)
	}
	if i := m.activeTab(); i < 0 || tabs[i].Path != second {
		t.Fatalf("active tab = %d (%+v), want %s, the newest request", i, tabs, second)
	}
	if !m.explorerFocus {
		t.Fatal("a background open took the focus from the explorer")
	}
}
