package runtime

import (
	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/engine"
	input "github.com/masterkeysrd/kite/internal/event"
)

// Dispatch routes input through the active native session on the loop.
func (e *Window) Dispatch(raw backend.RawEvent) {
	if e.sessionInput != nil {
		e.sessionInput(raw)

		return
	}

	e.HandleBackendInput(raw)
}

// Release is a no-op because the backend owns its samples.
func (*Window) Release(backend.RawEvent) {}

// Classify identifies a native sample stream on any goroutine.
func (*Window) Classify(raw backend.RawEvent) engine.InputKey {
	switch r := raw.(type) {
	case *backend.RawBeginFrameEvent:
		if r.Repaint {
			return engine.InputKey{Kind: engine.RepaintToken}
		}

		return engine.InputKey{Kind: engine.FrameToken}
	case *backend.RawResizeEvent:
		return engine.InputKey{Kind: engine.Resize}
	case *backend.RawMouseEvent:
		if r.Action == mouse.ActionDown || r.Action == mouse.ActionUp {
			return engine.InputKey{Kind: engine.ButtonChange}
		}
		if r.Action == mouse.ActionWheel {
			return engine.InputKey{Kind: engine.Wheel, Mod: r.Mod}
		}
		if r.Action == mouse.ActionMove {
			return engine.InputKey{Kind: engine.Motion, Button: r.Button, Mod: r.Mod}
		}
	}

	return engine.InputKey{}
}

// Coalesce sums wheel deltas without changing the original samples.
func (*Window) Coalesce(_ engine.InputKey, raw []backend.RawEvent) backend.RawEvent {
	last := *raw[len(raw)-1].(*backend.RawMouseEvent)
	last.DeltaX, last.DeltaY = 0, 0
	for _, sample := range raw {
		m := sample.(*backend.RawMouseEvent)
		last.DeltaX += m.DeltaX
		last.DeltaY += m.DeltaY
	}
	return &last
}

// FocusChange is how a raw event changed the window's focus.
type FocusChange uint8

const (
	// FocusUnchanged means the window's focus did not change.
	FocusUnchanged FocusChange = iota
	// FocusGained means the window became focused.
	FocusGained
	// FocusLost means the window lost focus.
	FocusLost
)

// WindowUpdate carries synthesized changes that also affect the window shell.
type WindowUpdate struct {
	Frame               *backend.RawWindowStateEvent
	StateChange         *event.BaseEvent
	Visibility          *event.VisibilityEvent
	Focus               FocusChange
	Resize, CapsChanged bool
}

// DispatchWindow handles one loop delivery and returns its shell effects.
func DispatchWindow(e *Window, raw backend.RawEvent) WindowUpdate {
	if e.IsClosed() {
		return WindowUpdate{}
	}
	switch r := raw.(type) {
	case *backend.RawWindowStateEvent:
		return e.windowState(r)
	case *backend.RawFocusEvent:
		return WindowUpdate{Focus: e.applyWindowFocus(convertRawInput(raw))}
	case *backend.RawCapsChangeEvent:
		gained := r.Caps.Has(backend.CapAccessibility) && !e.Caps().Has(backend.CapAccessibility)
		e.SetCaps(r.Caps)
		if !r.Caps.Has(backend.CapBackdrop) {
			e.SetBackdropActive(false)
		}
		if gained {
			e.refreshAccessibility()
		}
		return WindowUpdate{CapsChanged: true}
	case *backend.RawAccessibilityActionEvent:
		e.handleAccessibilityAction(r.Request)

		return WindowUpdate{}
	case *backend.RawResizeEvent:
		e.Resize(r.Width, r.Height, r.Scale)
		RefreshWindowControls(e)
		return WindowUpdate{Resize: true}
	default:
		e.HandleBackendInput(raw)
		return WindowUpdate{}
	}
}

func windowSnapshot(r *backend.RawWindowStateEvent) input.RawWindowState {
	frame := input.RawWindowState{Position: r.Position, PositionKnown: r.PositionKnown}
	switch r.State {
	case backend.DisplayStateNormal:
		frame.State = input.DisplayNormal
	case backend.DisplayStateMinimized:
		frame.State = input.DisplayMinimized
	case backend.DisplayStateMaximized:
		frame.State = input.DisplayMaximized
	case backend.DisplayStateFullscreen:
		frame.State = input.DisplayFullscreen
	default:
		frame.State = input.DisplayUnknown
	}
	return frame
}

func (e *Window) windowState(r *backend.RawWindowStateEvent) WindowUpdate {
	update := WindowUpdate{Frame: r}
	frame := windowSnapshot(r)
	for _, ev := range e.synth.Process(&frame) {
		switch v := ev.Event.(type) {
		case *event.VisibilityEvent:
			update.Visibility = v
		case *event.BaseEvent:
			update.StateChange = v
		}
	}
	return update
}

