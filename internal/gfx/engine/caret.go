package engine

import (
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	shared "github.com/masterkeysrd/kite/internal/engine"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/text"
	"github.com/masterkeysrd/kite/internal/render"
)

// caretBlinkPeriod is how long the caret stays in each blink phase.
const caretBlinkPeriod = 500 * time.Millisecond

// caretBlink tracks the blink phase of the focused text input's caret. The
// caret is solid for a full period after focus, caret movement, or typing, then
// alternates between hidden and visible.
type caretBlink struct {
	input    element.TextControl
	offset   int
	epoch    time.Time
	nextFlip time.Time
	timer    *shared.Timer
	fired    atomic.Bool
	reset    atomic.Bool
	// windowBlurred is set while the host window is not the key window.
	windowBlurred atomic.Bool
	// pressed is set while a mouse button is held, such as during a drag.
	pressed atomic.Bool
}

func (b *caretBlink) stopTimer() {
	if b.timer != nil {
		b.timer.Stop()
		b.timer = nil
	}
	b.nextFlip = time.Time{}
	b.fired.Store(false)
}

// restartCaretBlink makes the caret solid for a full period at the next frame.
// It marks the tree for repaint because interactions such as clicking inside
// the focused input or pressing an arrow key at a boundary change nothing else
// on screen.
func (e *Engine) restartCaretBlink() {
	e.blink.reset.Store(true)
	e.tree.MarkDirty(render.DirtyPaint)
}

// updateCaretBlink resolves the caret phase for the frame about to be painted
// and schedules the repaint that flips it. It runs on the frame thread.
func (e *Engine) updateCaretBlink() {
	b := &e.blink
	input, _ := e.FocusedTarget().(element.TextControl)
	restart := b.reset.Swap(false)
	if input == nil || input.IsDisabled() {
		b.stopTimer()
		b.input = nil
		e.painter.CaretHidden = false
		return
	}
	if b.windowBlurred.Load() {
		b.stopTimer()
		b.input = nil
		e.painter.CaretHidden = true
		return
	}
	if start, end := input.SelectionRange(); start != end {
		b.stopTimer()
		b.input = nil
		e.painter.CaretHidden = true
		return
	}
	now := e.clock.Now()
	if b.pressed.Load() {
		b.stopTimer()
		b.input, b.offset, b.epoch = input, input.CaretOffset(), now
		e.painter.CaretHidden = false
		return
	}
	if offset := input.CaretOffset(); input != b.input || offset != b.offset || restart {
		b.input, b.offset, b.epoch = input, offset, now
	}
	elapsed := max(0, now.Sub(b.epoch))
	phase := elapsed / caretBlinkPeriod
	e.painter.CaretHidden = phase%2 == 1
	wantFlip := b.epoch.Add((phase + 1) * caretBlinkPeriod)
	if b.timer != nil && !b.fired.Load() && b.nextFlip.Equal(wantFlip) {
		return
	}
	b.stopTimer()
	b.nextFlip = wantFlip
	b.timer = e.sched.SetTimeout(func() {
		b.fired.Store(true)
		e.tree.MarkDirty(render.DirtyPaint)
	}, wantFlip.Sub(now))
}

