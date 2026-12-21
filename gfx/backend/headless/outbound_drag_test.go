package headless_test

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
)

// discardInbox drops every event a window posts.
type discardInbox struct{}

var _ backend.Inbox = discardInbox{}

func (discardInbox) Post(backend.RawEvent) {}

// outboundRig is a started backend with one window and the drag answers.
type outboundRig struct {
	backend *headless.Backend
	driver  headless.Driver
	window  backend.Window
	answers []backend.DragEffect
}

func newOutboundRig(t *testing.T, hide bool) *outboundRig {
	t.Helper()

	driver := headless.NewDriver(headless.DriverConfig{})
	if hide {
		driver.NoOutboundDrag()
	}

	b := headless.New(headless.Config{Driver: driver})
	if err := b.Start(backend.StartOptions{}); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = b.Close() })

	win, err := b.CreateWindow(backend.WindowOptions{Width: 100, Height: 80}, discardInbox{})
	if err != nil {
		t.Fatal(err)
	}

	return &outboundRig{backend: b, driver: driver, window: win}
}

func (r *outboundRig) poll() {
	r.backend.PollEvents(time.Now(), nil)
}

func (r *outboundRig) start() {
	r.window.StartOutboundDrag(
		backend.OutboundDrag{
			Position: geom.Point{X: 120, Y: 10},
			Items:    []backend.OutboundDragItem{{Type: "text/plain", Data: "payload"}},
			Allowed:  backend.DragEffectCopy | backend.DragEffectMove,
		},
		func(effect backend.DragEffect) { r.answers = append(r.answers, effect) },
	)
}

func TestOutboundDragRoundTrip(t *testing.T) {
	for _, effect := range []backend.DragEffect{
		backend.DragEffectCopy, backend.DragEffectMove, backend.DragEffectNone,
	} {
		t.Run(effectName(effect), func(t *testing.T) {
			r := newOutboundRig(t, false)

			if !r.window.Capabilities().Has(backend.CapOutboundDrag) {
				t.Fatal("headless windows must advertise CapOutboundDrag")
			}

			r.start()
			r.poll()
			r.checkPending(t)

			if !r.driver.CompleteOutboundDrag(effect) {
				t.Fatal("CompleteOutboundDrag found no pending drag")
			}

			r.poll()

			if len(r.answers) != 1 || r.answers[0] != effect {
				t.Fatalf("answers = %v, want [%d]", r.answers, effect)
			}

			if _, ok := r.driver.PendingOutboundDrag(); ok {
				t.Error("the completed drag is still pending")
			}

			if r.driver.CompleteOutboundDrag(effect) {
				t.Error("CompleteOutboundDrag completed a drag twice")
			}
		})
	}
}

// checkPending verifies the drag the OS holds and that nothing answered yet.
func (r *outboundRig) checkPending(t *testing.T) {
	t.Helper()

	req, ok := r.driver.PendingOutboundDrag()
	if !ok || len(req.Items) != 1 || req.Items[0].Data != "payload" {
		t.Fatalf("pending drag = %+v, %v; want the started one", req, ok)
	}

	if req.Allowed != backend.DragEffectCopy|backend.DragEffectMove {
		t.Errorf("allowed = %d, want copy and move", req.Allowed)
	}

	if len(r.answers) != 0 {
		t.Fatalf("answered %v before the OS finished", r.answers)
	}
}

func effectName(effect backend.DragEffect) string {
	switch effect {
	case backend.DragEffectCopy:
		return "copy"
	case backend.DragEffectMove:
		return "move"
	default:
		return "none"
	}
}

func TestOutboundDragUnsupportedAnswersNone(t *testing.T) {
	r := newOutboundRig(t, true)

	if r.window.Capabilities().Has(backend.CapOutboundDrag) {
		t.Fatal("NoOutboundDrag left CapOutboundDrag in place")
	}

	r.start()

	if len(r.answers) != 0 {
		t.Fatalf("answered %v before the poll; commands must not answer inline", r.answers)
	}

	r.poll()

	if len(r.answers) != 1 || r.answers[0] != backend.DragEffectNone {
		t.Fatalf("answers = %v, want [none]", r.answers)
	}

	if _, ok := r.driver.PendingOutboundDrag(); ok {
		t.Error("an unsupported window recorded a pending drag")
	}
}

func TestOutboundDragClosedWindowAnswersNone(t *testing.T) {
	r := newOutboundRig(t, false)

	r.start()
	r.poll()

	r.window.Close()

	deadline := time.Now().Add(2 * time.Second)
	for len(r.answers) == 0 && time.Now().Before(deadline) {
		r.poll()
	}

	if len(r.answers) != 1 || r.answers[0] != backend.DragEffectNone {
		t.Fatalf("answers = %v, want [none] for the drag of a closed window", r.answers)
	}
}
