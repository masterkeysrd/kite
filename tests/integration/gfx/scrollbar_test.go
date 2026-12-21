package gfx_test

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func TestScrolledPaddingHit(t *testing.T) {
	for _, x := range []float32{2, 20} {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Width: 100, Height: 100},
		})
		child := element.Box().Style(
			style.S().Width(style.Px(60)).Height(style.Px(60)).Background(style.White),
		)
		box := element.Box(child).Style(style.S().Width(style.Px(40)).Height(style.Px(40)).
			Padding(5).OverflowX(style.OverflowAuto).OverflowY(style.OverflowAuto).
			ScrollbarX(false).ScrollbarY(false))
		env.Window.Body().AppendChild(box)
		env.Flush()
		mx := box.ScrollWidth() - box.ClientWidth()
		my := box.ScrollHeight() - box.ClientHeight()
		if mx != 30 || my != 30 {
			t.Errorf("maximum scroll = (%g,%g), want (30,30)", mx, my)
		}
		clicked := false
		child.OnClick(func(*event.MouseEvent) {
			clicked = true
		})
		box.ScrollTo(5, 5)
		env.Flush()
		frame := env.LastScene()
		if len(frame.Commands) == 0 {
			t.Fatal("missing scrolled child")
		}
		last := frame.Commands[len(frame.Commands)-1]
		clip := frame.Clips[last.Clip].Bounds
		if clip.Origin.X != 0 || clip.Origin.Y != 0 ||
			clip.Size.Width != 40 || clip.Size.Height != 40 {
			t.Errorf("scrolled child clip = %v, want full padding box", clip)
		}
		env.Click(x, 2)
		if !clicked {
			t.Errorf("missed child in padding at (%g,2)", x)
		}
		env.Close()
	}
}

func TestPointerInputFrameRequests(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 120, Height: 120},
	})
	child := element.Box().Style(style.S().Width(style.Px(100)).Height(style.Px(200)))
	box := element.Box(child).Style(style.S().Width(style.Px(100)).Height(style.Px(100)).OverflowY(style.OverflowScroll))
	env.Window.Body().AppendChild(box)
	env.Flush()
	eng := env.Window
	wakes := 0
	eng.SetWaker(func() { wakes++ })
	for _, tc := range []struct {
		name          string
		x, dy, scroll float32
		frames        int
	}{
		{"hover", 10, 0, 0, 1},
		{"same target", 11, 0, 0, 0},
		{"at top", 11, -20, 0, 0},
		{"scroll", 11, 10, 10, 1},
		{"to bottom", 11, 1000, 100, 1},
		{"at bottom", 11, 20, 100, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, beforeWake := env.FrameCount(), wakes
			if tc.dy == 0 {
				eng.SendMouse(tc.x, 10, 0, mouse.ActionMove)
			} else {
				eng.SendWheel(tc.x, 10, 0, tc.dy)
			}
			stepped := eng.StepFrame()
			_, y := box.Scroll()
			if got := env.FrameCount() - before; got != tc.frames || wakes-beforeWake != tc.frames || stepped != (tc.frames != 0) || y != tc.scroll {
				t.Errorf("wakes=%d stepped=%v renders=%d scroll=%g; want %d frame(s), scroll=%g", wakes-beforeWake, stepped, got, y, tc.frames, tc.scroll)
			}
		})
	}
}

func TestPointerListenersAndPendingFrames(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 120, Height: 120},
	})
	eng := env.Window
	s := style.S().Width(style.Px(100)).Height(style.Px(100))
	box := element.Box().Style(s)
	moves, wheels := 0, 0
	box.OnEvent(event.EventMouseMove, func(event.Event) { moves++ })
	box.OnEvent(event.EventWheel, func(event.Event) {
		wheels++
		box.Style(s.Cursor(style.CursorPointer))
	})
	env.Window.Body().AppendChild(box)
	env.Flush()
	move := func() { eng.SendMouse(10, 10, mouse.ButtonNone, mouse.ActionMove) }
	move()
	if !eng.StepFrame() {
		t.Fatal("missing hover frame")
	}
	move()
	if eng.StepFrame() || moves != 2 {
		t.Fatalf("idle motion: moves=%d", moves)
	}
	eng.SendWheel(10, 10, 0, -10)
	if !eng.StepFrame() || wheels != 1 || eng.HoveredCursor() != backend.CursorPointer {
		t.Fatal("wheel listener cursor update was lost")
	}
	raf, macro := false, false
	eng.RequestAnimationFrame(func(time.Time) { raf = true })
	eng.PostMacro(func() { macro = true })
	move()
	if !eng.StepFrame() || !raf || !macro {
		t.Fatal("idle motion lost pending work")
	}
}

