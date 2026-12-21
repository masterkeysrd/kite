//go:build darwin

package cocoa

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

var viewClass objc.Class
var windows = map[objc.ID]*Window{}

var (
	selAcceptsFirstResponder                        = objc.RegisterName("acceptsFirstResponder")
	selAcceptsFirstMouse                            = objc.RegisterName("acceptsFirstMouse:")
	selIsOpaque                                     = objc.RegisterName("isOpaque")
	selWindowShouldClose                            = objc.RegisterName("windowShouldClose:")
	selWindowWillClose                              = objc.RegisterName("windowWillClose:")
	selWindowDidBecomeKey                           = objc.RegisterName("windowDidBecomeKey:")
	selWindowDidResignKey                           = objc.RegisterName("windowDidResignKey:")
	selWindowDidResize                              = objc.RegisterName("windowDidResize:")
	selWindowDidChangeBackingProperties             = objc.RegisterName("windowDidChangeBackingProperties:")
	selViewDidChangeEffectiveAppearance             = objc.RegisterName("viewDidChangeEffectiveAppearance")
	selMouseDown                                    = objc.RegisterName("mouseDown:")
	selMouseUp                                      = objc.RegisterName("mouseUp:")
	selMouseDragged                                 = objc.RegisterName("mouseDragged:")
	selRightMouseDown                               = objc.RegisterName("rightMouseDown:")
	selRightMouseUp                                 = objc.RegisterName("rightMouseUp:")
	selRightMouseDragged                            = objc.RegisterName("rightMouseDragged:")
	selOtherMouseDown                               = objc.RegisterName("otherMouseDown:")
	selOtherMouseUp                                 = objc.RegisterName("otherMouseUp:")
	selOtherMouseDragged                            = objc.RegisterName("otherMouseDragged:")
	selMouseMoved                                   = objc.RegisterName("mouseMoved:")
	selMouseEntered                                 = objc.RegisterName("mouseEntered:")
	selMouseExited                                  = objc.RegisterName("mouseExited:")
	selScrollWheel                                  = objc.RegisterName("scrollWheel:")
	selPerformKeyEquivalent                         = objc.RegisterName("performKeyEquivalent:")
	selKeyDown                                      = objc.RegisterName("keyDown:")
	selKeyUp                                        = objc.RegisterName("keyUp:")
	selResetCursorRects                             = objc.RegisterName("resetCursorRects")
	selHasMarkedText                                = objc.RegisterName("hasMarkedText")
	selMarkedRange                                  = objc.RegisterName("markedRange")
	selSelectedRange                                = objc.RegisterName("selectedRange")
	selUnmarkText                                   = objc.RegisterName("unmarkText")
	selSetMarkedTextSelectedRangeReplacementRange   = objc.RegisterName("setMarkedText:selectedRange:replacementRange:")
	selInsertTextReplacementRange                   = objc.RegisterName("insertText:replacementRange:")
	selDoCommandBySelector                          = objc.RegisterName("doCommandBySelector:")
	selValidAttributesForMarkedText                 = objc.RegisterName("validAttributesForMarkedText")
	selAttributedSubstringForProposedRangeActualRng = objc.RegisterName("attributedSubstringForProposedRange:actualRange:")
	selFirstRectForCharacterRangeActualRange        = objc.RegisterName("firstRectForCharacterRange:actualRange:")
	selCharacterIndexForPoint                       = objc.RegisterName("characterIndexForPoint:")
)

var mouseBindings = []struct {
	selector objc.SEL
	button   mouse.Button
	action   mouse.Action
}{
	{selMouseDown, mouse.ButtonLeft, mouse.ActionDown},
	{selMouseUp, mouse.ButtonLeft, mouse.ActionUp},
	{selMouseDragged, mouse.ButtonLeft, mouse.ActionMove},

	{selRightMouseDown, mouse.ButtonRight, mouse.ActionDown},
	{selRightMouseUp, mouse.ButtonRight, mouse.ActionUp},
	{selRightMouseDragged, mouse.ButtonRight, mouse.ActionMove},

	{selOtherMouseDown, mouse.ButtonMiddle, mouse.ActionDown},
	{selOtherMouseUp, mouse.ButtonMiddle, mouse.ActionUp},
	{selOtherMouseDragged, mouse.ButtonMiddle, mouse.ActionMove},

	{selMouseMoved, mouse.ButtonNone, mouse.ActionMove},
	{selMouseEntered, mouse.ButtonNone, mouse.ActionMove},
	{selMouseExited, mouse.ButtonNone, mouse.ActionMove},
}

