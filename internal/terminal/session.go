package terminal

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
)

var (
	errClosed    = errors.New("term: session closed")
	errInboxFull = errors.New("term: input buffer full")
)

// Session is a program running in a pseudo-terminal. Its methods are safe for
// concurrent use.
//
// Goroutines per session:
//   - readOutput reads the PTY and feeds the emulator.
//   - relayReplies moves the emulator's replies into the inbox.
//   - writeInput is the only writer to the PTY.
//   - reap waits for the child.
//   - closeOnCancel closes the session when the Start context is cancelled.
type Session struct {
	pty ptyProc
	// osc52 is the clipboard hook the emulator's OSC 52 handler feeds; the
	// handler queues osc52Events under mu and feed dispatches them to the hook
	// after unlocking, because the hook may touch the system clipboard (IO).
	osc52       osc52Handler
	osc52Events []osc52Event
	// title is the terminal title the child last set with OSC 0/2, cleaned and
	// bounded. Its own mutex: the emulator's Title callback may run while feed
	// holds s.mu.
	titleMu sync.Mutex
	title   string

	mu        sync.Mutex // guards emu, closed and the child's reported modes
	emu       *vt.Emulator
	closed    bool // set by teardown; emu is not written after it
	appCursor bool // application cursor keys (DECCKM) is on, see noteMode
	// kitty is the child's Kitty keyboard protocol flags stack per screen. The
	// dock reads it to encode keys in CSI-u form when the child enabled the
	// protocol; zero means legacy encoding.
	kitty kittyKeyboard
	// kittyReplies are the CSI-u flags answers the emulator's kitty handlers
	// queue while feed parses; they go to the child after emu.Write returns.
	kittyReplies [][]byte
	// The state the dock reads to decide about scrollback and mouse forwarding;
	// all of it is reported by the child through the emulator's callbacks.
	cwd       string             // OSC 7 working directory, or "" until the child reports one
	altScreen bool               // the child is on the alternate screen
	mouse     map[ansi.Mode]bool // the mouse-reporting modes the child turned on
	// Focus reporting (DECSET 1004): the child wants CSI I/CSI O when this
	// terminal gains/loses the keyboard focus. focused is the host-side state the
	// dock reports with Focus; focusJustEnabled triggers the initial focus-in after
	// the child turns the mode on while already focused (a real terminal reports
	// the current focus state then, so a program that enables 1004 starts focused).
	focusEnabled     bool
	focusJustEnabled bool
	focused          bool
	// scrollbackOff disables the history: x/vt cannot remove its buffer, so the
	// session keeps it at one line and reports no history.
	scrollbackOff bool

	in *inbox // bytes for the child: user input and emulator replies

	updates   chan struct{} // one pending signal per screen change, see Updates
	done      chan struct{} // closed once the child has been reaped
	waitErr   error         // written before done is closed
	relayDone chan struct{} // closed when relayReplies returns

	closeOnce sync.Once
	closeErr  error // written inside closeOnce
}

func newSession(pty ptyProc, cols, rows, scrollbackLines int) *Session {
	s := &Session{
		pty:       pty,
		emu:       vt.NewEmulator(cols, rows),
		in:        newInbox(),
		updates:   make(chan struct{}, 1),
		done:      make(chan struct{}),
		relayDone: make(chan struct{}),
	}
	if scrollbackLines == 0 {
		scrollbackLines = DefaultScrollbackLines
	}
	if scrollbackLines > 0 {
		s.emu.SetScrollbackSize(scrollbackLines)
	} else if scrollbackLines < 0 {
		// x/vt's SetScrollbackSize cannot disable its buffer (a non-positive
		// size is ignored), so the session caps it at one line and reports no
		// history at all; see Scrollback.
		s.scrollbackOff = true
		s.emu.SetScrollbackSize(1)
	}
	s.emu.SetCallbacks(vt.Callbacks{
		EnableMode:  func(mode ansi.Mode) { s.noteMode(mode, true) },
		DisableMode: func(mode ansi.Mode) { s.noteMode(mode, false) },
		AltScreen: func(on bool) {
			s.altScreen = on
			s.kitty.setAltScreen(on)
		},
		WorkingDirectory: func(path string) { s.cwd = osc7Path(path) },
		Title:            s.setTitle,
	})
	// The emulator has no clipboard callback and no Kitty keyboard support, so
	// the session answers OSC 52 and the protocol's prefixed CSI-u controls
	// itself. The handlers run inside emu.Write under mu; see feed for how the
	// replies and events they collect are dispatched.
	s.emu.RegisterOscHandler(52, s.handleOSC52)
	s.emu.RegisterCsiHandler(ansi.Command('?', 0, 'u'), s.kittyQuery)
	s.emu.RegisterCsiHandler(ansi.Command('>', 0, 'u'), s.kittyPush)
	s.emu.RegisterCsiHandler(ansi.Command('<', 0, 'u'), s.kittyPop)
	s.emu.RegisterCsiHandler(ansi.Command('=', 0, 'u'), s.kittySet)
	// relayReplies starts first: the emulator blocks on replies until they are read.
	go s.relayReplies()
	go s.writeInput()
	go s.readOutput()
	go s.reap()
	return s
}