func TestScrollbarRange(t *testing.T) {
	for _, tc := range []struct {
		name          string
		mode          style.Overflow
		lane          style.ScrollbarMode
		width, gutter float32
		draws         int
	}{
		{"auto", style.OverflowAuto, style.ScrollbarClassic, 90, 0, 0},
		{"forced", style.OverflowScroll, style.ScrollbarClassic, 90, 10, 2},
		{"mixed", style.OverflowScroll, style.ScrollbarClassic, 300, 10, 3},
		{"overlay scroll", style.OverflowScroll, style.ScrollbarOverlay, 100, 0, 0},
		{"overlay auto", style.OverflowAuto, style.ScrollbarOverlay, 100, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Headless: gfxtest.WindowConfig{Width: 120, Height: 120},
			})
			defer env.Close()
			child := element.Box().Style(style.S().
				Width(style.Px(tc.width)).Height(style.Px(100 - tc.gutter)))
			box := element.Box(child).Style(style.S().Width(style.Px(100)).Height(style.Px(100)).
				Border(style.BorderRounded(0, style.White, 8)).ScrollbarMode(tc.lane).
				OverflowX(tc.mode).OverflowY(tc.mode))
			downs := 0
			box.OnEvent(event.EventMouseDown, func(event.Event) { downs++ })
			env.Window.Body().AppendChild(box)
			env.Flush()
			rect, ok := box.GetBoundingClientRect()
			if !ok {
				t.Fatal("box has no bounds")
			}
			size := gfx.Size{
				Width:  rect.Size.Width - box.ClientWidth() - 2*box.ClientLeft(),
				Height: rect.Size.Height - box.ClientHeight() - 2*box.ClientTop(),
			}
			if size.Width != tc.gutter || size.Height != tc.gutter {
				t.Errorf("gutter = %v, want %g on both axes", size, tc.gutter)
			}
			if tc.lane == style.ScrollbarOverlay {
				clicks := 0
				child.OnClick(func(*event.MouseEvent) { clicks++ })
				env.Click(95, 80)
				env.Click(80, 95)
				env.Flush()
				if clicks != 2 || downs != 2 {
					t.Errorf("content got %d clicks and %d presses, want two each", clicks, downs)
				}
			}
			if tc.draws > 0 {
				env.Click(95, 80)
				env.Window.SendMouse(95, 15, mouse.ButtonNone, mouse.ActionMove)
				env.Window.SendMouse(95, 15, mouse.ButtonLeft, mouse.ActionDown)
				env.Flush()
			}
			var bars []backend.Rect
			for _, q := range env.LastScene().Rects {
				if q.Bounds.Size.Width <= 10 || q.Bounds.Size.Height <= 10 {
					bars = append(bars, q)
				}
			}
			if len(bars) != tc.draws {
				t.Fatalf("got %d scrollbar draws, want %d: %+v", len(bars), tc.draws, bars)
			}
			if tc.draws == 0 {
				return
			}
			y := gfx.Rect{Origin: gfx.Point{X: 91, Y: 8}, Size: gfx.Size{Width: 8, Height: 82}}
			x := gfx.Rect{Origin: gfx.Point{X: 8, Y: 91}, Size: gfx.Size{Width: 82, Height: 8}}
			wantAlpha := float32(0.5)
			if tc.draws == 3 {
				wantAlpha = 1
			}
			if bars[0].Bounds != y || bars[1].Bounds != x || bars[0].Background.A != 0.5 ||
				bars[0].BorderColor.A != 0.5 || bars[1].Background.A != wantAlpha {
				t.Errorf("unexpected inset tracks: %+v", bars)
			}
			env.Window.SendMouse(95, 80, mouse.ButtonLeft, mouse.ActionMove)
			env.Window.SendMouse(95, 80, mouse.ButtonLeft, mouse.ActionUp)
			env.Flush()
			if sx, sy := box.Scroll(); sx != 0 || sy != 0 || downs != 0 {
				t.Errorf("disabled track: scroll=(%g,%g), downs=%d", sx, sy, downs)
			}
		})
	}
}

