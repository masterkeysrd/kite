package event

import (
	"slices"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/theme"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// FocusReader returns the currently focused render object. The Synthesizer
// uses it to route key events and paste events.
type FocusReader interface {
	// FocusedObject returns the currently focused render object, or nil.
	FocusedTarget() event.EventTarget
}

const (
	// mousePointerID identifies the mouse, the primary pointer of its type.
	mousePointerID int32 = 1
	// mousePressure is the pressure Pointer Events assigns to a pressed mouse.
	mousePressure float32 = 0.5
)

// HitTolerance measures pointer travel in the port's logical units.
type HitTolerance float32

const (
	// CellTolerance allows one terminal cell of travel.
	CellTolerance HitTolerance = 1
	// PixelTolerance allows three logical pixels of travel.
	PixelTolerance HitTolerance = 3
)

// DocumentFacts initializes the document without firing events.
type DocumentFacts struct {
	Shown    bool
	Viewport RawResize
	Theme    theme.Theme
	Backdrop RawBackdrop
}

// ClickInterval resolves a host preference to a positive press interval.
func ClickInterval(interval time.Duration) time.Duration {
	if interval <= 0 {
		return 500 * time.Millisecond
	}

	return interval
}

// Clock supplies input timestamps on the document loop.
type Clock interface {
	// Now returns the current host time when called on the document loop.
	Now() time.Time
}

// SynthesizerOptions configures a Synthesizer.
type SynthesizerOptions struct {
	// Clock timestamps presses. Nil disables multi-click recognition.
	Clock Clock
	// DoubleClickInterval overrides the default interval between presses.
	DoubleClickInterval time.Duration
	// ContextMenuAction selects mouse.ActionDown (default) or mouse.ActionUp.
	ContextMenuAction mouse.Action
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
	lastHovered event.EventTarget
	composing   event.EventTarget
	canceled    bool

	// suppressCompat holds back compatibility mouse events after a
	// pointerdown listener prevented its default action.
	suppressCompat bool
	lastPos        geom.Point

	// capture routes the mouse pointer to one element while it is held.
	capture pointerCapture

	clock          Clock
	interval       time.Duration
	menuAction     mouse.Action
	pressTime      time.Time
	buttons        uint16
	pressButton    mouse.Button
	pressCount     int
	pending        bool
	pendingDown    event.EventTarget
	pendingDownPos geom.Point

	// outBuf is a reused buffer for returned events.
	outBuf      []Result
	facts       DocumentFacts
	frame       RawWindowState
	occluded    bool
	windowFocus event.EventType
	scheme      theme.Scheme
}

// NewSynthesizer creates a Synthesizer with the given HitTester, FocusReader,
// and options.
func NewSynthesizer(hit HitTester, focus FocusReader, opts SynthesizerOptions) *Synthesizer {
	radius := opts.ClickRadius
	if radius <= 0 {
		radius = PixelTolerance
	}
	return &Synthesizer{
		clock:       opts.Clock,
		interval:    ClickInterval(opts.DoubleClickInterval),
		menuAction:  opts.ContextMenuAction,
		facts:       opts.Initial,
		scheme:      opts.Initial.Theme.Scheme,
		hit:         hit,
		focus:       focus,
		clickRadius: float32(radius),
	}
}

// Result pairs an event with its dispatch target. A nil destination uses
// the host's fallback for that input type.
type Result struct {
	event.Event
	Destination event.EventTarget
}

func (s *Synthesizer) emit(ev event.Event, target event.EventTarget) {
	s.outBuf = append(s.outBuf, Result{Event: ev, Destination: target})
}

// Process returns events and targets until the next call on this loop.
func (s *Synthesizer) Process(raw RawInput) []Result {
	s.outBuf = s.outBuf[:0]
	switch e := raw.(type) {
	case *RawMouse:
		return s.processMouse(e)
	case *RawPointerCancel:
		s.cancelPointer()
	case *RawComposition:
		s.processComposition(e)
	case *RawKey:
		return s.processKey(e)
	case *RawColorScheme:
		s.colorScheme(e.Scheme)
	case *RawTheme:
		s.colorScheme(e.Theme.Scheme)
		if !s.facts.Theme.Equal(e.Theme) {
			s.facts.Theme = e.Theme
			s.emit(event.NewThemeEvent(e.Theme), nil)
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
			s.emit(NewWindowStateChange(), nil)
		}
	case *RawResize:
		if s.facts.Viewport != *e {
			s.facts.Viewport = *e
			s.emit(event.NewResizeEvent(e.Width, e.Height), nil)
		}
	case *RawFocus:
		if e.Focused {
			s.focusChange(event.EventActivate)
		} else {
			s.buttons, s.pressCount = 0, 0
			s.pending, s.pendingDown = false, nil
			s.suppressCompat = false
			s.releaseCapture(s.lastPos, 0)
			s.focusChange(event.EventDeactivate)
			if s.composing != nil {
				end := newCompositionEvent(event.EventCompositionEnd, "")
				s.emit(end, s.composing)
				s.composing = nil
			}
		}
	}
	return s.outBuf
}

func (s *Synthesizer) focused() event.EventTarget {
	if s.focus == nil {
		return nil
	}

	return s.focus.FocusedTarget()
}

// processComposition emits the events of one input method transition. Every
// compositionend pairs with a compositionstart: a session that begins without
// one gets it synthesized, and an end with nothing to finish is dropped.
func (s *Synthesizer) processComposition(raw *RawComposition) {
	target := s.focused()
	if target == nil {
		s.composing, s.canceled = nil, false

		return
	}
	if s.composing != target {
		s.composing = nil
	}

	switch raw.Type {
	case event.EventCompositionStart:
		s.canceled = false
		s.startComposition(target)
	case event.EventCompositionUpdate:
		if !s.canceled {
			s.startComposition(target)
			s.emit(compositionEvent(raw), target)
		}
	case event.EventCompositionEnd:
		s.endComposition(raw, target)
	}
}

// startComposition opens a session on target unless one is already open. The
// start event carries the text the session will replace.
func (s *Synthesizer) startComposition(target event.EventTarget) {
	if s.composing != nil {
		return
	}
	s.composing = target

	var selected string
	if sp, ok := target.(event.SelectionProvider); ok {
		selected = sp.SelectedText()
	}
	s.emit(newCompositionEvent(event.EventCompositionStart, selected), target)
}

func (s *Synthesizer) endComposition(raw *RawComposition, target event.EventTarget) {
	if s.canceled {
		s.canceled = false

		return
	}
	if raw.Data != "" {
		s.startComposition(target)
	}
	if s.composing == nil {
		return
	}

	s.composing = nil
	s.emit(compositionEvent(raw), target)
}

// newCompositionEvent builds the trusted event an input method transition
// produces, with the flags of the UI Events summary table: all three types
// bubble and are composed, and only compositionstart is cancelable.
func newCompositionEvent(typ event.EventType, data string) *event.CompositionEvent {
	return event.NewCompositionEvent(typ, event.CompositionEventInit{
		Bubbles:    true,
		Cancelable: typ == event.EventCompositionStart,
		Composed:   true,
		Data:       data,
	})
}

func compositionEvent(raw *RawComposition) *event.CompositionEvent {
	ce := newCompositionEvent(raw.Type, raw.Data)
	ce.Cursor, ce.Clauses = raw.Cursor, raw.Clauses
	ce.CursorHidden = raw.CursorHidden

	return ce
}

// CancelComposition abandons the open session after a listener prevented its
// compositionstart. Keys stop reporting IsComposing, and the rest of the
// session is ignored until the next compositionstart.
func (s *Synthesizer) CancelComposition() {
	s.composing = nil
	s.canceled = true
}

// ComposingEnded forgets the session on target when something other than the
// synthesizer ended it, such as the control losing focus.
func (s *Synthesizer) ComposingEnded(target event.EventTarget) {
	if s.composing == target {
		s.composing = nil
	}
}

// SuppressedComposition reports whether r belongs to a session the author
// canceled, so the host skips it. The end of that session resets the state.
func (s *Synthesizer) SuppressedComposition(r Result) bool {
	ce, ok := r.Event.(*event.CompositionEvent)
	if !ok || !s.canceled || ce.Type() == event.EventCompositionStart {
		return false
	}
	if ce.Type() == event.EventCompositionEnd {
		s.canceled = false
	}

	return true
}

// FinishComposition lets the destination of a compositionend commit or
// restore its text. Hosts call it before they dispatch the event, so
// listeners observe the final value.
func FinishComposition(r Result) {
	ce, ok := r.Event.(*event.CompositionEvent)
	if !ok || ce.Type() != event.EventCompositionEnd {
		return
	}
	internaldom.FinishComposition(r.Destination, ce.Data)
}

func (s *Synthesizer) processKey(raw *RawKey) []Result {
	typ := event.EventKeyDown
	if raw.Up {
		typ = event.EventKeyUp
	}
	ke := event.NewKeyEvent(typ, raw.Key)
	target := s.focused()
	if target != s.composing {
		s.composing = nil
	}
	ke.IsComposing = raw.IsComposing || s.composing != nil
	s.emit(ke, target)
	if raw.Up || ke.IsComposing {
		return s.outBuf
	}

	switch {
	case raw.Code == key.KeyMenu || raw.MatchString("shift+f10"):
		if target != nil {
			s.emitMenu(target, raw.Mod)
		}
	}

	return s.outBuf
}

func (s *Synthesizer) emitMenu(target event.EventTarget, mods key.Mod) {
	var pos geom.Point
	if el, ok := target.(dom.Element); ok {
		if rect, found := el.GetBoundingClientRect(); found {
			pos = rect.Origin
			pos.Y += rect.Size.Height
		}
	}
	menu := event.NewMouseEvent(event.EventContextMenu, pos, mouse.ButtonNone, mods)
	menu.Buttons = s.buttons
	menu.Hit.Target = target
	s.emit(menu, target)
}

func (s *Synthesizer) recordPress(button mouse.Button, pos geom.Point) {
	count := 1
	if s.clock != nil {
		now := s.clock.Now()
		gap := now.Sub(s.pressTime)
		if button == s.pressButton && gap >= 0 && gap < s.interval &&
			!s.beyondTolerance(s.pendingDownPos, pos) {
			count += s.pressCount
		}
		s.pressTime = now
	}
	s.pressButton, s.pressCount, s.pendingDownPos = button, count, pos
}

// processMouse converts a RawMouse into mouse events, synthesizing click
// and drag as appropriate.
func (s *Synthesizer) processMouse(raw *RawMouse) []Result {
	pos := geom.Point{X: raw.X, Y: raw.Y}
	hitTarget := s.hitTest(pos)
	s.lastPos = pos

	switch raw.Action {
	case mouse.ActionDown:
		if s.buttons&buttonMask(raw.Button) != 0 {
			s.releaseCapture(pos, raw.Mod)
		}
		s.suppressCompat = false
		s.buttons |= buttonMask(raw.Button)
	case mouse.ActionUp:
		s.buttons &^= buttonMask(raw.Button)
	}

	if raw.Action != mouse.ActionWheel {
		s.processPendingCapture(pos, raw.Mod)
		if captured := s.capture.active; captured != nil {
			hitTarget = captured
		}
	}

	s.prepareHover(hitTarget, pos, raw.Mod)

	return s.mouseActions(raw, pos, hitTarget)
}

func buttonMask(button mouse.Button) uint16 {
	switch button {
	case mouse.ButtonLeft:
		return 1
	case mouse.ButtonRight:
		return 2
	case mouse.ButtonMiddle:
		return 4
	}

	return 0
}

func (s *Synthesizer) prepareHover(hitTarget event.EventTarget, pos geom.Point, mod key.Mod) {
	hoverCount := 0
	var oldNode, newNode dom.Node
	var commonAncestor dom.Node
	if hitTarget != s.lastHovered {
		oldNode, _ = s.lastHovered.(dom.Node)
		newNode, _ = hitTarget.(dom.Node)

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

	// Ensure capacity in s.outBuf, keeping the capture events already queued.
	s.outBuf = slices.Grow(s.outBuf, hoverCount*2+6)

	if hitTarget != s.lastHovered {
		s.outBuf = s.appendHoverTransition(
			s.outBuf,
			s.lastHovered,
			hitTarget,
			pos,
			mod,
			oldNode,
			newNode,
			commonAncestor,
		)
		s.lastHovered = hitTarget
	}
}

func (s *Synthesizer) mouseActions(
	raw *RawMouse,
	pos geom.Point,
	hitTarget event.EventTarget,
) []Result {
	if raw.Action == mouse.ActionWheel {
		// Wheel event.
		we := event.NewWheelEvent(pos, raw.DeltaX, raw.DeltaY, raw.Mod)
		we.Buttons = s.buttons
		we.Hit.Target = hitTarget
		s.emit(we, hitTarget)

		return s.outBuf
	}

	emit := func(kind event.EventType, count int) {
		me := event.NewMouseEvent(kind, pos, raw.Button, raw.Mod)
		me.Buttons = s.buttons
		me.Hit.Target = hitTarget
		me.ClickCount = count
		s.emit(me, hitTarget)
	}
	emitPointer := func(kind event.EventType) {
		pe := s.newPointerEvent(kind, pos, raw.Button, raw.Mod)
		pe.Hit.Target = hitTarget
		s.emit(pe, hitTarget)
	}
	switch raw.Action {
	case mouse.ActionMove:
		emitPointer(event.EventPointerMove)
		emit(event.EventMouseMove, 0)
		if s.pending && s.beyondTolerance(s.pendingDownPos, pos) {
			emit(event.EventDrag, 0)
			s.pending, s.pendingDown = false, nil
		}
	case mouse.ActionDown:
		s.recordPress(raw.Button, pos)
		s.pending, s.pendingDown = true, hitTarget
		emitPointer(event.EventPointerDown)
		emit(event.EventMouseDown, s.pressCount)
		if raw.Button == mouse.ButtonRight && s.menuAction == mouse.ActionDown {
			emit(event.EventContextMenu, 0)
		}
	case mouse.ActionUp:
		count := 0
		if raw.Button == s.pressButton {
			count = s.pressCount
		}
		emitPointer(event.EventPointerUp)
		emit(event.EventMouseUp, count)
		if raw.Button == mouse.ButtonRight && s.menuAction == mouse.ActionUp {
			emit(event.EventContextMenu, 0)
		}
		if s.buttons == 0 {
			s.releaseCapture(pos, raw.Mod)
		}
		click := s.pending && count > 0 && s.pendingDown == hitTarget &&
			!s.beyondTolerance(s.pendingDownPos, pos)
		s.pending, s.pendingDown = false, nil
		if click && raw.Button == mouse.ButtonLeft {
			emit(event.EventClick, count)
			if count == 2 {
				emit(event.EventDblClick, count)
			}
		} else if click && raw.Button != mouse.ButtonNone {
			emit(event.EventAuxClick, count)
		}
	}

	return s.outBuf
}

func (s *Synthesizer) colorScheme(next theme.Scheme) {
	if next != s.scheme {
		s.scheme = next
		s.emit(event.NewColorSchemeEvent(next), nil)
	}
}

func (s *Synthesizer) backdrop(next RawBackdrop) {
	if s.facts.Backdrop != next {
		s.facts.Backdrop = next
		s.emit(event.NewBackdropEvent(next.Active, next.Material), nil)
	}
}

// hitTest resolves the target at p, or nil if the hit tester is unset.
func (s *Synthesizer) hitTest(p geom.Point) event.EventTarget {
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

// boundaryKinds names the four events of a hover transition and says which
// family builds them.
type boundaryKinds struct {
	out, leave, over, enter event.EventType
	pointer                 bool
}

var (
	pointerBoundary = boundaryKinds{
		out:     event.EventPointerOut,
		leave:   event.EventPointerLeave,
		over:    event.EventPointerOver,
		enter:   event.EventPointerEnter,
		pointer: true,
	}
	mouseBoundary = boundaryKinds{
		out:   event.EventMouseOut,
		leave: event.EventMouseLeave,
		over:  event.EventMouseOver,
		enter: event.EventMouseEnter,
	}
)

// appendHoverTransition appends the pointer boundary events of a hover change
// followed by their compatibility mouse events.
func (s *Synthesizer) appendHoverTransition(
	events []Result,
	oldTarget, newTarget event.EventTarget,
	pos geom.Point,
	mods key.Mod,
	oldNode, newNode, commonAncestor dom.Node,
) []Result {
	for _, kinds := range [...]boundaryKinds{pointerBoundary, mouseBoundary} {
		appendHover := func(kind event.EventType, target, related event.EventTarget) {
			related = internaldom.VisibleTarget(related)
			if kinds.pointer {
				pe := s.newPointerEvent(kind, pos, mouse.ButtonNone, mods)
				pe.Hit.Target = target
				pe.RelatedTarget = related
				events = append(events, Result{Event: pe, Destination: target})

				return
			}
			me := event.NewMouseEvent(kind, pos, mouse.ButtonNone, mods)
			me.Buttons = s.buttons
			me.Hit.Target = target
			me.RelatedTarget = related
			events = append(events, Result{Event: me, Destination: target})
		}
		if oldTarget != nil {
			appendHover(kinds.out, oldTarget, newTarget)
		}
		for n := oldNode; n != nil && n != commonAncestor; n = n.Parent() {
			appendHover(kinds.leave, n, newTarget)
		}
		if newTarget != nil {
			appendHover(kinds.over, newTarget, oldTarget)
		}

		// Enter fires on newNode and its ancestors up to commonAncestor without
		// bubbling, from the highest ancestor down to the target.
		var enterBuf [64]dom.Node
		enterNodes := enterBuf[:0]
		for n := newNode; n != nil && n != commonAncestor; n = n.Parent() {
			enterNodes = append(enterNodes, n)
		}
		for _, n := range slices.Backward(enterNodes) {
			appendHover(kinds.enter, n, oldTarget)
		}
	}

	return events
}

// newPointerEvent builds the trusted event of the mouse pointer: the primary
// pointer, identified by one, pressed with half pressure while a button is
// down. Boundary events bubble and cancel except enter and leave, and
// pointercancel cannot be canceled.
func (s *Synthesizer) newPointerEvent(
	kind event.EventType,
	pos geom.Point,
	button mouse.Button,
	mods key.Mod,
) *event.PointerEvent {
	var pressure float32
	if s.buttons != 0 {
		pressure = mousePressure
	}

	bubbles := kind != event.EventPointerEnter && kind != event.EventPointerLeave
	cancelable := bubbles &&
		kind != event.EventPointerCancel &&
		kind != event.EventGotPointerCapture &&
		kind != event.EventLostPointerCapture

	return event.NewPointerEvent(kind, event.PointerEventInit{
		Bubbles:     bubbles,
		Cancelable:  cancelable,
		Composed:    bubbles,
		Screen:      pos,
		Client:      pos,
		Button:      button,
		Buttons:     s.buttons,
		Mod:         mods,
		PointerID:   mousePointerID,
		Pressure:    pressure,
		PointerType: event.PointerMouse,
		IsPrimary:   true,
	})
}

// cancelPointer ends the active press and reports pointercancel on the last
// hovered target. The compatibility mouse stream carries no cancel event.
func (s *Synthesizer) cancelPointer() {
	s.processPendingCapture(s.lastPos, 0)

	target := s.lastHovered
	if captured := s.capture.active; captured != nil {
		target = captured
	}

	s.suppressCompat = false
	s.buttons, s.pressCount = 0, 0
	s.pending, s.pendingDown = false, nil
	if target != nil {
		pe := s.newPointerEvent(event.EventPointerCancel, s.lastPos, mouse.ButtonNone, 0)
		pe.Hit.Target = target
		s.emit(pe, target)
	}

	s.releaseCapture(s.lastPos, 0)
}

// SuppressCompatMouse holds back the compatibility mouse events of the press
// in progress. Hosts call it right after dispatching a pointerdown whose
// default action a listener prevented.
func (s *Synthesizer) SuppressCompatMouse() {
	s.suppressCompat = true
}

// SuppressedMouse reports whether r is a compatibility mouse event the host
// skips because pointerdown was prevented. The mouseup of that press ends the
// suppression. Pointer events, click, auxclick, dblclick and contextmenu are
// never suppressed.
func (s *Synthesizer) SuppressedMouse(r Result) bool {
	me, ok := r.Event.(*event.MouseEvent)
	if !ok || !s.suppressCompat {
		return false
	}

	switch me.Type() {
	case event.EventMouseUp:
		s.suppressCompat = false

		return true
	case event.EventMouseDown,
		event.EventMouseMove,
		event.EventMouseOver,
		event.EventMouseOut,
		event.EventMouseEnter,
		event.EventMouseLeave:
		return true
	}

	return false
}

func (s *Synthesizer) focusChange(next event.EventType) {
	if s.windowFocus != next {
		s.windowFocus = next
		s.emit(event.NewWindowFocusEvent(next), nil)
	}
}

type visibility bool

func (s *Synthesizer) visible() visibility {
	return visibility(s.facts.Shown && s.frame.State != DisplayMinimized && !s.occluded)
}

func (s *Synthesizer) visibilityChange(previous visibility) {
	if next := s.visible(); previous != next {
		s.emit(event.NewVisibilityEvent(bool(next)), nil)
	}
}

// NewWindowStateChange creates the base event for a changed window snapshot.
func NewWindowStateChange() *event.BaseEvent {
	return event.New(event.EventStateChange, event.Init{})
}

// HitTester resolves the event target at a screen-space point. This is
// typically implemented by the engine.
type HitTester interface {
	HitTest(x, y float32) event.EventTarget
}
