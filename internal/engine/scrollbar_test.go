package engine

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/mouse"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/render"
)

func TestScrollbarThumbMetrics(t *testing.T) {
	tests := []struct {
		name      string
		track     float32
		scroll    float32
		maxScroll float32
		minThumb  float32
		wantLen   float32
		wantOff   float32
		wantMax   float32
	}{
		{
			name:      "zero track",
			track:     0,
			scroll:    0,
			maxScroll: 100,
			minThumb:  20,
		},
		{
			name:      "no overflow",
			track:     100,
			scroll:    0,
			maxScroll: 0,
			minThumb:  20,
			wantLen:   100,
		},
		{
			name:      "half scroll proportional",
			track:     100,
			scroll:    50,
			maxScroll: 100,
			minThumb:  20,
			wantLen:   50,
			wantOff:   25,
			wantMax:   50,
		},
		{
			name:      "clamped to minThumb at end",
			track:     100,
			scroll:    10000,
			maxScroll: 900,
			minThumb:  20,
			wantLen:   20,
			wantOff:   80,
			wantMax:   80,
		},
		{
			name:      "cell grid minThumb 1",
			track:     5,
			scroll:    15,
			maxScroll: 15,
			minThumb:  1,
			wantLen:   1.25,
			wantOff:   3.75,
			wantMax:   3.75,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotLen, gotOff, gotMax := ScrollbarThumbMetrics(tc.track, tc.scroll, tc.maxScroll, tc.minThumb)
			if gotLen != tc.wantLen || gotOff != tc.wantOff || gotMax != tc.wantMax {
				t.Fatalf("got (%v, %v, %v), want (%v, %v, %v)", gotLen, gotOff, gotMax, tc.wantLen, tc.wantOff, tc.wantMax)
			}
		})
	}
}

func TestScrollbarController_DragAndPage(t *testing.T) {
	doc := internaldom.NewDocument()
	el := doc.CreateElement("box", nil)
	doc.AppendChild(el)
	ro := render.NewBox(el, el)

	lookup := func(n dom.Node) render.Object {
		if n == el {
			return ro
		}
		return nil
	}

	hitFor := func(y float32) (ScrollbarHit, bool) {
		_, sy := el.Scroll()
		thumbLen, off, maxOff := ScrollbarThumbMetrics(100, sy, 100, 20)
		part := ScrollbarPartTrack
		if y >= off && y < off+thumbLen {
			part = ScrollbarPartThumb
		}
		return ScrollbarHit{
			Element:     el,
			Object:      ro,
			Axis:        ScrollbarAxisY,
			Part:        part,
			ThumbStart:  off,
			ThumbEnd:    off + thumbLen,
			TrackLength: 100,
			MaxOffset:   maxOff,
			MaxScroll:   100,
			PageSize:    40,
		}, true
	}

	var ctrl ScrollbarController
	hitTest := func(_, y float32) (ScrollbarHit, bool) { return hitFor(y) }

	// Hover thumb.
	consumed, frame := ctrl.HandleMouse(&input.RawMouse{
		X: 95, Y: 10, Action: mouse.ActionMove,
	}, hitTest, lookup)
	if consumed || !frame || !ctrl.IsHovered() {
		t.Fatalf("hover: consumed=%v frame=%v hovered=%v", consumed, frame, ctrl.IsHovered())
	}

	// Drag thumb down by 25px (half of maxOffset 50 -> scroll 50).
	consumed, frame = ctrl.HandleMouse(
		&input.RawMouse{X: 95, Y: 10, Button: mouse.ButtonLeft},
		hitTest,
		lookup,
	)
	if !consumed || !frame || !ctrl.IsDragging() {
		t.Fatalf("drag start: consumed=%v frame=%v dragging=%v", consumed, frame, ctrl.IsDragging())
	}
	consumed, frame = ctrl.HandleMouse(&input.RawMouse{
		X: 0, Y: 35, Action: mouse.ActionMove,
	}, hitTest, lookup)
	if !consumed || !frame {
		t.Fatalf("drag move: consumed=%v frame=%v", consumed, frame)
	}
	if _, sy := el.Scroll(); sy != 50 {
		t.Fatalf("scroll after drag = %v, want 50", sy)
	}

	// Release drag.
	consumed, frame = ctrl.HandleMouse(&input.RawMouse{
		X: 0, Y: 35, Button: mouse.ButtonLeft, Action: mouse.ActionUp,
	}, hitTest, lookup)
	if !consumed || !frame || ctrl.IsDragging() {
		t.Fatalf("drag end: consumed=%v frame=%v dragging=%v", consumed, frame, ctrl.IsDragging())
	}

	// Click track below thumb (thumb is at [25, 75)) -> page down by 40 to 90.
	consumed, frame = ctrl.HandleMouse(
		&input.RawMouse{X: 95, Y: 90, Button: mouse.ButtonLeft},
		hitTest,
		lookup,
	)
	if !consumed || !frame {
		t.Fatalf("track click: consumed=%v frame=%v", consumed, frame)
	}
	if _, sy := el.Scroll(); sy != 90 {
		t.Fatalf("scroll after page down = %v, want 90", sy)
	}

	// Click track above thumb -> page up by 40 to 50.
	consumed, frame = ctrl.HandleMouse(
		&input.RawMouse{X: 95, Y: 5, Button: mouse.ButtonLeft},
		hitTest,
		lookup,
	)
	if !consumed || !frame {
		t.Fatalf("track click up: consumed=%v frame=%v", consumed, frame)
	}
	if _, sy := el.Scroll(); sy != 50 {
		t.Fatalf("scroll after page up = %v, want 50", sy)
	}
}

