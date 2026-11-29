package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/tbxark/gvim/editor"
	"github.com/tbxark/gvim/internal/tui/prompt"
)

// forceSaver is the optional forced save of the editor. A save that finds the file
// changed on disk asks whether to overwrite it, and Yes plans the save with
// PlanSaveForce. An editor without it only shows the refusal.
type forceSaver interface {
	PlanSaveForce() (editor.SavePlan, error)
}

// overwriteSaveTag is the tag of the Overwrite question. f is the flow the save
// belongs to, which goes on once the file is written.
type overwriteSaveTag struct {
	f      flow
	target documentTarget
}

// askOverwriteSave asks whether the active document may be saved over the file that
// changed on disk. It reports false, and asks nothing, when the editor cannot force a
// save. The refusal stays in the notice row, so No or Esc leave it showing.
func (m *Model) askOverwriteSave(err error, f flow, target documentTarget) bool {
	if _, ok := m.ed.(forceSaver); !ok {
		return false
	}
	if i := m.targetIndex(target); i < 0 || docPath(m.docAt(i)) != target.path {
		return false
	}
	m.notice = err.Error()
	q := "File changed on disk. Overwrite it?"
	m.pushOverlay(prompt.NewConfirmWith(m.styles, q, overwriteSaveTag{f: f, target: target}, prompt.ConfirmOptions{Title: uiText("gvim.dialog.title.replace_file", "Replace File")}))
	return true
}

// overwriteAnswer applies the answer to the Overwrite question: Yes writes the buffer
// over the file and goes on with the flow.
func (m *Model) overwriteAnswer(tag overwriteSaveTag, d prompt.Done) tea.Cmd {
	fs, ok := m.ed.(forceSaver)
	as, ok2 := m.ed.(asyncSaver)
	if d.Outcome != prompt.Yes || !ok || !ok2 {
		return nil
	}
	i := m.targetIndex(tag.target)
	if i < 0 || docPath(m.docAt(i)) != tag.target.path {
		return nil
	}
	active := m.activeTab()
	if i != active {
		t := m.tabPort()
		if t == nil {
			return nil
		}
		t.ActivateTab(i)
		defer t.ActivateTab(active)
	}
	m.notice = ""
	p, err := fs.PlanSaveForce()
	return m.planned(as, p, err, tag.f, false, false)
}
