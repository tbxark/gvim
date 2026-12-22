package reviewdiff

import (
	"testing"

	"github.com/tbxark/gvim/internal/tui/style"
	"github.com/tbxark/gvim/syntax"
	"github.com/tbxark/gvim/theme"
)

// TestNewStylesNameTheKeysOfSwappedColors checks the roles NewStyles copies from one
// chrome role and recolors from another: each swapped side names the key of the color
// it shows, so the theme inspector does not blame the role it was copied from.
func TestNewStylesNameTheKeysOfSwappedColors(t *testing.T) {
	t.Parallel()
	th, err := theme.Load("dark")
	if err != nil {
		t.Fatal(err)
	}
	st := NewStyles(th)
	key := style.KeyIDFor
	cases := []struct {
		name      string
		got, want uint16
	}{
		{"HeaderBar fg", st.HeaderBar.FGKey, key("editor", "fg")},
		{"HeaderPill bg", st.HeaderPill.BGKey, key("ui", "tab_active_bg")},
		{"HeaderWarning fg", st.HeaderWarning.FGKey, key("diagnostic", "warning_fg")},
		{"HunkHeader bg", st.HunkHeader.BGKey, st.Chrome.Sticky.BGKey},
		{"HunkHeaderCur fg", st.HunkHeaderCur.FGKey, key("ui", "accent_bg")},
		{"Filler bg", st.Filler.BGKey, key("editor", "bg")},
		{"SplitBorder bg", st.SplitBorder.BGKey, key("editor", "bg")},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s key = %d, want %d", c.name, c.got, c.want)
		}
	}
	if got, want := st.Syntax[syntax.KindKeyword].FGKey, key("syntax", "keyword"); got != want {
		t.Errorf("keyword fg key = %d, want syntax.keyword (%d)", got, want)
	}
	if st.HunkHeader.BG != st.Chrome.Sticky.BG {
		t.Fatalf("HunkHeader bg = %v, want the sticky blend %v", st.HunkHeader.BG, st.Chrome.Sticky.BG)
	}
}

// TestNewStylesFallbacksNameTheirKeys checks the fallbacks NewStyles takes when the
// theme gives a role no foreground: the copied role names the key it fell back to.
func TestNewStylesFallbacksNameTheirKeys(t *testing.T) {
	t.Parallel()
	st := NewStyles(theme.Theme{})
	if got, want := st.HunkHeader.FGKey, style.KeyIDFor("editor", "fg"); got != want {
		t.Errorf("HunkHeader fg key = %d, want editor.fg (%d)", got, want)
	}
	if got, want := st.HeaderPill.FGKey, style.KeyIDFor("ui", "tab_active_fg"); got != want {
		t.Errorf("HeaderPill fg key = %d, want ui.tab_active_fg (%d)", got, want)
	}
}