// ApplyVisibility publishes a transition after the shell records its snapshot.
func ApplyVisibility(e *Window, update WindowUpdate) {
	if update.Visibility != nil {
		e.publishVisibility(update.Visibility)
	}
}

func (e *Window) applyWindowFocus(raw input.RawInput) FocusChange {
	events := e.synth.Process(raw)
	var ev event.Event
	for _, item := range events {
		if item.Type() == event.EventCompositionEnd {
			if n, ok := item.Destination.(dom.Node); ok {
				e.deliverComposition(n, item)
			}
		} else {
			ev = item.Event
		}
	}
	if ev == nil {
		return FocusUnchanged
	}
	focused := ev.Type() == event.EventActivate
	if !focused {
		e.drag.Cancel()
	}
	e.blink.windowBlurred.Store(!focused)
	e.restartCaretBlink()
	SetWindowFocused(e, focused)
	e.emit(ev)
	e.RequestFrame()
	if focused {
		return FocusGained
	}
	return FocusLost
}

// HandleBackendInput converts input reported by a backend and handles it.
func (e *Window) HandleBackendInput(raw backend.RawEvent) {
	if token, ok := raw.(*backend.RawBeginFrameEvent); ok && token.Repaint {
		e.Repaint()
		return
	}
	if drop, ok := raw.(*backend.RawDropEvent); ok {
		e.handleDrop(drop)

		return
	}
	if _, mouse := raw.(*backend.RawMouseEvent); mouse {
		if pending, ok := e.loop.PendingResize(); ok {
			size := pending.(*backend.RawResizeEvent)
			e.setLayoutViewport(size.Width, size.Height)
		}
	}
	if in := convertRawInput(raw); in != nil {
		e.HandleInput(in)
	}
}

// handleDrop routes an external drag from the OS into the drag session.
func (e *Window) handleDrop(ev *backend.RawDropEvent) {
	switch ev.Phase {
	case backend.DropEnter:
		e.drag.ExternalEnter(ev.Position, droppedBlobs(ev.Files))
	case backend.DropOver:
		e.drag.ExternalOver(ev.Position)
	case backend.DropLeave:
		e.drag.ExternalLeave()
	case backend.DropPerform:
		e.drag.ExternalDrop(ev.Position, droppedBlobs(ev.Files))
	}

	e.RequestFrame()
}

// droppedBlobs converts dropped files to blobs, skipping directories and
// paths that cannot be read.
func droppedBlobs(files []backend.DroppedFile) []*blob.File {
	out := make([]*blob.File, 0, len(files))
	for _, f := range files {
		if f.Path == "" {
			opts := blob.FileOptions{Type: f.Type}
			out = append(out, blob.NewFile(f.Data, f.Name, opts))

			continue
		}

		file, err := blob.FromOSFile(f.Path, f.Type)
		if err != nil {
			continue
		}

		out = append(out, file)
	}

	return out
}

func convertRawInput(raw backend.RawEvent) input.RawInput {
	switch r := raw.(type) {
	case *backend.RawMouseEvent:
		return (*input.RawMouse)(r)
	case *backend.RawKeyEvent:
		return (*input.RawKey)(r)
	case *backend.RawCompositionEvent:
		switch r.Phase {
		case backend.CompositionStart:
			return &input.RawComposition{Type: event.EventCompositionStart}
		case backend.CompositionUpdate:
			return &input.RawComposition{
				Type: event.EventCompositionUpdate, Data: r.Preedit,
				Cursor: r.Cursor, Clauses: r.Clauses, CursorHidden: r.CursorHidden,
			}
		case backend.CompositionEnd:
			return &input.RawComposition{Type: event.EventCompositionEnd, Data: r.Commit}
		}

		return nil
	case *backend.RawPasteEvent:
		return (*input.RawPaste)(r)
	case *backend.RawFocusEvent:
		return (*input.RawFocus)(r)
	case *backend.RawVisibilityEvent:
		return (*input.RawVisibility)(r)
	case *backend.RawWindowStateEvent:
		snapshot := windowSnapshot(r)
		return &snapshot
	case *backend.RawOcclusionEvent:
		return (*input.RawOcclusion)(r)
	case *backend.RawResizeEvent:
		return (*input.RawResize)(r)
	case *backend.RawThemeEvent:
		return (*input.RawTheme)(r)
	case *backend.RawBackdropActiveEvent:
		return (*input.RawBackdropActive)(r)
	}
	return nil
}
