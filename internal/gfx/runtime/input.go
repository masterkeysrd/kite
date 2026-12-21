package runtime

import (
	"github.com/masterkeysrd/kite/internal/render"
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/engine"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/focus"
	_ "github.com/masterkeysrd/kite/internal/focus/spatial"
)

func (e *Window) IsFocused(n dom.Node) bool {
	el, _ := n.(dom.Element)

	return e.doc.IsElementFocused(el) || e.ForcedPseudo(n)&style.PseudoFocus != 0
}

func (e *Window) IsFocusVisible(n dom.Node) bool {
	el, _ := n.(dom.Element)
	keyboard := e.doc.IsElementFocused(el) && e.focus.Reason() == focus.ReasonKeyboard

	return keyboard || e.ForcedPseudo(n)&style.PseudoFocusVisible != 0
}

func (e *Window) IsFocusWithin(n dom.Node) bool {
	if e.ForcedPseudo(n)&style.PseudoFocusWithin != 0 {
		return true
	}
	cur := e.doc.ActiveElement()

	return e.doc.IsElementFocused(cur) && (cur == n || n.Contains(cur))
}

func (e *Window) IsHovered(n dom.Node) bool {
	if e.ForcedPseudo(n)&style.PseudoHover != 0 {
		return true
	}
	return e.hover != nil && (e.hover == n || n.Contains(e.hover))
}

// HoveredCursor returns the pointer shape for the element under the pointer.
func (e *Window) HoveredCursor() backend.Cursor {
	if e.scrollbars.IsActive() {
		return backend.CursorDefault
	}
	if e.hover != nil {
		if c := e.computedStyle(e.hover); c != nil {
			return cursorOf(c.Cursor)
		}
	}
	return backend.CursorDefault
}

func cursorOf(shape style.CursorShape) backend.Cursor {
	switch shape {
	case style.CursorPointer:
		return backend.CursorPointer
	case style.CursorText:
		return backend.CursorText
	case style.CursorNotAllowed:
		return backend.CursorNotAllowed
	case style.CursorGrab:
		return backend.CursorGrab
	case style.CursorResizeEW:
		return backend.CursorResizeEW
	case style.CursorResizeNS:
		return backend.CursorResizeNS
	default:
		return backend.CursorDefault
	}
}

func (e *Window) IsActive(n dom.Node) bool {
	if e.ForcedPseudo(n)&style.PseudoActive != 0 {
		return true
	}
	return e.active != nil && (e.active == n || n.Contains(e.active))
}

func dirtyPath(n dom.Node) {
	for ; n != nil; n = n.Parent() {
		if d := internaldom.AsDirtyElement(n); d != nil {
			d.MarkStyleDirty()
		}
	}
}

func change(target *dom.Node, n dom.Node) {
	if *target != n {
		dirtyPath(*target)
		dirtyPath(n)
		*target = n
	}
}

func (e *Window) deliverFacts(raw input.RawInput) {
	var batch [2]input.Result
	for _, result := range append(batch[:0], e.synth.Process(raw)...) {
		ev := result.Event
		if v, ok := ev.(*event.VisibilityEvent); ok {
			e.publishVisibility(v)
		} else {
			e.emit(ev)
		}
	}
}

// noteActivation records a key or primary pointer press as user activation of
// the window's clipboard.
func (e *Window) noteActivation(raw input.RawInput) {
	pressed := false

	switch r := raw.(type) {
	case *input.RawKey:
		pressed = !r.Up
	case *input.RawMouse:
		pressed = r.Action == mouse.ActionDown
	}

	if pressed {
		e.Platform().NotifyClipboardActivation()
	}
}

