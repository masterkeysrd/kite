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
// Styles cannot query the scheme, so choose colors in the component from the
// returned value.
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