func TestScrollbarRoundedClips(t *testing.T) {
	for _, radius := range []float32{0, 14} {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Width: 120, Height: 120},
		})
		child := element.Box().Style(style.S().Background(style.Black).
			Width(style.Px(300)).Height(style.Px(300)))
		box := element.Box(child).Style(style.S().Width(style.Px(100)).Height(style.Px(100)).
			Border(style.BorderRounded(2, style.White, radius)).
			OverflowX(style.OverflowScroll).OverflowY(style.OverflowScroll))
		env.Window.Body().AppendChild(box)
		env.Flush()
		list, ok := env.LastDisplayList()
		if !ok || list.Len() < 6 {
			t.Fatal("missing box, content or scrollbars")
		}
		outer := gfx.Rect{Origin: gfx.Point{X: 2, Y: 2}, Size: gfx.Size{Width: 96, Height: 96}}
		inner := gfx.Rect{Origin: outer.Origin, Size: gfx.Size{Width: 86, Height: 86}}
		var ids []backend.ClipID
		for item := range list.Items() {
			ids = append(ids, item.Clip())
		}
		ids = ids[len(ids)-6:]
		if ids[0] != backend.NoClip || list.ClipBounds(ids[1]) != inner {
			t.Errorf("decoration clip %d, content clip %v", ids[0], list.ClipBounds(ids[1]))
		}
		for i, id := range ids[1:] {
			if radius == 0 {
				if i > 0 && id != backend.NoClip {
					t.Errorf("square scrollbar %d has extra clip %d", i, id)
				}
				for clip := range list.RoundedClips(id) {
					t.Errorf("unexpected rounded clip %v", clip)
				}
				continue
			}
			if i > 0 && (list.ClipBounds(id) != outer || id != ids[2]) {
				t.Errorf("scrollbar %d clip = %v, want shared %v", i, list.ClipBounds(id), outer)
			}
			count := 0
			for clip := range list.RoundedClips(id) {
				count++
				if clip != backend.NewClip(outer, backend.UniformRadii(12)) {
					t.Errorf("draw %d rounded at %v, want inner border %v", i, clip, outer)
				}
			}
			if count != 1 {
				t.Errorf("draw %d has %d rounded clips, want one", i, count)
			}
		}
		env.Close()
	}
}

func TestRoundedTrackHit(t *testing.T) {
	for _, tc := range []struct {
		x, y, scrollX, scrollY float32
	}{
		{95, 85, 0, 0},
		{85, 95, 0, 0},
		{95, 79, 0, 90},
		{79, 95, 90, 0},
	} {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Width: 120, Height: 120},
		})
		child := element.Box().Style(style.S().Width(style.Px(300)).Height(style.Px(300)))
		box := element.Box(child).Style(style.S().Width(style.Px(100)).Height(style.Px(100)).
			Border(style.BorderRounded(0, style.White, 20)).
			OverflowX(style.OverflowScroll).OverflowY(style.OverflowScroll))
		env.Window.Body().AppendChild(box)
		env.Flush()
		env.Click(tc.x, tc.y)
		env.Flush()
		if x, y := box.Scroll(); x != tc.scrollX || y != tc.scrollY {
			t.Errorf("click (%g,%g): scroll (%g,%g), want (%g,%g)",
				tc.x, tc.y, x, y, tc.scrollX, tc.scrollY)
		}
		env.Close()
	}
}

func TestScrollbarTrackAndThumbTravel(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 120, Height: 120},
	})
	child := element.Box().Style(style.S().Width(style.Px(1000)).Height(style.Px(1000)))
	box := element.Box(child).Style(style.S().Width(style.Px(100)).Height(style.Px(100)).
		OverflowX(style.OverflowScroll).OverflowY(style.OverflowScroll).ScrollbarX(true).ScrollbarY(true))
	env.Window.Body().AppendChild(box)
	env.Flush()
	for _, scroll := range []float32{0, 10000} {
		box.ScrollTo(scroll, scroll)
		env.Flush()
		quads := env.LastScene().Rects
		if len(quads) < 4 {
			t.Fatalf("expected two tracks and thumbs, got %+v", quads)
		}
		bars := quads[len(quads)-4:]
		for axis := range 2 {
			track, thumb := bars[axis*2], bars[axis*2+1]
			if track.BorderWidths != backend.UniformBorder(1) || track.CornerRadii != backend.UniformRadii(4) || thumb.CornerRadii != backend.UniformRadii(3) {
				t.Fatalf("incorrect scrollbar decoration: %+v", bars)
			}
			along, across := thumb.Bounds.Origin.Y-track.Bounds.Origin.Y, thumb.Bounds.Origin.X-track.Bounds.Origin.X
			length, thickness := thumb.Bounds.Size.Height, thumb.Bounds.Size.Width
			trackLength, trackWidth := track.Bounds.Size.Height, track.Bounds.Size.Width
			if axis == 1 {
				along, across = across, along
				length, thickness = thickness, length
				trackLength, trackWidth = trackWidth, trackLength
			}
			want := float32(0)
			if scroll > 0 {
				want = trackLength - length
			}
			if along != want || across != 1 || length != 20 || thickness != 6 || trackWidth != 8 {
				t.Fatalf("axis %d scroll %g: track %+v thumb %+v", axis, scroll, track, thumb)
			}
		}
	}
}

