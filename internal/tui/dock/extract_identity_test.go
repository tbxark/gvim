package dock

import "testing"

// TestExtractRefSurvivesAnotherTabClosing: the extract picker captures a
// default-named tab; another tab closes before the extract closes its source. The
// extract must close the captured tab's shell, never the tab that shifted into its
// slot, and a reference to a tab that is gone closes nothing.
func TestExtractRefSurvivesAnotherTabClosing(t *testing.T) {
	t.Parallel()
	a, b, c := newFakeTerm(), newFakeTerm(), newFakeTerm()
	tabs := identityTabs(t, a, b, c)
	ref := tabs.TabRefs()[1] // b, default name ""
	tabs.removeAt(0)         // a closes: c shifts into b's old slot
	if _, ok := tabs.SavedTabByID(ref.ID); !ok {
		t.Fatal("the captured tab's record is not found by id")
	}
	release, ok := tabs.CloseTabForExtract(ref.ID)
	if !ok || release == nil {
		t.Fatal("the captured tab was not closed")
	}
	release()
	if !b.closed || c.closed {
		t.Fatalf("closed b=%v c=%v; want the captured tab b closed and c running", b.closed, c.closed)
	}
	if _, ok := tabs.CloseTabForExtract(ref.ID); ok || tabs.Count() != 1 {
		t.Fatalf("a stale id closed a tab: count = %d", tabs.Count())
	}
	if _, ok := tabs.SavedTabByID(ref.ID); ok {
		t.Fatal("a stale id still resolves to a record")
	}
}
