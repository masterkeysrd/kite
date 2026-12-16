package host

import (
	"encoding/base64"
	"strings"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/engine"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/term/backend"
)

func classify(raw backend.RawEvent) engine.InputKey {
	switch r := raw.(type) {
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

func release(raw backend.RawEvent) {
	if m, ok := raw.(*backend.RawMouseEvent); ok {
		backend.ReleaseRawMouseEvent(m)
	}
}

func (e *Terminal) wheel(_ engine.InputKey, raw []backend.RawEvent) backend.RawEvent {
	last := &e.wheelSum
	*last = *raw[len(raw)-1].(*backend.RawMouseEvent)
	last.DeltaX, last.DeltaY = 0, 0
	for _, sample := range raw {
		m := sample.(*backend.RawMouseEvent)
		last.DeltaX += m.DeltaX
		last.DeltaY += m.DeltaY
	}
	return last
}

func (e *Terminal) processInput(raw backend.RawEvent) []event.Event {
	switch r := raw.(type) {
	case *backend.RawMouseEvent:
		m := &input.RawMouse{
			X: float32(r.X), Y: float32(r.Y),
			DeltaX: float32(r.DeltaX), DeltaY: float32(r.DeltaY),
			Button: r.Button, Up: r.Up, Move: r.Move, Mod: r.Mod,
		}
		if consumed, _ := e.scrollbars.HandleActiveDrag(
			m, e.layout.HitTestScrollbar, e.RenderObject,
		); consumed {
			return nil
		}
		if m.DeltaX == 0 && m.DeltaY == 0 {
			ptHit := e.layout.HitTestPoint(m.X, m.Y)
			if consumed, _ := e.scrollbars.HandleMouseWithHit(
				m, ptHit.Scrollbar, ptHit.HasScrollbar, e.layout.HitTestScrollbar, e.RenderObject,
			); consumed {
				return nil
			}
			e.layout.CacheHitTarget(m.X, m.Y, ptHit.Target)
			defer e.layout.ClearHitCache()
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
