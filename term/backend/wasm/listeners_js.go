//go:build js && wasm

package wasm

import (
	"syscall/js"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/term/backend"
)

var events = []string{
	"keydown",
	"mousedown",
	"mouseup",
	"mousemove",
	"mouseleave",
	"wheel",
	"focus",
	"blur",
	"paste",
	"selectstart",
}

func (b *Backend) bindListeners() {
	if q := b.schemeQuery; q.Truthy() &&
		q.Get("addEventListener").Type() == js.TypeFunction &&
		q.Get("removeEventListener").Type() == js.TypeFunction {
		fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.updateSchemeLocked(browserScheme(args[0]))
			return nil
		})
		q.Call("addEventListener", "change", fn)
		b.schemeListener = &fn
		b.updateSchemeLocked(browserScheme(q))
	}

	b.listeners = make(map[string]js.Func)
	for _, name := range events {
		fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
			e := args[0]
			if b.handleEvent(name, e) {
				e.Call("preventDefault")
			}
			return nil
		})
		b.listeners[name] = fn
		b.canvas.Call("addEventListener", name, fn, map[string]any{"passive": false})
	}

	if win := js.Global(); win.Get("addEventListener").Type() == js.TypeFunction {
		b.windowUp = js.FuncOf(func(_ js.Value, args []js.Value) any {
			if !b.mouseDown.CompareAndSwap(true, false) {
				return nil
			}
			e := args[0]
			mode := backend.MouseSupport(b.mode.Load())
			x, y := b.canvasPoint(e)
			in := DOMMouseInput{
				Type:    "mouseup",
				X:       x,
				Y:       y,
				Mod:     modifiers(e),
				Button:  e.Get("button").Int(),
				Buttons: e.Get("buttons").Int(),
			}
			if ev, ok := TranslateMouseEvent(in, b.renderer.metrics, mode); ok {
				b.post(ev)
			}
			return nil
		})
		win.Call("addEventListener", "mouseup", b.windowUp)
		b.hasWindowUp = true
	}
}

func (b *Backend) handleEvent(name string, e js.Value) bool {
	switch name {
	case "keydown":
		return b.handleKey(e)
	case "selectstart":
		return true
	case "focus":
		b.post(&backend.RawFocusEvent{Focused: true})
		return false
	case "blur":
		b.post(&backend.RawFocusEvent{Focused: false})
		return false
	case "paste":
		data := e.Get("clipboardData")
		if !data.Truthy() {
			return false
		}

		return b.post(&backend.RawPasteEvent{Text: data.Call("getData", "text/plain").String()})
	}

	mode := backend.MouseSupport(b.mode.Load())
	x, y := b.canvasPoint(e)
	if name == "wheel" {
		in := DOMWheelInput{
			X:      x,
			Y:      y,
			Mod:    modifiers(e),
			DeltaX: e.Get("deltaX").Float(),
			DeltaY: e.Get("deltaY").Float(),
		}
		ev, ok := TranslateWheelEvent(in, b.renderer.metrics, mode)
		return ok && b.post(ev)
	}

	switch name {
	case "mousedown":
		b.mouseDown.Store(true)
		b.focusCanvas()
	case "mouseup":
		b.mouseDown.Store(false)
	}

	in := DOMMouseInput{
		Type:    name,
		X:       x,
		Y:       y,
		Mod:     modifiers(e),
		Button:  e.Get("button").Int(),
		Buttons: e.Get("buttons").Int(),
	}
	ev, ok := TranslateMouseEvent(in, b.renderer.metrics, mode)
	posted := ok && b.post(ev)
	if name == "mousedown" {
		return true
	}
	return posted
}

func (b *Backend) focusCanvas() {
	doc := js.Global().Get("document")
	if doc.Truthy() && b.canvas.Equal(doc.Get("activeElement")) {
		return
	}

	if b.canvas.Get("focus").Type() == js.TypeFunction {
		b.canvas.Call("focus", map[string]any{"preventScroll": true})
	}
}

func (b *Backend) canvasPoint(e js.Value) (float64, float64) {
	if b.canvas.Get("getBoundingClientRect").Type() == js.TypeFunction &&
		e.Get("clientX").Type() == js.TypeNumber &&
		e.Get("clientY").Type() == js.TypeNumber {
		rect := b.canvas.Call("getBoundingClientRect")
		rectW := rect.Get("width").Float()
		rectH := rect.Get("height").Float()

		if rectW > 0 && rectH > 0 && b.renderer.cssWidth > 0 && b.renderer.cssHeight > 0 {
			x := (e.Get("clientX").Float() - rect.Get("left").Float()) * (b.renderer.cssWidth / rectW)
			y := (e.Get("clientY").Float() - rect.Get("top").Float()) * (b.renderer.cssHeight / rectH)
			return x, y
		}
	}

	return e.Get("offsetX").Float(), e.Get("offsetY").Float()
}

func (b *Backend) handleKey(e js.Value) bool {
	in := DOMKeyInput{Key: e.Get("key").String(), Code: e.Get("code").String(), Mod: modifiers(e), Repeat: e.Get("repeat").Bool()}
	ev, ok := TranslateKeyEvent(in)
	if !ok {
		return false
	}
	if ev.Code == key.KeyF5 || ev.Code == key.KeyF12 {
		return false
	}
	if ev.Mod&(key.ModMeta|key.ModCtrl) != 0 {
		switch ev.Code {
		case 'v', 'r':
			return false
		}
	}
	return b.post(ev)
}

func modifiers(e js.Value) key.Mod {
	var mod key.Mod
	if e.Get("ctrlKey").Bool() {
		mod |= key.ModCtrl
	}
	if e.Get("shiftKey").Bool() {
		mod |= key.ModShift
	}
	if e.Get("altKey").Bool() {
		mod |= key.ModAlt
	}
	if e.Get("metaKey").Bool() {
		mod |= key.ModMeta
	}
	return mod
}
