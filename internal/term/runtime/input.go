package runtime

import (
	"encoding/base64"
	"strings"

	"github.com/masterkeysrd/kite/core/mouse"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/engine"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/term/backend"
)

// Dispatch translates a terminal sample on the document loop.
func (e *Terminal) Dispatch(raw backend.RawEvent) { e.processRawEvent(raw) }

// Classify identifies a terminal sample stream on any goroutine.
func (*Terminal) Classify(raw backend.RawEvent) engine.InputKey {
	switch r := raw.(type) {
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

// Release returns a dispatched mouse sample to its pool.
func (*Terminal) Release(raw backend.RawEvent) {
	if m, ok := raw.(*backend.RawMouseEvent); ok {
		backend.ReleaseRawMouseEvent(m)
	}
}

// Coalesce sums wheel deltas without changing the original samples.
func (e *Terminal) Coalesce(_ engine.InputKey, raw []backend.RawEvent) backend.RawEvent {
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

func (e *Terminal) processInput(raw backend.RawEvent) []input.Result {
	switch r := raw.(type) {
	case *backend.RawMouseEvent:
		m := &input.RawMouse{
			X: float32(r.X), Y: float32(r.Y),
			DeltaX: float32(r.DeltaX), DeltaY: float32(r.DeltaY),
			Button: r.Button, Action: r.Action, Mod: r.Mod,
		}
		if consumed, _ := e.scrollbars.HandleActiveDrag(
			m, e.layout.HitTestScrollbar, e.RenderObject,
		); consumed {
			return nil
		}
		if m.Action != mouse.ActionWheel {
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
		return e.synthesizer.Process(&input.RawKey{Key: r.Key, Up: r.Up})
	case *backend.RawPasteEvent:
		return e.synthesizer.Process((*input.RawPaste)(r))
	case *backend.RawResizeEvent:
		return e.synthesizer.Process(&input.RawResize{Width: float32(r.Width), Height: float32(r.Height)})
	case *backend.RawFocusEvent:
		internaldom.SetDocumentFocus(e.document, r.Focused)
		return e.synthesizer.Process((*input.RawFocus)(r))
	case *backend.RawColorSchemeEvent:
		return e.synthesizer.Process((*input.RawColorScheme)(r))
	case *backend.RawProgramStatusSupportEvent:
		return []input.Result{{Event: terminal.NewProgramStatusSupportEvent()}}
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
