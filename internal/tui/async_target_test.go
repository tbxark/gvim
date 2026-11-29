package tui

import (
	"context"
	"os"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/tbxark/gvim/document"
	"github.com/tbxark/gvim/editor"
	"github.com/tbxark/gvim/internal/tui/dialog"
	"github.com/tbxark/gvim/pluginapi"
)

// asyncTargetEditor uses real documents and save plans, with the identities the app exposes.
type asyncTargetEditor struct{ *largeEditor }
type targetView struct{ *largeView }

func (v targetView) BufferID() pluginapi.BufferID { return pluginapi.BufferID(v.d.ID()) }
func (e asyncTargetEditor) Active() Document {
	d := e.ed.Active()
	if d == nil {
		return nil
	}
	return targetView{&largeView{d: d, e: e.largeEditor}}
}

func TestCloseAfterSaveRejectsReopenedDocument(t *testing.T) {
	t.Parallel()
	m, e, a, _ := asyncTargetModel(t)
	e.ed.Do("insert_char", map[string]any{"text": "x"})
	m.requestClose(0)
	d := m.dialogs.(*fakeDialogs)
	f := d.last(t).tag.(unsavedTag).f
	msgs := runCmd(m.unsavedAnswer(f, dialog.ChoiceSave))
	must(t, e.ed.CloseTab(0, true))
	must(t, e.ed.OpenFile(a))
	for _, msg := range msgs {
		_, cmd := m.Update(msg)
		settleAll(m, cmd)
	}
	if tabs := e.ed.Tabs(); len(tabs) != 2 {
		t.Fatalf("save completion closed a replacement tab: %+v", tabs)
	}
}
func (e asyncTargetEditor) DocAt(i int) Document {
	d := e.ed.DocAt(i)
	if d == nil {
		return nil
	}
	return targetView{&largeView{d: d, e: e.largeEditor}}
}
func (e asyncTargetEditor) PlanSaveForce() (editor.SavePlan, error) { return e.ed.PlanSaveForce() }
func (e asyncTargetEditor) WriteSaveContext(ctx context.Context, p editor.SavePlan) []document.SaveResult {
	return p.RunContext(ctx)
}

func asyncTargetModel(t *testing.T) (*Model, asyncTargetEditor, string, string) {
	t.Helper()
	a, b := writeAutoSaveFile(t, "aaa\n"), writeAutoSaveFile(t, "bbb\n")
	e := asyncTargetEditor{newLargeEditor(t, a, b)}
	e.ed.ActivateTab(0)
	m := New(Deps{Editor: e, Explorer: newFakeTree(3), Keys: testKeys(), Clock: testClock})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.dialogs = &fakeDialogs{}
	return m, e, a, b
}

func TestDelayedPasteKeepsItsDocument(t *testing.T) {
	t.Parallel()
	for _, failRead := range []bool{false, true} {
		t.Run(map[bool]string{false: "text", true: "register fallback"}[failRead], func(t *testing.T) {
			m, e, _, _ := asyncTargetModel(t)
			cb := recClipboard{text: "paste"}
			if failRead {
				cb.err = os.ErrPermission
				e.ed.Do("select_all", nil)
				e.ed.Do("copy", nil)
			}
			m.SetDock(DockPorts{Clipboard: cb})
			cmd, ok := m.editorPaste("paste", nil)
			if !ok || cmd == nil {
				t.Fatal("paste did not start")
			}
			e.ed.ActivateTab(1)
			settleAll(m, cmd)
			if got := e.ed.Active().Buffer.Text(); got != "bbb\n" {
				t.Fatalf("delayed paste changed another document to %q", got)
			}
		})
	}
}

