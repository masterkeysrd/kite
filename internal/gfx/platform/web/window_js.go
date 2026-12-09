//go:build js && wasm

package web

import (
	"errors"
	"fmt"
	"slices"
	"syscall/js"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/style"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
	"github.com/masterkeysrd/kite/internal/gpu/webgl"
)

type Window struct {
	browser            js.Value
	document           js.Value
	canvas             js.Value
	textarea           js.Value
	schemeQuery        js.Value
	reducedMotionQuery js.Value
	highContrastQuery  js.Value
	reducedTransQuery  js.Value
	colorSchemePref    theme.Preference
	transparent        bool
	opacity            float32
	handle             uintptr
	handler            contract.Handler
	done               chan struct{}
	cleanup            []func()
	frame              js.Func
	pending            bool
	frameID            int
	closed             bool
	width              float32
	height             float32
	scale              float32
	// devicePx is the canvas's exact size in device pixels as reported by a
	// ResizeObserver, valid once devicePxKnown is set. Unlike clientWidth it is
	// not rounded to whole CSS pixels, so the backing store always matches the
	// pixels the browser composites and the canvas is never resampled.
	devicePx      [2]float64
	devicePxKnown bool
}

var (
	_ contract.Window                   = (*Window)(nil)
	_ contract.ThemeTarget              = (*Window)(nil)
	_ contract.BackdropTarget           = (*Window)(nil)
	_ contract.TransparentSurfaceTarget = (*Window)(nil)
	_ contract.OpacityTarget            = (*Window)(nil)
)

func OpenWindow(opts contract.WindowOptions) (*Window, error) {
	browser := js.Global().Get("window")
	doc := js.Global().Get("document")
	if !browser.Truthy() || !doc.Truthy() || !doc.Get("body").Truthy() {
		return nil, errors.New("web: browser document not ready")
	}
	var canvas js.Value
	if opts.CanvasID != "" {
		canvas = doc.Call("getElementById", opts.CanvasID)
		if !canvas.Truthy() {
			return nil, fmt.Errorf("web: canvas %q not found", opts.CanvasID)
		}
	} else {
		canvas = doc.Call("querySelector", "canvas")
	}
	initialOpacity := opts.Opacity
	if initialOpacity <= 0 {
		initialOpacity = 1
	}
	w := &Window{
		browser:         browser,
		document:        doc,
		colorSchemePref: opts.ColorSchemePreference,
		transparent:     opts.Transparent,
		opacity:         initialOpacity,
		done:            make(chan struct{}),
	}
	if !canvas.Truthy() {
		canvas = doc.Call("createElement", "canvas")
		canvas.Get("style").Set("width", fmt.Sprintf("%gpx", opts.Width))
		canvas.Get("style").Set("height", fmt.Sprintf("%gpx", opts.Height))
		canvas.Get("style").Set("maxWidth", "100%")
		canvas.Get("style").Set("display", "block")
		doc.Get("body").Call("appendChild", canvas)
		w.cleanup = append(w.cleanup, func() {
			canvas.Call("remove")
		})
	} else if canvas.Get("getContext").Type() != js.TypeFunction {
		return nil, fmt.Errorf("web: %q is not a canvas", opts.CanvasID)
	}

	w.canvas = canvas
	if w.transparent {
		webgl.SetCanvasTransparent(w.handle)
	}
	if w.opacity < 1 {
		initialCSS := canvas.Get("style")
		initialCSS.Set("opacity", formatWebOpacity(w.opacity))
		w.cleanup = append(w.cleanup, func() {
			initialCSS.Set("opacity", "")
		})
	}
	css := canvas.Get("style")
	for _, prop := range []string{"cursor", "outline", "contain", "containIntrinsicSize"} {
		original := css.Get(prop)
		w.cleanup = append(w.cleanup, func() {
			css.Set(prop, original)
		})
	}
	intrinsicSize := fmt.Sprintf("%dpx %dpx", canvas.Get("width").Int(), canvas.Get("height").Int())
	css.Set("containIntrinsicSize", intrinsicSize)
	css.Set("contain", "size")
	css.Set("outline", "none")
	tabIndex := canvas.Call("getAttribute", "tabindex")
	w.cleanup = append(w.cleanup, func() {
		if tabIndex.IsNull() {
			canvas.Call("removeAttribute", "tabindex")
		} else {
			canvas.Call("setAttribute", "tabindex", tabIndex)
		}
	})
	canvas.Set("tabIndex", 0)

	w.textarea = createIMETextArea(doc)
	doc.Get("body").Call("appendChild", w.textarea)
	w.cleanup = append(w.cleanup, func() {
		w.textarea.Call("remove")
	})

	w.handle = webgl.RegisterCanvas(canvas)
	w.SetTitle(opts.Title)
	w.frame = js.FuncOf(func(js.Value, []js.Value) any {
		w.pending = false
		w.measure()
		if !w.closed && w.handler.OnFrame != nil {
			w.handler.OnFrame()
		}
		return nil
	})

	w.measure()
	w.listen(browser, "resize", func(js.Value) {
		w.measure()
	})
	if ctor := browser.Get("ResizeObserver"); ctor.Type() == js.TypeFunction {
		exact := supportsDevicePixelBox(browser)
		cb := js.FuncOf(func(_ js.Value, args []js.Value) any {
			if exact && len(args) > 0 {
				w.recordDevicePixels(args[0])
			}
			w.measure()
			return nil
		})
		observer := ctor.New(cb)
		if exact {
			observer.Call("observe", canvas, map[string]any{"box": "device-pixel-content-box"})
		} else {
			observer.Call("observe", canvas)
		}
		w.cleanup = append(w.cleanup, func() {
			observer.Call("disconnect")
			cb.Release()
		})
	}
	if browser.Get("matchMedia").Type() == js.TypeFunction {
		w.schemeQuery = browser.Call("matchMedia", "(prefers-color-scheme: dark)")
		w.reducedMotionQuery = browser.Call("matchMedia", "(prefers-reduced-motion: reduce)")
		w.highContrastQuery = browser.Call("matchMedia", "(prefers-contrast: more)")
		w.reducedTransQuery = browser.Call("matchMedia", "(prefers-reduced-transparency: reduce)")
		if w.schemeQuery.Truthy() {
			w.listen(w.schemeQuery, "change", func(e js.Value) {
				t := w.Theme()
				if e.Truthy() && e.Get("matches").Type() == js.TypeBoolean {
					if e.Get("matches").Bool() {
						t.SystemScheme = theme.SchemeDark
					} else {
						t.SystemScheme = theme.SchemeLight
					}
					t = t.Normalized()
				}
				w.emit(&input.RawTheme{Theme: t})
			})
		}
		if w.reducedMotionQuery.Truthy() {
			w.listen(w.reducedMotionQuery, "change", func(e js.Value) {
				t := w.Theme()
				if e.Truthy() && e.Get("matches").Type() == js.TypeBoolean {
					t.ReducedMotion = e.Get("matches").Bool()
				}
				w.emit(&input.RawTheme{Theme: t})
			})
		}
		if w.highContrastQuery.Truthy() {
			w.listen(w.highContrastQuery, "change", func(e js.Value) {
				t := w.Theme()
				if e.Truthy() && e.Get("matches").Type() == js.TypeBoolean {
					t.HighContrast = e.Get("matches").Bool()
				}
				w.emit(&input.RawTheme{Theme: t})
			})
		}
		if w.reducedTransQuery.Truthy() {
			w.listen(w.reducedTransQuery, "change", func(e js.Value) {
				t := w.Theme()
				if e.Truthy() && e.Get("matches").Type() == js.TypeBoolean {
					t.ReducedTransparency = e.Get("matches").Bool()
				}
				w.emit(&input.RawTheme{Theme: t})
			})
		}
	}
	w.bindInput()
	return w, nil
}

