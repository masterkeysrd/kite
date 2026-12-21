//go:build js && wasm

package web

import (
	"errors"
	"fmt"
	"slices"
	"syscall/js"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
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
	seeThrough         bool
	winID              backend.WindowID
	visible            bool
	visibility         js.Value
	transparency       float32
	in                 backend.Inbox
	done               chan struct{}
	cleanup            []func()
	ticks              browserTicks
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
	// mirror is the hidden ARIA DOM that exposes the accessibility tree.
	mirror ariaMirror
}

// Canvas selects the canvas element a window draws into. The zero value uses
// the first canvas of the page, or creates one when the page has none.
type Canvas struct {
	// ID is the id of an existing canvas element.
	ID string
	// New always creates a canvas appended to the page body, ignoring ID.
	New      bool
	occupied []*Window
}

func (c Canvas) nextSlot(doc js.Value) js.Value {
	slots := doc.Call("querySelectorAll", "canvas[data-kite-window]")
	for i := range slots.Length() {
		slot := slots.Index(i)
		if !slices.ContainsFunc(c.occupied, func(w *Window) bool {
			return w.canvas.Equal(slot)
		}) {
			return slot
		}
	}

	return js.Undefined()
}

// CreateWindow creates a canvas window that is not attached to an app.
func CreateWindow(opts backend.WindowOptions, choice Canvas) (*Window, error) {
	browser := js.Global().Get("window")
	doc := js.Global().Get("document")
	if !browser.Truthy() || !doc.Truthy() || !doc.Get("body").Truthy() {
		return nil, errors.New("web: browser document not ready")
	}
	var canvas js.Value
	switch {
	case choice.New:
	case len(choice.occupied) > 0:
		canvas = choice.nextSlot(doc)
	case choice.ID != "":
		canvas = doc.Call("getElementById", choice.ID)
		if !canvas.Truthy() {
			return nil, fmt.Errorf("web: canvas %q not found", choice.ID)
		}
	default:
		canvas = doc.Call("querySelector", "canvas")
	}
	initialTransparency := backend.ClampTransparency(opts.Transparency)
	w := &Window{
		browser:         browser,
		document:        doc,
		colorSchemePref: opts.ColorSchemePreference,
		winID:           backend.NewWindowID(),
		transparent:     opts.Backdrop == theme.BackdropTransparent,
		seeThrough:      opts.Backdrop == theme.BackdropTransparent,
		transparency:    initialTransparency,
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
		return nil, fmt.Errorf("web: %q is not a canvas", choice.ID)
	}

	w.canvas = canvas
	if w.transparency > 0 {
		initialCSS := canvas.Get("style")
		initialCSS.Set("opacity", formatWebOpacity(1-w.transparency))
		w.cleanup = append(w.cleanup, func() {
			initialCSS.Set("opacity", "")
		})
	}
	css := canvas.Get("style")
	for _, prop := range []string{
		"cursor", "outline", "contain", "containIntrinsicSize", "visibility",
	} {
		original := css.Get(prop)
		w.cleanup = append(w.cleanup, func() {
			css.Set(prop, original)
		})
	}
	intrinsicSize := fmt.Sprintf("%dpx %dpx", canvas.Get("width").Int(), canvas.Get("height").Int())
	w.visibility = css.Get("visibility")
	css.Set("visibility", "hidden")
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

	w.SetTitle(opts.Title)
	w.frame = js.FuncOf(func(js.Value, []js.Value) any {
		w.pending = false
		w.measure()
		if w.Visible() {
			w.ticks.Fire()
		}
		return nil
	})

	w.measure()
	w.listen(doc, "fullscreenchange", func(js.Value) { w.reportState() })
	w.listen(doc, "visibilitychange", func(js.Value) { w.reportOcclusion() })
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

	watchMedia := func() {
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
				w.emit(&backend.RawThemeEvent{Theme: t})
			})
		}
		if w.reducedMotionQuery.Truthy() {
			w.listen(w.reducedMotionQuery, "change", func(e js.Value) {
				t := w.Theme()
				if e.Truthy() && e.Get("matches").Type() == js.TypeBoolean {
					t.ReducedMotion = e.Get("matches").Bool()
				}
				w.emit(&backend.RawThemeEvent{Theme: t})
			})
		}
		if w.highContrastQuery.Truthy() {
			w.listen(w.highContrastQuery, "change", func(e js.Value) {
				t := w.Theme()
				if e.Truthy() && e.Get("matches").Type() == js.TypeBoolean {
					t.HighContrast = e.Get("matches").Bool()
				}
				w.emit(&backend.RawThemeEvent{Theme: t})
			})
		}
		if w.reducedTransQuery.Truthy() {
			w.listen(w.reducedTransQuery, "change", func(e js.Value) {
				t := w.Theme()
				if e.Truthy() && e.Get("matches").Type() == js.TypeBoolean {
					t.ReducedTransparency = e.Get("matches").Bool()
				}
				w.emit(&backend.RawThemeEvent{Theme: t})
			})
		}
	}

	if browser.Get("matchMedia").Type() == js.TypeFunction {
		watchMedia()
	}
	w.bindInput()
	w.bindDrops()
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
	w.emit(&backend.RawResizeEvent{Width: width, Height: height, Scale: scale})
}