func (e *Window) HandleInput(raw input.RawInput) {
	if e.IsClosed() {
		return
	}
	e.noteActivation(raw)
	defer e.syncDragGhost()
	switch raw := raw.(type) {
	case *input.RawResize:
		scale := raw.Scale
		if scale <= 0 {
			scale = e.ScaleFactor()
		}
		e.Resize(raw.Width, raw.Height, scale)
		return
	case *input.RawVisibility, *input.RawOcclusion:
		e.applyVisibility(raw)
		return
	case *input.RawTheme:
		e.applySystemTheme(raw.Theme)
		return
	case *input.RawBackdropActive:
		e.SetBackdropActive(raw.Active)
		return
	case *input.RawPaste:
		e.restartCaretBlink()
		e.runClipboardAction(event.EventPaste, raw.Text, true)
		e.RequestFrame()

		return
	case *input.RawKey, *input.RawComposition:
		e.restartCaretBlink()
	case *input.RawMouse:
		if raw.Button != mouse.ButtonNone {
			e.blink.pressed.Store(raw.Action != mouse.ActionUp)
			e.restartCaretBlink()
		} else if raw.Action == mouse.ActionMove {
			e.blink.pressed.Store(false)
		}
		if consumed, needsFrame := e.scrollbars.HandleActiveDrag(
			raw, e.layout.HitTestScrollbar, e.pipeline.RenderObject,
		); consumed {
			if needsFrame || e.pipeline.NeedsFrame() {
				e.RequestFrame()
			}
			return
		}
		if raw.Action != mouse.ActionWheel {
			ptHit := e.layout.HitTestPoint(raw.X, raw.Y)
			if consumed, needsFrame := e.scrollbars.HandleMouseWithHit(
				raw, ptHit.Scrollbar, ptHit.HasScrollbar,
				e.layout.HitTestScrollbar, e.pipeline.RenderObject,
			); consumed {
				if needsFrame || e.pipeline.NeedsFrame() {
					e.RequestFrame()
				}
				return
			}
			e.layout.CacheHitTarget(raw.X, raw.Y, ptHit.Target)
			defer e.layout.ClearHitCache()
		}
	case *input.RawFocus:
		e.applyWindowFocus(raw)
		return
	case *input.RawWindowState:
		e.deliverFacts(raw)
		return
	}
	previousHover := e.hover
	for _, result := range slices.Clone(e.synth.Process(raw)) {
		ev := result.Event
		n, _ := result.Destination.(dom.Node)
		switch pointer := ev.(type) {
		case *event.MouseEvent:
			e.setLocalMouseCoords(pointer, n)
		case *event.PointerEvent:
			e.setLocalMouseCoords(&pointer.MouseEvent, n)
		case *event.WheelEvent:
			e.setLocalMouseCoords(&pointer.MouseEvent, n)
		}
		switch ev.Type() {
		case event.EventMouseDown:
			change(&e.hover, n)
			if m, ok := ev.(*event.MouseEvent); ok && m.Button == mouse.ButtonLeft {
				change(&e.active, n)
			}
		case event.EventMouseUp:
			change(&e.hover, n)
			change(&e.active, nil)
		case event.EventMouseMove, event.EventWheel:
			change(&e.hover, n)
		}
		if n == nil {
			n = e.doc
		}
		if _, ok := ev.(*event.CompositionEvent); ok {
			e.deliverComposition(n, result)

			continue
		}

		if e.synth.SuppressedMouse(result) {
			continue
		}
		if e.drag.Handle(ev) {
			continue
		}

		keyConsumed := e.deliver(n, ev)
		if ev.Type() == event.EventPointerDown && ev.DefaultPrevented() {
			e.synth.SuppressCompatMouse()
		}
		if keyConsumed {
			break
		}
		if _, isWheel := ev.(*event.WheelEvent); isWheel {
			if m, ok := raw.(*input.RawMouse); ok {
				e.scrollbars.RefreshHover(
					m.X, m.Y, e.layout.HitTestScrollbar, e.pipeline.RenderObject,
				)
			}
		}
	}
	if m, ok := raw.(*input.RawMouse); ok && previousHover == e.hover {
		motion := m.Action == mouse.ActionMove && m.Button == mouse.ButtonNone
		wheel := m.Action == mouse.ActionWheel
		if (motion || wheel) && !e.pipeline.NeedsFrame() {
			return
		}
	}
	e.RequestFrame()
}

