package event

import (
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
	pub "github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/theme"
)

// FocusReader returns the currently focused render object. The Synthesizer
// uses it to route key events and paste events.
type FocusReader interface {
	// FocusedObject returns the currently focused render object, or nil.
	FocusedTarget() pub.EventTarget
}

// HitTolerance measures pointer travel in the port's logical units.
type HitTolerance float32

const (
	// CellTolerance allows one terminal cell of travel.
	CellTolerance HitTolerance = 1
	// PixelTolerance allows three logical pixels of travel.
	PixelTolerance HitTolerance = 3
	// EventWindowStateChange identifies changes to the window snapshot.
	EventWindowStateChange pub.EventType = "windowstatechange"
)

// DocumentFacts initializes the document without firing events.
type DocumentFacts struct {
	Shown    bool
	Viewport RawResize
	Theme    theme.Theme
	Backdrop RawBackdrop
}

// SynthesizerOptions configures a Synthesizer.
type SynthesizerOptions struct {
	// ClickRadius defaults to PixelTolerance.
	ClickRadius HitTolerance
	// Initial contains the facts known when the document opens.
	Initial DocumentFacts
}

// Synthesizer converts raw backend input (RawInput) into structured events
// ready for dispatch. Click and drag synthesis applies movement tolerance.
// Hit testing assigns the target render object.
//
// Synthesizer is not safe for concurrent use.
type Synthesizer struct {
	hit         HitTester
	focus       FocusReader
	clickRadius float32
	lastHovered pub.EventTarget

	// pendingDown is set when a mousedown is received; cleared on mouseup.
	pendingDown *pub.MouseEvent
	// pendingDownPos is the screen position of the pending mousedown.
	pendingDownPos geom.Point

	// outBuf is a reused buffer for returned events.
	outBuf      []pub.Event
	facts       DocumentFacts
	frame       RawWindowState
	occluded    bool
	windowFocus pub.EventType
	scheme      pub.ColorScheme
}

// NewSynthesizer creates a Synthesizer with the given HitTester, FocusReader,
// and options.
func NewSynthesizer(hit HitTester, focus FocusReader, opts SynthesizerOptions) *Synthesizer {
	radius := opts.ClickRadius
	if radius <= 0 {
		radius = PixelTolerance
	}
	return &Synthesizer{
		facts:       opts.Initial,
		scheme:      opts.Initial.Theme.Scheme,
		hit:         hit,
		focus:       focus,
		clickRadius: float32(radius),
	}
}

// Process converts a raw backend event into zero or more high-level events.
func (s *Synthesizer) Process(raw RawInput) []pub.Event {
	s.outBuf = s.outBuf[:0]
	switch e := raw.(type) {
	case *RawMouse:
		return s.processMouse(e)
	case *RawKey:
		return s.processKey(e)
	case *RawColorScheme:
		s.colorScheme(e.Scheme)
	case *RawTheme:
		s.colorScheme(e.Theme.Scheme)
		if !s.facts.Theme.Equal(e.Theme) {
			s.facts.Theme = e.Theme
			s.outBuf = append(s.outBuf, theme.NewChangeEvent(e.Theme))
		}
	case *RawBackdropActive:
		s.backdrop(RawBackdrop{Active: e.Active})
	case *RawBackdrop:
		s.backdrop(*e)
	case *RawVisibility:
		was := s.visible()
		s.facts.Shown = e.Visible
		s.visibilityChange(was)
	case *RawOcclusion:
		was := s.visible()
		s.occluded = e.Occluded
		s.visibilityChange(was)
	case *RawWindowState:
		was := s.visible()
		prev := s.frame
		s.frame = *e
		s.visibilityChange(was)
		if prev != s.frame {
			s.outBuf = append(s.outBuf, NewWindowStateChange())
		}
	case *RawResize:
		if s.facts.Viewport != *e {
			s.facts.Viewport = *e
			s.outBuf = append(s.outBuf, pub.NewResizeEvent(e.Width, e.Height))
		}
	case *RawFocus:
		if e.Focused {
			s.focusChange(pub.EventWindowFocus)
		} else {
			s.focusChange(pub.EventWindowBlur)
		}
	case *RawPaste:
		return s.processBracketedPaste(e)
	case *RawClipboard:
		return s.processClipboard(e)
	}
	return s.outBuf
}

