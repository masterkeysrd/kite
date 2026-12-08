package gfx

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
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

// UseColorScheme returns the host's preferred color scheme and re-renders the
// component whenever the user switches between light and dark mode. It returns
// ColorSchemeUnknown when the host reports no preference.
//
// When only styling changes between schemes, prefer declarative
// [style.Style.Media] rules with [style.Query]().ColorScheme(...) so elements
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
