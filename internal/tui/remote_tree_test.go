package tui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/tbxark/gvim/explorer"
)

// fakeRemoteLoader is an in-memory RemoteDirLoader: the map is the remote host, every
// call is recorded, and a configured error fails the batch.
type fakeRemoteLoader struct {
	mu     sync.Mutex
	dirs   map[string][]RemoteDirEntry
	calls  [][]string
	err    error
	notice string
}

func (l *fakeRemoteLoader) set(dir string, entries ...RemoteDirEntry) *fakeRemoteLoader {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.dirs == nil {
		l.dirs = map[string][]RemoteDirEntry{}
	}
	l.dirs[dir] = entries
	return l
}

func (l *fakeRemoteLoader) ReadDirs(_ context.Context, dirs []string) (map[string][]RemoteDirEntry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, append([]string(nil), dirs...))
	if l.err != nil {
		return nil, l.err
	}
	out := make(map[string][]RemoteDirEntry, len(dirs))
	for _, d := range dirs {
		if e, ok := l.dirs[d]; ok {
			out[d] = append([]RemoteDirEntry(nil), e...)
		}
	}
	return out, nil
}

// TakeNotice implements the optional load-notice surface the tree forwards to the root.
func (l *fakeRemoteLoader) TakeNotice() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	notice := l.notice
	l.notice = ""
	return notice
}

func (l *fakeRemoteLoader) callCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.calls)
}

func remoteTreeTestLoader() *fakeRemoteLoader {
	return (&fakeRemoteLoader{}).
		set("/srv/proj",
			RemoteDirEntry{Name: "cmd", IsDir: true},
			RemoteDirEntry{Name: "main.go"},
			RemoteDirEntry{Name: ".hidden.go", Hidden: true}).
		set("/srv/proj/cmd", RemoteDirEntry{Name: "app.go"})
}

func remoteRowNames(rows []explorer.Row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Name
	}
	return out
}

func wantRemoteRows(t *testing.T, tree *RemoteExplorerTree, want ...string) {
	t.Helper()
	got := remoteRowNames(tree.Rows())
	if len(got) != len(want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("rows = %v, want %v", got, want)
		}
	}
}

// TestRemoteTreeStartsWithOnlyTheRoot checks the tree reads nothing before the first
// command: the root row is visible, no loader call has happened.
func TestRemoteTreeStartsWithOnlyTheRoot(t *testing.T) {
	loader := remoteTreeTestLoader()
	tree := NewRemoteExplorerTree("/srv/proj", loader)
	wantRemoteRows(t, tree, "proj")
	if loader.callCount() != 0 {
		t.Fatalf("the tree listed %d directories before any command", loader.callCount())
	}
	if sel, ok := tree.Selected(); !ok || sel.Path != "/srv/proj" {
		t.Fatalf("selection = %+v, want the root", sel)
	}
}

// TestRemoteTreeToggleLoadsInTheCommand checks a toggle returns a command and does no
// remote read until the command runs; the listing then shows the directory expanded,
// directories first, with hidden entries filtered until the toggle is on.
func TestRemoteTreeToggleLoadsInTheCommand(t *testing.T) {
	loader := remoteTreeTestLoader()
	tree := NewRemoteExplorerTree("/srv/proj", loader)
	cmd := tree.ToggleCmd("/srv/proj")
	if cmd == nil {
		t.Fatal("ToggleCmd returned no command for an unloaded directory")
	}
	if loader.callCount() != 0 {
		t.Fatalf("the toggle read %d directories on the update loop", loader.callCount())
	}
	msg, ok := cmd().(remoteTreeToggleMsg)
	if !ok {
		t.Fatalf("toggle command returned %T", cmd())
	}
	if err := tree.applyToggle(msg); err != nil {
		t.Fatalf("applyToggle: %v", err)
	}
	if loader.callCount() != 1 {
		t.Fatalf("loader calls = %d, want one", loader.callCount())
	}
	wantRemoteRows(t, tree, "proj", "cmd", "main.go")
	tree.SetShowHidden(true)
	wantRemoteRows(t, tree, "proj", "cmd", ".hidden.go", "main.go")
	// An already loaded directory toggles without a command and without a read.
	if cmd := tree.ToggleCmd("/srv/proj"); cmd != nil {
		t.Fatalf("toggling a loaded directory returned a command")
	}
	wantRemoteRows(t, tree, "proj")
	if loader.callCount() != 1 {
		t.Fatalf("collapsing read the directory again: %d calls", loader.callCount())
	}
}