// Size returns the canvas size last measured. It runs on the platform thread.
func (w *Window) Size() (float32, float32, float32) {
	return w.width, w.height, w.scale
}

// NativeSurface returns the window's canvas element.
func (w *Window) NativeSurface() handle.Surface {
	return handle.Canvas{Element: w.canvas}
}

func (w *Window) SetTitle(title string) {
	w.document.Set("title", title)
}

func (w *Window) SetCursor(shape backend.Cursor) {
	shapes := [...]string{
		backend.CursorDefault:    "default",
		backend.CursorPointer:    "pointer",
		backend.CursorText:       "text",
		backend.CursorNotAllowed: "not-allowed",
		backend.CursorGrab:       "grab",
		backend.CursorResizeEW:   "ew-resize",
		backend.CursorResizeNS:   "ns-resize",
	}
	if int(shape) >= len(shapes) {
		shape = backend.CursorDefault
	}
	w.canvas.Get("style").Set("cursor", shapes[shape])
}

func queryMatches(query js.Value) bool {
	return query.Truthy() && query.Get("matches").Truthy()
}

func browserScheme(query js.Value) theme.Scheme {
	if !query.Truthy() {
		return theme.SchemeUnknown
	}
	if query.Get("matches").Truthy() {
		return theme.SchemeDark
	}

	return theme.SchemeLight
}