func TestScrollbarPlacementFlushInsideBorderBox(t *testing.T) {
	t.Run("classic with border and padding", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Width: 140, Height: 140},
		})
		child := element.Box().Style(style.S().Width(style.Pct(100)).Height(style.Px(400)))
		wide := element.Box().Style(style.S().Width(style.Px(400)).Height(style.Px(10)))
		box := element.Box(child, wide).Style(style.S().
			Width(style.Px(120)).
			Height(style.Px(100)).
			Border(style.BorderAll(2, style.Black)).
			Padding(12).
			OverflowX(style.OverflowScroll).
			OverflowY(style.OverflowScroll).
			ScrollbarWidth(14))
		env.Window.Body().AppendChild(box)
		env.Flush()

		// Child width in classic mode: 120 - border(4) - padding(24) - customWidth(14) = 78.
		childRect, ok := child.GetBoundingClientRect()
		if !ok || childRect.Size.Width != 78 {
			t.Fatalf("classic child width = %g (ok=%v), want 78", childRect.Size.Width, ok)
		}

		quads := env.LastScene().Rects
		bars := quads[len(quads)-4:]
		yTrack, xTrack := bars[0], bars[2]
		// Padding-box: X=[2, 118] (W=116), Y=[2, 98] (H=96).
		// With Inset=1 and Width=14: trackThickness = 12.
		// Y track: Origin.X = 118 - 14 + 1 = 105, Origin.Y = 2, Height = 96 - 14 = 82.
		if yTrack.Bounds != (gfx.Rect{Origin: gfx.Point{X: 105, Y: 2}, Size: gfx.Size{Width: 12, Height: 82}}) {
			t.Fatalf("classic Y track bounds = %+v, want {Origin:{105 2} Size:{12 82}}", yTrack.Bounds)
		}
		// X track: Origin.X = 2, Origin.Y = 98 - 14 + 1 = 85, Width = 116 - 14 = 102.
		if xTrack.Bounds != (gfx.Rect{Origin: gfx.Point{X: 2, Y: 85}, Size: gfx.Size{Width: 102, Height: 12}}) {
			t.Fatalf("classic X track bounds = %+v, want {Origin:{2 85} Size:{102 12}}", xTrack.Bounds)
		}
	})

	t.Run("overlay with border and padding", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Width: 140, Height: 140},
		})
		child := element.Box().Style(style.S().Width(style.Pct(100)).Height(style.Px(400)))
		box := element.Box(child).Style(style.S().
			Width(style.Px(120)).
			Height(style.Px(100)).
			Border(style.BorderAll(2, style.Black)).
			Padding(12).
			OverflowY(style.OverflowAuto).
			ScrollbarMode(style.ScrollbarOverlay).
			ScrollbarWidth(10))
		env.Window.Body().AppendChild(box)
		env.Flush()

		// Overlay reserves NO gutter: child width = 120 - border(4) - padding(24) = 92.
		childRect, ok := child.GetBoundingClientRect()
		if !ok || childRect.Size.Width != 92 {
			t.Fatalf("overlay child width = %g (ok=%v), want 92", childRect.Size.Width, ok)
		}

		quads := env.LastScene().Rects
		yTrack := quads[len(quads)-2]
		// Flush inside right border [2, 118], spanning full padding-box height 96.
		if yTrack.Bounds != (gfx.Rect{Origin: gfx.Point{X: 109, Y: 2}, Size: gfx.Size{Width: 8, Height: 96}}) {
			t.Fatalf("overlay Y track bounds = %+v, want {Origin:{109 2} Size:{8 96}}", yTrack.Bounds)
		}
	})
}

