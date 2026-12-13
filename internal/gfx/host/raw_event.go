package host

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/engine"
	input "github.com/masterkeysrd/kite/internal/event"
)

func classify(raw backend.RawEvent) engine.InputKey {
	switch r := raw.(type) {
	case *backend.RawFrameEvent:
		return engine.InputKey{Kind: engine.FrameDone}
	case *backend.RawResizeEvent:
		return engine.InputKey{Kind: engine.Resize}
	case *backend.RawMouseEvent:
		if r.DeltaX != 0 || r.DeltaY != 0 {
			return engine.InputKey{Kind: engine.Wheel, Mod: r.Mod}
		}
		if r.Move && !r.Up {
			return engine.InputKey{Kind: engine.Motion, Button: r.Button, Mod: r.Mod}
		}
	}
	return engine.InputKey{}
}

func wheel(_ engine.InputKey, raw []backend.RawEvent) backend.RawEvent {
	last := *raw[len(raw)-1].(*backend.RawMouseEvent)
	last.DeltaX, last.DeltaY = 0, 0
	for _, sample := range raw {
		m := sample.(*backend.RawMouseEvent)
		last.DeltaX += m.DeltaX
		last.DeltaY += m.DeltaY
	}
	return &last
}

// HandleBackendInput converts input reported by a backend and handles it.
func (e *Window) HandleBackendInput(raw backend.RawEvent) {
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

func convertRawInput(raw backend.RawEvent) input.RawInput {
	switch r := raw.(type) {
	case *backend.RawMouseEvent:
		return (*input.RawMouse)(r)
	case *backend.RawKeyEvent:
		return (*input.RawKey)(r)
	case *backend.RawPasteEvent:
		return (*input.RawPaste)(r)
	case *backend.RawFocusInEvent:
		return (*input.RawFocusIn)(r)
	case *backend.RawFocusOutEvent:
		return (*input.RawFocusOut)(r)
	case *backend.RawResizeEvent:
		return &input.RawResize{Width: r.Width, Height: r.Height}
	case *backend.RawColorSchemeEvent:
		return (*input.RawColorScheme)(r)
	case *backend.RawThemeEvent:
		return (*input.RawTheme)(r)
	case *backend.RawBackdropActiveEvent:
		return (*input.RawBackdropActive)(r)
	case *backend.RawClipboardEvent:
		return (*input.RawClipboard)(r)
	}
	return nil
}
