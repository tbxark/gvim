package editor

import (
	"errors"
	"fmt"
	"github.com/tbxark/gvim/document"
	"path/filepath"
	"strings"

	"github.com/tbxark/gvim/buffer"
	"slices"
	"time"
)

// ErrUnknownAction is returned by Do for an action name the editor does not implement.
var ErrUnknownAction = errors.New("unknown action")

// ErrUnsaved is returned by close_tab, CloseTab and quit when a buffer has
// unsaved edits. Pass the argument force=true to discard them.
var ErrUnsaved = errors.New("unsaved changes")

// ErrQuitNeedsConfirm is returned by the quit action when Options.ConfirmQuit is set
// and no tab has unsaved edits: the caller asks the user, then quits with force=true.
var ErrQuitNeedsConfirm = errors.New("quit needs confirmation")

// ErrNoDocument is returned by Do and by the document methods when no tab is
// open (Empty reports true). The status message says the same.
var ErrNoDocument = errors.New("no open document")

// Options configures a new Editor.
type Options struct {
	// Rows and Cols give the size of the editor pane. Zero values use 24 and 80.
	Rows, Cols int
	// Empty starts the editor with no open document, which is the state of
	// gvim started without files. The UI then shows its welcome screen.
	Empty bool
	// UseTabs makes Tab insert a literal tab. When it is false, Tab inserts
	// TabSize spaces, and Shift+Tab removes one indent unit. The zero value is false, so a zero Options inserts
	// spaces. The app should set UseTabs to the inverse of insert_spaces.
	UseTabs bool
	// TabSize is the columns per tab stop, and the width of one indent unit
	// when UseTabs is false. Zero means 4.
	TabSize int
	// AutoIndent makes insert_newline indent the new line like the caret line, one
	// level deeper after a line that ends in { [ ( or :, and makes a typed closing
	// bracket re-indent its line. The zero value keeps the line start empty.
	AutoIndent bool
	// TrimTrailingWhitespace strips trailing spaces and tabs from every line on
	// save. The buffer is changed to match, as one undo step.
	TrimTrailingWhitespace bool
	// EnsureFinalNewline ends the saved text with a line break, and the buffer
	// gets it too. An empty text stays empty.
	EnsureFinalNewline bool
	// DefaultLineEnding is "LF" or "CRLF" for a document that has no file to
	// read the ending from. Empty means "LF".
	DefaultLineEnding string
	// AutoSaveInterval is how often AutoSave saves the modified documents. Zero
	// or a negative value turns auto-save off. See AutoSaveDue.
	AutoSaveInterval time.Duration
	// Root is the workspace root that copy_relative_file_path measures from. Empty
	// means no root is known, and the relative copy then gives the absolute path.
	Root string
	// FileAccess is the file I/O seam of documents this editor opens: nil means the
	// local filesystem, non-nil means every read, stat and save goes through it (a
	// remote authority). The app installs it with SetFileAccess once a remote slot is
	// connected, before the remote file is opened.
	FileAccess document.FileAccess
	// SessionDir is the directory of the saved session, which InterruptedSaves reads.
	// Empty means there is no session, and InterruptedSaves lists nothing.
	SessionDir string
	// Shared is the process-wide cross-workspace buffer registry of a daemon-hosted
	// session (see shared.go), or nil for a direct launch. With it, opening a file that
	// another materialized workspace already owns yields a read-only mirror that
	// requests ownership when its workspace is focused.
	Shared *SharedBuffers

	// The options below come from the Fresh editor.* config options. The zero value of
	// each is "off" or 0, so a plain Options{} switches them off; the app sets them from
	// the config, whose defaults are Fresh's. RecoveryEnabled,
	// AutoRecoverySaveIntervalSecs and AutoRevertPollIntervalMS are carried for the app
	// and change nothing in the editor itself. The two that are not plain values, the
	// language resolver and the ephemeral patterns, are set with SetLanguageSettings and
	// SetEphemeralFilePatterns so that Options stays comparable.

	// AutoClose (editor.auto_close, Fresh default true) makes typing an opener insert its
	// closer. AutoSurround (editor.auto_surround, default true) makes it wrap a
	// selection. A language can switch either off; SettingsFor gives the result.
	AutoClose    bool
	AutoSurround bool
	// VirtualSpace is editor.virtual_space: VirtualSpaceOff (default), VirtualSpaceBlock or
	// VirtualSpaceOn. Empty reads as off. Only "on" puts the caret past the end of a
	// line; "block" only lets block selections extend past it (see virtualspace.go).
	VirtualSpace string
	// ScrollOffset is editor.scroll_offset (default 3): the lines kept visible above and
	// below the caret. Zero keeps none.
	ScrollOffset int
	// AutoReadOnly is editor.auto_read_only (default true): open files that are not
	// writable, or that sit in a library folder, as read-only.
	AutoReadOnly bool
	// ReadOnly forces all opened documents to be read-only (gvim -R / --view / --read-only).
	ReadOnly bool
	// ConfirmQuit is editor.confirm_quit (default false): quit asks even when no buffer
	// has unsaved edits (see QuitNeedsConfirm).
	ConfirmQuit bool
	// AutoCreateEmptyBufferOnLastBufferClose is
	// editor.auto_create_empty_buffer_on_last_buffer_close (default false): closing the
	// last tab opens an empty buffer instead of the welcome screen.
	AutoCreateEmptyBufferOnLastBufferClose bool
	// RecoveryEnabled is editor.recovery_enabled (default true), and
	// AutoRecoverySaveIntervalSecs is editor.auto_recovery_save_interval_secs
	// (default 2): the crash-recovery copies of modified buffers.
	RecoveryEnabled              bool
	AutoRecoverySaveIntervalSecs int
	// AutoRevertPollIntervalMS is editor.auto_revert_poll_interval_ms (default 2000): how
	// often an open file is checked for changes on disk when no watcher event arrives.
	AutoRevertPollIntervalMS int
	// LargeFileThresholdBytes is editor.large_file_threshold_bytes (default 10485760):
	// a file of at least this many bytes opens in large file mode, where the text stays
	// on disk and only an index of its lines is kept in memory (see large.go). Zero
	// turns large file mode off. Fresh differs here: its zero makes every file large.
	// EstimatedLineLength is editor.estimated_line_length (default 80), the line
	// length that the line count estimate assumes before enough lines are known.
	LargeFileThresholdBytes int
	EstimatedLineLength     int
	// LargeFileMode enables large file mode. It is not a config key: it is the
	// switch that the app always sets (editorOptions), and that the editor tests
	// leave off unless they test large file mode. Large file mode needs it and a
	// positive LargeFileThresholdBytes; a file of at least that size opens large.
	LargeFileMode bool

	// largeGeom, openSrc, fullLoadMax and indexBatch are for tests. A zero largeGeom
	// means the defaults of buffer.LargeOptions, a nil openSrc buffer.OpenFileSource,
	// a zero fullLoadMax maxFullLoad and a zero indexBatch indexBatchBytes. openSrc is
	// a pointer so that Options stays comparable.
	largeGeom   buffer.LargeOptions
	openSrc     *document.SourceOpener
	fullLoadMax int64
	indexBatch  int64
}