func TestScrollbarThumbDragToScroll(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 160, Height: 160},
	})
	eng := env.Window
	child := element.Box().Style(style.S().Width(style.Px(500)).Height(style.Px(500)))
	box := element.Box(child).Style(style.S().
		Width(style.Px(100)).
		Height(style.Px(100)).
		OverflowX(style.OverflowScroll).
		OverflowY(style.OverflowScroll).
		Cursor(style.CursorText))
	other := element.Box().Style(style.S().Width(style.Px(20)).Height(style.Px(20)))
	other.SetTabIndex(0)
	clicks, downs := 0, 0
	box.OnEvent(event.EventClick, func(event.Event) { clicks++ })
	box.OnEvent(event.EventMouseDown, func(event.Event) { downs++ })
	box.SetTabIndex(0)
	env.Window.Body().AppendChild(element.Box(box, other))
	env.Flush()
	other.Focus()
	env.Flush()

	// Y track length = 90, thumb length = 20, maxOffset = 70, maxScroll = 500 - 90 = 410.
	// Y thumb at scroll=0 spans X=[92, 98), Y=[0, 20).
	eng.SendMouse(95, 10, mouse.ButtonLeft, mouse.ActionDown) // mousedown on Y thumb
	eng.StepFrame()
	if clicks != 0 || downs != 0 || eng.FocusedTarget() != other {
		t.Fatalf("scrollbar thumb mousedown leaked DOM events/focus: clicks=%d downs=%d focused=%v", clicks, downs, eng.FocusedTarget())
	}
	if got := eng.HoveredCursor(); got != backend.CursorDefault {
		t.Fatalf("cursor during drag = %v, want CursorDefault", got)
	}

	// Drag outside container bounds (X=150) by +35px (half of maxOffset=70).
	eng.SendMouse(150, 45, mouse.ButtonLeft, mouse.ActionMove)
	eng.StepFrame()
	_, sy := box.Scroll()
	wantMid := float32(410) / 2
	if sy != wantMid {
		t.Fatalf("midpoint drag scrollY = %g, want %g", sy, wantMid)
	}

	// Drag past bottom -> clamps to maxScroll=410.
	eng.SendMouse(150, 150, mouse.ButtonLeft, mouse.ActionMove)
	eng.StepFrame()
	_, sy = box.Scroll()
	if sy != 410 {
		t.Fatalf("bottom drag scrollY = %g, want 410", sy)
	}

	// Release pointer capture; subsequent move must not change scroll.
	eng.SendMouse(150, 150, mouse.ButtonLeft, mouse.ActionUp)
	eng.StepFrame()
	eng.SendMouse(150, 10, mouse.ButtonNone, mouse.ActionMove)
	eng.StepFrame()
	_, sy = box.Scroll()
	if sy != 410 {
		t.Fatalf("scrollY changed after mouseup: %g", sy)
	}

	// Horizontal thumb drag: X thumb at scroll=0 spans X=[0, 20), Y=[92, 98).
	eng.SendMouse(10, 95, mouse.ButtonLeft, mouse.ActionDown)
	eng.SendMouse(45, 140, mouse.ButtonLeft, mouse.ActionMove)
	eng.StepFrame()
	sx, _ := box.Scroll()
	if sx != wantMid {
		t.Fatalf("midpoint drag scrollX = %g, want %g", sx, wantMid)
	}
	eng.SendMouse(45, 140, mouse.ButtonLeft, mouse.ActionUp)
	eng.StepFrame()
}