// Write queues p for the child's input and returns len(p). It does not wait
// for the child to read the bytes, so it is safe to call from a UI update. It
// fails once the session is closed or the child's input has gone away.
func (s *Session) Write(p []byte) (int, error) {
	if err := s.in.tryPush(p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Focus tells the session whether its terminal widget has the keyboard focus.
// When the child enabled focus reporting (DECSET 1004) this queues CSI I (focus in)
// or CSI O (focus out) as child input through the emulator's reply path; otherwise
// it only records the state so turning 1004 on later reports an initial focus-in
// when the terminal is focused. Duplicate reports are ignored. It is safe to call
// from the UI update path: the bytes go through the asynchronous input inbox.
func (s *Session) Focus(focused bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.focused == focused {
		return
	}
	s.focused = focused
	if !s.focusEnabled {
		return
	}
	if focused {
		s.emu.Focus()
	} else {
		s.emu.Blur()
	}
}

// ForegroundProcessSupported reports whether this session's transport can name its
// foreground process group (a local Unix PTY). Remote transports and ConPTY report
// false, and the dock then keeps the recorded launch/OSC title without polling.
func (s *Session) ForegroundProcessSupported() bool {
	s.mu.Lock()
	pty, closed := s.pty, s.closed
	s.mu.Unlock()
	return !closed && pty != nil && pty.supportsForegroundProcess()
}

// ForegroundProcessName reads the current foreground process group's program name
// through bounded OS introspection: one tcgetpgrp ioctl plus one bounded /proc read
// (Linux) or kern.proc.pid sysctl (macOS), and a ps spawn with a 500 ms timeout only
// where neither answers (the BSDs). It performs
// no IO on the update path and never blocks the dock: callers run it in a tea.Cmd.
// It returns false for remote/unsupported transports, a closed session, or a
// failed read.
func (s *Session) ForegroundProcessName() (string, bool) {
	s.mu.Lock()
	pty, closed := s.pty, s.closed
	s.mu.Unlock()
	if closed || pty == nil {
		return "", false
	}
	return pty.foregroundProcessName()
}

// Paste sends text to the child as a paste. The emulator wraps the text in the
// bracketed-paste markers when the child has turned that mode on, and sends it
// unchanged otherwise. Like Write, it does not wait for the child to read the
// bytes, so it is safe to call from a UI update.
func (s *Session) Paste(text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errClosed
	}
	s.emu.Paste(text)
	return nil
}

// Updates receives after the screen changes. Signals coalesce: a receiver that is
// slow sees the latest screen, not every change, so it reads Screen after each
// signal. The channel is closed when the output ends, which is when the child and
// its PTY are gone or the session is closed. Done is the signal that the child has
// exited.
func (s *Session) Updates() <-chan struct{} {
	return s.updates
}

// Resize changes the size of the PTY and of the emulated screen. The child is
// told about the new size through SIGWINCH.
func (s *Session) Resize(cols, rows int) error {
	if err := checkSize(cols, rows); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errClosed
	}
	if err := s.pty.Resize(cols, rows); err != nil {
		return fmt.Errorf("term: resize: %w", err)
	}
	s.emu.Resize(cols, rows)
	return nil
}

// Screen returns a copy of the screen as it is now. The copy does not change
// when the child prints more.
func (s *Session) Screen() Screen {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, cols := s.emu.Height(), s.emu.Width()
	sc := Screen{
		Rows:   rows,
		Cols:   cols,
		Cursor: s.cursorLocked(),
		Alt:    s.altScreen,
		cells:  make([]Cell, rows*cols),
	}
	for r := range rows {
		for c := range cols {
			sc.cells[r*cols+c] = cellOf(s.emu.CellAt(c, r))
		}
	}
	return sc
}

// Cursor returns the cursor as Screen reports it, without copying the cells, for
// a caller that needs only the cursor (the dock's caret, every frame).
func (s *Session) Cursor() Cursor {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cursorLocked()
}