// processKey converts a RawKey into a KeyEvent, and optionally a
// ClipboardEvent when Ctrl+C / Ctrl+X / Ctrl+V is pressed.
func (s *Synthesizer) processKey(raw *RawKey) []pub.Event {
	typ := pub.EventKeyDown
	if raw.Up {
		typ = pub.EventKeyUp
	}
	ke := pub.NewKeyEvent(typ, raw.Key)

	// Route to the focused element.
	if s.focus != nil {
		if ie, ok := any(ke).(pub.InternalEvent); ok {
			ie.SetTarget(s.focus.FocusedTarget())
		}
	}

	// Clipboard synthesis.
	s.outBuf = append(s.outBuf, ke)

	if raw.Up {
		return s.outBuf
	}

	switch {
	case raw.MatchString("ctrl+c", "cmd+c", "alt+c"):
		if ce := s.synthesizeCopy(ke); ce != nil {
			s.outBuf = append(s.outBuf, ce)
		}
	case raw.MatchString("ctrl+x", "cmd+x", "alt+x"):
		if ce := s.synthesizeCut(ke); ce != nil {
			s.outBuf = append(s.outBuf, ce)
		}
	case raw.MatchString("ctrl+v", "cmd+v", "alt+v"):
		// Emit a paste event. The engine or document will handle fetching
		// data from providers if the Items map is empty.
		ce := pub.NewClipboardEvent(pub.EventPaste, pub.ClipboardPaste)
		if s.focus != nil {
			if ie, ok := any(ce).(pub.InternalEvent); ok {
				ie.SetTarget(s.focus.FocusedTarget())
			}
		}
		s.outBuf = append(s.outBuf, ce)
	}

	return s.outBuf
}

// synthesizeCopy creates a ClipboardEvent{Copy}.
func (s *Synthesizer) synthesizeCopy(_ *pub.KeyEvent) *pub.ClipboardEvent {
	ce := pub.NewClipboardEvent(pub.EventCopy, pub.ClipboardCopy)
	if s.focus != nil {
		focused := s.focus.FocusedTarget()
		if focused != nil {
			if ie, ok := any(ce).(pub.InternalEvent); ok {
				ie.SetTarget(focused)
			}
			if sp, ok := focused.(pub.SelectionProvider); ok {
				text := sp.SelectedText()
				if text != "" {
					ce.Items["text/plain"] = []byte(text)
				}
			}
		}
	}
	return ce
}

// synthesizeCut creates a ClipboardEvent{Cut}.
func (s *Synthesizer) synthesizeCut(_ *pub.KeyEvent) *pub.ClipboardEvent {
	ce := pub.NewClipboardEvent(pub.EventCut, pub.ClipboardCut)
	if s.focus != nil {
		focused := s.focus.FocusedTarget()
		if focused != nil {
			if ie, ok := any(ce).(pub.InternalEvent); ok {
				ie.SetTarget(focused)
			}
			if sp, ok := focused.(pub.SelectionProvider); ok {
				text := sp.SelectedText()
				if text != "" {
					ce.Items["text/plain"] = []byte(text)
				}
			}
		}
	}
	return ce
}