func TestScrollbarTrackClickToPage(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 140, Height: 140},
	})
	eng := env.Window
	child := element.Box().Style(style.S().Width(style.Px(300)).Height(style.Px(350)))
	box := element.Box(child).Style(style.S().
		Width(style.Px(100)).
		Height(style.Px(100)).
		OverflowX(style.OverflowScroll).
		OverflowY(style.OverflowScroll))
	other := element.Box().Style(style.S().Width(style.Px(20)).Height(style.Px(20)))
	other.SetTabIndex(0)
	clicks, downs := 0, 0
	box.OnEvent(event.EventClick, func(event.Event) { clicks++ })
	box.OnEvent(event.EventMouseDown, func(event.Event) { downs++ })
	box.SetTabIndex(0)
	env.Window.Body().AppendChild(element.Box(box, other))
	env.Flush()
	other.Focus()
	env.Flush()

	// Viewport is 90x90. Y thumb at scroll=0 is at Y=[0, 22.5]. Click track below at Y=60.
	eng.SendMouse(95, 60, mouse.ButtonLeft, mouse.ActionDown)
	eng.StepFrame()
	eng.SendMouse(95, 60, mouse.ButtonLeft, mouse.ActionUp)
	eng.StepFrame()
	if clicks != 0 || downs != 0 || eng.FocusedTarget() != other {
		t.Fatalf("track click leaked DOM events/focus: clicks=%d downs=%d", clicks, downs)
	}
	_, sy := box.Scroll()
	if sy != 90 {
		t.Fatalf("after page down scrollY = %g, want 90", sy)
	}

	// Page down again -> 180.
	eng.SendMouse(95, 70, mouse.ButtonLeft, mouse.ActionDown)
	eng.StepFrame()
	eng.SendMouse(95, 70, mouse.ButtonLeft, mouse.ActionUp)
	eng.StepFrame()
	_, sy = box.Scroll()
	if sy != 180 {
		t.Fatalf("after second page down scrollY = %g, want 180", sy)
	}

	// Click above thumb at Y=5 -> pages up by 90 back to 90.
	eng.SendMouse(95, 5, mouse.ButtonLeft, mouse.ActionDown)
	eng.StepFrame()
	_, sy = box.Scroll()
	if sy != 90 {
		t.Fatalf("after page up scrollY = %g, want 90", sy)
	}

	// Horizontal track click right of thumb at X=60 -> pages right by 90.
	eng.SendMouse(60, 95, mouse.ButtonLeft, mouse.ActionDown)
	eng.StepFrame()
	sx, _ := box.Scroll()
	if sx != 90 {
		t.Fatalf("after horizontal page right scrollX = %g, want 90", sx)
	}
}

func TestScrollbarHoverActiveFeedbackAndCursor(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 120, Height: 120},
	})
	eng := env.Window
	thumb := style.Hex("#336699")
	hover := style.Hex("#5588bb")
	active := style.Hex("#114477")
	track := style.Hex("#e0e8f0")

	child := element.Box().Style(style.S().Width(style.Px(90)).Height(style.Px(300)))
	box := element.Box(child).Style(style.S().
		Width(style.Px(100)).
		Height(style.Px(100)).
		OverflowY(style.OverflowScroll).
		Cursor(style.CursorText).
		Scrollbar(style.Scrollbar{
			ThumbColor:       style.Some(thumb),
			ThumbHoverColor:  style.Some(hover),
			ThumbActiveColor: style.Some(active),
			TrackColor:       style.Some(track),
		}))
	env.Window.Body().AppendChild(box)
	env.Flush()

	wakes := 0
	eng.SetWaker(func() { wakes++ })

	// Hover content -> CursorText.
	eng.SendMouse(20, 20, mouse.ButtonNone, mouse.ActionMove)
	eng.StepFrame()
	if got := eng.HoveredCursor(); got != backend.CursorText {
		t.Fatalf("content cursor = %v, want CursorText", got)
	}

	// Move onto Y thumb -> 1 frame, CursorDefault, ThumbHoverColor.
	beforeWake := wakes
	eng.SendMouse(95, 10, mouse.ButtonNone, mouse.ActionMove)
	if wakes-beforeWake != 1 || !eng.StepFrame() {
		t.Fatalf("expected 1 hover frame entering thumb, wakes=%d", wakes-beforeWake)
	}
	if got := eng.HoveredCursor(); got != backend.CursorDefault {
		t.Fatalf("thumb hover cursor = %v, want CursorDefault", got)
	}
	quads := env.LastScene().Rects
	if got := quads[len(quads)-1].Background; got != backend.RGBA8(hover.R, hover.G, hover.B, hover.A) {
		t.Fatalf("hovered thumb color = %+v, want %+v", got, hover)
	}

	// Move within thumb -> 0 frames.
	beforeWake = wakes
	eng.SendMouse(95, 12, mouse.ButtonNone, mouse.ActionMove)
	if wakes-beforeWake != 0 || eng.StepFrame() {
		t.Fatalf("expected 0 frames moving within thumb, wakes=%d", wakes-beforeWake)
	}

	// Mousedown on thumb -> ThumbActiveColor.
	eng.SendMouse(95, 12, mouse.ButtonLeft, mouse.ActionDown)
	eng.StepFrame()
	quads = env.LastScene().Rects
	if got := quads[len(quads)-1].Background; got != backend.RGBA8(active.R, active.G, active.B, active.A) {
		t.Fatalf("active thumb color = %+v, want %+v", got, active)
	}

	// Mouseup outside -> back to resting ThumbColor.
	eng.SendMouse(20, 20, mouse.ButtonLeft, mouse.ActionUp)
	eng.StepFrame()
	quads = env.LastScene().Rects
	if got := quads[len(quads)-1].Background; got != backend.RGBA8(thumb.R, thumb.G, thumb.B, thumb.A) {
		t.Fatalf("resting thumb color = %+v, want %+v", got, thumb)
	}
	if got := eng.HoveredCursor(); got != backend.CursorText {
		t.Fatalf("cursor after mouseup on content = %v, want CursorText", got)
	}
}

