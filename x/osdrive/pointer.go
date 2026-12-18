package osdrive

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// MouseAction identifies a pointer transition.
type MouseAction uint8

const (
	// Click sends both button transitions.
	Click MouseAction = iota
	// Move repositions the pointer.
	Move
	// MouseDown depresses the button.
	MouseDown
	// MouseUp releases the button.
	MouseUp
	// Drag moves with the button down.
	Drag
)

// Button identifies a mouse button.
type Button uint8

const (
	// Left is the primary button.
	Left Button = iota
	// Right is the secondary button.
	Right
	// Middle is the center button.
	Middle
)

// MouseEvent uses global screen points, not backing pixels.
type MouseEvent struct {
	Position Point
	Button   Button
	Action   MouseAction
	Mod      Mod
	// Count is the click count for Click, MouseDown or MouseUp. Zero means one.
	Count int
}

// ScrollUnit specifies how the system interprets wheel deltas.
type ScrollUnit uint8

const (
	// Lines scrolls by logical lines.
	Lines ScrollUnit = iota
	// Pixels scrolls by individual pixels.
	Pixels
	// DefaultDragSteps provides intermediate points for tracking gestures.
	DefaultDragSteps = 12
	// DefaultDragPause spaces samples roughly one 120 Hz frame apart.
	DefaultDragPause = 8 * time.Millisecond
)

// ScrollEvent moves content right and down for positive X and Y deltas.
type ScrollEvent struct {
	Position Point
	DeltaX   int
	DeltaY   int
	Unit     ScrollUnit
	Mod      Mod
}

// DragOptions describes a straight path. Zero Steps and Pause select
// DefaultDragSteps and DefaultDragPause respectively.
type DragOptions struct {
	From, To Point
	Button   Button
	Steps    int
	Pause    time.Duration
	Mod      Mod
}

// Mouse sends one pointer action.
func (s *Session) Mouse(e MouseEvent) error {
	if e.Action > Drag || e.Button > Middle || e.Count < 0 {
		return errors.New("osdrive: invalid mouse event")
	}
	if e.Count == 0 && e.Action != Move && e.Action != Drag {
		e.Count = 1
	}
	if e.Action != Click {
		return s.emit(event{mouse: &e, mod: e.Mod})
	}

	for i := range e.Count {
		for _, action := range [...]MouseAction{MouseDown, MouseUp} {
			part := e
			part.Count, part.Action = i+1, action
			if err := s.emit(event{mouse: &part, mod: e.Mod}); err != nil {
				return err
			}
		}
	}

	return nil
}

// Scroll positions the pointer before sending one guarded wheel event.
func (s *Session) Scroll(e ScrollEvent) error {
	if e.Unit > Pixels || !validDelta(e.DeltaX) || !validDelta(e.DeltaY) {
		return errors.New("osdrive: invalid scroll event")
	}

	move := MouseEvent{Position: e.Position, Action: Move, Mod: e.Mod}
	if err := s.Mouse(move); err != nil {
		return err
	}

	return s.emit(event{scroll: &e, mod: e.Mod})
}

// Drag attempts one guarded release at the last delivered position after
// MouseDown, even on failure. If the guard denies release the button stays
// down. Refocus the target and send MouseUp through Session.Mouse to recover.
func (s *Session) Drag(opts DragOptions) error {
	if opts.Steps < 0 || opts.Pause < 0 {
		return errors.New("osdrive: invalid drag timing")
	}
	if opts.Steps == 0 {
		opts.Steps = DefaultDragSteps
	}
	if opts.Pause == 0 {
		opts.Pause = DefaultDragPause
	}

	e := MouseEvent{Position: opts.From, Button: opts.Button, Mod: opts.Mod, Action: Move}
	if err := s.Mouse(e); err != nil {
		return err
	}
	e.Action = MouseDown
	if err := s.Mouse(e); err != nil {
		return err
	}

	var stepErr error
	e.Action = Drag
	for i := range opts.Steps {
		if i > 0 {
			<-time.After(opts.Pause)
		}
		next := e
		next.Position = opts.position(i + 1)
		if stepErr = s.Mouse(next); stepErr != nil {
			break
		}
		e = next
	}

	e.Action = MouseUp
	releaseErr := s.Mouse(e)
	if releaseErr != nil {
		releaseErr = fmt.Errorf("osdrive: button stays down at %+v: %w", e.Position, releaseErr)
	}

	return errors.Join(stepErr, releaseErr)
}

func (d DragOptions) position(step int) Point {
	if step == d.Steps {
		return d.To
	}
	fraction := float64(step) / float64(d.Steps)

	return Point{
		X: d.From.X + (d.To.X-d.From.X)*fraction,
		Y: d.From.Y + (d.To.Y-d.From.Y)*fraction,
	}
}

func validDelta(v int) bool { return v >= math.MinInt32 && v <= math.MaxInt32 }