// TestRemoteTreeNaturalOrder checks the rows follow the local tree: directories first,
// names naturally (chapter-2 before chapter-10), case-insensitively.
func TestRemoteTreeNaturalOrder(t *testing.T) {
	loader := (&fakeRemoteLoader{}).set("/r",
		RemoteDirEntry{Name: "chapter-10.md"},
		RemoteDirEntry{Name: "chapter-2.md"},
		RemoteDirEntry{Name: "Zoo", IsDir: true},
		RemoteDirEntry{Name: "alpha", IsDir: true},
	)
	tree := NewRemoteExplorerTree("/r", loader)
	applyRemoteInitial(t, tree)
	wantRemoteRows(t, tree, "r", "alpha", "Zoo", "chapter-2.md", "chapter-10.md")
}

// TestRemoteTreeBreaksNumericTiesLikeTheLocalTree checks equal numbers with
// different spellings sort the shorter one first ("v1" before "v01"), as the local
// tree does.
func TestRemoteTreeBreaksNumericTiesLikeTheLocalTree(t *testing.T) {
	loader := (&fakeRemoteLoader{}).set("/r",
		RemoteDirEntry{Name: "v01.md"},
		RemoteDirEntry{Name: "v1.md"},
	)
	tree := NewRemoteExplorerTree("/r", loader)
	applyRemoteInitial(t, tree)
	wantRemoteRows(t, tree, "r", "v1.md", "v01.md")
}

// TestRemoteTreeNeverListsGitDir checks the repository metadata directory has no
// row even with Show Hidden Files on, as the local tree's listing drops it: it
// is never cached, so it cannot be expanded.
func TestRemoteTreeNeverListsGitDir(t *testing.T) {
	loader := (&fakeRemoteLoader{}).set("/r",
		RemoteDirEntry{Name: ".git", IsDir: true, Hidden: true},
		RemoteDirEntry{Name: ".env", Hidden: true},
		RemoteDirEntry{Name: "a.go"},
	)
	tree := NewRemoteExplorerTree("/r", loader)
	applyRemoteInitial(t, tree)
	tree.SetShowHidden(true)
	wantRemoteRows(t, tree, "r", ".env", "a.go")
	if cmd := tree.ToggleCmd("/r/.git"); cmd != nil {
		t.Fatal("ToggleCmd listed the repository metadata directory")
	}
}

// applyRemoteInitial runs the initial reload command and applies it.
func applyRemoteInitial(t *testing.T, tree *RemoteExplorerTree) {
	t.Helper()
	cmd := tree.ReloadCmd("")
	if cmd == nil {
		t.Fatal("ReloadCmd returned no command")
	}
	msg, ok := cmd().(remoteTreeLoadedMsg)
	if !ok {
		t.Fatalf("reload command returned %T", cmd())
	}
	if err := tree.ApplyReload(msg); err != nil {
		t.Fatalf("ApplyReload: %v", err)
	}
}

// TestRemoteTreeStaleToggleIsDropped checks a toggle result from before a newer reload is
// thrown away, so a slow expansion cannot overwrite the fresh tree.
func TestRemoteTreeStaleToggleIsDropped(t *testing.T) {
	loader := remoteTreeTestLoader()
	tree := NewRemoteExplorerTree("/srv/proj", loader)
	staleToggle := tree.ToggleCmd("/srv/proj")
	reload := tree.ReloadCmd("")
	if reload == nil {
		t.Fatal("ReloadCmd returned no command")
	}
	toggleMsg := staleToggle().(remoteTreeToggleMsg)
	reloadMsg := reload().(remoteTreeLoadedMsg)
	// The reload's result is newer: applying the old toggle first or after must not
	// change the rows beyond the reload's listing.
	if err := tree.ApplyReload(reloadMsg); err != nil {
		t.Fatalf("ApplyReload: %v", err)
	}
	if err := tree.applyToggle(toggleMsg); err != nil {
		t.Fatalf("stale toggle error = %v, want it dropped", err)
	}
	wantRemoteRows(t, tree, "proj", "cmd", "main.go")
}

// TestRemoteTreeToggleDuringReloadKeepsTheReload checks a folder expanded while a
// reload is in flight does not make the reload's result look stale.
func TestRemoteTreeToggleDuringReloadKeepsTheReload(t *testing.T) {
	loader := remoteTreeTestLoader()
	tree := NewRemoteExplorerTree("/srv/proj", loader)
	applyRemoteInitial(t, tree)
	loader.set("/srv/proj", RemoteDirEntry{Name: "cmd", IsDir: true}, RemoteDirEntry{Name: "new.go"})
	reload := tree.ReloadCmd("")
	toggle := tree.ToggleCmd("/srv/proj/cmd")
	if err := tree.ApplyReload(reload().(remoteTreeLoadedMsg)); err != nil {
		t.Fatalf("ApplyReload: %v", err)
	}
	if err := tree.applyToggle(toggle().(remoteTreeToggleMsg)); err != nil {
		t.Fatalf("applyToggle: %v", err)
	}
	wantRemoteRows(t, tree, "proj", "cmd", "app.go", "new.go")
}