// setLocalMouseCoords fills ev.Local with coordinates relative to the hit
// node's border box, matching the terminal port. Text controls translate
// their mousedown through Local to place the caret.
func (e *Window) setLocalMouseCoords(ev *event.MouseEvent, target dom.Node) {
	if target == nil {
		return
	}
	if bounds, found := e.layout.BoundingClientRect(target); found {
		ev.Local = geom.Point{
			X: ev.Screen.X - bounds.Origin.X,
			Y: ev.Screen.Y - bounds.Origin.Y,
		}
	}
}

// deliverComposition dispatches one input method event. A canceled session is
// skipped, the target commits or restores its text before compositionend
// reaches listeners, and a prevented compositionstart cancels the session.
func (e *Window) deliverComposition(n dom.Node, result input.Result) {
	if e.synth.SuppressedComposition(result) {
		return
	}

	input.FinishComposition(result)
	e.deliver(n, result.Event)

	if result.Type() == event.EventCompositionStart && result.DefaultPrevented() {
		e.synth.CancelComposition()
	}
}

func (e *Window) deliver(n dom.Node, ev event.Event) (keyConsumed bool) {
	if engine.GrantsUserActivation(ev) {
		e.closeWatchers.NotifyUserActivation()
	}

	path := internaldom.AppendEventPath(nil, n)
	for _, cur := range path {
		if d, ok := cur.(dom.Disableable); ok && d.IsDisabled() {
			switch ev.Type() {
			case event.EventClick, event.EventAuxClick, event.EventDblClick,
				event.EventContextMenu, event.EventMouseDown, event.EventKeyDown:
				return ev.Type() == event.EventKeyDown
			}
		}
	}
	if ev.Type() == event.EventPointerDown {
		e.popovers.LightDismissDown(n)
	}

	internaldom.Dispatch(e.doc, ev, path)

	if ev.Type() == event.EventPointerUp {
		e.popovers.LightDismissUp(n)
	}

	if mouse, ok := ev.(*event.MouseEvent); ok {
		e.selectionDrag.Handle(e.doc, e.layout, n, mouse)
		e.drag.Press(n, mouse)
	}
	if ev.DefaultPrevented() {
		return ev.Type() == event.EventKeyDown
	}
	switch v := ev.(type) {
	case *event.MouseEvent:
		if v.Type() == event.EventMouseDown && v.Button == mouse.ButtonLeft {
			focused := false
			for cur := n; cur != nil && !focused; cur = cur.Parent() {
				if el, ok := cur.(dom.Element); ok {
					focused = e.focus.SetFocus(el, focus.ReasonPointer)
				}
			}
			if !focused {
				e.focus.Blur()
			}
		}

	case *event.WheelEvent:
		e.scroll(n, v)
	case *event.KeyEvent:
		return e.keyDownDefault(v)
	}

	return false
}

// shortcutOSDarwin is the Traits.ShortcutOS value whose primary modifier is
// Cmd.
const shortcutOSDarwin = "darwin"

// keyDownDefault runs the default action of an unprevented keydown and
// reports whether the key was consumed. A clipboard shortcut runs its action
// now, before the keyup, unless an input method owns the key or a menu
// shortcut consumed it.
func (e *Window) keyDownDefault(v *event.KeyEvent) bool {
	if v.Type() != event.EventKeyDown {
		return false
	}
	if v.IsComposing {
		return true
	}
	if e.defaultKeyAction(v) {
		return true
	}

	if v.MatchString("escape") {
		e.closeWatchers.RequestCloseTop()

		return false
	}

	primaryMeta := e.Platform().Traits().ShortcutOS == shortcutOSDarwin
	if action, ok := input.ClipboardActionForKey(v.Key, primaryMeta); ok {
		e.runClipboardAction(action, "", false)
	}

	return false
}

// runClipboardAction runs a trusted copy, cut or paste on the window loop.
// hasRaw marks text the host received with the paste as the clipboard.
func (e *Window) runClipboardAction(action event.EventType, raw string, hasRaw bool) {
	engine.RunClipboardAction(engine.ClipboardAction{
		Document:   e.doc,
		Provider:   e.Platform().ClipboardProvider(),
		Loop:       e.sched,
		Queue:      &e.clipQueue,
		Type:       action,
		RawText:    raw,
		HasRawText: hasRaw,
		StyleOf:    e.copyStyler(),
		Selectable: e.copySelectable(),
		Changed:    e.Platform().NotifyClipboardChange,
	})
}

