//go:build darwin

package cocoa

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	internalevent "github.com/masterkeysrd/kite/internal/event"
)

var viewClass objc.Class
var windows = map[objc.ID]*Window{}

var (
	selAcceptsFirstResponder            = objc.RegisterName("acceptsFirstResponder")
	selAcceptsFirstMouse                = objc.RegisterName("acceptsFirstMouse:")
	selWindowShouldClose                = objc.RegisterName("windowShouldClose:")
	selWindowWillClose                  = objc.RegisterName("windowWillClose:")
	selWindowDidBecomeKey               = objc.RegisterName("windowDidBecomeKey:")
	selWindowDidResignKey               = objc.RegisterName("windowDidResignKey:")
	selWindowDidResize                  = objc.RegisterName("windowDidResize:")
	selWindowDidChangeBackingProperties = objc.RegisterName("windowDidChangeBackingProperties:")
	selViewDidChangeEffectiveAppearance = objc.RegisterName("viewDidChangeEffectiveAppearance")
	selMouseDown                        = objc.RegisterName("mouseDown:")
	selMouseUp                          = objc.RegisterName("mouseUp:")
	selMouseDragged                     = objc.RegisterName("mouseDragged:")
	selRightMouseDown                   = objc.RegisterName("rightMouseDown:")
	selRightMouseUp                     = objc.RegisterName("rightMouseUp:")
	selRightMouseDragged                = objc.RegisterName("rightMouseDragged:")
	selOtherMouseDown                   = objc.RegisterName("otherMouseDown:")
	selOtherMouseUp                     = objc.RegisterName("otherMouseUp:")
	selOtherMouseDragged                = objc.RegisterName("otherMouseDragged:")
	selMouseMoved                       = objc.RegisterName("mouseMoved:")
	selMouseEntered                     = objc.RegisterName("mouseEntered:")
	selMouseExited                      = objc.RegisterName("mouseExited:")
	selScrollWheel                      = objc.RegisterName("scrollWheel:")
	selPerformKeyEquivalent             = objc.RegisterName("performKeyEquivalent:")
	selKeyDown                          = objc.RegisterName("keyDown:")
	selKeyUp                            = objc.RegisterName("keyUp:")
	selResetCursorRects                 = objc.RegisterName("resetCursorRects")
)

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
	add(selWindowShouldClose, func(self objc.ID, _ objc.SEL, _ objc.ID) bool {
		w := windows[self]
		return w == nil || w.handler.OnCloseRequested == nil || w.handler.OnCloseRequested()
	})
	onNotification(selWindowWillClose, func(w *Window) {
		w.closed.Store(true)
	})
	onNotification(selWindowDidBecomeKey, func(w *Window) {
		w.input(&internalevent.RawFocusIn{})
	})
	onNotification(selWindowDidResignKey, func(w *Window) {
		w.input(&internalevent.RawFocusOut{})
	})
	for _, name := range []objc.SEL{
		selWindowDidResize,
		selWindowDidChangeBackingProperties,
	} {
		onNotification(name, func(w *Window) {
			w.resize()
			if w.view.InLiveResize() && w.handler.OnFrame != nil {
				w.handler.OnFrame()
			}
		})
	}
	add(selViewDidChangeEffectiveAppearance, func(self objc.ID, cmd objc.SEL) {
		foundation.SendSuperVoid(self, viewClass, cmd)
		if w := windows[self]; w != nil {
			w.input(&internalevent.RawColorScheme{Scheme: w.ColorScheme()})
		}
	})
	for _, binding := range []struct {
		selector objc.SEL
		button   event.MouseButton
		up       bool
		move     bool
	}{
		{selMouseDown, event.ButtonLeft, false, false},
		{selMouseUp, event.ButtonLeft, true, false},
		{selMouseDragged, event.ButtonLeft, false, true},

		{selRightMouseDown, event.ButtonRight, false, false},
		{selRightMouseUp, event.ButtonRight, true, false},
		{selRightMouseDragged, event.ButtonRight, false, true},

		{selOtherMouseDown, event.ButtonMiddle, false, false},
		{selOtherMouseUp, event.ButtonMiddle, true, false},
		{selOtherMouseDragged, event.ButtonMiddle, false, true},

		{selMouseMoved, event.ButtonNone, false, true},
		{selMouseEntered, event.ButtonNone, false, true},
		{selMouseExited, event.ButtonNone, false, true},
	} {
		onEvent(binding.selector, func(w *Window, e appkit.Event) {
			m := w.mouse(e)
			m.Button, m.Up, m.Move = binding.button, binding.up, binding.move
			w.input(m)
		})
	}
	onEvent(selScrollWheel, func(w *Window, e appkit.Event) {
		m := w.mouse(e)
		precise := e.HasPreciseScrollingDeltas()
		m.DeltaX = -scrollDelta(e.ScrollingDeltaX(), precise)
		m.DeltaY = -scrollDelta(e.ScrollingDeltaY(), precise)
		if m.DeltaX != 0 || m.DeltaY != 0 {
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

	var err error
	viewClass, err = objc.RegisterClass(
		"KiteGfxView",
		objc.GetClass("NSView"),
		[]*objc.Protocol{objc.GetProtocol("NSWindowDelegate")},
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

func (w *Window) mouse(e appkit.Event) *internalevent.RawMouse {
	point := w.view.ConvertPointFromWindow(e.LocationInWindow())
	bounds := w.view.Bounds()
	return &internalevent.RawMouse{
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
	w.input(&internalevent.RawKey{Key: k, Up: up})
}

func (w *Window) nativeCursor() appkit.Cursor {
	switch w.cursor {
	case style.CursorPointer:
		return appkit.PointingHandCursor()
	case style.CursorText:
		return appkit.IBeamCursor()
	case style.CursorNotAllowed:
		return appkit.OperationNotAllowedCursor()
	case style.CursorGrab:
		return appkit.OpenHandCursor()
	case style.CursorResizeEW:
		return appkit.ResizeLeftRightCursor()
	case style.CursorResizeNS:
		return appkit.ResizeUpDownCursor()
	default:
		return appkit.ArrowCursor()
	}
}

func (w *Window) SetCursor(cursor style.CursorShape) {
	w.setCursor(cursor, w.applyCursor)
}

func (w *Window) setCursor(cursor style.CursorShape, apply func()) {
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