func registerView() error {
	var methods []objc.MethodDef
	add := func(selector objc.SEL, fn any) {
		methods = append(methods, objc.MethodDef{Cmd: selector, Fn: fn})
	}
	onEvent := func(selector objc.SEL, fn func(*Window, appkit.Event)) {
		add(selector, func(self objc.ID, _ objc.SEL, nativeEvent objc.ID) {
			if window := windows[self]; window != nil {
				fn(window, appkit.EventFromID(nativeEvent))
			}
		})
	}
	onNotification := func(selector objc.SEL, fn func(*Window)) {
		add(selector, func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if window := windows[self]; window != nil {
				fn(window)
			}
		})
	}

	add(selAcceptsFirstResponder, func(objc.ID, objc.SEL) bool {
		return true
	})
	add(selAcceptsFirstMouse, func(objc.ID, objc.SEL, objc.ID) bool {
		return true
	})
	add(selIsOpaque, func(objc.ID, objc.SEL) bool {
		return false
	})
	add(selWindowShouldClose, func(self objc.ID, _ objc.SEL, _ objc.ID) bool {
		w := windows[self]
		if w == nil {
			return true
		}
		w.emit(&backend.RawCloseRequestEvent{})
		return false
	})
	onNotification(selWindowWillClose, func(w *Window) {
		w.closed.Store(true)
		if w.visible.Swap(false) {
			w.emit(&backend.RawVisibilityEvent{Visible: false})
		}
	})
	onNotification(selWindowDidBecomeKey, func(w *Window) {
		if !w.focused.Swap(true) {
			w.input(&backend.RawFocusEvent{Focused: true})
		}
		t := w.Theme()
		if !w.lastThemeSet || !t.Equal(w.lastTheme) {
			w.lastTheme = t
			w.lastThemeSet = true
			w.input(&backend.RawThemeEvent{Theme: t})
		}
	})
	onNotification(selWindowDidResignKey, func(w *Window) {
		w.pendingDrag = false
		if w.focused.Swap(false) {
			w.input(&backend.RawFocusEvent{Focused: false})
		}
		if w.role == backend.WindowRolePanel && w.hideOnBlur && !w.pinned.Load() && w.visible.Load() {
			w.Hide()
		}
	})
	state := func(w *Window) {
		p, known := w.Position()
		var flags backend.DisplayFlags
		if w.Minimized() {
			flags |= backend.DisplayMinimized
		}
		if w.Maximized() {
			flags |= backend.DisplayMaximized
		}
		if w.Fullscreen() {
			flags |= backend.DisplayFullscreen
		}
		frame := backend.RawWindowStateEvent{
			State:    backend.DisplayStateOf(flags),
			Position: p, PositionKnown: known,
		}
		if frame != w.lastFrameState && w.in != nil {
			w.lastFrameState = frame
			snapshot := frame
			w.emit(&snapshot)
		}
	}
	for _, name := range []string{
		"windowDidMove:", "windowDidMiniaturize:", "windowDidDeminiaturize:",
		"windowDidEnterFullScreen:", "windowDidExitFullScreen:",
	} {
		onNotification(objc.RegisterName(name), state)
	}
	onNotification(refreshSelector, func(w *Window) { w.displayClock.Fire() })
	onNotification(objc.RegisterName("windowDidChangeOcclusionState:"), func(w *Window) {
		w.updateClock()
		const visible = 1 << 1
		w.emit(&backend.RawOcclusionEvent{Occluded: w.native.OcclusionState()&visible == 0})
	})
	for _, name := range []objc.SEL{
		selWindowDidResize,
		selWindowDidChangeBackingProperties,
	} {
		onNotification(name, func(w *Window) {
			w.resize()
			state(w)
		})
	}
	add(selViewDidChangeEffectiveAppearance, func(self objc.ID, cmd objc.SEL) {
		foundation.SendSuperVoid(self, viewClass, cmd)
		if w := windows[self]; w != nil {
			t := w.Theme()
			w.lastTheme = t
			w.lastThemeSet = true
			w.input(&backend.RawThemeEvent{Theme: t})
		}
	})
	for _, binding := range mouseBindings {
		onEvent(binding.selector, func(w *Window, e appkit.Event) {
			if binding.selector == selMouseDragged && w.pendingDrag {
				// The armed plain click turned into a real drag: hand the
				// event to the OS drag loop now so the window move begins
				// cleanly without AppKit's "move completed without
				// beginning" warning.
				w.pendingDrag = false
				w.native.PerformWindowDrag(e)
				return
			}
			if binding.action == mouse.ActionUp ||
				binding.selector == selRightMouseDown || binding.selector == selOtherMouseDown {
				w.pendingDrag = false
			}
			w.trackMouseEvent(binding.selector, e)
			m := w.mouse(e)
			m.Button, m.Action = binding.button, binding.action
			w.input(m)
		})
	}
	onEvent(selScrollWheel, func(w *Window, e appkit.Event) {
		m := w.mouse(e)
		precise := e.HasPreciseScrollingDeltas()
		m.DeltaX = -scrollDelta(e.ScrollingDeltaX(), precise)
		m.DeltaY = -scrollDelta(e.ScrollingDeltaY(), precise)
		if m.DeltaX != 0 || m.DeltaY != 0 {
			m.Action = mouse.ActionWheel
			w.input(m)
		}
	})
	add(selPerformKeyEquivalent, func(self objc.ID, cmd objc.SEL, nativeEvent objc.ID) bool {
		e := appkit.EventFromID(nativeEvent)
		if w := windows[self]; w != nil &&
			e.ModifierFlags()&(appkit.ModifierShift|appkit.ModifierControl|appkit.ModifierOption|appkit.ModifierCommand) == appkit.ModifierCommand {
			switch e.CharactersIgnoringModifiers() {
			case "c", "x", "v", "a":
				w.key(e, false)
				return true
			}
		}
		return foundation.SendSuperBoolID(self, viewClass, cmd, nativeEvent)
	})
	onEvent(selKeyDown, func(w *Window, e appkit.Event) {
		hasMarked := w.markedLen > 0
		if (w.imeActive || hasMarked) && shouldInterpretKeyEvent(e.KeyCode(), uint64(e.ModifierFlags()), hasMarked) {
			w.inKeyDown = true
			w.imeHandledKey = false
			w.keyDownMod = modifiers(uint64(e.ModifierFlags()))
			w.keyDownRepeat = e.IsRepeat()
			if hasMarked {
				w.key(e, false)
			}
			w.view.InterpretKeyEvents(e)
			w.inKeyDown = false
			if !hasMarked && (!w.imeHandledKey || w.markedLen > 0) {
				w.key(e, false)
			}
			return
		}
		w.key(e, false)
	})
	onEvent(selKeyUp, func(w *Window, e appkit.Event) {
		w.key(e, true)
	})
	add(selResetCursorRects, func(self objc.ID, cmd objc.SEL) {
		foundation.SendSuperVoid(self, viewClass, cmd)
		if w := windows[self]; w != nil {
			w.view.AddCursorRect(w.view.Bounds(), w.nativeCursor())
		}
	})

	// NSTextInputClient methods for native IME and dead-key composition.
	add(selHasMarkedText, func(self objc.ID, _ objc.SEL) bool {
		w := windows[self]
		return w != nil && w.markedLen > 0
	})
	add(selMarkedRange, func(self objc.ID, _ objc.SEL) appkit.Range {
		w := windows[self]
		if w == nil || w.markedLen == 0 {
			return appkit.Range{Location: appkit.NotFound, Length: 0}
		}
		return appkit.Range{Location: 0, Length: w.markedLen}
	})
	add(selSelectedRange, func(self objc.ID, _ objc.SEL) appkit.Range {
		w := windows[self]
		if w != nil && w.markedLen > 0 {
			return w.markedSelected
		}
		return appkit.Range{Location: 0, Length: 0}
	})
	add(selUnmarkText, func(self objc.ID, _ objc.SEL) {
		if w := windows[self]; w != nil && w.markedLen != 0 {
			w.markedLen = 0
			w.markedSelected = appkit.Range{}
			w.imeHandledKey = true
			w.input(&backend.RawCompositionEvent{Phase: backend.CompositionEnd})
		}
	})
	add(selSetMarkedTextSelectedRangeReplacementRange, func(
		self objc.ID, _ objc.SEL, str objc.ID, selectedRange, _ appkit.Range,
	) {
		if w := windows[self]; w != nil {
			text, size := appkit.ExtractText(str)
			wasMarked := w.markedLen != 0
			w.markedLen = size
			w.imeHandledKey = true
			if size == 0 {
				w.markedSelected = appkit.Range{}
				if wasMarked {
					w.input(&backend.RawCompositionEvent{Phase: backend.CompositionEnd})
				}

				return
			}
			w.markedSelected = selectedRange
			if !wasMarked {
				w.input(&backend.RawCompositionEvent{Phase: backend.CompositionStart})
			}
			w.input(markedUpdate(text, selectedRange.Location, selectedRange.Length))
		}
	})
	add(selInsertTextReplacementRange, func(self objc.ID, _ objc.SEL, str objc.ID, _ appkit.Range) {
		w := windows[self]
		if w == nil {
			return
		}
		wasMarked := w.markedLen > 0
		w.markedLen = 0
		w.markedSelected = appkit.Range{}
		w.imeHandledKey = true
		text, _ := appkit.ExtractText(str)
		ctx := insertion{
			marked: wasMarked, keyDown: w.inKeyDown, mod: w.keyDownMod, repeat: w.keyDownRepeat,
		}
		if raw := classifyInsertedText(text, ctx); raw != nil {
			w.input(raw)
		}
	})
	add(selDoCommandBySelector, func(objc.ID, objc.SEL, objc.SEL) {})
	add(selValidAttributesForMarkedText, func(objc.ID, objc.SEL) objc.ID {
		return appkit.EmptyArray()
	})
	add(selAttributedSubstringForProposedRangeActualRng, func(objc.ID, objc.SEL, appkit.Range, *appkit.Range) objc.ID {
		return 0
	})
	add(selCharacterIndexForPoint, func(objc.ID, objc.SEL, foundation.Point) uint64 {
		return 0
	})
	add(selFirstRectForCharacterRangeActualRange, func(self objc.ID, _ objc.SEL, rng appkit.Range, actualRange *appkit.Range) foundation.Rect {
		if actualRange != nil {
			*actualRange = rng
		}
		w := windows[self]
		if w == nil || w.view.IsNil() {
			return foundation.Rect{}
		}
		bounds := w.view.Bounds()
		x, y, width, height := imeRectToAppKitView(w.imeRect, bounds.Size.Height)
		viewRect := foundation.Rect{
			Origin: foundation.Point{X: x, Y: y},
			Size:   foundation.Size{Width: width, Height: height},
		}
		winRect := w.view.ConvertRectToWindow(viewRect)
		if w.native.IsNil() {
			return winRect
		}
		return w.native.ConvertRectToScreen(winRect)
	})

	protocols := []*objc.Protocol{objc.GetProtocol("NSWindowDelegate")}
	if p := objc.GetProtocol("NSTextInputClient"); p != nil {
		protocols = append(protocols, p)
	}
	if p := objc.GetProtocol("NSDraggingDestination"); p != nil {
		protocols = append(protocols, p)
	}
	methods = append(methods, dropMethods()...)
	methods = append(methods, axViewMethods()...)

	var err error
	viewClass, err = objc.RegisterClass(
		"KiteGfxView",
		objc.GetClass("NSView"),
		protocols,
		nil,
		methods,
	)
	return err
}