func TestScrollbarHitTestingTransformClipAndOverlays(t *testing.T) {
	t.Run("ancestor and self transform", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Width: 200, Height: 200},
		})
		eng := env.Window
		innerChild := element.Box().Style(style.S().Width(style.Px(90)).Height(style.Px(300)))
		inner := element.Box(innerChild).Style(style.S().
			Width(style.Px(100)).
			Height(style.Px(100)).
			OverflowY(style.OverflowScroll).
			Transform(style.Translate(style.Px(15), style.Px(5))))
		outer := element.Box(inner).Style(style.S().
			Width(style.Px(160)).
			Height(style.Px(160)).
			Transform(style.Translate(style.Px(20), style.Px(10))))
		env.Window.Body().AppendChild(outer)
		env.Flush()

		// Inner shifted by (20+15, 10+5) = (35, 15).
		// Untransformed track at (95, 60) must miss.
		eng.SendMouse(95, 60, mouse.ButtonLeft, mouse.ActionDown)
		eng.StepFrame()
		if _, sy := inner.Scroll(); sy != 0 {
			t.Fatalf("untransformed hit should miss, got scrollY=%g", sy)
		}

		// Transformed track sits at X=[35+90, 35+100)=[125, 135), Y=[15, 115).
		eng.SendMouse(130, 80, mouse.ButtonLeft, mouse.ActionDown)
		eng.StepFrame()
		if _, sy := inner.Scroll(); sy != 100 {
			t.Fatalf("transformed track click scrollY = %g, want 100", sy)
		}
	})

	t.Run("ancestor scroll and clip", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Width: 200, Height: 200},
		})
		eng := env.Window
		innerChild := element.Box().Style(style.S().Width(style.Px(80)).Height(style.Px(400)))
		inner := element.Box(innerChild).Style(style.S().
			Width(style.Px(90)).
			Height(style.Px(120)).
			OverflowY(style.OverflowScroll))
		spacer := element.Box().Style(style.S().Width(style.Px(90)).Height(style.Px(80)))
		outer := element.Box(spacer, inner).Style(style.S().
			Width(style.Px(100)).
			Height(style.Px(100)).
			OverflowY(style.OverflowScroll))
		env.Window.Body().AppendChild(outer)
		env.Flush()

		// Scroll outer down by 100px: inner starts at Y = 80 - 100 = -20, clipped to outer [0, 100].
		outer.ScrollTo(0, 100)
		env.Flush()

		// Inner's Y scrollbar sits at X=[80, 90), Y=[-20, 100], visible at Y=[0, 100].
		// Click visible bottom track at (85, 80) -> pages inner.
		eng.SendMouse(85, 80, mouse.ButtonLeft, mouse.ActionDown)
		eng.StepFrame()
		if _, sy := inner.Scroll(); sy != 120 {
			t.Fatalf("clipped visible inner track scrollY = %g, want 120", sy)
		}
	})

	t.Run("overlay blocks underlying scrollbar", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Width: 200, Height: 200},
		})
		eng := env.Window
		child := element.Box().Style(style.S().Width(style.Px(90)).Height(style.Px(400)))
		box := element.Box(child).Style(style.S().
			Width(style.Px(100)).
			Height(style.Px(100)).
			OverflowY(style.OverflowScroll))
		// Overlay positioned over X=[50, 150), Y=[40, 120) covering part of box's track at (95, 70).
		popup := element.Box().Style(style.S().
			Width(style.Px(100)).
			Height(style.Px(80)).
			MarginTop(40).
			MarginLeft(50).
			Background(style.White))
		env.Window.Body().AppendChild(box)
		env.Flush()
		internaldom.AddTopLayer(env.Window.Document(), popup, 10)
		env.Flush()

		// Click covered region at (95, 70) -> blocked by overlay, box must not scroll.
		eng.SendMouse(95, 70, mouse.ButtonLeft, mouse.ActionDown)
		eng.StepFrame()
		if _, sy := box.Scroll(); sy != 0 {
			t.Fatalf("overlay-covered scrollbar should not scroll, got %g", sy)
		}

		// Click uncovered track region at (95, 38) -> pages box.
		eng.SendMouse(95, 38, mouse.ButtonLeft, mouse.ActionDown)
		eng.StepFrame()
		if _, sy := box.Scroll(); sy != 100 {
			t.Fatalf("uncovered scrollbar track click scrollY = %g, want 100", sy)
		}
	})
}

