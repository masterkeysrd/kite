// Regression tests for grouped tables — covers collapsed borders around spanning cells.
package regressions

import (
	"math"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	g "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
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
			env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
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

func TestHeaderJunctionPaintOrder(t *testing.T) {
	for _, tc := range []struct {
		name   string
		border gs.Border
	}{
		{"single", gs.BorderAll(1, gs.Black)},
		{"rounded", gs.BorderRounded(1, gs.Black, 5)},
		{"double-width", gs.BorderAll(2, gs.Black)},
	} {
		for _, grid := range []struct {
			name string
			mode gs.BorderCollapseMode
			span int
		}{
			{"collapse", gs.BorderCollapse, 1},
			{"collapse-span", gs.BorderCollapse, 2},
			{"separate", gs.BorderSeparate, 1},
			{"separate-span", gs.BorderSeparate, 2},
		} {
			t.Run(tc.name+"/"+grid.name, func(t *testing.T) {
				checkHeaderJunctions(t, tc.border, grid.mode, grid.span)
			})
		}
	}
}

func checkHeaderJunctions(t *testing.T, border gs.Border, mode gs.BorderCollapseMode, span int) {
	t.Helper()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 160},
	})
	table := gs.S().Width(gs.Pct(100)).Border(border).BorderCollapse(mode)
	cell := gs.S().Padding(8).Border(border)
	head := cell.Background(gs.RGB(210, 30, 40))
	a, b := g.TH(head, "A").SetRowSpan(span), g.TH(head, "B")
	bottom := g.TD(cell, "D").SetColSpan(3 - span)
	env.Window.Body().AppendChild(g.Table(table, g.THead(
		g.TR(a, b, g.TH(head, "C")),
		g.TR(bottom, g.TD(cell, "E")),
	)))
	env.Flush()
	qs := env.LastScene().Rects
	lastFill, firstStroke, fills := -1, len(qs), 0
	for i, q := range qs {
		if q.Background == backend.RGBA8(210, 30, 40, 255) {
			lastFill = i
			fills++
		}
		if q.BorderWidths != (backend.BorderWidths{}) {
			firstStroke = min(firstStroke, i)
		}
	}
	if fills != 3 || firstStroke == len(qs) {
		t.Fatalf("header fills=%d first stroke=%d of %d", fills, firstStroke, len(qs))
	}
	if mode == gs.BorderSeparate {
		if firstStroke >= lastFill || qs[lastFill].CornerRadii.TopRight != border.Radius.TopRight {
			t.Error("separate borders must retain box order and corner radii")
		}
		return
	}
	if firstStroke <= lastFill {
		t.Errorf("first border at %d must follow last header fill at %d", firstStroke, lastFill)
	}
	w := border.Widths.Top
	for _, el := range []*g.TableCellElement{a, b} {
		x, y, width, _ := gfxBounds(t, env, el)
		edge := float32(math.Round(float64(x + width)))
		for _, dx := range []float32{-1.25, -0.75, -0.25, 0.25} {
			for _, dy := range []float32{0.25, 0.75} {
				px, py := edge+dx*w, y+dy*w
				var got backend.Color
				for i, q := range qs {
					bg, stroke := countQuadsCoveringPoint(qs[i:i+1], px, py)
					if bg != 0 {
						got = q.Background
					}
					if stroke != 0 {
						got = q.BorderColor
					}
				}
				if got != backend.RGBA8(0, 0, 0, 255) {
					t.Errorf("junction (%g,%g) = %v, want black", px, py, got)
				}
			}
		}
	}
}

func TestCollapsedOuterCorners(t *testing.T) {
	for _, tc := range []struct {
		name              string
		table, head, body float32
	}{
		{"cells win top", 2, 2, 1},
		{"equal", 1, 1, 1},
		{"cells win", 1, 2, 2},
		{"table wins", 2, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkOuterCorners(t, tc.table, tc.head, tc.body)
		})
	}
}

func checkOuterCorners(t *testing.T, table, head, body float32) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 160},
	})
	line := gs.RGBA(15, 23, 42, 64)
	cell := gs.S().Padding(8)
	th := cell.Border(gs.BorderAll(head, line)).Background(gs.RGB(210, 30, 40))
	td := cell.Border(gs.BorderAll(body, line))
	tbl := g.Table(
		g.THead(g.TR(g.TH(th, "A"), g.TH(th, "B"))),
		g.TBody(g.TR(g.TD(td, "C"), g.TD(td, "D"))),
	).Style(gs.S().Width(gs.Pct(100)).Border(gs.BorderAll(table, line)).
		BorderCollapse(gs.BorderCollapse))
	env.Window.Body().AppendChild(tbl)
	env.Flush()
	x, y, w, h := gfxBounds(t, env, tbl)
	snap := func(v float32) float32 { return float32(math.Round(float64(v))) }
	left, top, right, bottom := snap(x), snap(y), snap(x+w), snap(y+h)
	qs := env.LastScene().DocumentRects()
	in := min(table, head, body) / 4
	for _, p := range []struct {
		name string
		x, y float32
	}{
		{"top left", left + in, top + in},
		{"top right", right - in, top + in},
		{"bottom left", left + in, bottom - in},
		{"bottom right", right - in, bottom - in},
	} {
		if _, hits := countQuadsCoveringPoint(qs, p.x, p.y); hits != 1 {
			t.Errorf("%s corner (%g,%g): strokes=%d, want 1", p.name, p.x, p.y, hits)
		}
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
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 600, Height: 320},
	})
	table := gs.S().Width(gs.Pct(100)).Border(border).BorderCollapse(mode)
	cell := gs.S().Padding(8, 12).Border(border)
	head := cell.Background(gs.RGB(210, 30, 40))
	body := cell.Background(gs.White)
	group := cell.Background(gs.RGB(40, 50, 60))
	td := func(s string) *g.TableCellElement { return g.TD(body, s) }
	release := g.TD(group, "Release").SetRowSpan(2)
	foot := g.TD(group, "Footer").SetColSpan(4)
	env.Window.Body().AppendChild(g.Table(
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
