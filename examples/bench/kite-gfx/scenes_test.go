package main

import (
	"math"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/examples/bench/frames"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
)

func sceneRect(t *testing.T, n dom.Node) geom.Rect {
	t.Helper()
	el, ok := n.(dom.Element)
	if !ok {
		t.Fatal("missing scene element")
	}
	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("missing bounds for %s", el.NodeName())
	}
	return r
}

func TestStartupScene(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 800, Height: 700},
	})
	root, tick := newScene("startup")
	env.Window.Body().AppendChild(root)
	env.Flush()
	panel := root.FirstChild()
	r := sceneRect(t, panel)
	if tick != nil || r.Origin != (geom.Point{X: 24, Y: 24}) || r.Size.Width != 240 || r.Size.Height <= 0 || r.Size.Height >= 120 {
		t.Fatalf("unexpected startup panel bounds %+v or animation callback", r)
	}
	heading, status := panel.FirstChild(), panel.LastChild()
	titleRect, statusRect := sceneRect(t, heading), sceneRect(t, status)
	if heading.TextContent() != "Kite telemetry" || status.TextContent() != "MONITOR ONLINE" {
		t.Fatalf("unexpected startup content: %q", panel.TextContent())
	}
	if titleRect.Intersect(r) != titleRect || statusRect.Intersect(r) != statusRect || statusRect.Origin.Y <= titleRect.Origin.Y {
		t.Fatalf("heading %+v and status %+v should stack inside panel %+v", titleRect, statusRect, r)
	}
}

func TestStaticListScenes(t *testing.T) {
	for _, name := range []string{"idle", "resize"} {
		t.Run(name, func(t *testing.T) {
			root, tick := newScene(name)
			if _, ok := root.(*element.BoxElement); !ok || tick != nil {
				t.Fatalf("%s should use a static scroll view, got %T", name, root)
			}
			count := 0
			for range root.ChildNodes() {
				count++
			}
			if count != sceneRows {
				t.Fatalf("unexpected static list with %d rows", count)
			}
			if label := root.LastChild().FirstChild(); label == nil || label.TextContent() != frames.Label(count-1) {
				t.Fatalf("last sensor label missing or incorrect: %q", root.LastChild().TextContent())
			}
		})
	}
}

func TestScrollScene(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 800, Height: 700},
	})
	root, tick := newScene("scroll")
	list, ok := root.(*element.BoxElement)
	if !ok || tick == nil {
		t.Fatalf("scroll should use a scroll view and a callback, got %T", root)
	}
	env.Window.Body().AppendChild(list)
	env.Flush()
	first, last := list.FirstChild(), list.LastChild()
	for i, row := 0, first; i <= 10 && row != nil; i, row = i+1, row.NextSibling() {
		label, reading := row.FirstChild(), row.LastChild()
		if label == nil || label == reading || label.NextSibling() != reading || label.TextContent() != frames.Label(i) {
			t.Fatalf("row %d is not a two-column sensor entry: %q", i, row.TextContent())
		}
		if _, ok := reading.(*element.TextElement); !ok {
			t.Fatalf("row %d reading is %T, want text", i, reading)
		}
		if i == 0 && reading.TextContent() != "1200 mV  /  NOMINAL" || i == 10 && reading.TextContent() != "1210 mV  /  WATCH" {
			t.Fatalf("row %d has unexpected reading %q", i, reading.TextContent())
		}
		r, left, right := sceneRect(t, row), sceneRect(t, label), sceneRect(t, reading)
		if r.Size.Height != 48 || r.Origin.Y != float32(i*48) || left.Origin.X != r.Origin.X+20 ||
			right.Origin.X+right.Size.Width != r.Origin.X+r.Size.Width-20 || right.Size.Width != 168 ||
			left.Origin.X+left.Size.Width > right.Origin.X || left.Intersect(r) != left || right.Intersect(r) != right {
			t.Fatalf("row %d bounds: row %+v, label %+v, reading %+v", i, r, left, right)
		}
	}
	if r := sceneRect(t, last); r.Size.Height != 48 || r.Origin.Y != float32((sceneRows-1)*48) {
		t.Fatalf("last row: %+v", r)
	}
	_, end := list.OwnerDocument().Layout().GetMaxScroll(list)
	if end != float32(sceneRows*48-700) {
		t.Fatalf("maximum scroll = %v", end)
	}
	for _, elapsed := range []time.Duration{time.Second, 2 * time.Second, 161 * time.Second, time.Second} {
		tick(elapsed)
		env.Flush()
		want := float32(math.Mod(elapsed.Seconds()*float64(frames.ScrollSpeed), float64(end)+1))
		if x, y := list.Scroll(); x != 0 || y != want || sceneRect(t, first).Origin.Y != -want {
			t.Fatalf("at %s scroll=(%v,%v), first row=%+v, want offset %v", elapsed, x, y, sceneRect(t, first), want)
		}
	}
	list.ScrollTo(0, end)
	env.Flush()
	if r := sceneRect(t, last); r.Origin.Y != 700-48 {
		t.Fatalf("last row not visible at bottom: %+v", r)
	}
}

