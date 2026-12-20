package event_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/mouse"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	internal "github.com/masterkeysrd/kite/internal/event"
)

// captureFixture holds two connected elements under one synthesizer.
type captureFixture struct {
	doc  dom.Document
	a, b dom.Element
	hit  *stubHitTester
	s    *internal.Synthesizer
}

func newCaptureFixture() *captureFixture {
	doc := internaldom.NewDocument()
	a, b := doc.CreateElement("div"), doc.CreateElement("div")
	doc.Body().AppendChild(a)
	doc.Body().AppendChild(b)
	hit := &stubHitTester{result: a}

	return &captureFixture{
		doc: doc,
		a:   a,
		b:   b,
		hit: hit,
		s:   internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{}),
	}
}

func (f *captureFixture) press() {
	f.s.Process(&internal.RawMouse{Button: mouse.ButtonLeft, Action: mouse.ActionDown})
}

// captureEvents lists the pointer events of results that matter to capture
// as "type" or "type@destination" pairs.
func captureEvents(results []internal.Result, names map[event.EventTarget]string) []string {
	var got []string

	for _, r := range results {
		if _, ok := r.Event.(*event.PointerEvent); !ok {
			continue
		}

		switch r.Type() {
		case event.EventPointerMove, event.EventPointerUp, event.EventPointerCancel,
			event.EventGotPointerCapture, event.EventLostPointerCapture:
			got = append(got, string(r.Type())+"@"+names[r.Destination])
		}
	}

	return got
}

func TestPointerCaptureErrors(t *testing.T) {
	f := newCaptureFixture()
	detached := f.doc.CreateElement("div")

	for _, tc := range []struct {
		name string
		call func() error
		want error
	}{
		{
			name: "set inactive",
			call: func() error { return f.s.SetPointerCapture(f.a, 1) },
			want: dom.NotFoundError,
		},
		{
			name: "release inactive",
			call: func() error { return f.s.ReleasePointerCapture(f.a, 1) },
			want: dom.NotFoundError,
		},
		{
			name: "set detached",
			call: func() error { return f.s.SetPointerCapture(detached, 1) },
			want: dom.InvalidStateError,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(); !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
		})
	}

	f.press()

	if err := f.s.SetPointerCapture(f.a, 2); !errors.Is(err, dom.NotFoundError) {
		t.Errorf("unknown pointer error = %v, want NotFoundError", err)
	}
	if err := f.s.ReleasePointerCapture(f.a, 1); err != nil {
		t.Errorf("release without capture = %v, want nil", err)
	}
}

func TestPointerCaptureRetargetsUntilRelease(t *testing.T) {
	f := newCaptureFixture()
	names := map[event.EventTarget]string{f.a: "a", f.b: "b", nil: "doc"}

	f.press()

	if err := f.s.SetPointerCapture(f.a, 1); err != nil {
		t.Fatalf("SetPointerCapture = %v", err)
	}
	if !f.s.HasPointerCapture(f.a, 1) || f.s.HasPointerCapture(f.b, 1) {
		t.Error("pending capture not reported by HasPointerCapture")
	}

	f.hit.result = f.b
	move := f.s.Process(&internal.RawMouse{Action: mouse.ActionMove, X: 50})
	want := []string{"gotpointercapture@a", "pointermove@a"}

	if got := captureEvents(move, names); !slices.Equal(got, want) {
		t.Errorf("move events = %v, want %v", got, want)
	}
	if !f.s.HasPointerCapture(f.a, 1) {
		t.Error("active capture not reported by HasPointerCapture")
	}

	up := f.s.Process(&internal.RawMouse{
		Button: mouse.ButtonLeft,
		Action: mouse.ActionUp,
		X:      50,
	})
	want = []string{"pointerup@a", "lostpointercapture@a"}

	if got := captureEvents(up, names); !slices.Equal(got, want) {
		t.Errorf("up events = %v, want %v", got, want)
	}
	if f.s.HasPointerCapture(f.a, 1) {
		t.Error("capture survived pointerup")
	}

	after := f.s.Process(&internal.RawMouse{Action: mouse.ActionMove})
	if got := captureEvents(after, names); !slices.Equal(got, []string{"pointermove@b"}) {
		t.Errorf("move after release = %v, want pointermove@b", got)
	}
}

