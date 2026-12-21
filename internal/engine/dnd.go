package engine

import (
	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// dragPhase is the stage of a DragSession.
type dragPhase uint8

const (
	// dragIdle is the zero value: no drag is armed or running.
	dragIdle dragPhase = iota
	// dragPending means a draggable element was pressed and the pointer has
	// not yet traveled the threshold.
	dragPending
	// dragActive means an in-app drag is running.
	dragActive
	// dragReleasing means an in-app drag ended early and the host still
	// swallows the pointer until the button is released.
	dragReleasing
	// dragExternal means a drag from outside the app is over the document.
	dragExternal
	// dragOutbound means an in-app drag left the viewport and the OS runs it
	// over other applications until it reports the outcome.
	dragOutbound
)

// primaryButtons is the pressed-button mask of the primary button.
const primaryButtons uint16 = 1

// ghostOpacity is the opacity of the floating drag preview.
const ghostOpacity float32 = 0.65

// DragGhost describes the translucent floating preview painted during an
// active in-app drag.
type DragGhost struct {
	// Element is the SetDragImage element or, by default, the drag source.
	Element dom.Element
	// Origin is the top-left viewport position of the preview, in logical
	// units: the pointer minus the hotspot.
	Origin geom.Point
	// Opacity is the preview opacity, 0.65 for a running drag.
	Opacity float32
}

// OutboundDragRequest is an in-app drag handed to the OS so other
// applications can receive it.
type OutboundDragRequest struct {
	// Source is the element the drag started on.
	Source dom.Element
	// Element is the SetDragImage element or, by default, the drag source:
	// the element a host rasterizes into the OS drag preview.
	Element dom.Element
	// Opacity is the opacity of the drag preview.
	Opacity float32
	// Position is the pointer where the drag left the viewport, in logical
	// units.
	Position geom.Point
	// Hotspot is the pointer's offset inside the drag preview.
	Hotspot geom.Point
	// Allowed is the effectAllowed the source set, or its default.
	Allowed datatransfer.EffectAllowed
	// Entries is the final drag data, copied from the store.
	Entries []datatransfer.Entry
}

// DragSession runs the WHATWG drag-and-drop processing model for one host.
// It starts a drag when the pointer travels Threshold from a press on a
// draggable element, fires dragstart, drag, dragenter, dragover, dragleave,
// drop and dragend with a protected data store, and swallows the mouse
// events of the gesture. The zero value is idle and ready once Document is
// set. All methods run on the host loop.
type DragSession struct {
	// Document is the host document. Events are dispatched inside it.
	Document dom.Document
	// Hit resolves a viewport point to the node under it. Only the external
	// entry points use it; nil resolves to the body.
	Hit func(geom.Point) dom.Node
	// Threshold is the pointer travel that starts a drag, in the port's
	// logical units. Zero starts the drag on the first movement.
	Threshold float32
	// Bounds resolves an element to its viewport border box, in logical
	// units. The default drag preview uses it to keep the pointer on the
	// spot of the source that was pressed. Nil places the hotspot at the
	// top-left corner.
	Bounds func(dom.Element) (geom.Rect, bool)
	// Viewport returns the host's logical size. A running drag whose pointer
	// leaves it is handed to Outbound. Nil keeps every drag inside the app.
	Viewport func() geom.Size
	// Outbound hands a drag that left the viewport to the OS and reports
	// whether the OS took it. It must not call finish before it returns; it
	// later calls finish once, on the host loop, with the effect a receiver
	// performed. Nil keeps every drag inside the app.
	Outbound func(req OutboundDragRequest, finish func(datatransfer.DropEffect)) bool

	phase            dragPhase
	outboundSeq      uint64
	source           dom.Element
	current          dom.Element
	pressAt          geom.Point
	pressClient      geom.Point
	ghostElement     dom.Element
	ghostHotspot     geom.Point
	screen           geom.Point
	client           geom.Point
	mods             key.Mod
	buttons          uint16
	dropAllowed      bool
	hasFiles         bool
	placeholderFiles bool
	swallowClick     bool
	data             *datatransfer.DataTransfer
	store            *datatransfer.Store
}

// Active reports whether a drag is running: internal, external or handed to
// the OS.
func (s *DragSession) Active() bool {
	return s.phase == dragActive || s.phase == dragExternal || s.phase == dragOutbound
}

// AwaitsRelease reports whether the session ended a drag and still swallows
// the pointer until the primary button is released. A host whose OS took the
// release away, as when an outbound drag finishes, replays it.
func (s *DragSession) AwaitsRelease() bool {
	return s.phase == dragReleasing
}

// Ghost returns the floating drag preview while an in-app drag runs. It is
// false when idle, pending, ending, handed to the OS or during an external
// drag.
func (s *DragSession) Ghost() (DragGhost, bool) {
	if s.phase != dragActive || s.ghostElement == nil {
		return DragGhost{}, false
	}

	return DragGhost{
		Element: s.ghostElement,
		Origin: geom.Point{
			X: s.client.X - s.ghostHotspot.X,
			Y: s.client.Y - s.ghostHotspot.Y,
		},
		Opacity: ghostOpacity,
	}, true
}

// Press arms a drag when ev is an unprevented primary mousedown on or inside
// a draggable element that is not inside an editable control. It also ends
// any gesture left over from an earlier press.
func (s *DragSession) Press(hit dom.Node, ev *event.MouseEvent) {
	if ev.Type() != event.EventMouseDown || ev.Button != mouse.ButtonLeft {
		return
	}

	s.Cancel()
	s.phase = dragIdle
	s.swallowClick = false

	if ev.DefaultPrevented() {
		return
	}

	source := draggableSource(hit)
	if source == nil {
		return
	}

	s.phase = dragPending
	s.source = source
	s.pressAt = ev.Screen
	s.pressClient = ev.Client
}

// Handle reports whether the session consumed ev. A consumed event must not
// reach listeners or default actions. It starts the drag, advances it and
// drops it from mouse events, and cancels it on Escape.
func (s *DragSession) Handle(ev event.Event) bool {
	switch typed := ev.(type) {
	case *event.KeyEvent:
		return s.handleKey(typed)
	case *event.PointerEvent:
		return s.phase == dragActive || s.phase == dragReleasing || s.phase == dragOutbound
	case *event.MouseEvent:
		return s.handleMouse(typed)
	default:
		return false
	}
}

// Cancel abandons an internal drag the way Escape does: dragleave on the
// current target, dragend with a drop effect of none. It is a no-op for an
// external drag.
func (s *DragSession) Cancel() {
	switch s.phase {
	case dragPending:
		s.clear()
	case dragActive:
		s.abort()
	}
}

// ExternalEnter starts a drag that came from outside the app at pos, such as
// files dragged from the desktop. The files are visible by name and type but
// their payload stays hidden until the drop. Without files, the drag still
// advertises the Files type, like a browser does before the drop. It does
// nothing while another drag is running.
func (s *DragSession) ExternalEnter(pos geom.Point, files []*blob.File) {
	if s.phase != dragIdle {
		return
	}

	s.data, s.store = datatransfer.NewStore(datatransfer.ModeProtected)
	s.phase = dragExternal

	if len(files) > 0 {
		s.populate(files)
	} else {
		s.populatePlaceholder()
	}

	s.moveExternal(pos)
}

// ExternalOver moves an external drag to pos.
func (s *DragSession) ExternalOver(pos geom.Point) {
	if s.phase != dragExternal {
		return
	}

	s.moveExternal(pos)
}

// ExternalLeave ends an external drag that left the document without a drop.
func (s *DragSession) ExternalLeave() {
	if s.phase != dragExternal {
		return
	}

	s.store.SetMode(datatransfer.ModeProtected)
	s.leaveCurrent()
	s.data.SetDropEffect(datatransfer.DropEffectNone)
	s.clear()
}

// ExternalDrop drops an external drag at pos. Files supplies the payload
// when ExternalEnter received none. A drop that no listener accepted fires
// dragleave instead.
func (s *DragSession) ExternalDrop(pos geom.Point, files []*blob.File) {
	if s.phase == dragIdle {
		s.ExternalEnter(pos, files)
	}
	if s.phase != dragExternal {
		return
	}

	if s.placeholderFiles {
		s.data, s.store = datatransfer.NewStore(datatransfer.ModeProtected)
		s.placeholderFiles = false
		s.hasFiles = false
	}

	s.populate(files)
	s.moveExternal(pos)
	s.buttons = 0

	s.resolveDrop()
	s.clear()
}

// handleKey cancels a running drag on Escape and consumes the key.
func (s *DragSession) handleKey(ev *event.KeyEvent) bool {
	if s.phase != dragActive {
		return false
	}
	if ev.Type() != event.EventKeyDown || !ev.MatchString("escape") {
		return false
	}

	s.abort()

	return true
}

// handleMouse routes a mouse event by the session phase.
func (s *DragSession) handleMouse(ev *event.MouseEvent) bool {
	if s.swallowClick {
		if isClickFamily(ev.Type()) {
			return true
		}

		s.swallowClick = false
	}

	switch s.phase {
	case dragPending:
		return s.handlePending(ev)
	case dragActive:
		return s.handleActive(ev)
	case dragReleasing:
		return s.handleReleasing(ev)
	case dragOutbound:
		return s.handleOutbound(ev)
	default:
		return false
	}
}

// handlePending starts the drag once the pointer travels the threshold.
func (s *DragSession) handlePending(ev *event.MouseEvent) bool {
	switch ev.Type() {
	case event.EventMouseUp:
		s.clear()
	case event.EventMouseMove:
		if ev.Buttons&primaryButtons == 0 {
			s.clear()

			return false
		}
		if !s.pastThreshold(ev.Screen) {
			return false
		}

		return s.start(ev)
	}

	return false
}

// handleActive advances or finishes a running drag.
func (s *DragSession) handleActive(ev *event.MouseEvent) bool {
	if isHoverBoundary(ev.Type()) {
		return false
	}

	s.track(ev)

	switch ev.Type() {
	case event.EventMouseMove:
		if s.leftViewport(ev.Client) && s.handOff() {
			return true
		}

		s.advance(hitNode(ev))
	case event.EventMouseUp:
		if ev.Button == mouse.ButtonLeft {
			s.release()
		}
	}

	return true
}

// handleReleasing swallows the pointer until the button that ended the drag
// is released.
func (s *DragSession) handleReleasing(ev *event.MouseEvent) bool {
	if isHoverBoundary(ev.Type()) {
		return false
	}
	if ev.Type() == event.EventMouseUp && ev.Button == mouse.ButtonLeft {
		s.phase = dragIdle
		s.swallowClick = true
	}

	return true
}

// handleOutbound swallows the pointer while the OS runs the drag. The OS owns
// the button, so the host sees no release until the drag finishes.
func (s *DragSession) handleOutbound(ev *event.MouseEvent) bool {
	return !isHoverBoundary(ev.Type())
}

// start fires dragstart on the pressed source. It reports whether the drag
// began and consumed ev.
func (s *DragSession) start(ev *event.MouseEvent) bool {
	s.track(ev)

	s.data, s.store = datatransfer.NewStore(datatransfer.ModeReadWrite)
	start := s.fire(event.EventDragStart, s.source, true, nil)

	if start.DefaultPrevented() {
		s.store.SetMode(datatransfer.ModeDisabled)
		s.clear()

		return false
	}

	s.store.SetMode(datatransfer.ModeProtected)
	s.chooseGhost()
	s.phase = dragActive

	if s.leftViewport(ev.Client) && s.handOff() {
		return true
	}

	s.advance(hitNode(ev))

	return true
}

// chooseGhost picks the preview element and hotspot: the listener's
// SetDragImage choice, else the source with the pointer held where the user
// pressed it.
func (s *DragSession) chooseGhost() {
	custom, hotspot, ok := s.store.DragImage()
	if ok {
		s.ghostElement, s.ghostHotspot = custom, hotspot

		return
	}

	s.ghostElement = s.source
	s.ghostHotspot = s.pressedHotspot()
}

// pressedHotspot returns where inside the source's border box the press
// landed, clamped to the box.
func (s *DragSession) pressedHotspot() geom.Point {
	if s.Bounds == nil {
		return geom.Point{}
	}

	bounds, ok := s.Bounds(s.source)
	if !ok {
		return geom.Point{}
	}

	return geom.Point{
		X: min(max(s.pressClient.X-bounds.Origin.X, 0), bounds.Size.Width),
		Y: min(max(s.pressClient.Y-bounds.Origin.Y, 0), bounds.Size.Height),
	}
}

// advance fires drag, the boundary events and dragover for a pointer move.
func (s *DragSession) advance(hit dom.Node) {
	if !s.source.IsConnected() {
		s.abort()

		return
	}

	step := s.fire(event.EventDrag, s.source, true, nil)
	if step.DefaultPrevented() {
		s.abort()

		return
	}

	s.retarget(s.dropTarget(hit))
	s.over()
}

// retarget moves the drag onto next, firing dragenter before dragleave.
func (s *DragSession) retarget(next dom.Element) {
	prev := s.current
	if next == nil || next == prev {
		return
	}

	s.fire(event.EventDragEnter, next, true, prev)

	if prev != nil {
		s.fire(event.EventDragLeave, prev, false, next)
	}

	s.current = next
}

// over fires dragover on the current target. The target accepts the drop
// when a listener prevented the event.
func (s *DragSession) over() {
	s.dropAllowed = false
	if s.current == nil {
		return
	}

	over := s.fire(event.EventDragOver, s.current, true, nil)
	s.dropAllowed = over.DefaultPrevented()
}

// release finishes a running drag at mouse up.
func (s *DragSession) release() {
	s.buttons = 0
	s.resolveDrop()
	s.end()

	s.phase = dragIdle
	s.swallowClick = true
}

// resolveDrop fires drop on an accepting target, or dragleave on a target
// that did not accept, and settles the drop effect.
func (s *DragSession) resolveDrop() {
	accepted := s.dropAllowed && s.current != nil && s.current.IsConnected()
	if !accepted {
		s.store.SetMode(datatransfer.ModeProtected)
		s.leaveCurrent()
		s.data.SetDropEffect(datatransfer.DropEffectNone)

		return
	}

	s.store.SetMode(datatransfer.ModeReadOnly)
	drop := s.fire(event.EventDrop, s.current, true, nil)
	s.store.SetMode(datatransfer.ModeDisabled)

	if !drop.DefaultPrevented() {
		s.data.SetDropEffect(datatransfer.DropEffectNone)

		return
	}
	if s.data.DropEffect() == datatransfer.DropEffectNone {
		s.data.SetDropEffect(effectFor(s.data.EffectAllowed()))
	}
}

// abort ends a running drag without a drop and waits for the button release.
func (s *DragSession) abort() {
	s.buttons = 0
	s.store.SetMode(datatransfer.ModeProtected)
	s.leaveCurrent()
	s.data.SetDropEffect(datatransfer.DropEffectNone)
	s.end()

	s.phase = dragReleasing
}

// end fires dragend on the source, locks the store and forgets the drag.
func (s *DragSession) end() {
	s.store.SetMode(datatransfer.ModeProtected)
	s.fire(event.EventDragEnd, s.source, false, nil)
	s.store.SetMode(datatransfer.ModeDisabled)

	s.clear()
}

// leftViewport reports whether at lies outside the host viewport. It is false
// when the host did not publish its size.
func (s *DragSession) leftViewport(at geom.Point) bool {
	if s.Viewport == nil || s.Outbound == nil {
		return false
	}

	size := s.Viewport()
	if size.Width <= 0 || size.Height <= 0 {
		return false
	}

	return at.X < 0 || at.Y < 0 || at.X >= size.Width || at.Y >= size.Height
}

// handOff passes the running drag to the OS. It reports whether the OS took
// it; on false the drag stays in the app.
func (s *DragSession) handOff() bool {
	entries := s.store.Snapshot()
	if len(entries) == 0 {
		return false
	}

	s.leaveCurrent()

	s.outboundSeq++
	seq := s.outboundSeq
	s.phase = dragOutbound

	req := OutboundDragRequest{
		Source:   s.source,
		Element:  s.ghostElement,
		Opacity:  ghostOpacity,
		Position: s.client,
		Hotspot:  s.ghostHotspot,
		Allowed:  s.data.EffectAllowed(),
		Entries:  entries,
	}
	finish := func(effect datatransfer.DropEffect) {
		if s.phase == dragOutbound && s.outboundSeq == seq {
			s.FinishOutbound(effect)
		}
	}

	if s.Outbound(req, finish) {
		return true
	}

	s.phase = dragActive

	return false
}

// FinishOutbound ends a drag the OS ran with the effect a receiver performed,
// dropEffect none meaning canceled or rejected. It fires dragend on the source
// and forgets the drag. The host still swallows the pointer until the button
// release it never saw reaches it.
func (s *DragSession) FinishOutbound(effect datatransfer.DropEffect) {
	if s.phase != dragOutbound {
		return
	}

	s.buttons = 0
	s.data.SetDropEffect(effect)
	s.end()

	s.phase = dragReleasing
}

// leaveCurrent fires dragleave on the current target, if any.
func (s *DragSession) leaveCurrent() {
	if s.current == nil {
		return
	}

	s.fire(event.EventDragLeave, s.current, false, nil)
	s.current = nil
}

// moveExternal updates an external drag for a pointer at pos.
func (s *DragSession) moveExternal(pos geom.Point) {
	s.screen, s.client = pos, pos
	s.buttons = primaryButtons

	var hit dom.Node
	if s.Hit != nil {
		hit = s.Hit(pos)
	}

	s.retarget(s.dropTarget(hit))
	s.over()
}

// populate adds files to the external store once.
func (s *DragSession) populate(files []*blob.File) {
	if s.hasFiles || len(files) == 0 {
		return
	}

	s.hasFiles = true
	for _, file := range files {
		s.store.PopulateFile(file)
	}
}

// populatePlaceholder advertises one empty file so listeners see the Files
// type while the platform has not yet revealed what is being dragged.
// ExternalDrop replaces it with the real files.
func (s *DragSession) populatePlaceholder() {
	s.store.PopulateFile(blob.NewFile(nil, "", blob.FileOptions{}))
	s.placeholderFiles = true
}

// clear forgets the drag and returns to idle.
func (s *DragSession) clear() {
	*s = DragSession{
		Document:     s.Document,
		Hit:          s.Hit,
		Threshold:    s.Threshold,
		Bounds:       s.Bounds,
		Viewport:     s.Viewport,
		Outbound:     s.Outbound,
		outboundSeq:  s.outboundSeq,
		swallowClick: s.swallowClick,
	}
}

// track records the pointer state later events of the drag report.
func (s *DragSession) track(ev *event.MouseEvent) {
	s.screen = ev.Screen
	s.client = ev.Client
	s.mods = ev.Mods
	s.buttons = primaryButtons
}

// pastThreshold reports whether at is at least Threshold from the press on
// either axis.
func (s *DragSession) pastThreshold(at geom.Point) bool {
	dx := abs32(at.X - s.pressAt.X)
	dy := abs32(at.Y - s.pressAt.Y)

	return max(dx, dy) >= s.Threshold
}

// dropTarget resolves hit to the nearest enabled element, or the body.
func (s *DragSession) dropTarget(hit dom.Node) dom.Element {
	for cur := hit; cur != nil; cur = cur.Parent() {
		outer := internaldom.Outer(cur)

		element, ok := outer.(dom.Element)
		if ok && !isDisabled(outer) {
			return element
		}
	}

	return s.Document.Body()
}

// fire dispatches one trusted drag event at target and returns it.
func (s *DragSession) fire(
	typ event.EventType,
	target dom.Element,
	cancelable bool,
	related dom.EventTarget,
) *event.DragEvent {
	ev := event.NewDragEvent(typ, event.DragEventInit{
		Bubbles:       true,
		Cancelable:    cancelable,
		Composed:      true,
		Screen:        s.screen,
		Client:        s.client,
		Button:        mouse.ButtonLeft,
		Buttons:       s.buttons,
		Mod:           s.mods,
		RelatedTarget: related,
		DataTransfer:  s.data,
	})

	internaldom.Fire(target, ev)

	return ev
}

// draggableSource returns the nearest enabled draggable element at or above
// hit. A draggable element inside an editable control does not count.
func draggableSource(hit dom.Node) dom.Element {
	for cur := hit; cur != nil; cur = cur.Parent() {
		outer := internaldom.Outer(cur)

		element, ok := outer.(dom.Element)
		if !ok || isDisabled(outer) {
			continue
		}
		if element.Draggable() {
			return element
		}
		if isEditable(cur) || isEditable(outer) {
			return nil
		}
	}

	return nil
}

// isEditable reports whether node is an editable control.
func isEditable(node dom.Node) bool {
	return internaldom.EditableClipboardOf(node) != nil
}

// isDisabled reports whether node itself is disabled.
func isDisabled(node dom.Node) bool {
	disableable, ok := node.(dom.Disableable)

	return ok && disableable.IsDisabled()
}

// hitNode returns the node under the pointer of ev, or nil.
func hitNode(ev *event.MouseEvent) dom.Node {
	node, _ := ev.Hit.Target.(dom.Node)

	return node
}

// isClickFamily reports whether typ is a click-like activation.
func isClickFamily(typ event.EventType) bool {
	switch typ {
	case event.EventClick, event.EventAuxClick, event.EventDblClick:
		return true
	default:
		return false
	}
}

// isHoverBoundary reports whether typ only moves hover state, which keeps
// flowing during a drag so enter and leave bookkeeping stays balanced.
func isHoverBoundary(typ event.EventType) bool {
	switch typ {
	case event.EventMouseEnter, event.EventMouseLeave,
		event.EventMouseOver, event.EventMouseOut:
		return true
	default:
		return false
	}
}

// effectFor picks the drop effect a drop that no listener refined gets.
func effectFor(allowed datatransfer.EffectAllowed) datatransfer.DropEffect {
	switch allowed {
	case datatransfer.EffectAllowedNone:
		return datatransfer.DropEffectNone
	case datatransfer.EffectAllowedLink, datatransfer.EffectAllowedLinkMove:
		return datatransfer.DropEffectLink
	case datatransfer.EffectAllowedMove:
		return datatransfer.DropEffectMove
	default:
		return datatransfer.DropEffectCopy
	}
}

// abs32 returns the magnitude of value.
func abs32(value float32) float32 {
	if value < 0 {
		return -value
	}

	return value
}
