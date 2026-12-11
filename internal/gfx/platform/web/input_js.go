//go:build js && wasm

package web

import (
	"syscall/js"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func eventModifiers(e js.Value) key.Mod {
	return modifiers(
		e.Get("shiftKey").Truthy(),
		e.Get("ctrlKey").Truthy(),
		e.Get("altKey").Truthy(),
		e.Get("metaKey").Truthy(),
	)
}

func (w *Window) bindInput() {
	focus := func() {
		w.textarea.Call("focus", map[string]any{"preventScroll": true})
	}
	w.listen(w.canvas, "focus", func(js.Value) {
		focus()
	})
	w.listen(w.textarea, "focus", func(js.Value) {
		w.emit(&backend.RawFocusInEvent{})
	})
	w.listen(w.textarea, "blur", func(js.Value) {
		w.emit(&backend.RawFocusOutEvent{})
	})
	for _, target := range []js.Value{w.canvas, w.textarea} {
		for _, name := range []string{"keydown", "keyup"} {
			w.listen(target, name, func(e js.Value) {
				if e.Get("isComposing").Truthy() {
					return
				}
				raw := translateKey(
					e.Get("key").String(),
					e.Get("code").String(),
					eventModifiers(e),
					e.Get("repeat").Truthy(),
					name == "keyup",
				)
				if raw == nil {
					return
				}
				if raw.Mod&(key.ModCtrl|key.ModMeta) != 0 && raw.Code == 'v' {
					return
				}
				e.Call("preventDefault")
				w.emit(raw)
			})
		}
		w.listen(target, "paste", func(e js.Value) {
			data := e.Get("clipboardData")
			if !data.Truthy() {
				return
			}
			e.Call("preventDefault")
			w.emit(&backend.RawPasteEvent{Text: data.Call("getData", "text/plain").String()})
		})
	}
	w.listen(w.textarea, "compositionend", func(e js.Value) {
		if text := e.Get("data"); text.Truthy() {
			w.emit(&backend.RawPasteEvent{Text: text.String()})
		}
		w.textarea.Set("value", "")
	})
	for _, name := range []string{"mousedown", "mouseup", "mousemove", "wheel"} {
		w.listen(w.canvas, name, func(e js.Value) {
			raw := &backend.RawMouseEvent{
				X:   float32(e.Get("offsetX").Float()),
				Y:   float32(e.Get("offsetY").Float()),
				Mod: eventModifiers(e),
			}
			switch name {
			case "wheel":
				raw.DeltaX = float32(e.Get("deltaX").Float())
				raw.DeltaY = float32(e.Get("deltaY").Float())
				e.Call("preventDefault")
			case "mousemove":
				raw.Move = true
				buttons := e.Get("buttons").Int()
				switch {
				case buttons&1 != 0:
					raw.Button = event.ButtonLeft
				case buttons&2 != 0:
					raw.Button = event.ButtonRight
				case buttons&4 != 0:
					raw.Button = event.ButtonMiddle
				}
			default:
				raw.Button = mouseButton(e.Get("button").Int())
				if raw.Button == event.ButtonNone {
					return
				}
				raw.Up = name == "mouseup"
				if !raw.Up {
					e.Call("preventDefault")
					focus()
				}
			}
			w.emit(raw)
		})
	}
}