// processMouse converts a RawMouse into mouse events, synthesizing click
// and drag as appropriate.
func (s *Synthesizer) processMouse(raw *RawMouse) []pub.Event {
	pos := geom.Point{X: raw.X, Y: raw.Y}
	hitTarget := s.hitTest(pos)

	// Pre-calculate count of hover events to make a single slice allocation
	hoverCount := 0
	var oldNode, newNode dom.Node
	var commonAncestor dom.Node
	if hitTarget != s.lastHovered {
		if s.lastHovered != nil {
			oldNode, _ = s.lastHovered.(dom.Node)
		}
		if hitTarget != nil {
			newNode, _ = hitTarget.(dom.Node)
		}

		// Zero-allocation Lowest Common Ancestor (LCA)
		depthA := 0
		for cur := oldNode; cur != nil; cur = cur.Parent() {
			depthA++
		}
		depthB := 0
		for cur := newNode; cur != nil; cur = cur.Parent() {
			depthB++
		}

		currA := oldNode
		currB := newNode
		for depthA > depthB {
			currA = currA.Parent()
			depthA--
		}
		for depthB > depthA {
			currB = currB.Parent()
			depthB--
		}

		for currA != currB {
			currA = currA.Parent()
			currB = currB.Parent()
		}
		commonAncestor = currA

		if s.lastHovered != nil {
			hoverCount++ // mouseout
		}
		for n := oldNode; n != nil && n != commonAncestor; n = n.Parent() {
			hoverCount++
		}
		if hitTarget != nil {
			hoverCount++ // mouseover
		}
		for n := newNode; n != nil && n != commonAncestor; n = n.Parent() {
			hoverCount++
		}
	}

	// Ensure capacity in s.outBuf
	requiredCap := hoverCount + 2
	if cap(s.outBuf) < requiredCap {
		s.outBuf = make([]pub.Event, 0, requiredCap)
	} else {
		s.outBuf = s.outBuf[:0]
	}

	if hitTarget != s.lastHovered {
		s.outBuf = s.appendHoverTransition(s.outBuf, s.lastHovered, hitTarget, pos, raw.Mod, oldNode, newNode, commonAncestor)
		s.lastHovered = hitTarget
	}

	if raw.Action == pub.MouseWheel {
		// Wheel event.
		we := pub.NewWheelEvent(pos, raw.DeltaX, raw.DeltaY, raw.Mod)
		if ie, ok := any(we).(pub.InternalEvent); ok {
			ie.SetTarget(hitTarget)
		}
		s.outBuf = append(s.outBuf, we)
		return s.outBuf
	}

	if raw.Action == pub.MouseDown {
		// Mouse down.
		me := pub.NewMouseEvent(pub.EventMouseDown, pos, raw.Button, raw.Mod)
		me.Hit = pub.HitResult{Target: hitTarget}
		if ie, ok := any(me).(pub.InternalEvent); ok {
			ie.SetTarget(hitTarget)
		}
		s.pendingDown = me
		s.pendingDownPos = pos
		s.outBuf = append(s.outBuf, me)
		return s.outBuf
	}

	if raw.Action == pub.MouseMove {
		// Mouse move.
		me := pub.NewMouseEvent(pub.EventMouseMove, pos, raw.Button, raw.Mod)
		me.Hit = pub.HitResult{Target: hitTarget}
		if ie, ok := any(me).(pub.InternalEvent); ok {
			ie.SetTarget(hitTarget)
		}
		s.outBuf = append(s.outBuf, me)

		// Check for drag: down pending and movement beyond tolerance.
		if s.pendingDown != nil && s.beyondTolerance(s.pendingDownPos, pos) {
			drag := pub.NewMouseEvent(pub.EventDrag, pos, raw.Button, raw.Mod)
			drag.Hit = pub.HitResult{Target: hitTarget}
			if ie, ok := any(drag).(pub.InternalEvent); ok {
				ie.SetTarget(hitTarget)
			}
			s.outBuf = append(s.outBuf, drag)
			s.pendingDown = nil // drag cancels pending click
		}
		return s.outBuf
	}

	if raw.Action == pub.MouseUp {
		// Mouse up.
		me := pub.NewMouseEvent(pub.EventMouseUp, pos, raw.Button, raw.Mod)
		me.Hit = pub.HitResult{Target: hitTarget}
		if ie, ok := any(me).(pub.InternalEvent); ok {
			ie.SetTarget(hitTarget)
		}
		s.outBuf = append(s.outBuf, me)

		// Synthesize click if we have a pending down on the same target and
		// within tolerance.
		if s.pendingDown != nil {
			if !s.beyondTolerance(s.pendingDownPos, pos) {
				click := pub.NewMouseEvent(pub.EventClick, pos, raw.Button, raw.Mod)
				click.Hit = pub.HitResult{Target: hitTarget}
				if ie, ok := any(click).(pub.InternalEvent); ok {
					ie.SetTarget(hitTarget)
				}
				s.outBuf = append(s.outBuf, click)
			}
			s.pendingDown = nil
		}
		return s.outBuf
	}

	return s.outBuf
}

func (s *Synthesizer) colorScheme(next pub.ColorScheme) {
	if next != s.scheme {
		s.scheme = next
		s.outBuf = append(s.outBuf, pub.NewColorSchemeEvent(next))
	}
}

func (s *Synthesizer) backdrop(next RawBackdrop) {
	if s.facts.Backdrop != next {
		s.facts.Backdrop = next
		s.outBuf = append(s.outBuf, theme.NewBackdropEvent(next.Active, next.Material))
	}
}

// processBracketedPaste converts a RawPaste into a PasteEvent and
// a ClipboardEvent.
func (s *Synthesizer) processBracketedPaste(raw *RawPaste) []pub.Event {
	pe := pub.NewPasteEvent(raw.Text)
	if s.focus != nil {
		if ie, ok := any(pe).(pub.InternalEvent); ok {
			ie.SetTarget(s.focus.FocusedTarget())
		}
	}
	ce := pub.NewClipboardEvent(pub.EventPaste, pub.ClipboardPaste)
	if s.focus != nil {
		if ie, ok := any(ce).(pub.InternalEvent); ok {
			ie.SetTarget(s.focus.FocusedTarget())
		}
	}
	ce.Items["text/plain"] = []byte(raw.Text)
	s.outBuf = append(s.outBuf, pe, ce)
	return s.outBuf
}

