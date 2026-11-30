package uiadapter

import (
	"testing"

	"github.com/tbxark/gvim/document"
	"github.com/tbxark/gvim/editor"
)

// TestEditorAdapterTabsCarryReadOnly checks the tab list marks a read-only document, so
// the root's strip need not look each tab's document up, and that the active index and the
// tab count agree with the list.
func TestEditorAdapterTabsCarryReadOnly(t *testing.T) {
	ed := editor.New(editor.Options{})
	a := &Editor{ed: ed}
	ro := document.NewDocument("/w/ro.txt", "x")
	ro.SetReadOnly(true)
	a.OpenLoaded(ro)
	a.OpenLoaded(document.NewDocument("/w/rw.txt", "y"))
	tabs := a.Tabs()
	if len(tabs) != 2 || !tabs[0].ReadOnly || tabs[1].ReadOnly {
		t.Fatalf("tabs = %+v, want ro.txt read-only and rw.txt not", tabs)
	}
	if a.ActiveIndex() != 1 || a.TabCount() != 2 {
		t.Fatalf("active = %d, count = %d; want 1, 2", a.ActiveIndex(), a.TabCount())
	}
}
