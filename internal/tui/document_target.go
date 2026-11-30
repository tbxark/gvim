package tui

import (
	"reflect"

	"github.com/tbxark/gvim/pluginapi"
)

// documentTarget survives tab moves without confusing a closed/reopened file with its
// old document. Ports without BufferID may use a stable comparable document reference.
type documentTarget struct {
	id   pluginapi.BufferID
	doc  Document
	path string
}

func targetDocument(doc Document) documentTarget {
	t := documentTarget{path: docPath(doc)}
	if d, ok := doc.(bufferIdentified); ok && d.BufferID() != 0 {
		t.id = d.BufferID()
	} else if doc != nil && reflect.ValueOf(doc).Comparable() {
		t.doc = doc
	}
	return t
}

func (t documentTarget) set() bool { return t.id != 0 || t.doc != nil }

func (t documentTarget) matches(doc Document) bool {
	if t.id != 0 {
		d, ok := doc.(bufferIdentified)
		return ok && d.BufferID() == t.id
	}
	return t.doc != nil && doc != nil && reflect.ValueOf(doc).Comparable() && t.doc == doc
}

func (m *Model) targetIndex(t documentTarget) int {
	for i := range m.ed.Tabs() {
		if t.matches(m.docAt(i)) {
			return i
		}
	}
	return -1
}

// docKey names the active document for the state that follows it: the occurrence
// highlight's pause, the find highlights' match cache and the Contents section. It is the
// document's buffer id, which the editor never gives to another document, so a preview
// tab that now shows another file of the same name, at the same text version, is another
// key. A document without an id is named by its tab and its name. The zero value names no
// document.
type docKey struct {
	id   pluginapi.BufferID
	tab  int
	name string
}

// activeDocKey returns the key of doc, the active document.
func (m *Model) activeDocKey(doc Document) docKey {
	if d, ok := doc.(bufferIdentified); ok && d.BufferID() != 0 {
		return docKey{id: d.BufferID()}
	}
	return docKey{tab: m.activeTab(), name: doc.Name()}
}