// processClipboard converts a RawClipboard into a ClipboardEvent.
//
// Hosts decode their clipboard protocols before calling the synthesizer.
func (s *Synthesizer) processClipboard(raw *RawClipboard) []pub.Event {
	ce := pub.NewClipboardEvent(pub.EventPaste, pub.ClipboardPaste)
	if s.focus != nil {
		if ie, ok := any(ce).(pub.InternalEvent); ok {
			ie.SetTarget(s.focus.FocusedTarget())
		}
	}
	// We use the raw content to preserve any newlines or other whitespace.
	ce.Items["text/plain"] = []byte(raw.Content)
	s.outBuf = append(s.outBuf, ce)
	return s.outBuf
}

// hitTest resolves the target at p, or nil if the hit tester is unset.
func (s *Synthesizer) hitTest(p geom.Point) pub.EventTarget {
	if s.hit == nil {
		return nil
	}
	return s.hit.HitTest(p.X, p.Y)
}

// beyondTolerance reports whether b is outside the click radius relative to a.
func (s *Synthesizer) beyondTolerance(a, b geom.Point) bool {
	dx := a.X - b.X
	if dx < 0 {
		dx = -dx
	}
	dy := a.Y - b.Y
	if dy < 0 {
		dy = -dy
	}
	return dx > s.clickRadius || dy > s.clickRadius
}

func (s *Synthesizer) appendHoverTransition(
	events []pub.Event,
	oldTarget, newTarget pub.EventTarget,
	pos geom.Point,
	mods pub.Modifiers,
	oldNode, newNode, commonAncestor dom.Node,
) []pub.Event {
	// 1. Dispatch mouseout on oldTarget (bubbles)
	if oldTarget != nil {
		mo := pub.NewMouseEvent(pub.EventMouseOut, pos, pub.ButtonNone, mods)
		mo.Hit = pub.HitResult{Target: oldTarget}
		if ie, ok := any(mo).(pub.InternalEvent); ok {
			ie.SetTarget(oldTarget)
		}
		events = append(events, mo)
	}

	// 2. Dispatch mouseleave on oldNode and its ancestors up to commonAncestor (does not bubble)
	for n := oldNode; n != nil && n != commonAncestor; n = n.Parent() {
		ml := pub.NewMouseEvent(pub.EventMouseLeave, pos, pub.ButtonNone, mods)
		ml.Hit = pub.HitResult{Target: n}
		if ie, ok := any(ml).(pub.InternalEvent); ok {
			ie.SetTarget(n)
		}
		events = append(events, ml)
	}

	// 3. Dispatch mouseover on newTarget (bubbles)
	if newTarget != nil {
		mo := pub.NewMouseEvent(pub.EventMouseOver, pos, pub.ButtonNone, mods)
		mo.Hit = pub.HitResult{Target: newTarget}
		if ie, ok := any(mo).(pub.InternalEvent); ok {
			ie.SetTarget(newTarget)
		}
		events = append(events, mo)
	}

	// 4. Dispatch mouseenter on newNode and its ancestors up to commonAncestor (does not bubble)
	var enterBuf [64]dom.Node
	enterNodes := enterBuf[:0]
	for n := newNode; n != nil && n != commonAncestor; n = n.Parent() {
		if len(enterNodes) < len(enterBuf) {
			enterNodes = append(enterNodes, n)
		} else {
			// Fallback to heap allocation for extremely deep trees (should almost never happen)
			if len(enterNodes) == len(enterBuf) {
				temp := make([]dom.Node, len(enterNodes), len(enterNodes)+8)
				copy(temp, enterNodes)
				enterNodes = temp
			}
			enterNodes = append(enterNodes, n)
		}
	}
	// Reverse so we dispatch from highest ancestor down to target
	for _, n := range slices.Backward(enterNodes) {

		me := pub.NewMouseEvent(pub.EventMouseEnter, pos, pub.ButtonNone, mods)
		me.Hit = pub.HitResult{Target: n}
		if ie, ok := any(me).(pub.InternalEvent); ok {
			ie.SetTarget(n)
		}
		events = append(events, me)
	}

	return events
}

func (s *Synthesizer) focusChange(next pub.EventType) {
	if s.windowFocus != next {
		s.windowFocus = next
		s.outBuf = append(s.outBuf, pub.NewWindowFocusEvent(next))
	}
}

type visibility bool

func (s *Synthesizer) visible() visibility {
	return visibility(s.facts.Shown && s.frame.State != DisplayMinimized && !s.occluded)
}

func (s *Synthesizer) visibilityChange(previous visibility) {
	if next := s.visible(); previous != next {
		s.outBuf = append(s.outBuf, pub.NewVisibilityEvent(bool(next)))
	}
}

// NewWindowStateChange creates the base event for a changed window snapshot.
func NewWindowStateChange() *pub.BaseEvent {
	return pub.NewBaseEvent(EventWindowStateChange, nil, false)
}

// HitTester resolves the event target at a screen-space point. This is
// typically implemented by the engine.
type HitTester interface {
	HitTest(x, y float32) pub.EventTarget
}