// Size returns the screen size in cells as Screen reports it, without copying the
// cells.
func (s *Session) Size() (cols, rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emu.Width(), s.emu.Height()
}

// cursorLocked reads the emulator's cursor. The caller holds mu.
func (s *Session) cursorLocked() Cursor {
	pos := s.emu.CursorPosition()
	style, _ := s.emu.CursorStyle()
	shape := "block"
	switch style {
	case vt.CursorUnderline:
		shape = "underline"
	case vt.CursorBar:
		shape = "bar"
	}
	return Cursor{Row: pos.Y, Col: pos.X, Visible: !s.emu.CursorHidden(), Shape: shape}
}

// AppCursorKeys reports whether the child has turned on application cursor keys
// (DECCKM). While it is on, the unmodified arrow keys, Home and End are sent in the
// SS3 form, ESC O followed by the letter.
func (s *Session) AppCursorKeys() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.appCursor
}

// KittyKeyboardFlags returns the Kitty keyboard protocol enhancement flags the
// child currently has in effect, or zero when it never enabled the protocol (or
// popped all of its entries). The dock uses it to decide between CSI-u and legacy
// key encoding for that child. The flags are per screen, so a child that pushed
// them on the main screen and is now on the alternate screen reports the alternate
// screen's stack.
func (s *Session) KittyKeyboardFlags() uint8 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.kitty.flags()
}

// noteMode records the modes the emulator turns on and off. The emulator calls it while
// it parses child output, which feed does under mu.
func (s *Session) noteMode(mode ansi.Mode, on bool) {
	switch mode {
	case ansi.ModeCursorKeys:
		s.appCursor = on
	case ansi.ModeFocusEvent:
		// DECSET/DECRST 1004: focus in/out reporting. On the enable transition the
		// feed loop sends the initial focus-in if the dock already has the focus.
		s.focusEnabled = on
		if on {
			s.focusJustEnabled = true
		}
	case ansi.ModeMouseX10, ansi.ModeMouseNormal, ansi.ModeMouseHighlight,
		ansi.ModeMouseButtonEvent, ansi.ModeMouseAnyEvent:
		// Any of the reporting modes means the child wants the mouse. The
		// all-motion mode (1003) is the only one that reports buttonless motion.
		if s.mouse == nil {
			s.mouse = make(map[ansi.Mode]bool)
		}
		if on {
			s.mouse[mode] = true
		} else {
			delete(s.mouse, mode)
		}
	}
}

// Done returns a channel that is closed when the child exits. The screen can
// still lag the child's last output when Done closes.
func (s *Session) Done() <-chan struct{} {
	return s.done
}

// Wait blocks until the child exits. It returns nil for exit status 0, and
// otherwise the error from os/exec, such as *exec.ExitError.
func (s *Session) Wait() error {
	<-s.done
	return s.waitErr
}

// ExitStatus reports the child's exit code after it exited. ok is false while it
// runs. A code of -1 means a signal ended the child (Unix; Windows reports the
// termination code). It blocks until the exit is reaped, so a caller that already
// received the dock's exit message gets the answer immediately.
func (s *Session) ExitStatus() (code int, ok bool) {
	<-s.done
	if s.waitErr == nil {
		return 0, true
	}
	var exiter interface{ ExitCode() int }
	if errors.As(s.waitErr, &exiter) {
		return exiter.ExitCode(), true
	}
	return -1, true
}

// Close ends the session. It closes the PTY, kills the child if it is still
// running, and returns once the child has been reaped and Done is closed.
// Close is idempotent. The screen stays readable after Close.
func (s *Session) Close() error {
	s.closeOnce.Do(s.teardown)
	<-s.done
	return s.closeErr
}

// teardown stops the session. Every write to the emulator's input pipe happens
// under mu, and closed is set under mu first. So after this point the only
// pipe write is the wake-up below. The emulator is never closed: its Read
// would race with emu.Close on the closed flag.
func (s *Session) teardown() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()

	s.in.close()
	// Kill first: a child that still holds the terminal must not keep the close
	// from returning on Windows, where closing the console waits for it.
	_ = s.pty.Kill()
	s.closeErr = s.pty.Close()

	// relayReplies is blocked in emu.Read. An empty write gives it a zero-byte
	// read, which no emulator reply can produce, and that is its stop signal.
	_, _ = s.emu.InputPipe().Write(nil)
	<-s.relayDone
}