// Result is what Do reports back to the caller.
type Result struct {
	// Err is non-nil when the action failed. The message is also in Status.
	Err error
	// Quit is true after the quit action succeeded; the caller should exit.
	Quit bool
	// Text is the text the action hands back, or "". copy_file_path and
	// copy_relative_file_path set it to the path they copied, which the caller may
	// also write to the terminal clipboard.
	Text string
}

// Tab describes one open document for the tab strip.
type Tab struct {
	// Name is the label for the tab strip. A preview tab carries the suffix
	// " (preview)" after its file name.
	Name     string
	Path     string
	Modified bool
	Active   bool
	// Preview is true for a tab opened with OpenPreview.
	Preview bool
	// Language is the lexer name set with SetLanguage, or "".
	Language string
}

// Dirty describes a tab with unsaved edits, as Quit lists it.
type Dirty struct {
	// Index is the tab index, for ActivateTab and CloseTab.
	Index int
	Name  string
	Path  string
	// Untitled is true for a buffer with no file name. It must go through Save As.
	Untitled bool
}

// Editor is one editing session. Use New to create one; the zero value is not usable.
type Editor struct {
	docs      []*document.Document
	active    int
	clipboard string
	rows      int
	cols      int
	quit      bool
	lastKind  string
	// untitledSeq is the last N handed out as Untitled-N in this session.
	untitledSeq int
	// emptyStatus is the status message while no tab is open.
	emptyStatus string
	// emptyErr is emptyStatus when it is an error, as Document.statusErr is.
	emptyErr string
	// opts is the configuration New was given, with TabSize defaulted.
	opts Options
	// rowMap reports where a line wraps (SetRowMapper).
	rowMap RowMapper
	// rowWin reports the rows around a column of a line too long to list (SetRowWindowMapper).
	rowWin RowWindowMapper
	// languages resolves the per-language settings (SetLanguageSettings).
	languages document.SettingsResolver
	// inString tells whether a position is inside a string literal (SetStringContext).
	inString document.StringContext
	// nonCode masks comments and strings for the indent rules (SetNonCodeContext).
	nonCode document.NonCodeContext
	// ephemeral holds editor.ephemeral_file_patterns (SetEphemeralFilePatterns).
	ephemeral []string
	// rulers holds editor.rulers (SetRulers), the columns every new text buffer starts with.
	rulers []int
	// shellEnv is the active project environment's set-only overlay for shell and
	// formatter runs (SetShellEnv). Nil means no environment overlay.
	shellEnv func() []string
	// extras is the state of the marks, navigation and dabbrev actions (marks.go).
	extras extraState
	// autoSaved is the time of the last AutoSave. It is zero before the first.
	autoSaved time.Time
	// prevDoc is the document that was active before the current one, for
	// switch_to_previous_tab. It is a pointer, so a closed tab is not found.
	prevDoc *document.Document
	// recent is the editor's MRU tab history: the active document first, then the
	// documents in the order they were last active. Closed documents are dropped by
	// releaseDoc; missing ones are skipped when the order is read. Multi-buffer
	// completion and dabbrev read it (RecentTabIndices).
	recent []*document.Document
	// formatters maps a language name or file extension to its formatter command. See
	// SetFormatters.
	formatters map[string]string
	// languageNamer names the language of a file from its path, for a document with no
	// language set with SetLanguage. See SetLanguageNamer.
	languageNamer func(path string) string
	// resultText is the text the running action hands back in Result.Text. Do clears
	// it before the action runs.
	resultText string
	// seam is the state of the plugin seams: ids, change tracking (docid.go, changes.go).
	seam seamState
	// shared is the cross-workspace buffer registry, nil for a direct launch (shared.go).
	shared *SharedBuffers
}

