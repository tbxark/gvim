package tui

// The extract-terminal-tab surface: the workspace layer (app) captures the active
// dock tab's saved record, moves it into a target workspace's terminal record and
// closes this dock tab. No PTY crosses the workspace boundary: the target restores
// the record and revives it on the first dive (docs/terminal.md, docs/ui.md).

import (
	"github.com/tbxark/gvim/internal/terminal"
	"github.com/tbxark/gvim/internal/tui/dock"
)

// ActiveTerminalTab returns the active dock tab's saved record and stable id, or
// false when the dock has no tab. It runs on the UI goroutine; the record carries
// the transcript, the launch/resume argv, the live flag and the styled screen
// snapshot.
func (m *Model) ActiveTerminalTab() (terminal.SavedTab, uint64, bool) {
	return m.dock.ActiveSavedTab()
}

// AppendRestoredTerminalTab appends a saved tab to this dock without running
// anything, for a terminal tab extracted from another workspace. It reports false
// when the record is empty. The tab revives on the user's first dive into it; the
// current tabs and active tab are unchanged.
func (m *Model) AppendRestoredTerminalTab(tab terminal.SavedTab) bool {
	if len(tab.Rows) == 0 && len(tab.LaunchArgv) == 0 && tab.Cwd == "" && tab.Name == "" {
		return false
	}
	m.dock.AppendRestoredTab(tab)
	return true
}

// TerminalTabRefs returns every dock tab as an extract-picker reference.
func (m *Model) TerminalTabRefs() []dock.TabRef { return m.dock.TabRefs() }

// TerminalTabState returns the saved record of the dock tab with the stable id, for
// the mixed extract action's capture on the UI goroutine.
func (m *Model) TerminalTabState(id uint64) (terminal.SavedTab, bool) {
	return m.dock.SavedTabByID(id)
}

// CloseTerminalTabForExtract force-closes the dock tab with the stable id, without
// asking: the extract action already wrote the tab's record into the target
// workspace, so closing stops the source shell and drops nothing. A tab that closed
// meanwhile reports false; no other tab is ever closed in its place. The tab leaves
// the dock at once; release stops its shell, which waits for the child to be
// reaped, so the caller runs it off the UI goroutine.
func (m *Model) CloseTerminalTabForExtract(id uint64) (release func(), ok bool) {
	cmd, ok := m.dock.CloseTabForExtract(id)
	return func() {
		if cmd != nil {
			cmd()
		}
	}, ok
}
