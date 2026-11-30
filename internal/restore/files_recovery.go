package restore

import (
	"errors"
	"fmt"
	"github.com/tbxark/gvim/document"
	"os"
	"path/filepath"
	"sync"

	"github.com/tbxark/gvim/buffer"
	"github.com/tbxark/gvim/editor"
	"github.com/tbxark/gvim/session"
)

// recoveryDirName is the folder of the session directory that holds the crash-recovery
// copy. It is a session of its own, so the saved session and its stash files stay as
// they are.
const recoveryDirName = "recovery"

// RecoveryPath is the crash-recovery directory of the session directory dir.
func RecoveryPath(dir string) string {
	return filepath.Join(dir, recoveryDirName)
}

// RecoveryWriter keeps a copy of the unsaved text of the open documents in a directory,
// as a session with one stash file for each document. It is the hot-exit copy that
// RecoverFromCrash reads after a crash. Plan runs on the editor's goroutine and the
// function it returns does the writes, so the editor is not read from a command. The
// write functions may run on other goroutines (a tick's command, the exit path): they
// are serialized, and one planned before a write that already ran does nothing.
type RecoveryWriter struct {
	ed  *editor.Editor
	dir string

	mu      sync.Mutex
	last    map[*document.Document]stashed // what the last write holds for each document
	wrote   bool                           // the directory holds a session with files
	planned uint64                         // the sequence number of the newest plan

	// writeMu is held for the whole of one write, so two writes never interleave their
	// stash files and session saves. written is the newest plan written (under writeMu).
	writeMu sync.Mutex
	written uint64
}

// stashed is the stash file that holds the text of a document at version ver of buffer buf.
// The buffer is part of the key because a reload with another encoding gives the document
// a new buffer, whose version counts from 0 again.
type stashed struct {
	buf  *buffer.Buffer
	ver  uint64
	name string
}

// NewRecoveryWriter returns a writer of the unsaved text of ed into dir.
func NewRecoveryWriter(ed *editor.Editor, dir string) *RecoveryWriter {
	return &RecoveryWriter{ed: ed, dir: dir}
}

// Plan reads the documents with unsaved text and returns the function that writes
// them. A document whose text has not changed since the last write keeps its stash
// file, so a quiet editor writes nothing but a small session file, and an editor with
// nothing unsaved writes nothing at all. When the last unsaved document is saved, the
// function empties the copy. Whether a stash file is reused is decided again when the
// function runs, against what the writes before it left.
func (w *RecoveryWriter) Plan() func() error {
	type entry struct {
		doc     *document.Document
		state   session.FileState
		buf     *buffer.Buffer
		ver     uint64
		text    string                      // the text to stash; empty when name is reused
		overlay func() session.OverlayStash // the edits of a large document to stash
		large   bool                        // the stash is an overlay, not a text
		name    string                      // the stash file to reuse
	}
	w.mu.Lock()
	var entries []entry
	for _, d := range w.ed.UnsavedDocs() {
		e := entry{
			doc: d, large: d.Large(),
			state: session.FileState{
				Path: d.Path,
				Line: d.Cursor.Line + 1,
				Col:  d.Cursor.Col + 1,
				Top:  d.Top,
			},
			buf: d.Buffer,
			ver: d.Buffer.Version(),
		}
		if d.Path == "" {
			// The recovery session names a pathless buffer by label, the same way the
			// saved session and the MRU references do; an older copy without it restores
			// as an ordinary untitled buffer.
			e.state.Label = d.Label()
		}
		stampDisk(&e.state, d)
		if prev, ok := w.last[d]; ok && prev.buf == e.buf && prev.ver == e.ver {
			e.name = prev.name
		} else if d.Large() {
			// The unsaved text of a large document is not held whole: its copy is the
			// edited lines over the file.
			later, ok := d.OverlayStashLater()
			if !ok {
				continue
			}
			e.overlay = later
		} else {
			e.text = d.Buffer.Text()
		}
		entries = append(entries, e)
	}
	// The recovery copy carries the editor MRU, like the saved session: after a crash
	// the restored tabs keep their relative completion/dabbrev order. Only the documents
	// in the copy can be referenced, so a saved ref is limited to entries that have a
	// stash (the same ones session.Save would write for a normal session).
	savedByDoc := make(map[*document.Document]int, len(entries))
	for i := range entries {
		savedByDoc[entries[i].doc] = i
	}
	var mru []session.MruFile
	active := 0
	for _, tabIndex := range w.ed.RecentTabIndices() {
		doc := w.ed.DocAt(tabIndex)
		fileIndex, ok := savedByDoc[doc]
		if !ok {
			continue
		}
		mru = append(mru, session.MruFile{Path: entries[fileIndex].state.Path, Label: entries[fileIndex].state.Label})
	}
	if doc := w.ed.Active(); doc != nil {
		if fileIndex, ok := savedByDoc[doc]; ok {
			active = fileIndex
		}
	}
	idle := len(entries) == 0 && !w.wrote
	w.planned++
	seq := w.planned
	w.mu.Unlock()
	if idle {
		return func() error { return nil }
	}
	return func() error {
		w.writeMu.Lock()
		defer w.writeMu.Unlock()
		if seq < w.written {
			// A newer plan's copy is on disk already: this older text must not replace it.
			return nil
		}
		w.mu.Lock()
		for i := range entries {
			// A write that ran since the plan may have replaced (and removed) the stash
			// this entry meant to reuse; take the stash that now holds the same text.
			if e := &entries[i]; e.name != "" {
				if prev, ok := w.last[e.doc]; ok && prev.buf == e.buf && prev.ver == e.ver {
					e.name = prev.name
				}
			}
		}
		w.mu.Unlock()
		var files []session.FileState
		var created []string
		last := make(map[*document.Document]stashed, len(entries))
		fail := func(err error) error {
			for _, name := range created {
				_ = os.Remove(filepath.Join(w.dir, name))
			}
			return err
		}
		for _, e := range entries {
			if e.name == "" {
				var name string
				var err error
				if e.overlay != nil {
					name, err = session.StashOverlay(w.dir, e.overlay())
				} else {
					name, err = session.StashContent(w.dir, e.text)
				}
				if err != nil {
					return fail(err)
				}
				e.name = name
				created = append(created, name)
			}
			if e.large {
				e.state.OverlayFile = e.name
			} else {
				e.state.StashFile = e.name
			}
			files = append(files, e.state)
			last[e.doc] = stashed{buf: e.buf, ver: e.ver, name: e.name}
		}
		if err := session.Save(w.dir, session.Session{Active: active, Files: files, MRU: mru}); err != nil {
			return fail(err)
		}
		w.mu.Lock()
		w.last, w.wrote = last, len(files) > 0
		w.mu.Unlock()
		w.written = seq
		return nil
	}
}