func (w *Window) listen(target js.Value, name string, handle func(js.Value)) {
	cb := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if !w.closed {
			handle(args[0])
		}
		return nil
	})
	target.Call("addEventListener", name, cb, map[string]any{"passive": false})
	w.cleanup = append(w.cleanup, func() {
		target.Call("removeEventListener", name, cb)
		cb.Release()
	})
}

// supportsDevicePixelBox reports whether ResizeObserver entries expose
// devicePixelContentBoxSize. The property is probed with Reflect.has because
// reading an accessor on the prototype itself throws.
func supportsDevicePixelBox(browser js.Value) bool {
	entry := browser.Get("ResizeObserverEntry")
	reflect := js.Global().Get("Reflect")
	if !entry.Truthy() || !reflect.Truthy() {
		return false
	}
	return reflect.Call("has", entry.Get("prototype"), "devicePixelContentBoxSize").Bool()
}

func (w *Window) recordDevicePixels(entries js.Value) {
	if entries.Get("length").Int() == 0 {
		return
	}
	sizes := entries.Index(0).Get("devicePixelContentBoxSize")
	if !sizes.Truthy() || sizes.Get("length").Int() == 0 {
		return
	}
	size := sizes.Index(0)
	w.devicePx = [2]float64{size.Get("inlineSize").Float(), size.Get("blockSize").Float()}
	w.devicePxKnown = true
}

func (w *Window) measure() {
	width := float32(w.canvas.Get("clientWidth").Float())
	height := float32(w.canvas.Get("clientHeight").Float())
	scale := float32(1)
	if value := w.browser.Get("devicePixelRatio"); value.Type() == js.TypeNumber && value.Float() > 0 {
		scale = float32(value.Float())
	}
	if w.devicePxKnown {
		width, height = float32(w.devicePx[0])/scale, float32(w.devicePx[1])/scale
	}
	if width == w.width && height == w.height && scale == w.scale {
		return
	}
	w.width, w.height, w.scale = width, height, scale
	if w.handler.OnResize != nil {
		w.handler.OnResize(width, height, scale)
	}
}