func TestPointerCaptureReleaseBeforeNextEvent(t *testing.T) {
	f := newCaptureFixture()
	f.press()

	_ = f.s.SetPointerCapture(f.a, 1)
	_ = f.s.ReleasePointerCapture(f.a, 1)

	if f.s.HasPointerCapture(f.a, 1) {
		t.Error("released pending capture still reported")
	}

	f.hit.result = f.b
	move := f.s.Process(&internal.RawMouse{Action: mouse.ActionMove})
	names := map[event.EventTarget]string{f.a: "a", f.b: "b"}

	if got := captureEvents(move, names); !slices.Equal(got, []string{"pointermove@b"}) {
		t.Errorf("events = %v, want pointermove@b only", got)
	}
}

func TestPointerCaptureReleasedByCancel(t *testing.T) {
	f := newCaptureFixture()
	names := map[event.EventTarget]string{f.a: "a", f.b: "b"}
	f.press()

	_ = f.s.SetPointerCapture(f.a, 1)
	f.s.Process(&internal.RawMouse{Action: mouse.ActionMove})
	f.hit.result = f.b

	got := captureEvents(f.s.Process(&internal.RawPointerCancel{}), names)
	want := []string{"pointercancel@a", "lostpointercapture@a"}

	if !slices.Equal(got, want) {
		t.Errorf("cancel events = %v, want %v", got, want)
	}
}

func TestPointerCaptureEventFlags(t *testing.T) {
	f := newCaptureFixture()
	f.press()

	_ = f.s.SetPointerCapture(f.a, 1)

	for _, r := range f.s.Process(&internal.RawMouse{Action: mouse.ActionMove}) {
		if r.Type() != event.EventGotPointerCapture {
			continue
		}

		if !r.Bubbles() || r.Cancelable() || !r.Composed() {
			t.Errorf(
				"gotpointercapture flags = %v/%v/%v",
				r.Bubbles(),
				r.Cancelable(),
				r.Composed(),
			)
		}

		return
	}

	t.Error("gotpointercapture was not emitted")
}

func TestPointerCaptureLeaving(t *testing.T) {
	f := newCaptureFixture()
	f.press()

	_ = f.s.SetPointerCapture(f.a, 1)
	f.s.Process(&internal.RawMouse{Action: mouse.ActionMove})

	if lost := f.s.CaptureLeaving(f.b); lost != nil {
		t.Errorf("unrelated subtree reported %v", lost.Type())
	}

	lost := f.s.CaptureLeaving(f.a)
	if lost == nil || lost.Type() != event.EventLostPointerCapture {
		t.Fatalf("leaving event = %v, want lostpointercapture", lost)
	}
	if f.s.HasPointerCapture(f.a, 1) {
		t.Error("capture survived removal")
	}

	_ = f.s.SetPointerCapture(f.b, 1)

	if lost := f.s.CaptureLeaving(f.b); lost != nil {
		t.Errorf("pending-only capture reported %v", lost.Type())
	}
	if f.s.HasPointerCapture(f.b, 1) {
		t.Error("pending capture survived removal")
	}
}

func TestPointerCaptureRepeatedPressReleases(t *testing.T) {
	f := newCaptureFixture()
	names := map[event.EventTarget]string{f.a: "a", f.b: "b"}
	f.press()

	_ = f.s.SetPointerCapture(f.a, 1)
	f.s.Process(&internal.RawMouse{Action: mouse.ActionMove})
	f.hit.result = f.b

	got := captureEvents(f.s.Process(&internal.RawMouse{
		Button: mouse.ButtonLeft,
		Action: mouse.ActionDown,
	}), names)

	if !slices.Equal(got, []string{"lostpointercapture@a"}) {
		t.Errorf("press after a lost release = %v, want lostpointercapture@a", got)
	}
}