// IMECaretRect returns the logical viewport rectangle of the active text
// control's insertion caret and reports whether an editable text control is
// currently active for IME candidate-window positioning.
func (e *Engine) IMECaretRect() (geom.Rect, bool) {
	input, _ := e.FocusedTarget().(element.TextControl)
	if input == nil || input.IsDisabled() || !input.IsConnected() || e.blink.windowBlurred.Load() {
		return geom.Rect{}, false
	}

	bounds, ok := e.view.GetBoundingClientRect(input)
	if !ok {
		return geom.Rect{}, false
	}
	ro := e.pipeline.RenderObject(input)
	if ro == nil {
		return geom.Rect{}, false
	}
	f := ro.Fragment()
	c, _ := ro.Computed().(*style.Computed)
	if f == nil || c == nil {
		return geom.Rect{}, false
	}

	b := c.Border.Widths
	l, t, r, bt := b.Left+c.Padding.Left,
		b.Top+c.Padding.Top,
		b.Right+c.Padding.Right,
		b.Bottom+c.Padding.Bottom
	content := geom.Rect{
		Origin: geom.Point{
			X: bounds.Origin.X + l,
			Y: bounds.Origin.Y + t,
		},
		Size: geom.Size{
			Width:  max(0, bounds.Size.Width-l-r),
			Height: max(0, bounds.Size.Height-t-bt),
		},
	}
	sbSize := f.ScrollbarSize()
	if sbSize.Width > 0 {
		content.Size.Width = max(0, content.Size.Width-port.UnitToPx(sbSize.Width))
	}
	if sbSize.Height > 0 {
		content.Size.Height = max(0, content.Size.Height-port.UnitToPx(sbSize.Height))
	}

	sx, sy := input.Scroll()
	mx, my := ro.MaxScroll()
	maxX, maxY := port.UnitToPx(mx), port.UnitToPx(my)
	if c.OverflowY != style.OverflowAuto && c.OverflowY != style.OverflowScroll {
		sy = 0
	}
	sx = min(max(0, sx), maxX)
	sy = min(max(0, sy), maxY)
	o := geom.Point{
		X: bounds.Origin.X - sx,
		Y: bounds.Origin.Y - sy,
	}

	var caretRect geom.Rect
	if len(f.Children) > 0 && f.Children[0].Fragment != nil {
		link := f.Children[0]
		ink := c
		if childRO, ok := link.Fragment.Node.(render.Object); ok {
			if cc, ok := childRO.Computed().(*style.Computed); ok && cc != nil {
				ink = cc
			}
		}
		var ascent, fontAscent, descent float32
		if shaper, ok := e.pipeline.Context.Shaper.(*text.Shaper); ok && shaper != nil {
			line := shaper.ShapeGlyphs("", ink)
			ascent = line.AscentPx
			fontAscent = line.FontAscentPx
			descent = line.DescentPx
		} else {
			ascent = ink.FontSize
			fontAscent = ink.FontSize
		}

		hit := text.HitTester{}
		x, y, _ := hit.PositionForOffset(link.Fragment, input.DisplayOffset(input.CaretOffset()))
		originX := port.UnitToPx(link.Offset.X)
		originY := port.UnitToPx(link.Offset.Y)
		baseline := o.Y + originY + port.UnitToPx(y) + ascent
		width := max(float32(1), ink.FontSize/14)
		height := fontAscent + descent
		if height <= 0 {
			height = max(float32(1), ink.FontSize)
		}
		caretRect = geom.Rect{
			Origin: geom.Point{
				X: o.X + originX + port.UnitToPx(x),
				Y: baseline - fontAscent,
			},
			Size: geom.Size{
				Width:  width,
				Height: height,
			},
		}
	} else {
		width := max(float32(1), c.FontSize/14)
		height := max(float32(1), c.FontSize)
		caretRect = geom.Rect{
			Origin: content.Origin,
			Size:   geom.Size{Width: width, Height: height},
		}
	}

	if content.Size.Width > 0 {
		if caretRect.Size.Width > content.Size.Width {
			caretRect.Size.Width = content.Size.Width
		}
		caretRect.Origin.X = min(
			max(caretRect.Origin.X, content.Origin.X),
			content.Origin.X+content.Size.Width-caretRect.Size.Width,
		)
	} else {
		caretRect.Origin.X = content.Origin.X
	}
	if content.Size.Height > 0 {
		if caretRect.Size.Height > content.Size.Height {
			caretRect.Size.Height = content.Size.Height
		}
		caretRect.Origin.Y = min(
			max(caretRect.Origin.Y, content.Origin.Y),
			content.Origin.Y+content.Size.Height-caretRect.Size.Height,
		)
	} else {
		caretRect.Origin.Y = content.Origin.Y
	}

	return caretRect, true
}
