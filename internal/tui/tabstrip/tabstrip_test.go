package tabstrip

import (
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tbxark/gvim/internal/tui/frame"
	"github.com/tbxark/gvim/internal/tui/grid"
	"github.com/tbxark/gvim/internal/tui/icons"
	"github.com/tbxark/gvim/internal/tui/style"
)

func TestActiveTabBoundariesMatch(t *testing.T) {
	tabs := []frame.TabInfo{{Name: "one.go"}, {Name: "two.go", Active: true}, {Name: "three.go"}}
	s := frame.PlaceStrip(0, 60, tabs, 0, icons.Plain)
	st := style.Styles{TabBar: grid.Style{BG: ansi.BasicColor(0)}, TabActive: grid.Style{BG: ansi.BasicColor(4)}, Scrollbar: grid.Style{FG: ansi.BasicColor(8)}}
	g := grid.New(60, 1)
	Draw(g, st, 0, 0, s, frame.HitTarget{})
	var boundaries []grid.Cell
	for i, r := range s.Runs {
		if i > 0 && r.Kind == frame.HitTab && r.Index != s.Runs[i-1].Index && s.Runs[i-1].Kind == frame.HitTab {
			boundaries = append(boundaries, g.At(r.X, 0))
			if got := g.At(r.X+1, 0).Text; got != " " {
				t.Errorf("tab %d: cell after divider = %q, want padding", r.Index, got)
			}
			if hit, ok := runAt(s.Runs, r.X+1); !ok || hit.Kind != frame.HitTab || hit.Index != r.Index {
				t.Errorf("tab %d: padding hit = %+v", r.Index, hit)
			}
		}
	}
	if len(boundaries) != 2 || boundaries[0].Text != "│" || boundaries[1].Text != "│" || boundaries[0].Style != boundaries[1].Style {
		t.Fatalf("boundaries = %+v, want matching vertical lines", boundaries)
	}
}

func TestPreviewItalicAndTabCloseHoverColors(t *testing.T) {
	tabs := []frame.TabInfo{{Name: "a.go", Preview: true}, {Name: "b.go", Active: true}}
	s := frame.PlaceStrip(0, 60, tabs, 0, icons.Plain)
	hoverBG := color.RGBA{R: 0x22, G: 0x33, B: 0x44, A: 0xff}
	closeFG := color.RGBA{R: 0xff, G: 0x55, B: 0x55, A: 0xff}
	st := style.Styles{
		TabBar:    grid.Style{BG: color.RGBA{R: 0x11, G: 0x11, B: 0x11, A: 0xff}},
		Tab:       grid.Style{BG: color.RGBA{R: 0x18, G: 0x18, B: 0x18, A: 0xff}, FG: color.RGBA{R: 0xcc, G: 0xcc, B: 0xcc, A: 0xff}},
		TabActive: grid.Style{BG: color.RGBA{R: 0x00, G: 0xAD, B: 0xD8, A: 0xff}, FG: color.RGBA{R: 0x00, G: 0x00, B: 0x00, A: 0xff}},
		Decor: style.Decor{
			TabHoverBG:      grid.Style{BG: hoverBG, BGKey: 7},
			TabCloseHoverFG: grid.Style{FG: closeFG, FGKey: 9},
		},
	}
	g := grid.New(60, 1)
	hover := frame.HitTarget{Kind: frame.HitTabClose, Index: 0}
	Draw(g, st, 0, 0, s, hover)

	var labelX, closeX int
	for _, r := range s.Runs {
		if r.Index == 0 && r.Kind == frame.HitTab && labelX == 0 {
			labelX = r.X + 2
		}
		if r.Index == 0 && r.Kind == frame.HitTabClose {
			closeX = r.X
		}
	}
	labelCell := g.At(labelX, 0)
	if !labelCell.Style.Italic {
		t.Fatal("preview tab label was not drawn italic")
	}
	if labelCell.Style.BG != hoverBG || labelCell.Style.BGKey != 7 {
		t.Fatalf("hovered inactive tab BG = %v key %d, want %v key 7", labelCell.Style.BG, labelCell.Style.BGKey, hoverBG)
	}
	closeCell := g.At(closeX, 0)
	if closeCell.Style.FG != closeFG || closeCell.Style.FGKey != 9 {
		t.Fatalf("hovered tab close FG = %v key %d, want %v key 9", closeCell.Style.FG, closeCell.Style.FGKey, closeFG)
	}
	for _, r := range s.Runs {
		if r.Kind == frame.HitTabNew {
			if newCell := g.At(r.X, 0); newCell.Style.BG == hoverBG {
				t.Fatalf("HitTabNew cell got tab hover BG %v", hoverBG)
			}
		}
	}
}

// runAt returns the strip run covering column x.
func runAt(runs []frame.Run, x int) (frame.Run, bool) {
	for _, r := range runs {
		if x >= r.X && x < r.X+r.W {
			return r, true
		}
	}
	return frame.Run{}, false
}