// closeOnCancel closes the session when ctx is cancelled.
func (s *Session) closeOnCancel(ctx context.Context) {
	select {
	case <-ctx.Done():
		_ = s.Close()
	case <-s.done:
	}
}

// readOutput feeds child output to the emulator. It returns when the PTY read
// fails. That happens when every process holding the PTY has exited, or when
// Close closes the PTY.
func (s *Session) readOutput() {
	defer close(s.updates)
	buf := make([]byte, 32<<10)
	for {
		n, err := s.pty.Read(buf)
		if n > 0 && s.feed(buf[:n]) {
			s.signal()
		}
		if err != nil {
			return
		}
	}
}

// feed gives child output to the emulator. It reports false, and writes nothing,
// once the session is closed.
func (s *Session) feed(p []byte) bool {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	// emu.Write runs the registered OSC 52 and Kitty CSI-u handlers in byte-stream
	// order (alt-screen switches reach s.kitty through the AltScreen callback);
	// they collect child replies and clipboard events under the lock.
	_, _ = s.emu.Write(p)
	for _, reply := range s.kittyReplies {
		s.in.push(reply)
	}
	s.kittyReplies = s.kittyReplies[:0]
	// The child may just have enabled focus reporting; tell it that it is focused once,
	// after this output chunk (writing to the emulator's reply pipe from the parse
	// callback would interleave with the parse).
	if s.focusJustEnabled {
		s.focusJustEnabled = false
		if s.focused {
			s.emu.Focus()
		}
	}
	events := s.osc52Events
	s.osc52Events = nil
	s.mu.Unlock()
	// The clipboard hook may touch the system clipboard (IO), so events collected
	// during the parse are dispatched outside the lock.
	for _, ev := range events {
		if ev.query {
			s.osc52.query(ev.selection)
		} else {
			s.osc52.emit(ev.selection, ev.text)
		}
	}
	return true
}

// signal tells Updates receivers that the screen changed. It never blocks: a
// signal that is already pending covers this change too.
func (s *Session) signal() {
	select {
	case s.updates <- struct{}{}:
	default:
	}
}

// relayReplies moves the emulator's replies (cursor position, device
// attributes and so on) into the inbox. The emulator writes a reply while it
// parses output, and that write blocks until this goroutine reads it. So this
// goroutine must never wait on the child.
func (s *Session) relayReplies() {
	defer close(s.relayDone)
	buf := make([]byte, 256)
	for {
		n, err := s.emu.Read(buf)
		if err != nil || n == 0 {
			return
		}
		s.in.push(buf[:n])
	}
}

// writeInput drains the inbox into the PTY. It is the only writer of the PTY,
// so user input and replies never interleave.
func (s *Session) writeInput() {
	for {
		b, ok := s.in.take()
		if !ok {
			return
		}
		if _, err := s.pty.Write(b); err != nil {
			s.in.close()
			return
		}
	}
}

// reap waits for the child and then announces that it has exited.
func (s *Session) reap() {
	s.waitErr = s.pty.Wait()
	close(s.done)
}

// maxInboxBytes caps the pending input/reply queue so runaway terminal queries
// behind an unresponsive child cannot exhaust memory.
const maxInboxBytes = 4 << 20

// inbox is a bounded FIFO of bytes for the child. push never blocks, so
// neither a UI update calling Write nor the emulator's reply path can stall
// behind a child that is not reading its input.
type inbox struct {
	mu     sync.Mutex
	avail  *sync.Cond // signalled when data is pushed, and on close
	buf    []byte
	closed bool
}

func newInbox() *inbox {
	q := &inbox{}
	q.avail = sync.NewCond(&q.mu)
	return q
}

// push appends p. It reports false once the inbox is closed or full.
func (q *inbox) push(p []byte) bool {
	return q.tryPush(p) == nil
}

// tryPush appends p unless the inbox is closed or adding p would exceed maxInboxBytes.
func (q *inbox) tryPush(p []byte) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return errClosed
	}
	if len(p) > maxInboxBytes-len(q.buf) {
		return errInboxFull
	}
	q.buf = append(q.buf, p...)
	q.avail.Signal()
	return nil
}

// take blocks until there is data, then returns all of it. It reports false
// once the inbox is closed.
func (q *inbox) take() ([]byte, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.buf) == 0 && !q.closed {
		q.avail.Wait()
	}
	if q.closed {
		return nil, false
	}
	b := q.buf
	q.buf = nil
	return b, true
}

// close discards queued data and wakes any blocked take.
func (q *inbox) close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.closed = true
	q.buf = nil
	q.avail.Broadcast()
}
