package engine

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	input "github.com/masterkeysrd/kite/internal/event"
)

// HandleBackendInput converts input reported by a backend and handles it.
func (e *Engine) HandleBackendInput(raw backend.RawEvent) {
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
