package tui

import "testing"

// TestDockKeyboardClosedNeedsNoLayout: dockKeyboard runs several times per key, so
// a closed dock answers false without building the frame layout (which allocates).
func TestDockKeyboardClosedNeedsNoLayout(t *testing.T) {
	m := newDockModel(t, newFakeEditor("hello"), DockPorts{Starter: newFakeStarter()})
	if m.dock.Open() {
		t.Fatal("the dock is open before it was shown")
	}
	if m.dockKeyboard() {
		t.Fatal("a closed dock takes the keys")
	}
	if allocs := testing.AllocsPerRun(20, func() { m.dockKeyboard() }); allocs != 0 {
		t.Fatalf("dockKeyboard with the dock closed allocates %v times per call, want 0 (no layout)", allocs)
	}
}
