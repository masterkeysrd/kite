package clipboard

import (
	"fmt"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
)

// TransientDuration is how long a user gesture keeps transient activation
// alive, as in the HTML standard.
const TransientDuration = 5 * time.Second

// Policy decides when a host may use the clipboard. The zero value trusts the
// application, like a native desktop app: nothing is gated. Strict applies the
// web permission model of the W3C Clipboard API.
type Policy struct {
	// Strict gates every operation on system focus and user activation.
	Strict bool
	// AllowReadWithoutGesture lets a strict host read the clipboard, and
	// receive clipboardchange, without user activation. Focus is still
	// required.
	AllowReadWithoutGesture bool
	// AllowWriteWithoutGesture lets a strict host write the clipboard without
	// user activation. Focus is still required.
	AllowWriteWithoutGesture bool
}

// Activation tracks the user activation state of one host. Hosts call
// [Activation.Notify] for trusted key and pointer presses. Its zero value is
// ready to use and reads the time from [time.Now]; set Now to inject a clock.
// It is safe for concurrent use once Now is set.
type Activation struct {
	// Now returns the current time. Nil means [time.Now].
	Now func() time.Time

	mu         sync.Mutex
	sticky     bool
	lastActive time.Time
}

// Notify records a user gesture: it sets sticky activation and restarts the
// transient window.
func (a *Activation) Notify() {
	now := a.now()

	a.mu.Lock()
	defer a.mu.Unlock()

	a.sticky = true
	a.lastActive = now
}

// HasSticky reports whether the user has ever interacted with the host.
func (a *Activation) HasSticky() bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.sticky
}

// HasTransient reports whether the last gesture is younger than
// [TransientDuration].
func (a *Activation) HasTransient() bool {
	now := a.now()

	a.mu.Lock()
	defer a.mu.Unlock()

	return a.transientAt(now)
}

// ConsumeTransient reports whether transient activation was active and ends
// it, so that one gesture pays for one gated action.
func (a *Activation) ConsumeTransient() bool {
	now := a.now()

	a.mu.Lock()
	defer a.mu.Unlock()

	active := a.transientAt(now)
	a.lastActive = time.Time{}

	return active
}

// transientAt reports transient activation at now. The caller holds a.mu.
func (a *Activation) transientAt(now time.Time) bool {
	return !a.lastActive.IsZero() && now.Sub(a.lastActive) < TransientDuration
}

// now reads the injected clock.
func (a *Activation) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}

	return time.Now()
}

// NotifyActivation records a trusted user gesture. Call it on the host loop
// for key and pointer presses.
func (h *Host) NotifyActivation() { h.activation.Notify() }

// checkRead returns [dom.NotAllowedError] when the policy denies a read.
func (h *Host) checkRead() error {
	if !h.policy.Strict {
		return nil
	}

	if !h.isFocused() {
		return fmt.Errorf("%w: the document is not focused", dom.NotAllowedError)
	}

	if !h.policy.AllowReadWithoutGesture && !h.activation.HasTransient() {
		return fmt.Errorf("%w: reading needs user activation", dom.NotAllowedError)
	}

	return nil
}

// checkWrite returns [dom.NotAllowedError] when the policy denies a write.
func (h *Host) checkWrite() error {
	if !h.policy.Strict {
		return nil
	}

	if !h.isFocused() {
		return fmt.Errorf("%w: the document is not focused", dom.NotAllowedError)
	}

	if !h.policy.AllowWriteWithoutGesture && !h.activation.HasTransient() {
		return fmt.Errorf("%w: writing needs user activation", dom.NotAllowedError)
	}

	return nil
}

// allowsChangeEvent reports whether the policy lets clipboardchange reach the
// host. The caller has already checked focus.
func (h *Host) allowsChangeEvent() bool {
	if !h.policy.Strict {
		return true
	}

	return h.policy.AllowReadWithoutGesture || h.activation.HasSticky()
}

// isFocused reports system focus.
func (h *Host) isFocused() bool {
	h.notice.mu.Lock()
	defer h.notice.mu.Unlock()

	return h.notice.focused
}
