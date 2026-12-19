package devtools

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/composition"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/gfx/backend"
	gfxruntime "github.com/masterkeysrd/kite/internal/gfx/runtime"
	termruntime "github.com/masterkeysrd/kite/internal/term/runtime"
	tb "github.com/masterkeysrd/kite/term/backend"
)

const (
	// A synthetic gesture may request a single, double or triple click.
	maxClickCount = 3
	// Kite assigns consecutive codes to F1 through F35.
	maxFunctionKey = 35
)

// InputDispatchKeyEvent forwards a press or release to the host.
func (call *rpcCall) InputDispatchKeyEvent(
	params kdp.InputDispatchKeyEventParams,
	done func(kdp.InputDispatchKeyEventResult),
) {
	stroke := key.Key{
		Code: keyCode(params.Key),
		Text: params.Text,
		Mod:  key.Mod(params.Modifiers),
	}

	validType := params.Type == "down" || params.Type == "up"
	if stroke.Code == 0 || stroke.Mod >= key.ModScrollLock<<1 || !validType {
		call.invalid()

		return
	}

	switch engine := call.eng.(type) {
	case *gfxruntime.Window:
		engine.HandleBackendInput(&backend.RawKeyEvent{Key: stroke, Up: params.Type == "up"})
	case *termruntime.Terminal:
		engine.ProcessRawEvent(&tb.RawKeyEvent{Key: stroke, Up: params.Type == "up"})
	default:
		call.unsupported()

		return
	}

	done(kdp.InputDispatchKeyEventResult{})
}

// InputInsertText types text without a physical key code.
func (call *rpcCall) InputInsertText(
	params kdp.InputInsertTextParams,
	done func(kdp.InputInsertTextResult),
) {
	if params.Text == "" {
		call.invalid()

		return
	}

	// Inserted text is typing (emoji picker, dictation), never a paste: paste
	// listeners must not run, matching how platforms report such insertions.
	switch engine := call.eng.(type) {
	case *gfxruntime.Window:
		engine.HandleBackendInput(&backend.RawKeyEvent{Key: key.Key{Text: params.Text}})
	case *termruntime.Terminal:
		engine.ProcessRawEvent(&tb.RawKeyEvent{Key: key.Key{Text: params.Text}})
	default:
		call.unsupported()

		return
	}

	done(kdp.InputInsertTextResult{})
}

// InputDispatchMouseEvent expands clicks into raw transitions on the loop.
func (call *rpcCall) InputDispatchMouseEvent(
	params kdp.InputDispatchMouseEventParams,
	done func(kdp.InputDispatchMouseEventResult),
) {
	button, valid := map[string]mouse.Button{
		"":       mouse.ButtonNone,
		"none":   mouse.ButtonNone,
		"left":   mouse.ButtonLeft,
		"middle": mouse.ButtonMiddle,
		"right":  mouse.ButtonRight,
	}[params.Button]

	actions := map[string][]mouse.Action{
		"down":  {mouse.ActionDown},
		"up":    {mouse.ActionUp},
		"move":  {mouse.ActionMove},
		"wheel": {mouse.ActionWheel},
		"click": {mouse.ActionDown, mouse.ActionUp},
	}[params.Type]

	validCount := params.ClickCount >= 0 && params.ClickCount <= maxClickCount
	if !valid || len(actions) == 0 || !validCount {
		call.invalid()

		return
	}

	if params.Button == "" && params.Type != "move" && params.Type != "wheel" {
		button = mouse.ButtonLeft
	}

	count := 1
	if params.Type == "click" {
		count = max(1, params.ClickCount)
	}

	for range count {
		for _, action := range actions {
			if call.ctx.Err() != nil || !call.sendMouse(params, button, action) {
				return
			}
		}
	}

	done(kdp.InputDispatchMouseEventResult{})
}

// InputSetComposition delivers one validated IME transition to a GFX surface.
func (call *rpcCall) InputSetComposition(
	params kdp.InputSetCompositionParams,
	done func(kdp.InputSetCompositionResult),
) {
	window, ok := call.eng.(*gfxruntime.Window)
	if !ok {
		call.unsupported()

		return
	}

	raw := compositionEvent(params)
	if raw == nil {
		call.invalid()

		return
	}

	window.HandleBackendInput(raw)
	done(kdp.InputSetCompositionResult{})
}

// sendMouse preserves logical points on GFX and uses whole cells on terminals.
func (call *rpcCall) sendMouse(
	params kdp.InputDispatchMouseEventParams,
	button mouse.Button,
	action mouse.Action,
) bool {
	switch engine := call.eng.(type) {
	case *gfxruntime.Window:
		engine.HandleBackendInput(&backend.RawMouseEvent{
			X:      params.X,
			Y:      params.Y,
			Action: action,
			Button: button,
			DeltaX: params.DeltaX,
			DeltaY: params.DeltaY,
		})

	case *termruntime.Terminal:
		engine.ProcessRawEvent(&tb.RawMouseEvent{
			X:      int(params.X),
			Y:      int(params.Y),
			Action: action,
			Button: button,
			DeltaX: int(params.DeltaX),
			DeltaY: int(params.DeltaY),
		})

	default:
		call.unsupported()

		return false
	}

	return true
}

// compositionEvent rejects invalid phases and offsets inside UTF-8 sequences.
func compositionEvent(params kdp.InputSetCompositionParams) *backend.RawCompositionEvent {
	phase, ok := map[string]backend.CompositionPhase{
		"start":  backend.CompositionStart,
		"update": backend.CompositionUpdate,
		"end":    backend.CompositionEnd,
	}[params.Phase]

	boundary := func(offset int) bool {
		text := params.Preedit
		if offset == len(text) {
			return true
		}

		return offset >= 0 && offset < len(text) && utf8.RuneStart(text[offset])
	}

	if !ok || !boundary(params.Cursor) {
		return nil
	}

	raw := &backend.RawCompositionEvent{
		Phase:   phase,
		Preedit: params.Preedit,
		Cursor:  params.Cursor,
		Commit:  params.Commit,
	}

	for _, clause := range params.Clauses {
		kind := composition.ClauseKind(clause.Kind)
		validRange := boundary(clause.Start) && boundary(clause.End) && clause.Start <= clause.End
		if !validRange || kind > composition.ClauseTarget {
			return nil
		}

		segment := composition.Clause{
			Start: clause.Start,
			End:   clause.End,
			Kind:  kind,
		}
		raw.Clauses = append(raw.Clauses, segment)
	}

	return raw
}

// keyCode accepts one Unicode character or a case-insensitive logical key name.
func keyCode(name string) rune {
	if code, size := utf8.DecodeRuneInString(name); size > 0 && size == len(name) {
		return code
	}

	name = strings.ToLower(name)
	if strings.HasPrefix(name, "f") {
		number, err := strconv.Atoi(name[1:])
		if err == nil && number >= 1 && number <= maxFunctionKey {
			return key.KeyF1 + rune(number-1)
		}
	}

	return map[string]rune{
		"enter":     key.KeyEnter,
		"tab":       key.KeyTab,
		"backspace": key.KeyBackspace,
		"escape":    key.KeyEscape,
		"space":     key.KeySpace,
		"up":        key.KeyUp,
		"down":      key.KeyDown,
		"left":      key.KeyLeft,
		"right":     key.KeyRight,
		"home":      key.KeyHome,
		"end":       key.KeyEnd,
		"insert":    key.KeyInsert,
		"delete":    key.KeyDelete,
		"pageup":    key.KeyPgUp,
		"pagedown":  key.KeyPgDown,
	}[strings.TrimPrefix(name, "arrow")]
}