func (w *Window) addTrackingArea() {
	const options = appkit.TrackingMouseEnteredAndExited | appkit.TrackingMouseMoved | appkit.TrackingActiveAlways | appkit.TrackingInVisibleRect
	area := appkit.NewTrackingArea(foundation.Rect{}, options, w.view)
	defer area.Release()
	w.view.AddTrackingArea(area)
}

func (w *Window) mouse(e appkit.Event) *backend.RawMouseEvent {
	point := w.view.ConvertPointFromWindow(e.LocationInWindow())
	bounds := w.view.Bounds()
	return &backend.RawMouseEvent{
		X:   float32(point.X),
		Y:   FlipY(point.Y, bounds.Size.Height),
		Mod: modifiers(uint64(e.ModifierFlags())),
	}
}

func (w *Window) key(e appkit.Event, up bool) {
	k := translateKey(
		e.KeyCode(),
		e.Characters(),
		e.CharactersIgnoringModifiers(),
		uint64(e.ModifierFlags()),
	)
	if k.MatchString("cmd+q", "cmd+w", "cmd+m") {
		return
	}
	k.IsRepeat = !up && e.IsRepeat()
	w.input(&backend.RawKeyEvent{Key: k, Up: up, IsComposing: w.markedLen > 0})
}

func (w *Window) nativeCursor() appkit.Cursor {
	switch w.cursor {
	case backend.CursorPointer:
		return appkit.PointingHandCursor()
	case backend.CursorText:
		return appkit.IBeamCursor()
	case backend.CursorNotAllowed:
		return appkit.OperationNotAllowedCursor()
	case backend.CursorGrab:
		return appkit.OpenHandCursor()
	case backend.CursorResizeEW:
		return appkit.ResizeLeftRightCursor()
	case backend.CursorResizeNS:
		return appkit.ResizeUpDownCursor()
	default:
		return appkit.ArrowCursor()
	}
}

func (w *Window) SetCursor(cursor backend.Cursor) {
	w.setCursor(cursor, w.applyCursor)
}

func (w *Window) setCursor(cursor backend.Cursor, apply func()) {
	if w.cursorSet && w.cursor == cursor {
		return
	}
	w.cursor = cursor
	w.cursorSet = true
	apply()
}

func (w *Window) applyCursor() {
	w.native.InvalidateCursorRects(w.view)
	w.nativeCursor().Set()
}
