package runtime

import (
	"encoding/base64"
	"strings"

	"github.com/masterkeysrd/kite/core/event"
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

// noteActivation records a key or pointer press as user activation of the
// terminal's clipboard.
func (e *Terminal) noteActivation(raw backend.RawEvent) {
	pressed := false

	switch r := raw.(type) {
	case *backend.RawKeyEvent:
		pressed = !r.Up
	case *backend.RawMouseEvent:
		pressed = r.Action == mouse.ActionDown
	}

	if pressed {
		e.clipboard.host.NotifyActivation()
	}
}

func (e *Terminal) processInput(raw backend.RawEvent) []input.Result {
	e.noteActivation(raw)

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
	case *backend.RawResizeEvent:
		return e.synthesizer.Process(&input.RawResize{Width: float32(r.Width), Height: float32(r.Height)})
	case *backend.RawFocusEvent:
		internaldom.SetDocumentFocus(e.document, r.Focused)
		if !r.Focused {
			e.drag.Cancel()
			e.syncDragGhost()
		}
		e.clipboard.host.SyncFocus(r.Focused)
		return e.synthesizer.Process((*input.RawFocus)(r))
	case *backend.RawColorSchemeEvent:
		return e.synthesizer.Process((*input.RawColorScheme)(r))
	case *backend.RawProgramStatusSupportEvent:
		return []input.Result{{Event: terminal.NewProgramStatusSupportEvent()}}
	}

	return nil
}

// handleClipboardInput runs the paste a terminal clipboard sample asks for
// and reports whether raw was such a sample. A bracketed paste is the whole
// clipboard. A clipboard report answers a pending read when one waits and is
// a paste otherwise.
func (e *Terminal) handleClipboardInput(raw backend.RawEvent) bool {
	switch r := raw.(type) {
	case *backend.RawPasteEvent:
		e.runClipboardAction(event.EventPaste, r.Text, true)
	case *backend.RawClipboardEvent:
		fromSystem := r.Selection == backend.SystemClipboard ||
			r.Selection == backend.UnknownClipboard
		if fromSystem && strings.TrimSpace(r.Content) != "" {
			e.clipboardReport(r.Content)
		}
	case *backend.RawOscEvent:
		if r.Code != clipboardOSC {
			return false
		}
		if text, ok := decodeClipboardOSC(r.Data); ok {
			e.clipboardReport(text)
		}
	default:
		return false
	}

	return true
}

// clipboardOSC is the OSC code of terminal clipboard reports.
const clipboardOSC = 52

// decodeClipboardOSC returns the text of an OSC 52 payload of the form
// "selection;base64".
func decodeClipboardOSC(data string) (string, bool) {
	_, encoded, ok := strings.Cut(data, ";")
	if !ok {
		return "", false
	}

	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", false
	}

	return string(decoded), true
}

// clipboardReport handles clipboard text the terminal sent. A pending read
// takes it; otherwise it counts as a clipboard change and a paste.
func (e *Terminal) clipboardReport(text string) {
	items := map[string][]byte{"text/plain": []byte(text)}
	if e.clipboard.resolvePending(items) {
		return
	}

	e.clipboard.received()
	e.clipboard.host.NotifyChange()
	e.runClipboardAction(event.EventPaste, text, true)
}

// runClipboardAction runs a trusted copy, cut or paste on the terminal loop.
// hasRaw marks text the terminal delivered as the clipboard.
func (e *Terminal) runClipboardAction(action event.EventType, raw string, hasRaw bool) {
	engine.RunClipboardAction(engine.ClipboardAction{
		Document:   e.document,
		Provider:   e.clipboard.provider,
		Loop:       e.scheduler,
		Queue:      &e.clipboard.queue,
		Type:       action,
		RawText:    raw,
		HasRawText: hasRaw,
		StyleOf:    e.copyStyler(),
		Selectable: e.copySelectable(),
		Changed:    e.clipboard.host.NotifyChange,
	})
}
