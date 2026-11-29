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
