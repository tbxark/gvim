package tui

import (
	"errors"
	"testing"

	"github.com/tbxark/gvim/document"
	expanel "github.com/tbxark/gvim/internal/tui/explorer"
	"github.com/tbxark/gvim/theme"
)

// remoteStartupEditor is a fake editor with the asynchronous (large-file) open path and
// the remote path classifier: LoadFunc fails or succeeds on demand and OpenLoaded records
// what the root opened. The synchronous file methods are inert, so a test can prove the
// startup open only went through the async path.
type remoteStartupEditor struct {
	*fakeEditor
	loadErr   error
	loads     int
	opened    *document.Document
	previewed *document.Document // the document OpenLoadedPreview opened
	syncOpens int                // OpenFile and OpenPreview calls, which would read on the update loop
	line, col int
}

func newRemoteStartupEditor() *remoteStartupEditor {
	return &remoteStartupEditor{fakeEditor: newFakeEditor("local")}
}

func (e *remoteStartupEditor) LoadFunc(path string) func() (*document.Document, error) {
	return func() (*document.Document, error) {
		e.loads++
		if e.loadErr != nil {
			return nil, e.loadErr
		}
		return document.NewDocument(path, "remote text"), nil
	}
}

func (e *remoteStartupEditor) OpenLoaded(d *document.Document) { e.opened = d }

func (e *remoteStartupEditor) OpenLoadedPreview(d *document.Document) { e.previewed = d }

func (e *remoteStartupEditor) IsLargePath(string) bool { return false }

func (e *remoteStartupEditor) NeedsAsyncLoad(string) bool { return true }

func (e *remoteStartupEditor) OpenFile(string) error { e.syncOpens++; return nil }

func (e *remoteStartupEditor) OpenPreview(string) error { e.syncOpens++; return nil }

func (e *remoteStartupEditor) GotoLine(line, col int) error {
	e.line, e.col = line, col
	return nil
}

// startupModel builds a model whose first command opens a remote file.
func startupModel(e *remoteStartupEditor) *Model {
	return New(Deps{Editor: e, StartupOpen: "/remote/a.txt", Theme: theme.Theme{}, Clock: testClock, Keys: fakeKeymap{}})
}

func TestStartupOpenUsesRequestedPositionAfterRetry(t *testing.T) {
	e := newRemoteStartupEditor()
	m := New(Deps{Editor: e, StartupOpen: "/remote/a.txt", StartupLine: 3, StartupCol: 5, Theme: theme.Theme{}, Clock: testClock, Keys: fakeKeymap{}})
	e.loadErr = errors.New("disconnected")
	m.Update(m.startupOpenCmd()())
	e.loadErr = nil
	_, retry := m.Update(authorityReconnectedMsg{})
	if retry == nil {
		t.Fatal("reconnect did not retry")
	}
	m.Update(retry())
	if e.opened == nil || e.line != 3 || e.col != 5 {
		t.Fatalf("open = %v, position = %d:%d; want opened at 3:5", e.opened, e.line, e.col)
	}
}

// TestStartupOpenRetriesAfterReconnect checks the remote startup-open path: a load failure
// while the authority is down is a notice (never a local empty buffer), repeated failed
// reconnects keep the open pending, and the first successful reconnect retries exactly
// once and opens the document.
func TestStartupOpenRetriesAfterReconnect(t *testing.T) {
	e := newRemoteStartupEditor()
	m := startupModel(e)
	if !m.startupPending {
		t.Fatal("the startup open is not pending")
	}
	// Before any connection the first command runs and fails: notice only.
	e.loadErr = errors.New("SSH: connection is down")
	cmd := m.startupOpenCmd()
	if cmd == nil {
		t.Fatal("no startup command was scheduled")
	}
	m.Update(cmd())
	if e.opened != nil {
		t.Fatal("a failed startup open opened a document")
	}
	if m.notice == "" {
		t.Fatal("a failed startup open left no notice")
	}
	if !m.startupPending {
		t.Fatal("a failed startup open stopped being retryable")
	}
	// A failed reconnect does not attempt the open.
	loads := e.loads
	if _, retry := m.Update(authorityReconnectedMsg{err: errors.New("dial failed")}); retry != nil {
		t.Fatal("a failed reconnect retried the open")
	}
	if e.loads != loads {
		t.Fatal("a failed reconnect ran the loader")
	}
	// Repeated failures keep the open pending.
	e.loadErr = errors.New("still down")
	if _, retry := m.Update(authorityReconnectedMsg{err: errors.New("dial failed again")}); retry != nil {
		t.Fatal("a repeated failed reconnect retried the open")
	}
	if !m.startupPending {
		t.Fatal("repeated failed reconnects dropped the retry")
	}
	// The first successful reconnect retries the open, off the update loop.
	e.loadErr = nil
	_, retry := m.Update(authorityReconnectedMsg{})
	if retry == nil {
		t.Fatal("a successful reconnect did not retry the startup open")
	}
	m.Update(retry())
	if e.opened == nil {
		t.Fatal("the retried startup open did not open the document")
	}
	if e.opened.Path != "/remote/a.txt" {
		t.Fatalf("opened %q, want the remote startup path", e.opened.Path)
	}
	if m.startupPending {
		t.Fatal("a successful open stayed pending")
	}
	if m.notice != "" {
		t.Fatalf("notice after a successful retry = %q", m.notice)
	}
	// A further reconnect does not re-open (the retry is done).
	opened := e.opened
	loads = e.loads
	if _, again := m.Update(authorityReconnectedMsg{}); again != nil {
		t.Fatal("a reconnect after a successful startup open retried it again")
	}
	if e.opened != opened || e.loads != loads {
		t.Fatal("a later reconnect re-ran the startup open")
	}
}

// TestRemotePreviewReadsInACommand is the regression test for an explorer click on a file
// of a remote workspace: the remote check made every file look large, so the preview said
// "Large file: open it to load". The preview is read in a command and opened in the
// preview tab, and the explorer keeps the focus.
func TestRemotePreviewReadsInACommand(t *testing.T) {
	e := newRemoteStartupEditor()
	m := New(Deps{Editor: e, Theme: theme.Theme{}, Clock: testClock, Keys: fakeKeymap{}})
	m.explorerFocus = true
	_, cmd := m.Update(expanel.OpenFileMsg{Path: "/remote/b.txt", Preview: true})
	if cmd == nil || e.syncOpens != 0 {
		t.Fatalf("cmd = %v, sync opens = %d: want the read in a command", cmd != nil, e.syncOpens)
	}
	drain(t, m, cmd)
	if e.previewed == nil || e.previewed.Path != "/remote/b.txt" || e.opened != nil {
		t.Fatalf("previewed = %v, opened = %v: want the file in the preview tab", e.previewed, e.opened)
	}
	if !m.explorerFocus {
		t.Fatal("the preview took the focus from the explorer")
	}
}

// TestRemoteCompareAsksToOpenFirst checks Compare Files with a remote file that is not
// open: it is not called too large, and nothing is read on the update loop.
func TestRemoteCompareAsksToOpenFirst(t *testing.T) {
	e := newRemoteStartupEditor()
	m := New(Deps{Editor: e, Theme: theme.Theme{}, Clock: testClock, Keys: fakeKeymap{}})
	m.compareFiles("/remote/x.txt", "/remote/y.txt")
	if m.notice != "Compare: open x.txt first" || e.syncOpens != 0 {
		t.Fatalf("notice = %q, sync opens = %d; want the open-first notice and no read", m.notice, e.syncOpens)
	}
}
