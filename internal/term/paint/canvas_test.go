package paint

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/term/backend"
)

type writeOnlyFrame struct {
	backend.Surface
	t *testing.T
}

var _ backend.Surface = (*writeOnlyFrame)(nil)

func (f *writeOnlyFrame) CellAt(x, y int) backend.Cell {
	f.t.Errorf("unexpected CellAt(%d,%d) during resolution", x, y)
	return backend.Cell{}
}

func (f *writeOnlyFrame) ReadRow(pt geom.CellPoint, dst []backend.Cell) []backend.Cell {
	f.t.Errorf("unexpected ReadRow(%v) during resolution", pt)
	return dst
}

func (f *writeOnlyFrame) Clip(r geom.CellRect) backend.Surface {
	f.t.Errorf("unexpected backend Clip(%v)", r)
	return f.Surface.Clip(r)
}

func TestCanvasNestedClipAllocations(t *testing.T) {
	for _, tc := range []struct {
		name  string
		depth int
	}{
		{"nested", 2},
		{"deep", 32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buf := backend.NewBuffer(64, 2)
			var canvas Canvas
			frame := func() {
				canvas.Bind(buf)
				clip := &canvas
				for i := range tc.depth {
					r := buf.Bounds()
					r.Origin.X = i + 1
					clip = clip.Clip(r)
				}
				if clip.Bounds().Origin.X != tc.depth || clip.Bounds().Size.Width != 64-tc.depth {
					t.Fatalf("incorrect intersection: %v", clip.Bounds())
				}
				canvas.Release()
			}
			if got := testing.AllocsPerRun(100, frame); got != 0 {
				t.Errorf("nested clips allocated %.0f times per frame, want zero", got)
			}
		})
	}
}

func TestCanvasClipUsesRoot(t *testing.T) {
	var canvas Canvas
	for _, width := range []int{6, 8} {
		buf := backend.NewBuffer(width, 2)
		canvas.Bind(&writeOnlyFrame{Surface: buf, t: t})
		r := buf.Bounds()
		r.Origin.X = 2
		outer := canvas.Clip(r)
		inner := outer.Clip(geom.CellRect{Size: geom.CellSize{Width: 4, Height: 1}})
		glyph := Cell{Cell: backend.Cell{Content: "x", Width: 1, Bg: defaultDarkBg}}
		for x := range width {
			inner.Set(x, 0, glyph)
		}
		for x := range width {
			want := ""
			if x >= 2 && x < 4 {
				want = "x"
			}
			if got := buf.CellAt(x, 0).Content; got != want {
				t.Errorf("cell %d = %q, want %q", x, got, want)
			}
		}
		canvas.Release()
	}
}

func TestResolveBordersWithoutReads(t *testing.T) {
	for _, tc := range []struct {
		name string
		last int
		want string
	}{
		{"tee", 1, "┴"},
		{"cross", 2, "┼"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buf := backend.NewBuffer(3, 3)
			var canvas Canvas
			canvas.Bind(buf)
			canvas.borders.collapsed = true
			for y := 0; y <= tc.last; y++ {
				canvas.Set(1, y, Cell{Cell: backend.Cell{Content: "│"}, BorderStyle: BorderSingle})
			}
			for x := range 3 {
				canvas.Set(x, 1, Cell{Cell: backend.Cell{Content: "─"}, BorderStyle: BorderSingle})
			}
			canvas.target = &writeOnlyFrame{Surface: buf, t: t}
			NewPaintEngine().ResolveBorders(nil, &canvas)
			if got := buf.CellAt(1, 1).Content; got != tc.want {
				t.Errorf("junction = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCanvasDirectPaint(t *testing.T) {
	size := geom.CellSize{Width: 3, Height: 1}
	for _, tc := range []struct {
		name   string
		target backend.Surface
	}{
		{"buffer", backend.NewBuffer(size.Width, size.Height)},
		{"clip", backend.NewBuffer(8, 2).Clip(geom.CellRect{Size: size})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var canvas Canvas
			canvas.Bind(tc.target)
			line := backend.Cell{Content: "─", Width: 1}
			canvas.Set(1, 0, Cell{Cell: line, BorderStyle: BorderSingle})
			if got := tc.target.CellAt(1, 0); got != line {
				t.Fatalf("backend before commit = %+v, want %+v", got, line)
			}

			glyph := backend.Cell{Content: "x", Width: 1, Style: backend.CellBold}
			tc.target.Set(0, 0, glyph)
			NewPaintEngine().ApplySelection(&canvas, []SelectionRect{{Rect: canvas.Bounds()}})
			glyph.Style |= backend.CellReverse
			if got := tc.target.CellAt(0, 0); got != glyph {
				t.Errorf("selected backend cell = %+v, want %+v", got, glyph)
			}
			if got := canvas.CellAt(1, 0).BorderStyle; got != BorderSingle {
				t.Errorf("selected border = %v, want single", got)
			}
			canvas.Release()
			next := backend.NewBuffer(2, 1)
			canvas.Bind(next)
			if got := canvas.CellAt(1, 0); got != (Cell{}) {
				t.Errorf("new frame inherited %+v", got)
			}
		})
	}
}
