package style

import (
	"testing"

	"github.com/tbxark/gvim/internal/tui/grid"
	"github.com/tbxark/gvim/theme"
)

// TestThemeKeyIDsAreDenseUniqueAndRoundTrip pins the role table the provenance
// uses: every theme key has one dense non-zero id in table order, ids resolve back
// to exactly that key, and an alias resolves to the canonical key's id.
func TestThemeKeyIDsAreDenseUniqueAndRoundTrip(t *testing.T) {
	t.Parallel()
	keys := theme.Keys()
	seen := map[uint16]bool{}
	for i, key := range keys {
		id := KeyIDFor(key.Section, key.Key)
		if want := uint16(i + 1); id != want {
			t.Fatalf("KeyIDFor(%s) = %d, want the dense id %d", key.Name(), id, want)
		}
		if seen[id] {
			t.Fatalf("duplicate id %d", id)
		}
		seen[id] = true
		section, name, ok := KeyName(id)
		if !ok || section != key.Section || name != key.Key {
			t.Fatalf("KeyName(%d) = %s.%s (%v), want %s", id, section, name, ok, key.Name())
		}
	}
	if len(seen) != len(keys) {
		t.Fatalf("%d ids for %d keys", len(seen), len(keys))
	}
	if got, want := KeyID("ui.popup_fg"), KeyID("ui.popup_text_fg"); got != want || got == 0 {
		t.Errorf("alias ui.popup_fg id = %d, want the canonical %d", got, want)
	}
	if KeyIDFor("ui", "not_a_key") != 0 || KeyID("nonsense") != 0 {
		t.Error("an unknown key got a non-zero id")
	}
	if _, _, ok := KeyName(0); ok || func() bool { _, _, ok := KeyName(uint16(len(keys) + 1)); return ok }() {
		t.Error("an out-of-range id resolved")
	}
}

// TestRolesRecordTheirThemeKeys checks that New tags each role with the keys it
// reads, so a caller can paint a role without tagging it again. A side with no key
// stays unknown, and a blended color names no key.
func TestRolesRecordTheirThemeKeys(t *testing.T) {
	t.Parallel()
	dark, err := theme.Load("dark")
	if err != nil {
		t.Fatal(err)
	}
	s := New(dark)
	cases := []struct {
		name   string
		got    grid.Style
		fg, bg uint16
	}{
		{"Editor", s.Editor, KeyIDFor("editor", "fg"), KeyIDFor("editor", "bg")},
		{"Selection", s.Selection, KeyIDFor("editor", "fg"), KeyIDFor("editor", "selection_bg")},
		{"Status", s.Status, KeyIDFor("ui", "status_bar_fg"), KeyIDFor("ui", "status_bar_bg")},
		{"CurrentLine", s.CurrentLine, 0, KeyIDFor("editor", "current_line_bg")},
		{"DiagError", s.DiagError, KeyIDFor("diagnostic", "error_fg"), 0},
		{"Sticky", s.Sticky, KeyIDFor("editor", "fg"), 0},
	}
	for _, c := range cases {
		if c.got.FGKey != c.fg || c.got.BGKey != c.bg {
			t.Errorf("%s keys = %d/%d, want %d/%d", c.name, c.got.FGKey, c.got.BGKey, c.fg, c.bg)
		}
	}
}

// TestDecorRecordsTheKeyItRead checks that a decoration role names the key whose
// color it took from its fallback chain.
func TestDecorRecordsTheKeyItRead(t *testing.T) {
	t.Parallel()
	d := New(loadDark(t)).Decor
	cases := []struct {
		name string
		got  uint16
		want uint16
	}{
		{"IndentGuide", d.IndentGuide.FGKey, KeyIDFor("editor", "indentation_guide_fg")},
		{"IndentRainbow[0]", d.IndentRainbow[0].FGKey, KeyIDFor("editor", "indent_rainbow_1")},
		{"BracketRainbow[1]", d.BracketRainbow[1].FGKey, KeyIDFor("editor", "bracket_rainbow_2")},
		{"BracketMatch", d.BracketMatch.FGKey, KeyIDFor("editor", "bracket_match_fg")},
		{"TabHoverBG", d.TabHoverBG.BGKey, KeyIDFor("ui", "tab_hover_bg")},
	}
	for _, c := range cases {
		if c.want == 0 || c.got != c.want {
			t.Errorf("%s key = %d, want %d", c.name, c.got, c.want)
		}
	}
}

// TestTaggedStyleKeepsAnEmptySide checks that TaggedStyle overwrites only the sides
// it names, so re-tagging a role does not drop the key New recorded.
func TestTaggedStyleKeepsAnEmptySide(t *testing.T) {
	t.Parallel()
	base := grid.Style{FGKey: KeyIDFor("editor", "fg"), BGKey: KeyIDFor("editor", "bg")}
	got := TaggedStyle(base, "ui", "accent_fg", "", "")
	if got.FGKey != KeyIDFor("ui", "accent_fg") || got.BGKey != KeyIDFor("editor", "bg") {
		t.Errorf("TaggedStyle = %d/%d, want accent_fg/editor.bg", got.FGKey, got.BGKey)
	}
}

// TestOverlayRolesCarryThemeKeys checks the overlay construction tagging: the box,
// selection and border styles name the popup/accent keys they are built from, so
// palette, settings and popup rows inherit provenance for free.
func TestOverlayRolesCarryThemeKeys(t *testing.T) {
	t.Parallel()
	dark, err := theme.Load("dark")
	if err != nil {
		t.Fatal(err)
	}
	ov := NewOverlay(dark)
	if ov.Box.BGKey != KeyIDFor("ui", "popup_bg") || ov.Box.FGKey != KeyIDFor("ui", "popup_text_fg") {
		t.Errorf("Box keys = %d/%d, want popup_text_fg/popup_bg", ov.Box.FGKey, ov.Box.BGKey)
	}
	if ov.Selected.FGKey != KeyIDFor("ui", "accent_fg") || ov.Selected.BGKey != KeyIDFor("ui", "accent_bg") {
		t.Errorf("Selected keys = %d/%d, want accent_fg/accent_bg", ov.Selected.FGKey, ov.Selected.BGKey)
	}
	if ov.Focus.FGKey != KeyIDFor("ui", "accent_fg") || ov.Focus.BGKey != KeyIDFor("ui", "accent_bg") {
		t.Errorf("Focus keys = %d/%d, want accent_fg/accent_bg", ov.Focus.FGKey, ov.Focus.BGKey)
	}
	if ov.Border.FGKey != KeyIDFor("ui", "accent_bg") || ov.Border.BGKey != KeyIDFor("ui", "popup_bg") {
		t.Errorf("Border keys = %d/%d, want accent_bg/popup_bg", ov.Border.FGKey, ov.Border.BGKey)
	}
	if ov.Muted.FGKey != KeyIDFor("ui", "popup_text_fg") || ov.Muted.BGKey != KeyIDFor("ui", "popup_bg") {
		t.Errorf("Muted keys = %d/%d, want popup_text_fg/popup_bg", ov.Muted.FGKey, ov.Muted.BGKey)
	}
}
