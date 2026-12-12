// Regression tests for grouped tables — covers collapsed borders around spanning cells.
package regressions

import (
	"testing"

	g "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	gs "github.com/masterkeysrd/kite/gfx/style"
	e "github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestGroupedCollapseTerm(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		border                style.Border
		mode                  style.BorderCollapseMode
		vertical, start, join string
	}{
		{"single", style.SingleBorder(), style.BorderCollapse, "│", "├", "┤"},
		{"rounded", style.RoundedBorder(), style.BorderCollapse, "│", "├", "┤"},
		{"double", style.DoubleBorder(), style.BorderCollapse, "║", "╠", "╣"},
		{"separate", style.SingleBorder(), style.BorderSeparate, "│", "┌", "┐"},
		{"separate-rounded", style.RoundedBorder(), style.BorderSeparate, "│", "╭", "╮"},
		{"separate-double", style.DoubleBorder(), style.BorderSeparate, "║", "╔", "╗"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, 80, 24)
			defer env.Close()
			header := style.RGB(210, 30, 40)
			cell := style.S().Padding(0, 1).Border(tc.border.Color(style.RGB(50, 60, 70)))
			head := cell.Background(header)
			body := cell.Background(style.RGB(20, 30, 40))
			group := cell.Background(style.RGB(40, 50, 60))
			table := style.S().Width(style.Pct(100)).Border(tc.border).
				BorderCollapse(tc.mode)
			parent := style.S().Background(style.RGB(12, 14, 16))
			if tc.name == "rounded" {
				table = table.Background(style.RGB(30, 35, 40))
			}
			row := style.S().Background(style.RGB(160, 60, 40))
			td := func(s string) *e.TableCellElement { return e.TD(s).Style(body) }
			tbl := e.Table(
				e.THead(e.TR(row, e.TH(head, "Group"), e.TH(head, "Port"),
					e.TH(head, "Engine"), e.TH(head, "Status"))),
				e.TBody(
					e.TR(
						e.TD(group, "Release").SetRowSpan(2),
						td("gfx"), td("GPU"), td("Active"),
					),
					e.TR(td("term"), td("UV"), td("Active")),
					e.TR(
						e.TD(group, "Core"),
						td("layout"), td("Grid"), td("Port-neutral"),
					),
				),
				e.TFoot(e.TR(e.TD(group, "Footer").SetColSpan(4))),
			).Style(table)
			env.Mount(e.Box(parent, tbl))
			env.RenderFrame()
			s := env.Backend.LastFrame().Surface
			left, top, end, foot := 0, 2, 6, 8
			if tc.mode == style.BorderSeparate {
				left, top, end, foot = 1, 4, 9, 13
			}
			if got := s.CellAt(left, top).Content; got != tc.start {
				t.Errorf("Release left join: %q, want %q", got, tc.start)
			}
			for y := top + 1; y < end; y++ {
				if got := s.CellAt(left, y).Content; got != tc.vertical {
					t.Errorf("Release left y=%d: %q, want %q", y, got, tc.vertical)
				}
			}
			if s.CellAt(left+1, left+1).Bg != header {
				t.Error("missing header fill")
			}
			right := 79 - left
			for _, p := range [][2]int{
				{left, left}, {left, left + 1}, {5, left},
				{right, left}, {right, left + 1}, {5, left + 2},
			} {
				if got := s.CellAt(p[0], p[1]).Bg; got != header {
					t.Errorf("header border %v: %v, want %v", p, got, header)
				}
			}
			if got := s.CellAt(79-left, foot).Content; got != tc.join {
				t.Errorf("footer right: %q, want %q", got, tc.join)
			}
			if got := s.CellAt(79-left, foot+1).Content; got != tc.vertical {
				t.Errorf("footer side: %q, want %q", got, tc.vertical)
			}
		})
	}
}

func TestGroupedCollapseGFX(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mode   gs.BorderCollapseMode
		border gs.Border
	}{
		{"single", gs.BorderCollapse, gs.BorderAll(1, gs.Black)},
		{"rounded", gs.BorderCollapse, gs.BorderRounded(1, gs.Black, 5)},
		{"wide", gs.BorderCollapse, gs.BorderAll(2, gs.Black)},
		{"separate", gs.BorderSeparate, gs.BorderAll(1, gs.Black)},
		{"separate-rounded", gs.BorderSeparate, gs.BorderRounded(1, gs.Black, 5)},
		{"separate-wide", gs.BorderSeparate, gs.BorderAll(2, gs.Black)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkGroupedGFX(t, tc.mode, tc.border)
		})
	}
}

func checkGroupedGFX(t *testing.T, mode gs.BorderCollapseMode, border gs.Border) {
	env := gfxtest.New(t, 600, 320)
	table := gs.S().Width(gs.Pct(100)).Border(border).BorderCollapse(mode)
	cell := gs.S().Padding(8, 12).Border(border)
	head := cell.Background(gs.RGB(210, 30, 40))
	body := cell.Background(gs.White)
	group := cell.Background(gs.RGB(40, 50, 60))
	td := func(s string) *g.TableCellElement { return g.TD(body, s) }
	release := g.TD(group, "Release").SetRowSpan(2)
	foot := g.TD(group, "Footer").SetColSpan(4)
	env.Mount(g.Table(
		g.THead(g.TR(g.TH(head, "Group"), g.TH(head, "Port"),
			g.TH(head, "Engine"), g.TH(head, "Status"))),
		g.TBody(
			g.TR(release, td("gfx"), td("GPU"), td("Active")),
			g.TR(td("term"), td("UV"), td("Active")),
			g.TR(g.TD(group, "Core"), td("layout"), td("Grid"), td("Port-neutral")),
		),
		g.TFoot(g.TR(foot)),
	).Style(table))
	env.Flush()
	qs := env.LastScene().Rects
	if len(qs) < 2 {
		t.Fatal("no table quads")
	}
	qs = qs[1:]
	_, y, _, h := gfxBounds(t, env, release)
	_, fy, _, _ := gfxBounds(t, env, foot)
	w := border.Widths.Left
	for _, p := range []struct {
		name string
		x, y float32
	}{
		{"Release", w / 4, y + h/2},
		{"header left", w / 4, 10},
		{"header right", 600 - w/4, 10},
		{"header top", 10, w / 4},
		{"footer join", 600 - w/4, fy + 0.5},
		{"footer side", 600 - w/4, fy + w + 0.5},
	} {
		bg, hits := countQuadsCoveringPoint(qs, p.x, p.y)
		if hits != 1 || bg != 0 {
			t.Errorf("%s: strokes=%d fills=%d, want 1/0", p.name, hits, bg)
		}
	}
	if bg, _ := countQuadsCoveringPoint(qs, 10, 10); bg != 1 {
		t.Errorf("header interior fills=%d, want 1", bg)
	}
	if mode == gs.BorderSeparate {
		return
	}
	for _, q := range qs {
		if q.BorderWidths.Left > 0 && q.Bounds.Origin.Y > 0 && q.CornerRadii.TopLeft != 0 {
			t.Errorf("left junction rounded at %v", q.Bounds)
		}
		if q.BorderWidths.Right > 0 && q.Bounds.Origin.Y > fy && q.CornerRadii.TopRight != 0 {
			t.Errorf("footer junction rounded at %v", q.Bounds)
		}
	}
}
