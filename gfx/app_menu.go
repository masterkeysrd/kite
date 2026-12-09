package gfx

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/kitex"
)

// AppMenuPreference controls how a window presents its registered AppMenu.
type AppMenuPreference uint8

const (
	// AppMenuAuto lets the OS global menu bar host the AppMenu where available
	// (macOS NSMenu, KDE Global Menu) and leaves it for in-window rendering
	// (gfx.MenuBar or gfx.MenuButton) elsewhere.
	AppMenuAuto AppMenuPreference = iota
	// AppMenuNative prefers the OS global menu bar where available.
	AppMenuNative
	// AppMenuCustom suppresses OS global menu bar hosting (clearing the OS
	// bar while keeping registered shortcuts active) so the app renders its
	// AppMenu in-window via gfx.MenuBar or gfx.MenuButton.
	AppMenuCustom
)

// SetAppMenuPreference updates eng's runtime [AppMenuPreference].
// [AppMenuCustom] suppresses OS global menu bar hosting (clearing the OS bar
// while keeping the registered menu and its compiled shortcuts active) so the
// app renders its AppMenu in-window via [MenuBar] or [MenuButton].
func SetAppMenuPreference(eng *Engine, p AppMenuPreference) {
	if eng == nil {
		return
	}
	engine.SetAppMenuCustom(eng, p == AppMenuCustom)
}

// resolveEngineAppMenu returns the engine's registered application menu from
// doc's host, or the zero menu when doc has no engine host.
func resolveEngineAppMenu(doc dom.Document) menu.Menu {
	if doc == nil {
		return menu.Menu{}
	}
	if eng, ok := dom.HostAs[*Engine](doc); ok {
		return eng.AppMenu()
	}
	return menu.Menu{}
}

// useEngineAppMenu returns the engine's registered application menu and
// re-renders the component whenever the menu changes via [Engine.SetAppMenu],
// so in-window [MenuBar] and [MenuButton] components stay in sync with the
// registered AppMenu in every hosting mode.
func useEngineAppMenu() menu.Menu {
	getDoc := UseDocument()
	m, setM := kitex.UseState(resolveEngineAppMenu(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(engine.EventAppMenuChange, func(event.Event) {
			setM(resolveEngineAppMenu(doc))
		})
		if cur := resolveEngineAppMenu(doc); !cur.EqualStructure(m()) {
			setM(cur)
		}
		return sub.Cancel
	})
	return m()
}
