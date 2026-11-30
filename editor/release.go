package editor

import "github.com/tbxark/gvim/document"

// releaseDoc ends the life of a document that leaves the editor: a closed tab, a
// preview that another file replaces, a placeholder that a file replaces, and a document
// that was loaded but not opened because its file is already open. It drops the work
// that waits for the line index, cancels the background scan, and closes the buffer,
// which releases the file. It is safe to call more than once, and on a document that
// is not large.
//
// A scan whose job is running (inFlight) is not closed here, because the job is
// reading from it on another goroutine. The scan is forgotten instead, so ApplyIndex
// drops the job's result and closes the scan then.
//
// The editor forgets d: the MRU list, the navigation history, the bookmarks, mark
// mode and the previous tab no longer refer to it, so they do not keep a closed
// document, and its text, alive. The document is not changed otherwise: a caller
// that still holds it sees a closed buffer, whose lines read as empty.
func (e *Editor) releaseDoc(d *document.Document) {
	if d == nil {
		return
	}
	e.forgetRecent(d)
	e.forgetNav(d)
	e.releaseDocResources(d)
}

// forgetNav drops d from the navigation history, the bookmarks, the set of tabs in
// mark mode and the previous tab. When the current history place is removed, the current
// place becomes the first kept place after it, or the last place when none is, so
// navigate_back still goes to the place before it.
func (e *Editor) forgetNav(d *document.Document) {
	h := &e.extras.jumps
	kept := h.entries[:0]
	cur := 0
	for i, en := range h.entries {
		if en.Doc == d {
			continue
		}
		if i < h.cur {
			cur++
		}
		kept = append(kept, en)
	}
	clear(h.entries[len(kept):])
	h.entries, h.cur = kept, min(cur, max(len(kept)-1, 0))
	for slot, m := range e.extras.slots {
		if m.Doc == d {
			delete(e.extras.slots, slot)
		}
	}
	delete(e.extras.marked, d)
	if e.prevDoc == d {
		e.prevDoc = nil
	}
}

// releaseDocResources cancels any pending/in-flight large scan and closes the
// document's buffer while keeping d's position in e.recent.
func (e *Editor) releaseDocResources(d *document.Document) {
	if d == nil {
		return
	}
	if l := d.LargeState(); l != nil {
		l.Pending = nil
		if !l.InFlight {
			l.Scan.Close()
		}
		l.Scan = nil
	}
	_ = d.Buffer.Close()
}

// Close releases the files of every open document. The editor keeps its documents, so
// the caller can still read their text, for the session, before it calls Close; it
// calls Close once, when the program ends. It is safe to call more than once.
func (e *Editor) Close() {
	for _, d := range e.docs {
		e.releaseDoc(d)
	}
}
