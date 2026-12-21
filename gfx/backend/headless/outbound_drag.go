package headless

import (
	"slices"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// outboundDrag is one OS drag session the simulated desktop is holding until
// a test completes it.
type outboundDrag struct {
	window *Window
	req    backend.OutboundDrag
	done   func(backend.DragEffect)
}

// NoOutboundDrag makes every window opened afterwards behave like a backend
// that cannot hand a drag to the OS (Wayland, the browser): it lacks
// CapOutboundDrag and answers every request with [backend.DragEffectNone].
func (d Driver) NoOutboundDrag() {
	d.app.mu.Lock()
	d.app.hide |= backend.CapOutboundDrag
	d.app.mu.Unlock()
}

// PendingOutboundDrag returns the oldest drag the app handed to the simulated
// OS and that no test has completed yet, from any goroutine.
func (d Driver) PendingOutboundDrag() (backend.OutboundDrag, bool) {
	d.app.mu.Lock()
	defer d.app.mu.Unlock()

	if len(d.app.outbound) == 0 {
		return backend.OutboundDrag{}, false
	}

	req := d.app.outbound[0].req
	req.Items = slices.Clone(req.Items)

	return req, true
}

// CompleteOutboundDrag ends the oldest pending outbound drag as if a receiving
// application had performed effect, or the user had canceled it for
// [backend.DragEffectNone]. The app hears the answer on the next poll. It
// reports whether a drag was pending.
func (d Driver) CompleteOutboundDrag(effect backend.DragEffect) bool {
	a := d.app

	a.mu.Lock()
	if len(a.outbound) == 0 {
		a.mu.Unlock()

		return false
	}

	drag := a.outbound[0]
	a.outbound = a.outbound[1:]
	a.mu.Unlock()

	a.enqueue(func() { drag.done(effect) })

	return true
}

// StartOutboundDrag holds the drag until [Driver.CompleteOutboundDrag]. A
// closed window or one without CapOutboundDrag answers none at once.
func (w *native) StartOutboundDrag(req backend.OutboundDrag, done func(backend.DragEffect)) {
	req.Items = slices.Clone(req.Items)

	w.enqueue(func() {
		if w.closed.Load() || !w.Capabilities().Has(backend.CapOutboundDrag) {
			done(backend.DragEffectNone)

			return
		}

		drag := &outboundDrag{
			window: w.Window,
			req:    req,
			done:   done,
		}

		w.app.mu.Lock()
		w.app.outbound = append(w.app.outbound, drag)
		w.app.mu.Unlock()
	})
}

// cancelOutbound answers none for every drag still pending on w.
func (a *desktop) cancelOutbound(w *Window) {
	a.mu.Lock()
	var canceled []*outboundDrag
	kept := a.outbound[:0]

	for _, drag := range a.outbound {
		if drag.window == w {
			canceled = append(canceled, drag)

			continue
		}

		kept = append(kept, drag)
	}

	clear(a.outbound[len(kept):])
	a.outbound = kept
	a.mu.Unlock()

	for _, drag := range canceled {
		a.enqueue(func() { drag.done(backend.DragEffectNone) })
	}
}