func TestAnimationScene(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 800, Height: 700},
	})
	root, tick := newScene("animate")
	if tick == nil {
		t.Fatal("animate scene must supply a frame callback")
	}
	env.Window.Body().AppendChild(root)
	env.Flush()
	panel := root.FirstChild()
	panelBounds := sceneRect(t, panel)
	if heading := panel.FirstChild(); heading == nil || heading.TextContent() != "Signal levels" {
		t.Fatalf("instrument heading missing or incorrect: %q", panel.TextContent())
	}
	grid := panel.LastChild()
	gridBounds := sceneRect(t, grid)
	if gridBounds.Intersect(panelBounds) != gridBounds || gridBounds.Size.Height != 342 {
		t.Fatalf("meter grid %+v must fit in panel %+v", gridBounds, panelBounds)
	}
	measure := func() [frames.Meters]float32 {
		t.Helper()
		var heights [frames.Meters]float32
		count := 0
		for cell := range grid.ChildNodes() {
			if count == len(heights) {
				t.Fatal("extra meter")
			}
			r, bar := sceneRect(t, cell), sceneRect(t, cell.FirstChild())
			wantOrigin := geom.Point{X: gridBounds.Origin.X + 28*float32(count%25), Y: gridBounds.Origin.Y + 88*float32(count/25)}
			if r.Origin != wantOrigin || r.Size != (geom.Size{Width: 22, Height: 78}) {
				t.Fatalf("meter %d track bounds: %+v", count, r)
			}
			if bar.Size.Width != 10 || bar.Size.Height < 10 || bar.Size.Height > 66 || bar.Origin.X != r.Origin.X+6 ||
				bar.Origin.Y+bar.Size.Height != r.Origin.Y+r.Size.Height {
				t.Fatalf("meter %d bar %+v not centered and bottom-aligned in %+v", count, bar, r)
			}
			heights[count] = bar.Size.Height
			count++
		}
		if count != 100 {
			t.Fatalf("got %d meter tracks, want 100", count)
		}
		return heights
	}
	initial := measure()
	const sample = 137 * time.Millisecond
	tick(sample)
	env.Flush()
	advanced := measure()
	var rising, falling, fractional int
	for i, height := range advanced {
		if height > initial[i] {
			rising++
		} else if height < initial[i] {
			falling++
		}
		if height != float32(int(height)) {
			fractional++
		}
	}
	if rising == 0 || falling == 0 || fractional == 0 {
		t.Fatalf("expected staggered fractional motion: %d rising, %d falling, %d fractional", rising, falling, fractional)
	}
	tick(2400*time.Millisecond + sample)
	env.Flush()
	if got := measure(); got != advanced {
		t.Fatal("meter heights did not repeat after one cycle")
	}
	tick(0)
	env.Flush()
	if got := measure(); got != initial {
		t.Fatal("meter heights depend on prior ticks")
	}
}