func (w *Window) Size() (float32, float32, float32) {
	return w.width, w.height, w.scale
}

func (w *Window) SurfaceHandle() uintptr {
	return w.handle
}

func (w *Window) SetTitle(title string) {
	w.document.Set("title", title)
}

func (w *Window) SetCursor(shape style.CursorShape) {
	shapes := [...]string{
		style.CursorDefault:    "default",
		style.CursorPointer:    "pointer",
		style.CursorText:       "text",
		style.CursorNotAllowed: "not-allowed",
		style.CursorGrab:       "grab",
		style.CursorResizeEW:   "ew-resize",
		style.CursorResizeNS:   "ns-resize",
	}
	if int(shape) >= len(shapes) {
		shape = style.CursorDefault
	}
	w.canvas.Get("style").Set("cursor", shapes[shape])
}

func queryMatches(query js.Value) bool {
	return query.Truthy() && query.Get("matches").Truthy()
}

func browserScheme(query js.Value) event.ColorScheme {
	if !query.Truthy() {
		return event.ColorSchemeUnknown
	}
	if query.Get("matches").Truthy() {
		return event.ColorSchemeDark
	}
	return event.ColorSchemeLight
}

func (w *Window) ColorScheme() event.ColorScheme {
	return w.Theme().Scheme
}

func (w *Window) Theme() theme.Theme {
	return theme.Theme{
		SystemScheme:        browserScheme(w.schemeQuery),
		Preference:          w.colorSchemePref,
		ReducedMotion:       queryMatches(w.reducedMotionQuery),
		HighContrast:        queryMatches(w.highContrastQuery),
		ReducedTransparency: queryMatches(w.reducedTransQuery),
	}.Normalized()
}

func (w *Window) SetColorSchemePreference(pref theme.Preference) {
	w.colorSchemePref = pref
}

func (w *Window) BackdropActive() bool {
	return false
}

func (w *Window) SetBackdrop(theme.Backdrop) bool {
	return false
}

func (w *Window) TransparentSurface() bool {
	return w.transparent
}

// SetOpacity adjusts whole-window opacity via the canvas CSS opacity. It
// returns true when the browser applied the opacity natively, or false when
// the canvas is unavailable.
func (w *Window) SetOpacity(opacity float32) bool {
	if opacity != opacity {
		opacity = 1
	}
	if opacity < 0 {
		opacity = 0
	}
	if opacity > 1 {
		opacity = 1
	}
	w.opacity = opacity
	if !w.canvas.Truthy() {
		return false
	}
	w.canvas.Get("style").Set("opacity", formatWebOpacity(opacity))
	return true
}

// Opacity reports the current whole-window opacity in [0, 1].
func (w *Window) Opacity() float32 {
	return w.opacity
}

func (w *Window) emit(raw input.RawInput) {
	if w.handler.OnInput != nil {
		w.handler.OnInput(raw)
	}
}

func (w *Window) Wake() {
	if w.closed || w.pending {
		return
	}
	w.pending = true
	w.frameID = w.browser.Call("requestAnimationFrame", w.frame).Int()
}

func (w *Window) Run(handler contract.Handler) error {
	w.handler = handler
	w.Wake()
	<-w.done
	return nil
}

func (w *Window) Close() {
	if w.closed {
		return
	}
	w.closed = true
	if w.pending {
		w.browser.Call("cancelAnimationFrame", w.frameID)
	}
	w.frame.Release()
	for _, cleanup := range slices.Backward(w.cleanup) {
		cleanup()
	}
	w.cleanup = nil
	w.handler = contract.Handler{}
	webgl.UnregisterCanvas(w.handle)
	close(w.done)
}

func createIMETextArea(doc js.Value) js.Value {
	ta := doc.Call("createElement", "textarea")
	ta.Set("tabIndex", -1)
	if ta.Get("setAttribute").Type() == js.TypeFunction {
		ta.Call("setAttribute", "aria-hidden", "true")
		ta.Call("setAttribute", "spellcheck", "false")
		ta.Call("setAttribute", "autocomplete", "off")
		ta.Call("setAttribute", "autocorrect", "off")
		ta.Call("setAttribute", "autocapitalize", "off")
		ta.Call("setAttribute", "data-gramm", "false")
		ta.Call("setAttribute", "data-gramm_editor", "false")
		ta.Call("setAttribute", "data-enable-grammarly", "false")
	}
	ta.Get("style").Set("cssText", `
position: fixed;
left: -10000px;
top: 0;
width: 1px;
height: 1px;
opacity: 0;
`)
	return ta
}
