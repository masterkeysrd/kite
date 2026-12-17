package event

// Dispatcher performs 3-phase (capture → target → bubble) event dispatch.
//
// Dispatcher is not safe for concurrent use.
type Dispatcher struct {
	targetsBuf []EventTarget
}

// NewDispatcher creates a dispatcher.
func NewDispatcher() *Dispatcher {
	return &Dispatcher{}
}

// Dispatch routes e through the ancestor chain described by path.
// path must be ordered root → target (index 0 = root, last = target).
// Dispatch modifies e's internal phase/target/currentTarget fields in-place.
func (d *Dispatcher) Dispatch(e Event, path []EventTarget) {
	if len(path) == 0 {
		return
	}

	// Step i's target is the deepest ancestor of the real target that step i can see.
	targets := d.computeRetargeting(path)
	d.targetsBuf = nil
	defer func() { d.targetsBuf = targets }()
	realTarget := path[len(path)-1]

	ie, ok := any(e).(InternalEvent)
	if !ok {
		// If the event doesn't implement InternalEvent, we can't dispatch it
		// properly because we can't set its phase/target.
		return
	}

	d.dispatchPhases(e, ie, path, targets)
	if mouse, ok := e.(*MouseEvent); ok && mouse.contextMenu != nil {
		open := mouse.contextMenu
		mouse.contextMenu = nil
		if !e.DefaultPrevented() {
			open()
		}
	}

	// Post-dispatch default action runs unless a listener called PreventDefault().
	if !e.DefaultPrevented() {
		if dh, ok := realTarget.(DefaultActionHandler); ok {
			dh.HandleDefaultAction(e)
		}
	}
}

func (d *Dispatcher) dispatchPhases(
	e Event,
	ie InternalEvent,
	path []EventTarget,
	targets []EventTarget,
) {
	realTarget := path[len(path)-1]
	// Phase 1: Capture — root → target's parent.
	ie.SetPhase(PhaseCapture)
	for i, et := range path[:len(path)-1] {
		if e.PropagationStopped() {
			return
		}
		ie.SetTarget(targets[i])
		ie.SetCurrentTarget(et)
		et.DispatchTo(e)
	}

	if e.PropagationStopped() {
		return
	}

	// Phase 2: Target — both capture and bubble listeners fire.
	ie.SetPhase(PhaseTarget)
	ie.SetTarget(realTarget)
	ie.SetCurrentTarget(realTarget)
	realTarget.DispatchToTarget(e)

	if e.PropagationStopped() || !e.Bubbles() {
		return
	}

	// Phase 3: Bubble — target's parent → root.
	ie.SetPhase(PhaseBubble)
	for i := len(path) - 2; i >= 0; i-- {
		if e.PropagationStopped() {
			return
		}
		et := path[i]
		ie.SetTarget(targets[i])
		ie.SetCurrentTarget(et)
		et.DispatchTo(e)
	}
}

// DispatchWheel routes a WheelEvent through the ancestor chain, stopping at
// the first ancestor that implements Scrollable. Non-scrollable ancestors are
// skipped silently.
//
// path must be ordered root → target.
func (d *Dispatcher) DispatchWheel(e *WheelEvent, path []EventTarget, scrollables []Scrollable) {
	if len(path) == 0 {
		return
	}

	targets := d.computeRetargeting(path)
	d.targetsBuf = nil
	defer func() { d.targetsBuf = targets }()
	realTarget := path[len(path)-1]

	ie, ok := any(e).(InternalEvent)
	if !ok {
		return
	}

	// Capture.
	ie.SetPhase(PhaseCapture)
	for i, et := range path[:len(path)-1] {
		if e.PropagationStopped() {
			return
		}
		ie.SetTarget(targets[i])
		ie.SetCurrentTarget(et)
		et.DispatchTo(e)
	}

	if e.PropagationStopped() {
		return
	}

	// Target.
	ie.SetPhase(PhaseTarget)
	ie.SetTarget(realTarget)
	ie.SetCurrentTarget(realTarget)
	realTarget.DispatchToTarget(e)

	// Check if target itself is Scrollable.
	if len(scrollables) > len(path)-1 {
		if sc := scrollables[len(path)-1]; sc != nil {
			sc.OnWheel(e)
		}
	}

	if e.PropagationStopped() {
		return
	}

	// Bubble — stop at first Scrollable ancestor that consumes it.
	ie.SetPhase(PhaseBubble)
	for i := len(path) - 2; i >= 0; i-- {
		if e.PropagationStopped() {
			return
		}
		et := path[i]
		ie.SetTarget(targets[i])
		if len(scrollables) > i {
			if sc := scrollables[i]; sc != nil {
				ie.SetCurrentTarget(et)
				sc.OnWheel(e)
				if e.PropagationStopped() {
					return
				}
				continue
			}
		}
		ie.SetCurrentTarget(et)
		et.DispatchTo(e)
	}
}

func (d *Dispatcher) computeRetargeting(path []EventTarget) []EventTarget {
	if cap(d.targetsBuf) < len(path) {
		d.targetsBuf = make([]EventTarget, len(path))
	} else {
		d.targetsBuf = d.targetsBuf[:len(path)]
	}

	if len(path) == 0 {
		return d.targetsBuf
	}

	// We walk from target to root.
	// The current visible target starts as the deepest node.
	currentTarget := path[len(path)-1]

	for i := len(path) - 1; i >= 0; i-- {
		d.targetsBuf[i] = currentTarget

		if i > 0 {
			parent := path[i-1]
			child := path[i]

			isBoundary := false

			// 1. UA Shadow Boundary: The child's visible identity is the parent.
			if et := child.EventTarget(); et != nil && et == parent {
				isBoundary = true
			}

			// 2. Overlay Boundary: The child is an overlay anchored to the parent.
			if ov, ok := child.(interface{ Anchor() any }); ok {
				if ov.Anchor() == parent {
					isBoundary = true
				}
			}

			if isBoundary {
				// Crossing a boundary outward. The new visible target for ancestors
				// is the boundary node itself.
				currentTarget = parent
				// If the boundary node itself has a different user-visible identity
				// (e.g., it's also a wrapper), we use that.
				if et := parent.EventTarget(); et != nil {
					currentTarget = et
				}
			}
		}
	}

	return d.targetsBuf
}