func TestScrollbarController_SnapScroll(t *testing.T) {
	doc := internaldom.NewDocument()
	el := doc.CreateElement("box", nil)
	doc.AppendChild(el)
	ro := render.NewBox(el, el)

	ctrl := ScrollbarController{SnapScroll: true}
	hitTest := func(_, _ float32) (ScrollbarHit, bool) {
		return ScrollbarHit{
			Element:     el,
			Object:      ro,
			Axis:        ScrollbarAxisY,
			Part:        ScrollbarPartThumb,
			ThumbStart:  0,
			ThumbEnd:    2,
			TrackLength: 5,
			MaxOffset:   3,
			MaxScroll:   10,
			PageSize:    5,
		}, true
	}
	lookup := func(dom.Node) render.Object { return ro }

	ctrl.HandleMouse(&input.RawMouse{X: 9, Y: 0, Button: mouse.ButtonLeft}, hitTest, lookup)
	ctrl.HandleMouse(&input.RawMouse{X: 9, Y: 1, Action: mouse.ActionMove}, hitTest, lookup)
	if _, sy := el.Scroll(); sy != 3 {
		t.Fatalf("snapped scroll = %v, want 3 (round(10/3))", sy)
	}
}

func BenchmarkScrollbarController_DragMove(b *testing.B) {
	doc := internaldom.NewDocument()
	el := doc.CreateElement("box", nil)
	doc.AppendChild(el)
	ro := render.NewBox(el, el)
	lookup := func(dom.Node) render.Object { return ro }
	hitTest := func(_, _ float32) (ScrollbarHit, bool) {
		return ScrollbarHit{
			Element:     el,
			Object:      ro,
			Axis:        ScrollbarAxisY,
			Part:        ScrollbarPartThumb,
			ThumbStart:  0,
			ThumbEnd:    20,
			TrackLength: 100,
			MaxOffset:   80,
			MaxScroll:   400,
			PageSize:    100,
		}, true
	}
	var ctrl ScrollbarController
	ctrl.HandleMouse(&input.RawMouse{X: 95, Y: 5, Button: mouse.ButtonLeft}, hitTest, lookup)
	move := &input.RawMouse{X: 95, Y: 25, Action: mouse.ActionMove}

	b.ReportAllocs()

	for i := 0; b.Loop(); i++ {
		move.Y = float32(10 + (i % 60))
		ctrl.HandleMouse(move, hitTest, lookup)
	}
}