func TestOverwriteSaveKeepsInitiatingDocument(t *testing.T) {
	t.Parallel()
	for _, when := range []string{"before result", "at prompt"} {
		for _, closeTarget := range []bool{false, true} {
			t.Run(when+"/"+map[bool]string{false: "switched", true: "closed and reopened"}[closeTarget], func(t *testing.T) {
				m, e, a, b := asyncTargetModel(t)
				e.ed.Do("insert_char", map[string]any{"text": "x"})
				must(t, os.WriteFile(a, []byte("external\n"), 0o644))
				cmd := m.save()
				if when == "at prompt" {
					settleAll(m, cmd)
					cmd = nil
					if len(m.overlays) != 1 {
						t.Fatal("save did not ask to overwrite")
					}
				}
				if closeTarget {
					must(t, e.ed.CloseTab(0, true))
					must(t, e.ed.OpenFile(a))
					e.ed.Do("insert_char", map[string]any{"text": "replacement"})
				} else {
					e.ed.ActivateTab(1)
					e.ed.Do("insert_char", map[string]any{"text": "y"})
				}
				settleAll(m, cmd)
				if len(m.overlays) > 0 {
					settleAll(m, press(m, typed("y")))
				}
				want := "xaaa\n"
				if closeTarget {
					want = "external\n"
				}
				if got := saveFileText(a); got != want {
					t.Errorf("initiating file = %q, want %q", got, want)
				}
				if got := saveFileText(b); got != "bbb\n" {
					t.Errorf("unrelated file overwritten: %q", got)
				}
			})
		}
	}
}

func TestDelayedPasteKeepsItsPanel(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"other panel", "reused id", "editor", "panel from editor"} {
		t.Run(change, func(t *testing.T) {
			m, rt := widgetPanelModel(t)
			mount := widgetMountFixture()
			mount.Panel = pluginapi.WidgetPanel{Root: pluginapi.Widget{Kind: pluginapi.WidgetText, Key: "q", Text: "before"}, FocusKey: "q"}
			must(t, m.plug.host.MountWidgetPanel("p", 7, mount))
			if change == "panel from editor" {
				m.focusEditor()
			}
			m.SetDock(DockPorts{Clipboard: recClipboard{text: "late"}})
			cmd, ok := m.editorPaste("paste", nil)
			if !ok || cmd == nil {
				t.Fatal("paste did not start")
			}
			switch change {
			case "other panel":
				must(t, m.plug.host.MountWidgetPanel("p", 8, mount))
			case "reused id":
				m.plug.host.UnmountWidgetPanel(7)
				must(t, m.plug.host.MountWidgetPanel("p", 7, mount))
			case "editor":
				m.focusEditor()
			case "panel from editor":
				m.focusPluginPanel(7)
			}
			rt.emitted = nil
			settleAll(m, cmd)
			if got := lastWidgetEvent(rt, "change"); got != nil {
				t.Fatalf("stale paste changed a panel: %+v", got)
			}
			if got := m.ed.(*fakeEditor).actions; len(got) != 0 {
				t.Fatalf("stale paste reached editor: %v", got)
			}
		})
	}
}
func TestCloseAfterSaveFollowsDocumentAcrossReorder(t *testing.T) {
	t.Parallel()
	m, e, a, b := asyncTargetModel(t)
	e.ed.Do("insert_char", map[string]any{"text": "x"})
	m.requestClose(0)
	d := m.dialogs.(*fakeDialogs)
	f := d.opened[len(d.opened)-1].tag.(unsavedTag).f
	cmd := m.unsavedAnswer(f, dialog.ChoiceSave)
	must(t, e.ed.MoveTab(e.ed.ActiveID(), 1))
	settleAll(m, cmd)
	tabs := e.ed.Tabs()
	if len(tabs) != 1 || tabs[0].Path != b {
		t.Fatalf("remaining tabs = %+v, want only %s (saved %s must close)", tabs, b, a)
	}
}

func TestFloatReleaseEndsRootDrag(t *testing.T) {
	t.Parallel()
	m, _ := widgetPanelModel(t)
	must(t, m.plug.host.MountWidgetPanel("p", 7, widgetMountFixture()))
	m.paint()
	mp := m.plug.panels.get(7)
	m.drag = drag{active: true, tick: 7, last: tea.Mouse{X: 1, Y: m.height + 2, Button: tea.MouseLeft}}
	m.Update(tea.MouseReleaseMsg(tea.Mouse{X: mp.rect.X + 2, Y: mp.rect.Y + 2, Button: tea.MouseLeft}))
	if m.drag.active || m.drag.tick != 0 {
		t.Fatalf("release inside float left root drag running: %+v", m.drag)
	}
	before := slices.Clone(m.ed.(*fakeEditor).extends)
	if cmd := m.dragScroll(dragScrollMsg{seq: 7}); cmd != nil {
		t.Fatal("released gesture scheduled another autoscroll")
	}
	if !slices.Equal(before, m.ed.(*fakeEditor).extends) {
		t.Fatal("released gesture extended selection")
	}
}
