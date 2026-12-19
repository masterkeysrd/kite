package element_test

import (
	"image/color"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/kitex"
	el "github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
)

var canvasModes = []struct {
	name string
	mode el.CanvasMode
	w, h int
}{
	{"block", el.CanvasBlock, 1, 1},
	{"half", el.CanvasHalfBlock, 1, 2},
	{"braille", el.CanvasBraille, 2, 4},
}

var ink = color.NRGBA{R: 231, A: 255}
var paper = color.NRGBA{B: 202, A: 255}

func TestCanvasPrimitives(t *testing.T) {
	r := geom.CellRect{Size: geom.CellSize{Width: 3, Height: 3}}
	for _, m := range canvasModes {
		t.Run(m.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 8, Height: 5})
			defer env.Close()
			canvas := el.Canvas(3, 3, m.mode)
			env.Mount(el.Box(canvas))
			env.Flush()
			c := canvas.Context()
			c.Color, c.Background = ink, paper
			for _, tc := range []struct {
				name string
				want [3]string
			}{
				{"set", [3]string{"█.. ... ...", "▀.. ...", "⠁."}},
				{"line", [3]string{"█.. .█. ..█", "▀▄. ..▀", "⠑⠄"}},
				{"rect", [3]string{"███ █.█ ███", "▀▀▀ ▀▀▀", "⠯⠇"}},
				{"fill", [3]string{"███ ███ ███", "▀▀▀ ▀▀▀", "⠿⠇"}},
				{"circle", [3]string{".█. █.█ .█.", "▄▀▄ .▀.", "⠪⠂"}},
				{"text", [3]string{"A│C ... ...", "... ...", ".."}},
				{"clear", [3]string{"... ... ...", "... ...", ".."}},
			} {
				c.Clear()
				switch tc.name {
				case "set":
					c.Set(0, 0)
					c.Set(-1, 0)
					c.Set(3, 0)
					c.Set(0, 3)
				case "line":
					c.Line(geom.CellPoint{X: -2, Y: -2}, geom.CellPoint{X: 4, Y: 4})
				case "rect":
					c.Rect(r)
				case "fill":
					c.FillRect(geom.CellRect{
						Origin: geom.CellPoint{X: -1, Y: -1},
						Size:   geom.CellSize{Width: 5, Height: 5},
					})
				case "circle":
					c.Circle(geom.CellPoint{X: 1, Y: 1}, 1)
				case "text":
					c.Text(-1, 0, "0A│CD")
				case "clear":
					c.FillRect(r)
					c.Clear()
				}
				env.Flush()
				fb := env.Backend.LastFrame().Surface
				if fb == nil {
					t.Fatal("missing frame")
				}
				for y, row := range strings.Fields(tc.want[m.mode]) {
					for x, ch := range []rune(row) {
						got := fb.CellAt(x, y)
						if ch == '.' && strings.TrimSpace(got.Content) == "" {
							continue
						}
						if got.Content != string(ch) || got.Fg != color.RGBA(ink) {
							t.Errorf("%s (%d,%d): got %+v, want %c in red", tc.name, x, y, got, ch)
						}
						if m.mode == el.CanvasBlock && got.Bg != color.RGBA(paper) {
							t.Errorf("%s background = %v", tc.name, got.Bg)
						}
						both := tc.name == "fill" || tc.name == "rect" && x != 1
						if m.mode == el.CanvasHalfBlock && both && y == 0 && got.Bg != got.Fg {
							t.Errorf("%s lower half = %v", tc.name, got.Bg)
						}
					}
				}
			}
		})
	}
}

func TestCanvasIntrinsicSize(t *testing.T) {
	for _, m := range canvasModes {
		t.Run(m.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 24, Height: 16})
			defer env.Close()
			canvas := el.Canvas(5, 9, m.mode)
			env.Mount(el.Box(canvas))
			for _, size := range []geom.CellSize{{Width: 5, Height: 9}, {Width: 8, Height: 12}} {
				canvas.Resize(size.Width, size.Height, m.mode)
				env.Flush()
				ro := env.Engine.RenderObject(canvas)
				if ro == nil || ro.Fragment() == nil {
					t.Fatal("expected a laid-out canvas")
				}
				want := geom.CellSize{
					Width:  (size.Width + m.w - 1) / m.w,
					Height: (size.Height + m.h - 1) / m.h,
				}
				if got := geom.SizeAs[int](ro.Fragment().Size); got != want {
					t.Errorf("intrinsic size = %v, want %v", got, want)
				}
			}
		})
	}
}