// New returns an Editor. Unless opts.Empty is set, it holds one empty
// placeholder buffer named "[No Name]", which is replaced by the first New or
// OpenFile. With opts.Empty it holds no document at all (see Empty).
func New(opts Options) *Editor {
	rows, cols := opts.Rows, opts.Cols
	if rows <= 0 {
		rows = 24
	}
	if cols <= 0 {
		cols = 80
	}
	if opts.TabSize <= 0 {
		opts.TabSize = 4
	}
	e := &Editor{rows: rows, cols: cols, opts: opts, shared: opts.Shared}
	if !opts.Empty {
		d := document.NewDocument("", "")
		d.Eol = e.defaultEOL()
		e.addDoc(d)
	}
	return e
}

// defaultEOL is the line ending of a document with no file to read it from:
// CRLF when Options.DefaultLineEnding says so, LF otherwise.
func (e *Editor) defaultEOL() string {
	if e.opts.DefaultLineEnding == document.EolCRLF {
		return document.EolCRLF
	}
	return document.EolLF
}

// Empty reports whether no tab is open. Active returns nil then, Tabs returns
// nothing, and the actions that need a document return ErrNoDocument.
func (e *Editor) Empty() bool {
	return len(e.docs) == 0
}

// SetViewport records the size of the editor pane and keeps the cursor visible.
func (e *Editor) SetViewport(rows, cols int) {
	e.rows = max(rows, 1)
	e.cols = max(cols, 1)
	e.ensureVisible(e.Active())
}

// openPath resolves a path for open/load/save. With a local filesystem it is absPath; with
// a non-local FileAccess the path belongs to the remote host, so it is kept as written and
// only absolute or ~-rooted paths are accepted: a relative path must not be resolved
// against the local working directory (that would silently name a different file).
func (e *Editor) openPath(path string) (string, error) {
	return resolveOpenPath(e.opts.FileAccess, path)
}

func resolveOpenPath(access document.FileAccess, path string) (string, error) {
	if access == nil {
		return document.AbsPath(path)
	}
	if path == "" {
		return "", document.ErrEmptyPath
	}
	if filepath.IsAbs(path) || path == "~" || strings.HasPrefix(path, "~/") {
		return path, nil
	}
	return "", fmt.Errorf("open %s: a remote path must be absolute or start with ~", path)
}

