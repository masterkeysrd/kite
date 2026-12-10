package gfx

import (
	"image"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// docWindow returns a [chrome.Window] for the document the component renders
// into.
func docWindow(getDoc func() dom.Document) chrome.Window {
	return chrome.InDocument(getDoc())
}

// MenuBarProps configures the [MenuBar] component.
type MenuBarProps struct {
	// ID is the wrapper element's ID.
	ID string
	// Menu is the menu whose top-level items the bar shows.
	Menu menu.Menu
	// Renderer draws the bar. Nil uses the built-in look.
	Renderer chrome.MenuBarRenderer
	// MenuRenderer draws the dropdowns. Nil uses the built-in look.
	MenuRenderer chrome.MenuRenderer
	// Placement is where dropdowns open relative to their entry.
	Placement chrome.Placement
	// Style styles the wrapper element.
	Style style.Style
}

// MenuBar shows the top-level items of Menu as a menu bar. It is
// [chrome.NewMenuBar] in a wrapper element: a plain widget for any menu that
// never touches the OS menu bar. Use [AppMenu] for the window's application
// menu.
var MenuBar = kitex.FC("MenuBar", func(p MenuBarProps) kitex.Node {
	getDoc := UseDocument()
	wrapper := kitex.UseRef[*element.ViewElement](nil)
	bar := kitex.UseRef[*chrome.MenuBar](nil)
	kitex.UseLayoutEffectCleanup(func() func() {
		host := wrapper.Current
		if host == nil {
			return func() {}
		}
		b := chrome.NewMenuBar(docWindow(getDoc), p.Menu, chrome.MenuBarOptions{
			Renderer:  p.Renderer,
			Menu:      p.MenuRenderer,
			Placement: p.Placement,
		})
		if p.ID != "" {
			b.Element().SetID(p.ID)
		}
		bar.Current = b
		host.AppendChild(b.Element())
		return func() {
			b.Detach()
			host.RemoveChild(b.Element())
			bar.Current = nil
		}
	}, p.Renderer, p.MenuRenderer, p.Placement)
	shown := kitex.UseRef(p.Menu)
	kitex.UseLayoutEffectEveryRender(func() {
		if bar.Current != nil && !shown.Current.EqualStructure(p.Menu) {
			shown.Current = p.Menu
			bar.Current.SetMenu(p.Menu)
		}
	})
	return View(ViewProps{
		Style: style.S().Display(style.DisplayFlex).Width(style.Pct(100)).Merge(p.Style),
		Ref: refCallback(func(n kitex.HostNode) {
			if v, ok := n.(*element.ViewElement); ok {
				wrapper.Current = v
			}
		}),
	})
})

// MenuButtonProps configures the [MenuButton] component.
type MenuButtonProps struct {
	// ID is the wrapper element's ID.
	ID string
	// Menu is the menu the button opens.
	Menu menu.Menu
	// Icon is the button's image. Nil shows the default glyph.
	Icon image.Image
	// Label is text shown in the button.
	Label string
	// Placement is where the menu opens relative to the button.
	Placement chrome.Placement
	// Renderer draws the button. Nil uses the built-in look.
	Renderer chrome.MenuButtonRenderer
	// MenuRenderer draws the dropdown. Nil uses the built-in look.
	MenuRenderer chrome.MenuRenderer
	// Style styles the wrapper element.
	Style style.Style
}

// MenuButton is a compact button that opens Menu. It is
// [chrome.NewMenuButton] in a wrapper element: a plain widget for any menu
// that never touches the OS menu bar. Use [AppMenu] for the window's
// application menu. Presses stop propagating, so a button inside a [TitleBar]
// never starts a window drag.
var MenuButton = kitex.FC("MenuButton", func(p MenuButtonProps) kitex.Node {
	getDoc := UseDocument()
	wrapper := kitex.UseRef[*element.ViewElement](nil)
	btn := kitex.UseRef[*chrome.MenuButton](nil)
	opts := chrome.MenuButtonOptions{
		Icon:      p.Icon,
		Label:     p.Label,
		Placement: p.Placement,
		Renderer:  p.Renderer,
		Menu:      p.MenuRenderer,
	}
	kitex.UseLayoutEffectCleanup(func() func() {
		host := wrapper.Current
		if host == nil {
			return func() {}
		}
		b := chrome.NewMenuButton(docWindow(getDoc), p.Menu, opts)
		if p.ID != "" {
			b.Element().SetID(p.ID)
		}
		btn.Current = b
		host.AppendChild(b.Element())
		return func() {
			b.Detach()
			host.RemoveChild(b.Element())
			btn.Current = nil
		}
	}, p.Renderer, p.MenuRenderer)
	kitex.UseLayoutEffectEveryRender(func() {
		if btn.Current != nil {
			btn.Current.SetMenu(p.Menu)
			btn.Current.SetOptions(opts)
		}
	})
	return View(ViewProps{
		Style: style.S().
			Display(style.DisplayFlex).
			Flex(0, 0, style.Auto).
			Merge(p.Style),
		Ref: refCallback(func(n kitex.HostNode) {
			if v, ok := n.(*element.ViewElement); ok {
				wrapper.Current = v
			}
		}),
	})
})

// AppMenuProps mirrors [chrome.AppMenuOptions].
type AppMenuProps struct {
	// Form is the shape of the slot. Nil means chrome.AutoForm{}.
	Form chrome.AppMenuForm
	// Menu draws the dropdowns of every form. Nil uses the built-in look.
	Menu chrome.MenuRenderer
}

// AppMenu is the slot that shows the window's registered application menu
// where Kite handles it, and renders nothing when the OS menu bar shows it.
// It is [chrome.NewAppMenu] in a wrapper element. Place it where the menu
// should go: at the top of the window, or in a titlebar slot.
var AppMenu = kitex.FC("AppMenu", func(p AppMenuProps) kitex.Node {
	getDoc := UseDocument()
	wrapper := kitex.UseRef[*element.ViewElement](nil)
	kitex.UseLayoutEffectCleanup(func() func() {
		host := wrapper.Current
		if host == nil {
			return func() {}
		}
		slot := chrome.NewAppMenu(docWindow(getDoc), chrome.AppMenuOptions{
			Form: p.Form,
			Menu: p.Menu,
		})
		host.AppendChild(slot.Element())
		slot.Attach()
		return func() {
			slot.Detach()
			host.RemoveChild(slot.Element())
		}
	}, p.Form, p.Menu)
	return View(ViewProps{
		Style: style.S().Display(style.DisplayFlex),
		Ref: refCallback(func(n kitex.HostNode) {
			if v, ok := n.(*element.ViewElement); ok {
				wrapper.Current = v
			}
		}),
	})
})
