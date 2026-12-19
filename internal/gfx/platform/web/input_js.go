//go:build js && wasm

package web

import (
	"syscall/js"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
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
		w.emit(&backend.RawFocusEvent{Focused: true})
	})
	var composing bool
	w.listen(w.textarea, "blur", func(js.Value) {
		composing = false
		w.emit(&backend.RawFocusEvent{Focused: false})
	})
	for _, target := range []js.Value{w.canvas, w.textarea} {
		for _, name := range []string{"keydown", "keyup"} {
			w.listen(target, name, func(e js.Value) {
				keyName := e.Get("key").String()
				owned := composing || e.Get("isComposing").Truthy() || keyName == "Process" ||
					e.Get("keyCode").Equal(js.ValueOf(229))
				raw := translateKey(
					keyName,
					e.Get("code").String(),
					eventModifiers(e),
					e.Get("repeat").Truthy(),
					name == "keyup",
				)
				if owned {
					if raw == nil {
						raw = &backend.RawKeyEvent{Up: name == "keyup"}
						raw.Mod = eventModifiers(e)
					}
					raw.IsComposing = true
					w.emit(raw)

					return
				}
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
	for name, phase := range map[string]backend.CompositionPhase{
		"compositionstart":  backend.CompositionStart,
		"compositionupdate": backend.CompositionUpdate,
		"compositionend":    backend.CompositionEnd,
	} {
		w.listen(w.textarea, name, func(e js.Value) {
			var text string
			if data := e.Get("data"); data.Truthy() {
				text = data.String()
			}
			composing = phase != backend.CompositionEnd
			w.emit(composition(phase, text))
			if !composing {
				w.textarea.Set("value", "")
			}
		})
	}
	w.listen(w.textarea, "beforeinput", func(e js.Value) {
		plain := e.Get("inputType").String() == "insertText"
		if composing || e.Get("isComposing").Truthy() || !plain {
			return
		}
		if data := e.Get("data"); data.Truthy() {
			e.Call("preventDefault")
			w.emit(&backend.RawKeyEvent{Key: key.Key{Text: data.String()}})
		}
	})
	w.listen(w.canvas, "contextmenu", func(e js.Value) {
		e.Call("preventDefault")
	})
	for _, binding := range mouseBindings {
		w.listen(w.canvas, binding.name, func(e js.Value) {
			raw := &backend.RawMouseEvent{
				Action: binding.action,
				X:      float32(e.Get("offsetX").Float()),
				Y:      float32(e.Get("offsetY").Float()),
				Mod:    eventModifiers(e),
			}
			switch raw.Action {
			case mouse.ActionWheel:
				raw.DeltaX = float32(e.Get("deltaX").Float())
				raw.DeltaY = float32(e.Get("deltaY").Float())
				e.Call("preventDefault")
			case mouse.ActionMove:
				buttons := e.Get("buttons").Int()
				switch {
				case buttons&1 != 0:
					raw.Button = mouse.ButtonLeft
				case buttons&2 != 0:
					raw.Button = mouse.ButtonRight
				case buttons&4 != 0:
					raw.Button = mouse.ButtonMiddle
				}
			default:
				raw.Button = mouseButton(e.Get("button").Int())
				if raw.Button == mouse.ButtonNone {
					return
				}

				if raw.Action == mouse.ActionDown {
					e.Call("preventDefault")
					focus()
				}
			}
			w.emit(raw)
		})
	}
}
