package engine

import (
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/element"
	inputevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	"github.com/masterkeysrd/kite/internal/render"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) After(time.Duration) <-chan time.Time { return nil }

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func TestCaretBlinks(t *testing.T) {
	rec := new(gputest.Recorder)
	e := New(rec, Options{Width: 300, Height: 150, ScaleFactor: 1})
	t.Cleanup(e.Close)
	clock := &fakeClock{now: time.Unix(1000, 0)}
	e.clock = clock
	input := element.TextInput("Hello")
	e.Mount(input)
	input.Focus()

	carets := func() int {
		frame, _ := rec.LastFrame()
		n := 0
		for _, q := range frame.Quads {
			if q.Bounds.Size.Width < 3 {
				n++
			}
		}
		return n
	}
	frame := func(d time.Duration) int {
		clock.advance(d)
		e.tree.MarkDirty(render.DirtyPaint)
		e.RequestFrame()
		e.StepFrame()
		return carets()
	}

	e.StepFrame()
	for _, step := range []struct {
		advance time.Duration
		want    int
	}{
		{0, 1},
		{caretBlinkPeriod - time.Millisecond, 1},
		{time.Millisecond, 0},
		{caretBlinkPeriod, 1},
		{caretBlinkPeriod, 0},
	} {
		if got := frame(step.advance); got != step.want {
			t.Fatalf("after +%v: %d carets, want %d", step.advance, got, step.want)
		}
	}

	input.SetSelectionRange(1, 1)
	e.blink.reset.Store(true)
	if got := frame(0); got != 1 {
		t.Fatalf("caret must be solid right after caret movement, got %d", got)
	}
	if e.blink.timer == nil {
		t.Fatal("blink repaint was not scheduled while the input is focused")
	}
	input.Blur()
	if got := frame(0); got != 0 || e.blink.timer != nil {
		t.Fatalf("blurred input: carets=%d timer=%v", got, e.blink.timer)
	}
}

func TestCaretBlinkTimerRequestsFrame(t *testing.T) {
	rec := new(gputest.Recorder)
	e := New(rec, Options{Width: 300, Height: 150, ScaleFactor: 1})
	t.Cleanup(e.Close)
	input := element.TextInput("Hello")
	e.Mount(input)
	input.Focus()
	e.StepFrame()
	if e.StepFrame() {
		t.Fatal("an idle focused input must not spin frames")
	}
	before := rec.FrameCount()
	deadline := time.Now().Add(2 * time.Second)
	for rec.FrameCount() == before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		e.StepFrame()
	}
	if rec.FrameCount() == before {
		t.Fatal("the blink timer never produced a frame")
	}
}

func newBlinkEngine(t *testing.T) (*Engine, *element.TextInputElement, *fakeClock, func() int) {
	t.Helper()
	rec := new(gputest.Recorder)
	e := New(rec, Options{Width: 300, Height: 150, ScaleFactor: 1})
	t.Cleanup(e.Close)
	clock := &fakeClock{now: time.Unix(1000, 0)}
	e.clock = clock
	input := element.TextInput("Hello")
	e.Mount(input)
	input.Focus()
	e.StepFrame()
	carets := func() int {
		frame, _ := rec.LastFrame()
		n := 0
		for _, q := range frame.Quads {
			if q.Bounds.Size.Width < 3 {
				n++
			}
		}
		return n
	}
	return e, input, clock, carets
}

func TestCaretStaysSolidWhileInteracting(t *testing.T) {
	for _, tc := range []struct {
		name string
		act  func(e *Engine)
	}{
		{"typing", func(e *Engine) { e.SendKey(key.Key{Code: 'a', Text: "a"}) }},
		{"arrow at boundary", func(e *Engine) {
			e.SendKey(key.Key{Code: key.KeyRight})
		}},
		{"click inside focused input", func(e *Engine) {
			e.SendMouse(20, 15, event.ButtonLeft, false, false)
			e.SendMouse(20, 15, event.ButtonLeft, true, false)
		}},
		{"mouse release", func(e *Engine) {
			e.SendMouse(20, 15, event.ButtonLeft, true, false)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, clock, carets := newBlinkEngine(t)
			for i := range 4 {
				clock.advance(caretBlinkPeriod + 100*time.Millisecond)
				tc.act(e)
				e.StepFrame()
				if got := carets(); got != 1 {
					t.Fatalf("interaction %d at the hidden phase left %d carets, want 1", i, got)
				}
			}
			clock.advance(caretBlinkPeriod)
			e.tree.MarkDirty(render.DirtyPaint)
			e.RequestFrame()
			e.StepFrame()
			if got := carets(); got != 0 {
				t.Fatalf("caret never resumed blinking, got %d", got)
			}
		})
	}
}

func TestCaretHiddenForSelectionAndBlurredWindow(t *testing.T) {
	e, input, _, carets := newBlinkEngine(t)
	if carets() != 1 {
		t.Fatal("expected a caret")
	}
	input.SetSelectionRange(1, 3)
	e.restartCaretBlink()
	e.StepFrame()
	if carets() != 0 || e.blink.timer != nil {
		t.Fatalf("selection: carets=%d timer=%v", carets(), e.blink.timer)
	}
	input.SetSelectionRange(3, 3)
	e.restartCaretBlink()
	e.StepFrame()
	if carets() != 1 {
		t.Fatal("collapsing the selection must bring the caret back")
	}
	e.HandleInput(&inputevent.RawFocusOut{})
	e.StepFrame()
	if carets() != 0 || e.blink.timer != nil {
		t.Fatalf("blurred window: carets=%d timer=%v", carets(), e.blink.timer)
	}
	e.HandleInput(&inputevent.RawFocusIn{})
	e.StepFrame()
	if carets() != 1 {
		t.Fatal("regaining window focus must show the caret")
	}
}

func TestCaretDoesNotBlinkWhileMouseIsDown(t *testing.T) {
	e, _, clock, carets := newBlinkEngine(t)
	e.SendMouse(20, 15, event.ButtonLeft, false, false)
	e.StepFrame()
	for i := range 4 {
		clock.advance(caretBlinkPeriod)
		e.tree.MarkDirty(render.DirtyPaint)
		e.RequestFrame()
		e.StepFrame()
		if carets() != 1 || e.blink.timer != nil {
			t.Fatalf("frame %d while pressed: carets=%d timer=%v", i, carets(), e.blink.timer)
		}
	}
	e.SendMouse(20, 15, event.ButtonLeft, true, false)
	e.StepFrame()
	if carets() != 1 || e.blink.timer == nil {
		t.Fatal("releasing the button must restart a solid blink cycle")
	}
	clock.advance(caretBlinkPeriod)
	e.tree.MarkDirty(render.DirtyPaint)
	e.RequestFrame()
	e.StepFrame()
	if carets() != 0 {
		t.Fatal("caret must blink again after release")
	}
}

func BenchmarkPaintFrameWithInput(b *testing.B) {
	for _, tc := range []struct {
		name     string
		focus    bool
		password bool
	}{
		{"unfocused", false, false},
		{"focused", true, false},
		{"focused-password", true, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			e := New(new(gputest.Recorder), Options{Width: 300, Height: 150, ScaleFactor: 2})
			b.Cleanup(e.Close)
			input := element.TextInput("correct horse battery staple").Password(tc.password)
			e.Mount(input)
			if tc.focus {
				input.Focus()
			}
			e.StepFrame()
			b.ReportAllocs()
			for b.Loop() {
				e.tree.MarkDirty(render.DirtyPaint)
				e.RequestFrame()
				e.StepFrame()
			}
		})
	}
}