// SetFileAccess installs the file I/O seam for documents opened from now on, and for
// the ones already open: a remote authority connects after the editor exists, before the
// remote file is opened. Nil returns the editor to the local filesystem.
func (e *Editor) SetFileAccess(a document.FileAccess) {
	e.opts.FileAccess = a
	for _, d := range e.docs {
		d.SetFileAccess(a)
	}
}

// OpenFile opens path in a new tab and makes it active. If path is already open
// in a tab, that tab is activated instead and its text is kept, not reloaded.
// A missing file opens as an empty buffer bound to path, which is created on
// save. A file that is not valid UTF-8 is decoded in its detected encoding, and
// errors wrap ErrNotDecodable, ErrEmptyPath or the underlying file error. An
// untouched placeholder or untitled buffer is replaced rather than kept. The
// document's path is the absolute form of path. A file of at
// least Options.LargeFileThresholdBytes opens in large file mode (see large.go) when
// Options.LargeFileMode is set. If it is not UTF-8, the error is an
// ErrLargeNeedsFullLoad, and the caller may load it with LoadFullFunc.
func (e *Editor) OpenFile(path string) error {
	if path == "" {
		err := fmt.Errorf("open: %w", document.ErrEmptyPath)
		e.setError(err)
		return err
	}
	path, err := e.openPath(path)
	if err != nil {
		e.setError(err)
		return err
	}
	if e.shared != nil {
		if handled, err := e.shared.Open(e, path); handled {
			if err != nil {
				e.setError(err)
			}
			return err
		}
	}
	if i := e.pathIndex(path); i >= 0 {
		e.docs[i].SetPreview(false)
		if i != e.active {
			e.pushJump()
		}
		e.switchTo(i)
		e.setStatus("Opened " + e.docs[i].Name())
		return nil
	}
	d, err := document.LoadDocument(path, e.loadSpec())
	if err != nil {
		e.setError(err)
		return err
	}
	e.OpenLoaded(d)
	return nil
}

// Active returns the document in the active tab, or nil when no tab is open.
func (e *Editor) Active() *document.Document {
	if len(e.docs) == 0 {
		return nil
	}
	return e.docs[e.active]
}

// DocAt returns the document of tab i, or nil when there is no tab i. Unlike
// Active it does not change the active tab, so a split pane can show a tab that is
// not active.
func (e *Editor) DocAt(i int) *document.Document {
	if i < 0 || i >= len(e.docs) {
		return nil
	}
	return e.docs[i]
}

// ActiveIndex returns the index of the active tab, or -1 when no tab is open.
func (e *Editor) ActiveIndex() int {
	if len(e.docs) == 0 {
		return -1
	}
	return e.active
}

// TabCount returns the number of open tabs, without building the list Tabs returns.
func (e *Editor) TabCount() int { return len(e.docs) }

// Tabs returns the open documents in tab order.
func (e *Editor) Tabs() []Tab {
	tabs := make([]Tab, len(e.docs))
	for i, d := range e.docs {
		name := d.Name()
		if d.Preview() {
			name += previewSuffix
		}
		tabs[i] = Tab{
			Name:     name,
			Path:     d.Path,
			Modified: d.Modified(),
			Active:   i == e.active,
			Preview:  d.Preview(),
			Language: d.Language(),
		}
	}
	return tabs
}

// Status returns the message for the active tab. Each tab keeps its own message,
// so a switch of tabs shows that tab's message, or "" if it has none. With no
// tab open it is the message of the empty editor.
func (e *Editor) Status() string {
	if d := e.Active(); d != nil {
		return d.Status
	}
	return e.emptyStatus
}

// setStatus sets the message of the active tab, or of the empty editor.
func (e *Editor) setStatus(msg string) {
	if d := e.Active(); d != nil {
		d.Status = msg
		return
	}
	e.emptyStatus = msg
}

// setError sets err as the status message of the active tab, or of the empty editor,
// and marks the message as an error (see StatusIsError).
func (e *Editor) setError(err error) {
	msg := err.Error()
	e.setStatus(msg)
	if d := e.Active(); d != nil {
		d.StatusErr = msg
		return
	}
	e.emptyErr = msg
}

// StatusIsError reports whether the current status message reports a failure, as
// opposed to a note such as "Saved" or "Copied". The warnings log keeps the failures.
func (e *Editor) StatusIsError() bool {
	if d := e.Active(); d != nil {
		return d.Status != "" && d.Status == d.StatusErr
	}
	return e.emptyStatus != "" && e.emptyStatus == e.emptyErr
}

