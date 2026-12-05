package engine

import (
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/gfx/element"
	shared "github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/render"
)

// caretBlinkPeriod is how long the caret stays in each blink phase.
const caretBlinkPeriod = 500 * time.Millisecond

// caretBlink tracks the blink phase of the focused text input's caret. The
// caret is solid for a full period after focus, caret movement, or typing, then
// alternates between hidden and visible.
type caretBlink struct {
	input  *element.TextInputElement
	offset int
	epoch  time.Time
	timer  *shared.Timer
	reset  atomic.Bool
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
	b.stopTimer()
	input, _ := e.FocusedTarget().(*element.TextInputElement)
	restart := b.reset.Swap(false)
	if input == nil || input.IsDisabled() {
		b.input = nil
		e.painter.CaretHidden = false
		return
	}
	if b.windowBlurred.Load() {
		b.input = nil
		e.painter.CaretHidden = true
		return
	}
	if start, end := input.SelectionRange(); start != end {
		b.input = nil
		e.painter.CaretHidden = true
		return
	}
	now := e.clock.Now()
	if b.pressed.Load() {
		b.input, b.offset, b.epoch = input, input.CaretOffset(), now
		e.painter.CaretHidden = false
		return
	}
	if offset := input.CaretOffset(); input != b.input || offset != b.offset || restart {
		b.input, b.offset, b.epoch = input, offset, now
	}
	elapsed := max(0, now.Sub(b.epoch))
	e.painter.CaretHidden = elapsed/caretBlinkPeriod%2 == 1
	b.timer = e.sched.SetTimeout(func() {
		e.tree.MarkDirty(render.DirtyPaint)
	}, caretBlinkPeriod-elapsed%caretBlinkPeriod)
}
