package gfx

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/kitex"
)

// UseDocument returns a function that resolves the document the component is
// rendered into. The function returns nil until the component is mounted, so
// call it from effects and event handlers rather than during render.
func UseDocument() func() dom.Document {
	get := kitex.UseHostResolver()
	return func() dom.Document {
		if h, ok := get().(interface{ Document() dom.Document }); ok {
			return h.Document()
		}
		return nil
	}
}

type schemeHost interface {
	ColorScheme() event.ColorScheme
}

func currentScheme(doc dom.Document) ColorScheme {
	if doc == nil {
		return ColorSchemeUnknown
	}
	if h, ok := dom.HostAs[schemeHost](doc); ok {
		return h.ColorScheme()
	}
	return ColorSchemeUnknown
}

// UseColorScheme returns the host's effective color scheme and re-renders the
// component whenever the active light/dark appearance changes. It returns
// ColorSchemeUnknown when the host reports no preference.
//
// When only styling changes between schemes, prefer declarative
// [style.Style.Media] rules with [style.Q]().Dark() / Light() so elements
// adapt without re-rendering components.
func UseColorScheme() ColorScheme {
	getDoc := UseDocument()
	scheme, setScheme := kitex.UseState(currentScheme(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(event.EventColorSchemeChange, func(ev event.Event) {
			if change, ok := ev.(*event.ColorSchemeEvent); ok {
				setScheme(change.Scheme)
			}
		})
		if s := currentScheme(doc); s != scheme() {
			setScheme(s)
		}
		return sub.Cancel
	})
	return scheme()
}

func currentViewport(doc dom.Document) Size {
	if doc == nil {
		return Size{}
	}
	if view := doc.DefaultView(); view != nil {
		return view.ViewportSize()
	}
	return Size{}
}

// UseViewport returns the current viewport dimensions in logical pixels and
// re-renders the component whenever the window or host surface is resized.
//
// When only styling changes across breakpoints, prefer declarative
// [style.Style.Media] rules so layout and paint adapt without re-rendering
// components.
func UseViewport() Size {
	getDoc := UseDocument()
	size, setSize := kitex.UseState(currentViewport(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(event.EventResize, func(ev event.Event) {
			if view := doc.DefaultView(); view != nil {
				setSize(view.ViewportSize())
				return
			}
			if resize, ok := ev.(*event.ResizeEvent); ok {
				setSize(Size{Width: resize.Width, Height: resize.Height})
			}
		})
		if cur := currentViewport(doc); cur != size() {
			setSize(cur)
		}
		return sub.Cancel
	})
	return size()
}

// UseWindowSize returns the current window content dimensions in logical pixels
// and re-renders the component whenever the window is resized. It is an alias
// for [UseViewport].
func UseWindowSize() Size {
	return UseViewport()
}

type themeStateHost interface {
	Theme() theme.Theme
}

func currentTheme(doc dom.Document) Theme {
	if doc == nil {
		return Theme{}
	}
	if h, ok := dom.HostAs[themeStateHost](doc); ok {
		return h.Theme()
	}
	return Theme{SystemScheme: currentScheme(doc)}.Normalized()
}

// UseTheme returns the host's current resolved [Theme] (system scheme, app
// preference, effective scheme, OS accent color, reduced-motion, and
// high-contrast flags) and re-renders whenever any theme property changes.
func UseTheme() Theme {
	getDoc := UseDocument()
	cur, setCur := kitex.UseState(currentTheme(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(event.EventThemeChange, func(ev event.Event) {
			if change, ok := ev.(*theme.ChangeEvent); ok {
				setCur(change.Theme)
			}
		})
		if t := currentTheme(doc); !t.Equal(cur()) {
			setCur(t)
		}
		return sub.Cancel
	})
	return cur()
}

type backdropStateHost interface {
	BackdropActive() bool
}

type effectiveBackdropHost interface {
	EffectiveBackdrop() theme.Backdrop
}

func currentBackdropActive(doc dom.Document) bool {
	if doc == nil {
		return false
	}
	if h, ok := dom.HostAs[backdropStateHost](doc); ok {
		return h.BackdropActive()
	}
	return false
}

func currentBackdrop(doc dom.Document) Backdrop {
	if doc == nil {
		return BackdropNone
	}
	if h, ok := dom.HostAs[effectiveBackdropHost](doc); ok {
		return h.EffectiveBackdrop()
	}
	return BackdropNone
}

// UseBackdrop returns the host window or panel's currently active native
// [Backdrop] material ([BackdropNone] when opaque or unsupported), and
// re-renders whenever the active backdrop or material changes.
func UseBackdrop() Backdrop {
	getDoc := UseDocument()
	cur, setCur := kitex.UseState(currentBackdrop(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(event.EventBackdropChange, func(ev event.Event) {
			if change, ok := ev.(*theme.BackdropEvent); ok {
				setCur(change.Backdrop)
			}
		})
		if b := currentBackdrop(doc); b != cur() {
			setCur(b)
		}
		return sub.Cancel
	})
	return cur()
}

// UseBackdropActive reports whether the host window or panel currently has an
// active native translucent backdrop (e.g. macOS vibrancy, Win11 Mica/Acrylic,
// KDE Wayland blur), and re-renders whenever that activation state changes.
func UseBackdropActive() bool {
	getDoc := UseDocument()
	active, setActive := kitex.UseState(currentBackdropActive(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(event.EventBackdropChange, func(ev event.Event) {
			if change, ok := ev.(*theme.BackdropEvent); ok {
				setActive(change.Active)
			}
		})
		if cur := currentBackdropActive(doc); cur != active() {
			setActive(cur)
		}
		return sub.Cancel
	})
	return active()
}

type clipboardHost interface {
	Clipboard() Clipboard
}

func currentClipboard(doc dom.Document) Clipboard {
	if doc == nil {
		return nil
	}
	if h, ok := dom.HostAs[clipboardHost](doc); ok {
		return h.Clipboard()
	}
	return nil
}

// UseClipboard returns the [Clipboard] provider installed on the host engine,
// or nil when none is configured.
func UseClipboard() Clipboard {
	getDoc := UseDocument()
	cur, setCur := kitex.UseState(currentClipboard(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		next := currentClipboard(getDoc())
		if (next == nil) != (cur() == nil) {
			setCur(next)
		}
		return nil
	})
	return cur()
}

type traitsHost interface {
	Traits() platform.Traits
}

func currentTraits(doc dom.Document) platform.Traits {
	if doc != nil {
		if h, ok := dom.HostAs[traitsHost](doc); ok {
			return h.Traits()
		}
	}
	return defaultTraits()
}

// UseTraits returns the host engine's [platform.Traits] conventions (shortcut
// style, titlebar chrome, menu overlay look, and OS shell behaviours). Traits
// are fixed per engine, so the value never changes across re-renders.
func UseTraits() platform.Traits {
	return currentTraits(UseDocument()())
}