// TestRemoteTreeReloadPrunesAndKeepsExpansion checks a reload drops entries that are
// gone, keeps the loaded subdirectory and its expansion.
func TestRemoteTreeReloadPrunesAndKeepsExpansion(t *testing.T) {
	loader := remoteTreeTestLoader()
	tree := NewRemoteExplorerTree("/srv/proj", loader)
	applyRemoteInitial(t, tree)
	openCmd := tree.ToggleCmd("/srv/proj/cmd")
	if err := tree.applyToggle(openCmd().(remoteTreeToggleMsg)); err != nil {
		t.Fatalf("toggle cmd: %v", err)
	}
	wantRemoteRows(t, tree, "proj", "cmd", "app.go", "main.go")
	// The remote side removes main.go; a reload lists the loaded directories, so the
	// removed entry goes and cmd stays expanded.
	loader.set("/srv/proj", RemoteDirEntry{Name: "cmd", IsDir: true}).set("/srv/proj/cmd", RemoteDirEntry{Name: "app.go"})
	applyRemoteInitial(t, tree)
	wantRemoteRows(t, tree, "proj", "cmd", "app.go")
}

// TestRemoteTreeErrorAndRetry checks a failed listing is returned once (the root shows
// it) and a later successful reload recovers the tree.
func TestRemoteTreeErrorAndRetry(t *testing.T) {
	loader := remoteTreeTestLoader()
	tree := NewRemoteExplorerTree("/srv/proj", loader)
	loader.mu.Lock()
	loader.err = ErrRemoteExplorerDisconnected
	loader.mu.Unlock()
	msg := tree.ReloadCmd("")().(remoteTreeLoadedMsg)
	if err := tree.ApplyReload(msg); !errors.Is(err, ErrRemoteExplorerDisconnected) {
		t.Fatalf("reload error = %v, want the disconnected error", err)
	}
	loader.mu.Lock()
	loader.err = nil
	loader.mu.Unlock()
	applyRemoteInitial(t, tree)
	wantRemoteRows(t, tree, "proj", "cmd", "main.go")
}

// TestRemoteTreeReveal checks a loaded reveal selects the row and an unloaded one is a
// not-found so the root reloads the waypoints and reveals it in the new listing.
func TestRemoteTreeReveal(t *testing.T) {
	loader := remoteTreeTestLoader()
	tree := NewRemoteExplorerTree("/srv/proj", loader)
	applyRemoteInitial(t, tree)
	if err := tree.RevealLoaded("/srv/proj/main.go"); err != nil {
		t.Fatalf("RevealLoaded loaded path: %v", err)
	}
	if sel, _ := tree.Selected(); sel.Path != "/srv/proj/main.go" {
		t.Fatalf("selection = %q, want the revealed file", sel.Path)
	}
	if err := tree.RevealLoaded("/srv/proj/deep/x.go"); !errors.Is(err, explorer.ErrNotFound) {
		t.Fatalf("RevealLoaded unloaded path = %v, want not found", err)
	}
	// The remote side now has deep/x.go: the root listing names the new directory, and
	// the waypoint listing loads it so the reveal can select the file.
	loader.set("/srv/proj",
		RemoteDirEntry{Name: "cmd", IsDir: true},
		RemoteDirEntry{Name: "main.go"},
		RemoteDirEntry{Name: "deep", IsDir: true},
	).set("/srv/proj/deep", RemoteDirEntry{Name: "x.go"})
	cmd := tree.ReloadCmd("/srv/proj/deep/x.go")
	apply := cmd().(remoteTreeLoadedMsg)
	if err := tree.ApplyReload(apply); err != nil {
		t.Fatalf("ApplyReload: %v", err)
	}
	wantRemoteRows(t, tree, "proj", "cmd", "deep", "x.go", "main.go")
	if sel, _ := tree.Selected(); sel.Path != "/srv/proj/deep/x.go" {
		t.Fatalf("selection = %q, want the revealed deep file", sel.Path)
	}
}

