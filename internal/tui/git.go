package tui

import tea "charm.land/bubbletea/v2"

// gitStatusMsg carries the status letters read for the tree root root. err is set
// when the read failed.
type gitStatusMsg struct {
	root  string
	marks map[string]rune
	err   error
}

// gitRead is the state of the git status read. One read runs at a time: a request while
// one runs sets again, and the read that ends starts one more, so a burst of watcher
// events costs at most two reads, and the results arrive in the order they were read.
type gitRead struct {
	running, again bool
}

// gitCmd returns the command that reads the git status of the tree root, or nil
// when there is no git port or no tree, or a read is already running (it is read again
// when that one ends). The read is done by the port in a command, so Update never
// touches git.
func (m *Model) gitCmd() tea.Cmd {
	g := m.root.ports.Git
	if g == nil || m.tree == nil {
		return nil
	}
	if m.root.git.running {
		m.root.git.again = true
		return nil
	}
	m.root.git.running = true
	dir := m.tree.Root()
	return func() tea.Msg {
		marks, err := g.Marks(dir)
		return gitStatusMsg{root: dir, marks: marks, err: err}
	}
}

// applyGitStatus stores the marks of a read for the current root, and returns the next
// read when one was asked for while this one ran. A read for a root the tree has left
// is dropped. A failed read clears the marks and shows the error in the notice row.
func (m *Model) applyGitStatus(msg gitStatusMsg) tea.Cmd {
	m.root.git.running = false
	var next tea.Cmd
	if m.root.git.again {
		m.root.git.again = false
		next = m.gitCmd()
	}
	if msg.root != m.rootDir() {
		return next
	}
	if msg.err != nil {
		m.root.gitMarks = nil
		m.notice = "git status: " + msg.err.Error()
		return next
	}
	m.root.gitMarks = msg.marks
	return next
}