func (e *Window) defaultKeyAction(v *event.KeyEvent) (keyConsumed bool) {
	if binding, ok := e.matchMenuShortcut(v.Key); ok {
		binding.onClick()

		return !binding.clipboardRole()
	}

	switch {
	case v.MatchString("tab"):
		e.focus.FocusNext()
	case v.MatchString("shift+tab"):
		e.focus.FocusPrev()
	case v.MatchString("up"):
		e.focus.NavigateFocus(dom.DirectionUp)
	case v.MatchString("down"):
		e.focus.NavigateFocus(dom.DirectionDown)
	case v.MatchString("left"):
		e.focus.NavigateFocus(dom.DirectionLeft)
	case v.MatchString("right"):
		e.focus.NavigateFocus(dom.DirectionRight)
	}

	return false
}

func (e *Window) scroll(n dom.Node, w *event.WheelEvent) {
	for ; n != nil; n = n.Parent() {
		el, ok := n.(dom.Element)
		if !ok {
			continue
		}
		// Parent can return the raw inner element; the wrapper is what
		// implements Scrollable (ADR-0036).
		if s, ok := internaldom.Outer(n).(event.Scrollable); ok {
			s.OnWheel(w)
			return
		}
		c := e.computedStyle(n)
		if c == nil {
			continue
		}
		x, y := el.Scroll()
		mx, my := e.layout.MaxScroll(el)
		nx, ny := x, y
		if c.OverflowX == style.OverflowAuto || c.OverflowX == style.OverflowScroll {
			nx = max(0, min(mx, x+w.DeltaX))
		}
		if c.OverflowY == style.OverflowAuto || c.OverflowY == style.OverflowScroll {
			ny = max(0, min(my, y+w.DeltaY))
		}
		if x != nx || y != ny {
			el.ScrollTo(nx, ny)
			return
		}
	}
}

// dragThreshold is the pointer travel in logical pixels that turns a press on
// a draggable element into a drag.
const dragThreshold float32 = 4

// dragHit resolves a viewport point for the drag session.
func (e *Window) dragHit(at geom.Point) dom.Node {
	node, _ := e.HitTest(at).(dom.Node)

	return node
}

// RenderView returns the render tree root of the window.
func (e *Window) RenderView() *render.RenderView { return e.tree }

// dragBounds returns the viewport border box of el for the drag preview.
func (e *Window) dragBounds(el dom.Element) (geom.Rect, bool) {
	return e.layout.BoundingClientRect(el)
}

// syncDragGhost mirrors the drag preview onto the render view and asks for a
// frame while it is shown or has just gone, so it follows the pointer
// without layout work.
func (e *Window) syncDragGhost() {
	if e.layout == nil {
		return
	}

	shown := e.layout.SyncDragGhost(e.tree, &e.drag)
	if shown || e.ghostShown {
		e.RequestFrame()
	}

	e.ghostShown = shown
}

// HitTest returns the synthesizer's target on the document loop.
func (e *Window) HitTest(at geom.Point) event.EventTarget {
	return e.layout.HitTest(at.X, at.Y)
}

// SendMouse delivers a button or motion sample on the document loop.
func (e *Window) SendMouse(x, y float32, button mouse.Button, action mouse.Action) {
	e.HandleInput(&input.RawMouse{X: x, Y: y, Button: button, Action: action})
}

// SendWheel delivers a scroll sample on the document loop.
func (e *Window) SendWheel(x, y, dx, dy float32) {
	e.HandleInput(&input.RawMouse{X: x, Y: y, Action: mouse.ActionWheel, DeltaX: dx, DeltaY: dy})
}

func (e *Window) SendKey(k key.Key) {
	e.HandleInput(&input.RawKey{Key: k})
}

func (e *Window) SendPaste(s string) {
	e.HandleInput(&input.RawPaste{Text: s})
}
