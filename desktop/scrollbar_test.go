package desktop_test

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"

	"github.com/masterkeysrd/kite/desktop/desktoptest"
	"github.com/masterkeysrd/kite/desktop/element"
	"github.com/masterkeysrd/kite/desktop/style"
	"github.com/masterkeysrd/kite/internal/gpu"
)

func TestPointerInputFrameRequests(t *testing.T) {
	env := desktoptest.New(t, 120, 120)
	child := element.View().Style(style.S().Width(style.Px(100)).Height(style.Px(200)))
	box := element.View(child).Style(style.S().Width(style.Px(100)).Height(style.Px(100)).OverflowY(style.OverflowScroll))
	env.Mount(box)
	eng := env.Engine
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
				eng.SendMouse(tc.x, 10, 0, false, true)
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
	env := desktoptest.New(t, 120, 120)
	eng := env.Engine
	s := style.S().Width(style.Px(100)).Height(style.Px(100))
	box := element.View().Style(s)
	moves, wheels := 0, 0
	box.OnEvent(event.EventMouseMove, func(event.Event) { moves++ })
	box.OnEvent(event.EventWheel, func(event.Event) {
		wheels++
		box.Style(s.Cursor(style.CursorPointer))
	})
	env.Mount(box)
	move := func() { eng.SendMouse(10, 10, event.ButtonNone, false, true) }
	move()
	if !eng.StepFrame() {
		t.Fatal("missing hover frame")
	}
	move()
	if eng.StepFrame() || moves != 2 {
		t.Fatalf("idle motion: moves=%d", moves)
	}
	eng.SendWheel(10, 10, 0, -10)
	if !eng.StepFrame() || wheels != 1 || eng.HoveredCursor() != style.CursorPointer {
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

func TestScrollbarTrackAndThumbTravel(t *testing.T) {
	env := desktoptest.New(t, 120, 120)
	child := element.View().Style(style.S().Width(style.Px(1000)).Height(style.Px(1000)))
	box := element.View(child).Style(style.S().Width(style.Px(100)).Height(style.Px(100)).
		OverflowX(style.OverflowScroll).OverflowY(style.OverflowScroll).ScrollbarX(true).ScrollbarY(true))
	env.Mount(box)
	for _, scroll := range []float32{0, 10000} {
		box.ScrollTo(scroll, scroll)
		env.Flush()
		quads := env.LastScene().Quads
		if len(quads) < 4 {
			t.Fatalf("expected two tracks and thumbs, got %+v", quads)
		}
		bars := quads[len(quads)-4:]
		for axis := range 2 {
			track, thumb := bars[axis*2], bars[axis*2+1]
			if track.BorderWidths != gpu.UniformBorder(1) || track.CornerRadii != gpu.UniformRadii(4) || thumb.CornerRadii != gpu.UniformRadii(3) {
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