func (w *Window) ColorScheme() theme.Scheme {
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

// ID returns the window's identity within the backend.
func (w *Window) ID() backend.WindowID { return w.winID }

// Show reveals the canvas. Every canvas window starts hidden.
func (w *Window) Show() {
	if w.closed || w.visible {
		return
	}
	w.visible = true
	w.canvas.Get("style").Set("visibility", w.visibility)
	w.emit(&backend.RawVisibilityEvent{Visible: true})
	w.Wake()
}

// Hide hides the canvas without removing it from the page.
func (w *Window) Hide() {
	if w.closed || !w.visible {
		return
	}
	w.visible = false
	w.canvas.Get("style").Set("visibility", "hidden")
	w.emit(&backend.RawVisibilityEvent{Visible: false})
}

// Visible reports whether the canvas is shown.
func (w *Window) Visible() bool { return w.visible && !w.closed }

// Display reports false: a page cannot know its monitor.
func (w *Window) Display() (backend.DisplayInfo, bool) { return backend.DisplayInfo{}, false }

// HasOverlayControls reports false: a canvas has no native window controls.
func (w *Window) HasOverlayControls() bool { return false }

// ControlsOnLeft reports false: a canvas has no native window controls.
func (w *Window) ControlsOnLeft() bool { return false }

// SafeInset returns the zero value: a canvas has no native chrome.
func (w *Window) SafeInset() geom.Edges { return geom.Edges{} }

// BackdropActive reports whether the canvas is see-through: only
// [theme.BackdropTransparent], which needs an alpha canvas from creation.
func (w *Window) BackdropActive() bool {
	return w.seeThrough
}

// SetBackdrop reports whether the canvas is see-through afterwards. Browsers
// have no material backdrops, and the canvas alpha is fixed when the window is
// created with [theme.BackdropTransparent].
func (w *Window) SetBackdrop(b theme.Backdrop) bool {
	w.seeThrough = b == theme.BackdropTransparent && w.transparent
	return w.seeThrough
}

// NeedsAlphaSurface reports whether the canvas was created with an alpha
// channel.
func (w *Window) NeedsAlphaSurface() bool {
	return w.transparent
}

// SetTransparency fades the whole window via the canvas CSS opacity. It
// returns true when the browser applied the fade natively, or false when the
// canvas is unavailable.
func (w *Window) SetTransparency(transparency float32) bool {
	transparency = backend.ClampTransparency(transparency)
	w.transparency = transparency
	if !w.canvas.Truthy() {
		return false
	}
	w.canvas.Get("style").Set("opacity", formatWebOpacity(1-transparency))
	return true
}

// Transparency reports the current whole-window transparency in [0, 1].
func (w *Window) Transparency() float32 {
	return w.transparency
}

// Emit posts raw to the window's inbox. The window wrapper reports finished
// frames through it.
func (w *Window) Emit(raw backend.RawEvent) { w.emit(raw) }

// SetFullscreen leaves browser-controlled fullscreen unchanged.
func (*Window) SetFullscreen(bool) {}

// Maximize cannot change a browser tab's size.
func (*Window) Maximize() {}

// Minimize cannot iconify a browser tab.
func (*Window) Minimize() {}

// Restore cannot restore a browser tab.
func (*Window) Restore() {}

func (w *Window) reportState() {
	doc := w.canvas.Get("ownerDocument")
	var flags backend.DisplayFlags
	if doc.Get("fullscreenElement").Equal(w.canvas) {
		flags |= backend.DisplayFullscreen
	}
	w.emit(&backend.RawWindowStateEvent{State: backend.DisplayStateOf(flags)})
}

func (w *Window) reportOcclusion() {
	hidden := w.canvas.Get("ownerDocument").Get("hidden").Truthy()
	w.emit(&backend.RawOcclusionEvent{Occluded: hidden})
}

func (w *Window) emit(raw backend.RawEvent) {
	if w.in != nil {
		w.in.Post(raw)
	}
}

func (w *Window) Wake() {
	if w.closed || w.pending {
		return
	}
	w.pending = true
	w.frameID = w.browser.Call("requestAnimationFrame", w.frame).Int()
}

func (w *Window) Close() {
	if w.closed {
		return
	}
	w.closed = true
	w.ticks.Stop()
	if w.pending {
		w.browser.Call("cancelAnimationFrame", w.frameID)
	}
	w.frame.Release()
	w.closeAccessibility()
	for _, cleanup := range slices.Backward(w.cleanup) {
		cleanup()
	}
	w.cleanup = nil
	w.in = nil
	close(w.done)
}

// SetIMECaretRect positions the browser's input context in viewport CSS pixels.
func (w *Window) SetIMECaretRect(c backend.IMECaret) {
	style := w.textarea.Get("style")
	if !c.Active {
		style.Set("left", "-10000px")

		return
	}
	bounds := w.canvas.Call("getBoundingClientRect")
	x := bounds.Get("left").Float() + float64(c.Rect.Origin.X)
	y := bounds.Get("top").Float() + float64(c.Rect.Origin.Y)
	style.Set("left", fmt.Sprintf("%gpx", x))
	style.Set("top", fmt.Sprintf("%gpx", y))
	style.Set("height", fmt.Sprintf("%gpx", c.Rect.Size.Height))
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
