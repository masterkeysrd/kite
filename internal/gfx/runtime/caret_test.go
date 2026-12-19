package runtime

import (
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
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
	e := New(Options{Width: 300, Height: 150, ScaleFactor: 1})
	e.Bind(rec)
	t.Cleanup(e.Close)
	clock := &fakeClock{now: time.Unix(1000, 0)}
	e.clock = clock
	input := element.TextInput("Hello")
	e.Mount(input)
	input.Focus()

	carets := func() int {
		frame, _ := rec.LastFrame()
		n := 0
		for _, q := range frame.Rects {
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
	e := New(Options{Width: 300, Height: 150, ScaleFactor: 1})
	e.Bind(rec)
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

func newBlinkEngine(t *testing.T) (*Window, *element.TextInputElement, *fakeClock, func() int) {
	t.Helper()
	rec := new(gputest.Recorder)
	e := New(Options{Width: 300, Height: 150, ScaleFactor: 1})
	e.Bind(rec)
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
		for _, q := range frame.Rects {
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
		act  func(e *Window)
	}{
		{"typing", func(e *Window) { e.SendKey(key.Key{Code: 'a', Text: "a"}) }},
		{"arrow at boundary", func(e *Window) {
			e.SendKey(key.Key{Code: key.KeyRight})
		}},
		{"click inside focused input", func(e *Window) {
			e.SendMouse(20, 15, mouse.ButtonLeft, mouse.ActionDown)
			e.SendMouse(20, 15, mouse.ButtonLeft, mouse.ActionUp)
		}},
		{"mouse release", func(e *Window) {
			e.SendMouse(20, 15, mouse.ButtonLeft, mouse.ActionUp)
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
	e.HandleInput(&inputevent.RawFocus{Focused: false})
	e.StepFrame()
	if carets() != 0 || e.blink.timer != nil {
		t.Fatalf("blurred window: carets=%d timer=%v", carets(), e.blink.timer)
	}
	e.HandleInput(&inputevent.RawFocus{Focused: true})
	e.StepFrame()
	if carets() != 1 {
		t.Fatal("regaining window focus must show the caret")
	}
}

func TestCaretDoesNotBlinkWhileMouseIsDown(t *testing.T) {
	e, _, clock, carets := newBlinkEngine(t)
	e.SendMouse(20, 15, mouse.ButtonLeft, mouse.ActionDown)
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
	e.SendMouse(20, 15, mouse.ButtonLeft, mouse.ActionUp)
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

func TestIMECaretRectTextInputAndStates(t *testing.T) {
	rec := new(gputest.Recorder)
	e := New(Options{Width: 300, Height: 150, ScaleFactor: 1})
	e.Bind(rec)
	t.Cleanup(e.Close)

	// Unfocused and before mount/layout must not panic and must report inactive.
	if _, active := e.IMECaretRect(); active {
		t.Fatal("expected inactive IME caret before mounting")
	}

	input := element.TextInput("")
	e.Mount(input)
	if _, active := e.IMECaretRect(); active {
		t.Fatal("expected inactive IME caret when input is unfocused")
	}

	input.Focus()
	// Calling IMECaretRect before StepFrame must not panic.
	r0, active := e.IMECaretRect()
	if !active {
		t.Fatal("expected active IME caret for focused TextInput")
	}
	e.StepFrame()
	rStart, active := e.IMECaretRect()
	if !active {
		t.Fatal("expected active IME caret after StepFrame")
	}
	bounds, ok := e.layout.GetBoundingClientRect(input)
	if !ok {
		t.Fatal("expected bounding rect for TextInput")
	}
	if rStart.Size.Width <= 0 || rStart.Size.Height <= 0 {
		t.Fatalf("expected positive caret size, got %+v", rStart)
	}
	if rStart.Origin.X < bounds.Origin.X || rStart.Origin.X > bounds.Origin.X+bounds.Size.Width ||
		rStart.Origin.Y < bounds.Origin.Y || rStart.Origin.Y > bounds.Origin.Y+bounds.Size.Height {
		t.Fatalf("caret rect %+v outside input bounds %+v", rStart, bounds)
	}
	if r0.Size.Height <= 0 {
		t.Fatalf("pre-StepFrame caret rect had non-positive height: %+v", r0)
	}

	// Typing characters must move the caret rect to the right.
	e.SendKey(key.Key{Code: 'h', Text: "h"})
	e.SendKey(key.Key{Code: 'i', Text: "i"})
	e.StepFrame()
	rTyped, active := e.IMECaretRect()
	if !active {
		t.Fatal("expected active IME caret after typing")
	}
	if rTyped.Origin.X <= rStart.Origin.X {
		t.Fatalf("expected caret X to advance after typing: before=%v after=%v", rStart.Origin.X, rTyped.Origin.X)
	}

	// Window blur hides IME caret.
	e.HandleInput(&inputevent.RawFocus{Focused: false})
	if _, active := e.IMECaretRect(); active {
		t.Fatal("expected inactive IME caret while window is blurred")
	}
	e.HandleInput(&inputevent.RawFocus{Focused: true})
	if _, active := e.IMECaretRect(); !active {
		t.Fatal("expected active IME caret after window regains focus")
	}

	// Disabled input reports inactive.
	input.Disabled(true)
	if _, active := e.IMECaretRect(); active {
		t.Fatal("expected inactive IME caret for disabled input")
	}
	input.Disabled(false)
	if _, active := e.IMECaretRect(); !active {
		t.Fatal("expected active IME caret after re-enabling input")
	}

	// Blurring the input reports inactive.
	input.Blur()
	if _, active := e.IMECaretRect(); active {
		t.Fatal("expected inactive IME caret after Blur")
	}
}

func TestIMECaretRectTextArea(t *testing.T) {
	rec := new(gputest.Recorder)
	e := New(Options{Width: 300, Height: 200, ScaleFactor: 1})
	e.Bind(rec)
	t.Cleanup(e.Close)

	area := element.TextArea("abc")
	e.Mount(area)
	area.Focus()
	e.StepFrame()

	rLine1, active := e.IMECaretRect()
	if !active {
		t.Fatal("expected active IME caret for focused TextArea")
	}
	bounds, ok := e.layout.GetBoundingClientRect(area)
	if !ok {
		t.Fatal("expected bounding rect for TextArea")
	}
	if rLine1.Origin.X < bounds.Origin.X || rLine1.Origin.Y < bounds.Origin.Y ||
		rLine1.Origin.X > bounds.Origin.X+bounds.Size.Width || rLine1.Origin.Y > bounds.Origin.Y+bounds.Size.Height {
		t.Fatalf("textarea caret %+v outside bounds %+v", rLine1, bounds)
	}

	e.SendKey(key.Key{Code: key.KeyEnter})
	e.StepFrame()
	rLine2, active := e.IMECaretRect()
	if !active {
		t.Fatal("expected active IME caret on second line")
	}
	if rLine2.Origin.Y <= rLine1.Origin.Y {
		t.Fatalf("expected caret Y to move down on newline: line1=%v line2=%v", rLine1.Origin.Y, rLine2.Origin.Y)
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
			rec := new(gputest.Recorder)
			e := New(Options{Width: 300, Height: 150, ScaleFactor: 2})
			e.Bind(rec)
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