// TestRemoteTreeWriteCapabilities checks the remote tree's ignored-entry setting
// round-trips.
func TestRemoteTreeWriteCapabilities(t *testing.T) {
	tree := NewRemoteExplorerTree("/srv/proj", remoteTreeTestLoader())
	if !tree.ShowIgnored() {
		t.Fatal("the remote tree hides ignored entries by default")
	}
	tree.SetShowIgnored(true)
	if !tree.ShowIgnored() {
		t.Fatal("SetShowIgnored did not include the ignored entries")
	}
	tree.SetShowIgnored(false)
	if tree.ShowIgnored() {
		t.Fatal("SetShowIgnored did not hide the ignored entries again")
	}
}

// TestRemoteTreeDimsIgnoredRows checks the loader's Ignored flag dims rows by
// default and the hide-ignored toggle removes them, as the local tree does.
func TestRemoteTreeDimsIgnoredRows(t *testing.T) {
	loader := (&fakeRemoteLoader{}).set("/srv/proj",
		RemoteDirEntry{Name: "a.go"},
		RemoteDirEntry{Name: "b.log", Ignored: true},
	)
	tree := NewRemoteExplorerTree("/srv/proj", loader)
	applyRemoteInitial(t, tree)
	wantRemoteRows(t, tree, "proj", "a.go", "b.log")
	for _, r := range tree.Rows() {
		if r.Name == "b.log" && !r.Ignored {
			t.Fatalf("b.log row = %+v, want the ignored mark", r)
		}
	}
	tree.SetShowIgnored(false)
	wantRemoteRows(t, tree, "proj", "a.go")
	tree.SetShowIgnored(true)
	wantRemoteRows(t, tree, "proj", "a.go", "b.log")
}

// TestRemoteTreeTakeLoadNotice checks a degraded load/watch notice is handed to the root
// once.
func TestRemoteTreeTakeLoadNotice(t *testing.T) {
	loader := remoteTreeTestLoader()
	tree := NewRemoteExplorerTree("/srv/proj", loader)
	loader.mu.Lock()
	loader.notice = "remote directory watching is not supported by this backend; refresh manually (Ctrl+R)"
	loader.mu.Unlock()
	if got := tree.TakeLoadNotice(); !strings.Contains(got, "not supported by this backend") {
		t.Fatalf("notice = %q", got)
	}
	if got := tree.TakeLoadNotice(); got != "" {
		t.Fatalf("the notice repeated: %q", got)
	}
}

// TestRemoteTreeErrorNotice checks the notice text names the disconnected workspace.
func TestRemoteTreeErrorNotice(t *testing.T) {
	if got := noticeRemoteExplorerError(ErrRemoteExplorerDisconnected); got != ErrRemoteExplorerDisconnected.Error() {
		t.Fatalf("notice = %q, want the disconnected notice", got)
	}
	if got := noticeRemoteExplorerError(errors.New("boom")); got != "boom" {
		t.Fatalf("notice = %q, want the error text", got)
	}
}

// TestRemoteTreeRowsAreCachedUntilTheTreeChanges checks the row cache: repeated reads share
// one flattening, and each change that moves the rows (a toggle, the hidden filter, a new
// listing) is seen by the next read.
func TestRemoteTreeRowsAreCachedUntilTheTreeChanges(t *testing.T) {
	loader := remoteTreeTestLoader()
	tree := NewRemoteExplorerTree("/srv/proj", loader)
	msg, _ := tree.ToggleCmd("/srv/proj")().(remoteTreeToggleMsg)
	if err := tree.applyToggle(msg); err != nil {
		t.Fatalf("applyToggle: %v", err)
	}
	first := tree.Rows()
	if again := tree.Rows(); &first[0] != &again[0] {
		t.Fatal("a second read rebuilt the rows")
	}
	tree.SetShowHidden(true)
	if got := tree.Rows(); len(got) != len(first)+1 {
		t.Fatalf("rows after showing hidden = %d, want %d", len(got), len(first)+1)
	}
	if cmd := tree.ToggleCmd("/srv/proj"); cmd != nil {
		t.Fatal("a loaded directory toggled through a command")
	}
	wantRemoteRows(t, tree, "proj")
	tree.ToggleCmd("/srv/proj")
	wantRemoteRows(t, tree, "proj", "cmd", ".hidden.go", "main.go")
	loader.set("/srv/proj", RemoteDirEntry{Name: "only.go"})
	reload, _ := tree.ReloadCmd("")().(remoteTreeLoadedMsg)
	if err := tree.ApplyReload(reload); err != nil {
		t.Fatalf("ApplyReload: %v", err)
	}
	wantRemoteRows(t, tree, "proj", "only.go")
}