// restoreCrash puts the unsaved text that a crashed session left in dir back into ed:
// each document is opened, or found if it is open already, and takes the stashed text.
// It returns the files it could not restore and the number it did. The tab that was
// active stays active. spent reports that every file was restored, so the copy in dir
// may go once the text is safe somewhere else. A copy with failures is moved aside to
// a fresh dir+".failed*" archive so the writer, which starts again in dir, does not replace the stashes
// of the files that failed.
func restoreCrash(ed *editor.Editor, dir string) (failed []Unrestored, n int, spent bool) {
	s, ok, err := session.Load(dir)
	if err != nil || !ok || len(s.Files) == 0 {
		return nil, 0, false
	}
	prev := activeIndex(ed)
	failed = restoreFiles(ed, dir, s, true, nil)
	if prev >= 0 {
		ed.ActivateTab(prev)
	}
	if len(failed) == 0 {
		return nil, len(s.Files), true
	}
	aside, moveErr := moveAside(dir)
	for i := range failed {
		if failed[i].Stash != "" && aside != "" {
			moved := filepath.Join(aside, filepath.Base(failed[i].Stash))
			if _, err := os.Stat(moved); err == nil {
				failed[i].Stash = moved
			}
		}
		if moveErr != nil {
			failed[i].Err = errors.Join(failed[i].Err, fmt.Errorf("archive recovery copy: %w", moveErr))
		}
	}
	return failed, len(s.Files) - len(failed), false
}

// moveAside moves the copy in dir to a fresh dir+".failed*" archive without
// replacing older failed copies. Only the files move: the legacy
// copy lives in the recovery root itself, next to the per-process directories of the
// runs that may still be editing, and those must stay where their writers look.
func moveAside(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	aside := dir + ".failed"
	if err := os.Mkdir(aside, 0o700); errors.Is(err, os.ErrExist) {
		aside, err = os.MkdirTemp(filepath.Dir(dir), filepath.Base(dir)+".failed-")
		if err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	var moveErr error
	for _, e := range entries {
		if !e.IsDir() {
			moveErr = errors.Join(moveErr, os.Rename(filepath.Join(dir, e.Name()), filepath.Join(aside, e.Name())))
		}
	}
	return aside, moveErr
}

// ClearRecovery empties the copy in dir: a clean exit has nothing to recover.
func ClearRecovery(dir string) error {
	if _, ok, _ := session.Load(dir); !ok {
		return nil
	}
	return session.Save(dir, session.Session{})
}