func TestCanvasCoordinatesAndResize(t *testing.T) {
	for _, m := range canvasModes {
		t.Run(m.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 18, Height: 12})
			defer env.Close()
			canvas := el.Canvas(10*m.w, 9*m.h, m.mode).Style(style.S().Padding(1).
				Border(style.SingleBorder()))
			var local, screen geom.Point
			canvas.OnClick(func(e *event.MouseEvent) {
				local, screen = e.Local, e.Screen
			})
			env.Mount(el.Box(canvas))
			env.Flush()
			c := canvas.Context()
			c.Set(0, 0)
			ro := env.Engine.RenderObject(canvas)
			if ro == nil || !ro.IsDirtyPaint() || ro.IsDirtyLayout() {
				t.Fatal("drawing should invalidate paint only")
			}
			env.Flush()
			env.Click(4, 3)
			env.Flush()
			want := geom.Point{X: float32(2 * m.w), Y: float32(m.h)}
			if local != want || screen != (geom.Point{X: 4, Y: 3}) {
				t.Errorf("local=%v want %v screen=%v", local, want, screen)
			}
			var calls int
			canvas.OnEvent(event.EventCanvasResize, func(ev event.Event) {
				calls++
				e, ok := ev.(*event.ResizeEvent)
				if !ok || e.Width != 16 || e.Height != 24 || e.Target() != canvas {
					t.Errorf("resize: %+v", ev)
				}
			})
			canvas.Resize(10*m.w, 9*m.h, m.mode)
			canvas.Resize(16, 24, m.mode)
			env.Flush()
			newSize := geom.CellSize{Width: 16, Height: 24}
			if calls != 1 || c != canvas.Context() || c.Size() != newSize {
				t.Errorf("resize count %d size %v", calls, c.Size())
			}
			if strings.ContainsAny(env.DumpText(), "█▀⠁") {
				t.Error("resize retained pixels")
			}
		})
	}
}

func TestCanvasColors(t *testing.T) {
	for _, tc := range []struct {
		mode   el.CanvasMode
		glyph  string
		fg, bg color.NRGBA
	}{
		{el.CanvasHalfBlock, "▀", paper, ink},
		{el.CanvasBraille, "⠃", paper, color.NRGBA{}},
	} {
		env := termtest.New(t, termtest.Config{Width: 5, Height: 3})
		canvas := el.Canvas(2, 4, tc.mode)
		c := canvas.Context()
		c.Color = ink
		c.Set(0, 1)
		c.Color = paper
		c.Set(0, 0)
		env.Mount(el.Box(canvas))
		env.Flush()
		fb := env.Backend.LastFrame().Surface
		if fb == nil {
			t.Fatal("missing frame")
		}
		cell := fb.CellAt(0, 0)
		if cell.Content != tc.glyph || cell.Fg != color.RGBA(tc.fg) ||
			tc.bg.A != 0 && cell.Bg != color.RGBA(tc.bg) {
			t.Errorf("mode %d: %+v", tc.mode, cell)
		}
		env.Close()
	}
}

func TestCanvasClippingAndBorders(t *testing.T) {
	modes := []style.BorderCollapseMode{style.BorderSeparate, style.BorderCollapse}
	for _, collapse := range modes {
		env := termtest.New(t, termtest.Config{Width: 12, Height: 6})
		s := style.S().BorderCollapse(collapse).Border(style.SingleBorder().Color(color.RGBA(ink)))
		s = s.Width(style.Cells(7)).Height(style.Cells(4))
		canvas := el.Canvas(9, 4, el.CanvasBlock).Style(s)
		c := canvas.Context()
		c.Color = ink
		c.Text(0, 0, "──│──────")
		c.Text(0, 1, "ABCDE1234")
		c.Text(0, 2, "XXXXX")
		clip := style.S().Width(style.Cells(6)).Overflow(style.OverflowHidden)
		env.Mount(el.Box(el.Box(canvas).Style(clip)))
		env.Flush()
		text := env.DumpText()
		for i, line := range []string{"┌─────", "│──│──", "│ABCDE", "└─────"} {
			rows := strings.Split(text, "\n")
			if i >= len(rows) || strings.TrimSpace(rows[i]) != line {
				t.Errorf("collapse %v row %d want %q:\n%s", collapse, i, line, text)
			}
		}
		env.Close()
	}
}

func TestCanvasKitex(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 10, Height: 3})
	defer env.Close()
	root := ui.CreateRoot(env.Document().Body())
	defer root.Unmount()
	chart := kitex.FC("Chart", func(kitex.NoProps) kitex.Node {
		ref := kitex.UseRef[*el.CanvasElement](nil)
		kitex.UseLayoutEffect(func() {
			if c := ref.Current; c != nil {
				c.Context().Text(0, 0, "ref")
			}
		})
		return ui.Canvas(ui.CanvasProps{Width: 3, Height: 1, Ref: ref})
	})
	root.Render(chart())
	env.Flush()
	if !strings.Contains(env.DumpText(), "ref") {
		t.Errorf("missing layout effect drawing: %s", env.DumpText())
	}
}

func redrawCanvas(c *el.CanvasContext) {
	c.Clear()
	r := geom.CellRect{Size: c.Size()}
	c.FillRect(r)
	c.Color = paper
	c.Rect(r)
	c.Set(0, 0)
	c.Circle(geom.CellPoint{X: 20, Y: 10}, 8)
	c.Line(geom.CellPoint{}, geom.CellPoint{X: 40, Y: 15})
	c.Color = ink
	c.Text(0, 0, "Chart │ 123")
}

func TestCanvasDrawingAllocations(t *testing.T) {
	for _, m := range canvasModes {
		c := el.Canvas(60, 20, m.mode).Context()
		if got := testing.AllocsPerRun(100, func() { redrawCanvas(c) }); got != 0 {
			t.Errorf("%s drawing allocated %v", m.name, got)
		}
	}
}

func BenchmarkCanvasRedraw(b *testing.B) {
	for _, m := range canvasModes {
		b.Run(m.name, func(b *testing.B) {
			c := el.Canvas(80*m.w, 24*m.h, m.mode).Context()
			b.ReportAllocs()
			for b.Loop() {
				redrawCanvas(c)
			}
		})
	}
}
