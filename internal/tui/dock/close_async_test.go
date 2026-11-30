package dock

import "testing"

// TestClosingATabReleasesTheShellInACommand: removing a tab takes it out of the
// dock at once, but its shell is closed by the returned command, because a close
// waits for the child to be reaped and must not block Update.
func TestClosingATabReleasesTheShellInACommand(t *testing.T) {
	t.Parallel()
	a, b := newFakeTerm(), newFakeTerm()
	tabs := identityTabs(t, a, b)
	cmd := tabs.CloseTab()
	if tabs.Count() != 1 {
		t.Fatalf("tabs after close = %d, want 1", tabs.Count())
	}
	if b.closed || cmd == nil {
		t.Fatalf("closed in Update = %v, command = %v; want the close in a command", b.closed, cmd != nil)
	}
	cmd()
	if !b.closed || a.closed {
		t.Fatalf("after the command closed a=%v b=%v; want only b", a.closed, b.closed)
	}
}
