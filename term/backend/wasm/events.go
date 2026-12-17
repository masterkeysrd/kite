package wasm

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/term/backend"
)

// DOMKeyInput describes a browser keydown, including its physical code.
type DOMKeyInput struct {
	Key, Code string
	Mod       key.Mod
	Repeat    bool
}

var namedKeys = map[string]rune{
	"Enter": key.KeyEnter, "Backspace": key.KeyBackspace, "Delete": key.KeyDelete,
	"Tab": key.KeyTab, "Escape": key.KeyEscape, "Home": key.KeyHome, "End": key.KeyEnd,
	"ArrowUp": key.KeyUp, "ArrowDown": key.KeyDown, "ArrowLeft": key.KeyLeft, "ArrowRight": key.KeyRight,
	"PageUp": key.KeyPgUp, "PageDown": key.KeyPgDown,
	"F1": key.KeyF1, "F2": key.KeyF2, "F3": key.KeyF3, "F4": key.KeyF4,
	"F5": key.KeyF5, "F6": key.KeyF6, "F7": key.KeyF7, "F8": key.KeyF8,
	"F9": key.KeyF9, "F10": key.KeyF10, "F11": key.KeyF11, "F12": key.KeyF12,
}

// TranslateKeyEvent translates named keys and single printable characters.
func TranslateKeyEvent(in DOMKeyInput) (*backend.RawKeyEvent, bool) {
	k := key.Key{Mod: in.Mod, IsRepeat: in.Repeat}
	if code, ok := namedKeys[in.Key]; ok {
		k.Code = code
		return &backend.RawKeyEvent{Key: k}, true
	}

	r, size := utf8.DecodeRuneInString(in.Key)
	if size == 0 || size != len(in.Key) || !unicode.IsPrint(r) {
		return nil, false
	}

	k.Code = unicode.ToLower(r)
	if in.Mod&(key.ModCtrl|key.ModAlt|key.ModMeta) == 0 {
		k.Text = in.Key
	}
	if letter, ok := strings.CutPrefix(in.Code, "Key"); ok && len(letter) == 1 {
		k.BaseCode = unicode.ToLower(rune(letter[0]))
	}
	return &backend.RawKeyEvent{Key: k}, true
}

// CellMetrics describes the grid in canvas-local CSS pixels.
type CellMetrics struct {
	PaddingX, PaddingY    float64
	CellWidth, CellHeight float64
	Cols, Rows            int
}

// PixelToCell returns clamped coordinates and whether the point hits the grid.
func (m CellMetrics) PixelToCell(x, y float64) (col, row int, inside bool) {
	if m.CellWidth <= 0 || m.CellHeight <= 0 || m.Cols <= 0 || m.Rows <= 0 {
		return 0, 0, false
	}

	cx := math.Floor((x - m.PaddingX) / m.CellWidth)
	cy := math.Floor((y - m.PaddingY) / m.CellHeight)
	inside = cx >= 0 && cx < float64(m.Cols) && cy >= 0 && cy < float64(m.Rows)
	return int(max(0, min(cx, float64(m.Cols-1)))), int(max(0, min(cy, float64(m.Rows-1)))), inside
}

// DOMMouseInput describes a mouse event with local CSS coordinates and DOM button values.
type DOMMouseInput struct {
	Type            string
	X, Y            float64
	Button, Buttons int
	Mod             key.Mod
}

// TranslateMouseEvent maps button transitions and filters motion by tracking mode.
func TranslateMouseEvent(in DOMMouseInput, m CellMetrics, mode backend.MouseSupport) (*backend.RawMouseEvent, bool) {
	if mode == backend.MouseSupportNone {
		return nil, false
	}

	x, y, inside := m.PixelToCell(in.X, in.Y)
	out := &backend.RawMouseEvent{X: x, Y: y, Mod: in.Mod}
	switch in.Type {
	case "mouseleave", "mousemove":
		if mode == backend.MouseSupportClick {
			return nil, false
		}
		if mode == backend.MouseSupportDrag && in.Buttons == 0 {
			return nil, false
		}

		out.Action = event.MouseMove
		if !inside || in.Type == "mouseleave" {
			out.X, out.Y = -1, -1
		}
		switch {
		case in.Buttons&1 != 0:
			out.Button = event.ButtonLeft
		case in.Buttons&2 != 0:
			out.Button = event.ButtonRight
		case in.Buttons&4 != 0:
			out.Button = event.ButtonMiddle
		}
	case "mousedown", "mouseup":
		if in.Type == "mousedown" && !inside {
			return nil, false
		}
		buttons := [...]event.MouseButton{event.ButtonLeft, event.ButtonMiddle, event.ButtonRight}
		if in.Button < 0 || in.Button >= len(buttons) {
			return nil, false
		}

		if !inside {
			out.X, out.Y = -1, -1
		}
		out.Button = buttons[in.Button]
		if in.Type == "mouseup" {
			out.Action = event.MouseUp
		}
	default:
		return nil, false
	}
	return out, true
}

// DOMWheelInput describes a wheel gesture over the canvas.
type DOMWheelInput struct {
	X, Y, DeltaX, DeltaY float64
	Mod                  key.Mod
}

// TranslateWheelEvent converts each moving axis into a signed wheel tick.
func TranslateWheelEvent(in DOMWheelInput, m CellMetrics, mode backend.MouseSupport) (*backend.RawMouseEvent, bool) {
	if mode == backend.MouseSupportNone {
		return nil, false
	}

	x, y, inside := m.PixelToCell(in.X, in.Y)
	if !inside {
		return nil, false
	}
	if in.DeltaX == 0 && in.DeltaY == 0 {
		return nil, false
	}

	return &backend.RawMouseEvent{
		X: x, Y: y, Mod: in.Mod, Action: event.MouseWheel,
		DeltaX: tick(in.DeltaX), DeltaY: tick(in.DeltaY),
	}, true
}

func tick(delta float64) int {
	switch {
	case delta > 0:
		return 1
	case delta < 0:
		return -1
	default:
		return 0
	}
}