// ClearStatus drops the status message of the active tab, or of the empty editor. The
// UI calls it when the user acts, so a message such as "Saved" does not outlive the
// next edit. Other tabs keep their messages.
func (e *Editor) ClearStatus() { e.setStatus("") }

// SetLanguage records the lexer name of the active tab. The UI resolves the
// name (syntax) and sets it, because the lexer depends on the file
// name. An empty name clears it. Renaming the tab clears it. It does nothing
// when no tab is open.
func (e *Editor) SetLanguage(name string) {
	if d := e.Active(); d != nil {
		d.SetLanguage(name)
	}
}

// Save writes the active document to its path and marks it saved. An untitled
// buffer returns ErrNoPath, and the caller should run Save As, which calls
// SaveAs. Errors wrap the file error and are also in the tab's status. A read-only
// document returns ErrReadOnly, because a save would change its file. With no tab
// open it returns ErrNoDocument.
func (e *Editor) Save() error {
	p, err := e.PlanSave()
	if err != nil {
		return err
	}
	return e.ApplySavePlan(p, p.Run())
}

// Quit reports the tabs with unsaved edits, in tab order. If there are none, or
// force is true, the editor is marked for quit: Quitting reports true, and the
// caller should exit. If a list is returned, nothing changes. The caller runs
// one unsaved-changes dialog per tab (ActivateTab, then Save or CloseTab with
// force), then calls Quit again. Cancel stops the quit. With Options.ConfirmQuit
// and no unsaved tab, Quit returns nil without marking the quit: the caller asks
// the user and then calls Quit(true).
func (e *Editor) Quit(force bool) []Dirty {
	if !force {
		if dirty := e.dirtyTabs(); len(dirty) > 0 {
			return dirty
		}
		if e.opts.ConfirmQuit {
			return nil
		}
	}
	e.quit = true
	return nil
}

// QuitNeedsConfirm reports Options.ConfirmQuit: a quit with nothing unsaved still
// asks the user first (Fresh's editor.confirm_quit). Unsaved tabs are asked about by
// the unsaved-changes dialog instead, so a caller checks this only when none is
// modified, and quits with Quit(true) once the user agrees.
func (e *Editor) QuitNeedsConfirm() bool {
	return e.opts.ConfirmQuit
}

// Quitting reports whether a quit has been granted by Quit or the quit action.
func (e *Editor) Quitting() bool {
	return e.quit
}

// dirtyTabs lists the tabs with unsaved edits, in tab order.
func (e *Editor) dirtyTabs() []Dirty {
	var dirty []Dirty
	for i, d := range e.docs {
		if d.Modified() {
			dirty = append(dirty, Dirty{Index: i, Name: d.Name(), Path: d.Path, Untitled: d.Untitled()})
		}
	}
	return dirty
}

// Actions returns every action name Do understands, sorted.
func Actions() []document.Action {
	names := make([]document.Action, 0, len(handlers))
	for a := range handlers {
		names = append(names, a)
	}
	slices.Sort(names)
	return names
}

// IsAction reports whether Do understands a.
func IsAction(a document.Action) bool {
	_, ok := handlers[a]
	return ok
}

// Do runs action a. args carries action parameters: insert_char takes "text",
// and close_tab and quit take "force" (bool). Do never panics on bad arguments;
// it reports them through Result.Err and Status.
func (e *Editor) Do(a document.Action, args map[string]any) Result {
	h, ok := handlers[a]
	if !ok {
		err := fmt.Errorf("%w: %s", ErrUnknownAction, a)
		e.setError(err)
		return Result{Err: err}
	}
	d := e.Active()
	if d == nil && !worksWithoutDocument[a] {
		err := ErrNoDocument
		e.setError(err)
		return Result{Err: err}
	}
	// An edit or a move that is not taught about virtual space ends the caret's
	// virtual position before it runs (Fresh's safe default). The virtual moves
	// and edits set it again themselves.
	if d != nil && !virtualSpaceActions[a] {
		d.ClearVirtual()
	}
	kind := typingKind(a)
	if d != nil && (kind == "" || kind != e.lastKind) {
		d.Buffer.Break()
	}
	e.lastKind = kind

	e.resultText = ""
	var mark jumpMark
	if a != "navigate_back" && a != "navigate_forward" {
		mark = e.markJump()
	}
	// A refusal belongs to the action that caused it, so none from before is left over.
	// A refused action in a large document puts the carets back (see takeRefusal).
	var carets *document.CursorSnapshot
	if d != nil && d.LargeState() != nil {
		_ = d.TakeRefusal()
		carets = d.SnapCursors()
	}
	err := h(e, args)
	if carets != nil && e.Active() == d {
		if refused := d.TakeRefusal(); refused != nil {
			d.RestoreCursors(carets)
			if err == nil {
				err = refused
			}
		}
	}
	r := e.finish(err)
	e.recordJump(mark)
	r.Text = e.resultText
	return r
}