func TestScrollbarInheritanceAndModeSwitch(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 160, Height: 160},
	})
	childContent := element.Box().Style(style.S().Width(style.Pct(100)).Height(style.Px(400)))
	child := element.Box(childContent).Style(style.S().
		Width(style.Px(100)).
		Height(style.Px(100)).
		OverflowY(style.OverflowScroll))
	parent := element.Box(child).Style(style.S().
		Width(style.Px(140)).
		Height(style.Px(140)).
		ScrollbarMode(style.ScrollbarClassic).
		ScrollbarWidth(12).
		ScrollbarColor(style.Hex("#225588"), style.Hex("#ddeeff")).
		ScrollbarY(false))
	env.Window.Body().AppendChild(parent)
	env.Flush()

	// Child inherits Width=12 and Mode=Classic, but NOT ScrollbarY=false.
	contentRect, ok := childContent.GetBoundingClientRect()
	if !ok || contentRect.Size.Width != 88 {
		t.Fatalf("inherited classic width=12 content width = %g (ok=%v), want 88", contentRect.Size.Width, ok)
	}

	// Switch parent to Overlay mode -> child inherits Overlay and frees the 12px gutter.
	parent.SetStyle(parent.RawStyle().ScrollbarMode(style.ScrollbarOverlay))
	env.Flush()
	contentRect, ok = childContent.GetBoundingClientRect()
	if !ok || contentRect.Size.Width != 100 {
		t.Fatalf("inherited overlay content width = %g (ok=%v), want 100", contentRect.Size.Width, ok)
	}
}

func TestUnifiedHitTest_TransformedAndClippedDOMTargets(t *testing.T) {
	t.Run("transformed button escaping OverflowVisible parent", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Width: 240, Height: 120},
		})
		eng := env.Window

		clicks := 0
		btn := element.Box().Style(style.S().
			Width(style.Px(40)).
			Height(style.Px(30)).
			Transform(style.Translate(style.Px(120), style.Px(20))))
		btn.OnEvent(event.EventClick, func(event.Event) { clicks++ })

		// Parent is only 60x60 OverflowVisible; transformed child renders at X=[120,160), Y=[20,50).
		parent := element.Box(btn).Style(style.S().Width(style.Px(60)).Height(style.Px(60)))
		env.Window.Body().AppendChild(parent)
		env.Flush()

		// Untransformed origin (10, 10) must NOT click the button.
		eng.SendMouse(10, 10, mouse.ButtonLeft, mouse.ActionDown)
		eng.SendMouse(10, 10, mouse.ButtonLeft, mouse.ActionUp)
		env.Flush()
		if clicks != 0 {
			t.Fatalf("untransformed click hit button (%d clicks), want 0", clicks)
		}

		// Transformed position (130, 30) outside parent's 60x60 box MUST click the button.
		eng.SendMouse(130, 30, mouse.ButtonLeft, mouse.ActionDown)
		eng.SendMouse(130, 30, mouse.ButtonLeft, mouse.ActionUp)
		env.Flush()
		if clicks != 1 {
			t.Fatalf("transformed click count = %d, want 1", clicks)
		}
	})

	t.Run("overflow clipped child ignores clicks outside clip rect", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Width: 200, Height: 200},
		})
		eng := env.Window

		clicks := 0
		btn := element.Box().Style(style.S().Width(style.Px(100)).Height(style.Px(100)))
		btn.OnEvent(event.EventClick, func(event.Event) { clicks++ })

		clipBox := element.Box(btn).Style(style.S().
			Width(style.Px(60)).
			Height(style.Px(60)).
			Padding(10).
			OverflowX(style.OverflowHidden).
			OverflowY(style.OverflowHidden))
		env.Window.Body().AppendChild(clipBox)
		env.Flush()

		for _, tc := range []struct {
			x    float32
			want int
		}{
			{60, 0},
			{55, 1},
			{25, 2},
		} {
			eng.SendMouse(tc.x, 25, mouse.ButtonLeft, mouse.ActionDown)
			eng.SendMouse(tc.x, 25, mouse.ButtonLeft, mouse.ActionUp)
			env.Flush()
			if clicks != tc.want {
				t.Fatalf("after click at x=%g: count = %d, want %d", tc.x, clicks, tc.want)
			}
		}
	})
}
