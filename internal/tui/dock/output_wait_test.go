package dock

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// msgPump runs commands the way the program does, each in its own goroutine
// (looking into batches), and collects their messages. A wait that blocks keeps
// running and can still deliver later; the test closes its channels.
type msgPump struct{ ch chan tea.Msg }

func newMsgPump() *msgPump { return &msgPump{ch: make(chan tea.Msg, 64)} }

func (m *msgPump) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				m.run(c)
			}
			return
		}
		m.ch <- msg
	}()
}

// drain returns the messages that arrive within d.
func (m *msgPump) drain(d time.Duration) []tea.Msg {
	var out []tea.Msg
	deadline := time.After(d)
	for {
		select {
		case msg := <-m.ch:
			out = append(out, msg)
		case <-deadline:
			return out
		}
	}
}

// syncRound runs one Sync of tabs, applies the messages that arrive within d and
// returns the generations of the output messages among them.
func (m *msgPump) syncRound(tabs *Tabs, d time.Duration) map[int]bool {
	m.run(tabs.Sync())
	gens := make(map[int]bool)
	for _, msg := range m.drain(d) {
		if o, ok := msg.(outputMsg); ok {
			gens[o.gen] = true
		}
		tabs.Update(msg)
	}
	return gens
}

// TestOnlyTheShownTabWaitsForOutput: a background tab, or every tab of a hidden
// dock, watches only its exit, so its output does not wake the UI for a frame that
// does not show it; the output wait is armed again when the tab is shown, and the
// change it missed is still pending then.
func TestOnlyTheShownTabWaitsForOutput(t *testing.T) {
	t.Parallel()
	a, b := newFakeTerm(), newFakeTerm()
	tabs := identityTabs(t, a, b)
	t.Cleanup(func() { close(a.done); close(b.done) })
	if tabs.ActiveIndex() != 1 || !tabs.Open() {
		t.Fatalf("active = %d open = %v, want the second tab shown", tabs.ActiveIndex(), tabs.Open())
	}
	genA, genB := tabs.tabs[0].gen, tabs.tabs[1].gen
	pump := newMsgPump()
	const d = 200 * time.Millisecond

	if gens := pump.syncRound(tabs, d); gens[genA] || !gens[genB] {
		t.Fatalf("output waits answered for gens %v; want only the active tab's %d", gens, genB)
	}

	// Hidden: the active tab's next change does not wake the UI either.
	b.updates <- struct{}{}
	tabs.Hide()
	if gens := pump.syncRound(tabs, d); len(gens) != 0 {
		t.Fatalf("a hidden dock waited for output: gens %v", gens)
	}

	// Shown again on the first tab: its exit-only wait ends, the output wait is
	// armed and the change it missed arrives at once; the second tab stays quiet.
	tabs.SetActive(0)
	pump.run(tabs.Show())
	gens := make(map[int]bool)
	for range 2 {
		for g := range pump.syncRound(tabs, d) {
			gens[g] = true
		}
	}
	if !gens[genA] || gens[genB] {
		t.Fatalf("output waits answered for gens %v; want only the newly active tab's %d", gens, genA)
	}
}