// finish ends an action that ran with err. An edited preview tab becomes
// permanent, err goes to the status, and the caret stays visible. Do and EndShell
// both end this way.
func (e *Editor) finish(err error) Result {
	if d := e.Active(); d != nil && d.Preview() && d.Modified() {
		// An edit makes a preview tab permanent.
		d.SetPreview(false)
	}
	if d := e.Active(); d != nil && d.LargeState() != nil {
		// A large document refuses an edit or a read it cannot do. The reason is the
		// action's error unless the action has one already.
		if refused := d.TakeRefusal(); err == nil {
			err = refused
		}
	}
	if err != nil {
		e.setError(err)
	}
	e.ensureVisible(e.Active())
	return Result{Err: err, Quit: e.quit}
}

// worksWithoutDocument lists the actions that run with no tab open. Every other
// action needs a document, and Do refuses it with ErrNoDocument.
var worksWithoutDocument = map[document.Action]bool{
	"new":                      true,
	"noop":                     true,
	"quit":                     true,
	"save":                     true,
	"save_as":                  true,
	"close_tab":                true,
	"next_buffer":              true,
	"prev_buffer":              true,
	"goto_line":                true,
	"remove_secondary_cursors": true,
}

// typingKind groups consecutive edits that should share one undo step.
// Any other action returns "" and always ends the current step.
func typingKind(a document.Action) string {
	switch a {
	case "insert_char", "insert_newline", "insert_tab":
		return "insert"
	case "delete_backward":
		return "backspace"
	case "delete_forward":
		return "delete"
	}
	return ""
}

// switchTo makes tab i active and resets the typing-group state. The tab that was
// active becomes the previous tab, for switch_to_previous_tab.
func (e *Editor) switchTo(i int) {
	// closeAt can switch away from a tab that was the last one, so e.active may be
	// past the end here.
	inRange := func(j int) bool { return j >= 0 && j < len(e.docs) }
	if inRange(e.active) && inRange(i) && e.docs[i] != e.docs[e.active] {
		e.prevDoc = e.docs[e.active]
	}
	e.active = i
	e.lastKind = ""
	if inRange(i) {
		e.touchRecent(e.docs[i])
	}
}

// ensureVisible scrolls the document so its cursor line is inside the pane,
// keeping the scroll-off margin from the pane edge once the caret has moved. It
// does nothing when d is nil.
func (e *Editor) ensureVisible(d *document.Document) {
	if d == nil {
		return
	}
	line := d.Cursor.Line
	margin := 0
	if d.Cursor != d.Seen {
		margin = e.scrollMargin()
	}
	d.Seen = d.Cursor
	if line < d.Top+margin {
		d.Top = line - margin
	}
	if line >= d.Top+e.rows-margin {
		top := line - e.rows + 1 + margin
		if margin > 0 {
			// Do not scroll past the end just to keep the margin, and never scroll
			// up when the view already shows more than the end.
			top = max(min(top, d.Buffer.Lines()-e.rows), line-e.rows+1, d.Top)
		}
		d.Top = top
	}
	d.Top = max(d.Top, 0)
}

// newUntitled returns an empty buffer named Untitled-N, where N is the next
// number of this session. Numbers start at 1.
func (e *Editor) newUntitled() *document.Document {
	e.untitledSeq++
	d := document.NewDocument("", "")
	d.SetUntitledNumber(e.untitledSeq)
	d.Eol = e.defaultEOL()
	return d
}

// pristineUntitled reports whether the only open document is an untouched
// buffer with no path: no edits and no text.
func (e *Editor) pristineUntitled() bool {
	if len(e.docs) != 1 {
		return false
	}
	d := e.docs[0]
	return d.Path == "" && !d.Ext().Virtual && !d.Modified() && d.Buffer.Empty()
}
