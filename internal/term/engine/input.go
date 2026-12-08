package engine

import (
	"encoding/base64"
	"strings"

	"github.com/masterkeysrd/kite/core/event"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/term/backend"
)

func (e *Engine) processInput(raw backend.RawEvent) []event.Event {
	switch r := raw.(type) {
	case *backend.RawMouseEvent:
		m := &input.RawMouse{
			X: float32(r.X), Y: float32(r.Y),
			DeltaX: float32(r.DeltaX), DeltaY: float32(r.DeltaY),
			Button: r.Button, Up: r.Up, Move: r.Move, Mod: r.Mod,
		}
		if consumed, _ := e.scrollbars.HandleActiveDrag(m, e.view.HitTestScrollbar, e.RenderObject); consumed {
			return nil
		}
		if m.DeltaX == 0 && m.DeltaY == 0 {
			ptHit := e.view.HitTestPoint(m.X, m.Y)
			if consumed, _ := e.scrollbars.HandleMouseWithHit(m, ptHit.Scrollbar, ptHit.HasScrollbar, e.view.HitTestScrollbar, e.RenderObject); consumed {
				return nil
			}
			e.view.CacheHitTarget(m.X, m.Y, ptHit.Target)
			defer e.view.ClearHitCache()
		}
		return e.synthesizer.Process(m)
	case *backend.RawKeyEvent:
		return e.synthesizer.Process((*input.RawKey)(r))
	case *backend.RawBracketedPaste:
		return e.synthesizer.Process((*input.RawPaste)(r))
	case *backend.RawResizeEvent:
		return e.synthesizer.Process(&input.RawResize{Width: float32(r.Width), Height: float32(r.Height)})
	case *backend.RawFocusInEvent:
		return e.synthesizer.Process(&input.RawFocusIn{})
	case *backend.RawFocusOutEvent:
		return e.synthesizer.Process(&input.RawFocusOut{})
	case *backend.RawColorSchemeEvent:
		return e.synthesizer.Process((*input.RawColorScheme)(r))
	case *backend.RawProgramStatusSupportEvent:
		return []event.Event{terminal.NewProgramStatusSupportEvent()}
	case *backend.RawClipboardEvent:
		if (r.Selection == backend.SystemClipboard || r.Selection == backend.UnknownClipboard) && strings.TrimSpace(r.Content) != "" {
			return e.synthesizer.Process(&input.RawClipboard{Content: r.Content})
		}
	case *backend.RawOscEvent:
		const clipboardOSC = 52
		if r.Code != clipboardOSC {
			return nil
		}
		_, encoded, ok := strings.Cut(r.Data, ";")
		if !ok {
			return nil
		}
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil
		}
		return e.synthesizer.Process(&input.RawClipboard{Content: string(decoded)})
	}
	return nil
}
