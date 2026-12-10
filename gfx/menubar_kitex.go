package gfx

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	"github.com/masterkeysrd/kite/kitex"
)

// KitexMenuBarRenderer is the Kitex twin of [chrome.MenuBarRenderer]: Bar
// draws the strip and BarItem draws one top-level entry. Embed
// [DefaultKitexMenuBarRenderer] and override only the method that should
// differ. Wrap it with [KitexMenuBar] to pass it where a
// [chrome.MenuBarRenderer] is expected. Every bar and every entry is its own
// Kitex root, so hooks inside renderers are safe.
type KitexMenuBarRenderer interface {
	// Bar draws the strip. Build entries with [MenuBarItems].
	Bar(p chrome.MenuBarProps) kitex.Node
	// BarItem draws one entry.
	BarItem(p chrome.MenuBarItemProps) kitex.Node
}

// KitexMenuBar adapts a [KitexMenuBarRenderer] to the imperative
// [chrome.MenuBarRenderer]. The adapter holds r, so it stays comparable and
// can be used in props.
func KitexMenuBar(r KitexMenuBarRenderer) chrome.MenuBarRenderer {
	return &kitexMenuBarAdapter{r: r}
}

type kitexMenuBarAdapter struct {
	r KitexMenuBarRenderer
}

var _ chrome.MenuBarRenderer = (*kitexMenuBarAdapter)(nil)

func (a *kitexMenuBarAdapter) CreateBar(p chrome.MenuBarProps) dom.Element {
	host := adapterHost(p.Env.Document)
	Render(a.r.Bar(p), host)
	return host
}

func (a *kitexMenuBarAdapter) UpdateBar(el dom.Element, p chrome.MenuBarProps) {
	Render(a.r.Bar(p), el)
}

func (a *kitexMenuBarAdapter) CreateBarItem(p chrome.MenuBarItemProps) dom.Element {
	host := adapterHost(p.Env.Document)
	host.SetStyle(style.S().Display(style.DisplayFlex).Flex(0, 0, style.Auto))
	Render(a.r.BarItem(p), host)
	return host
}

func (a *kitexMenuBarAdapter) UpdateBarItem(el dom.Element, p chrome.MenuBarItemProps) {
	Render(a.r.BarItem(p), el)
}

// DefaultKitexMenuBarRenderer is Kite's built-in menu bar look as a
// [KitexMenuBarRenderer]. Its Bar builds entries through the bar controller,
// so overriding only BarItem changes the entries of the default bar.
type DefaultKitexMenuBarRenderer struct{}

var _ KitexMenuBarRenderer = (*DefaultKitexMenuBarRenderer)(nil)

// Bar draws the strip: a row holding one entry per item.
func (*DefaultKitexMenuBarRenderer) Bar(p chrome.MenuBarProps) kitex.Node {
	return View(ViewProps{
		ID:    "kite-menubar",
		Role:  "menubar",
		Style: chrome.DefaultMenuBarStyle(p),
	},
		MenuBarItems(p),
	)
}

// BarItem draws one entry, or a separator for separator items.
func (*DefaultKitexMenuBarRenderer) BarItem(p chrome.MenuBarItemProps) kitex.Node {
	if p.Item.Kind == menu.KindSeparator {
		pal := menuOverlayThemeFor(p.Env.Traits, p.Env.Theme, p.Env.BackdropActive)
		return View(ViewProps{
			Role: "separator",
			Style: style.S().
				Width(style.Px(1)).
				Height(style.Px(16)).
				Margin(0, 4).
				Background(pal.DividerBg),
		})
	}
	return View(ViewProps{Style: chrome.DefaultMenuBarItemStyle(p)},
		Text(TextProps{Style: style.S().WhiteSpace(style.WhiteSpaceNoWrap)},
			kitex.Text(p.Label),
		),
	)
}

type menuBarItemsProps struct {
	Controller chrome.MenuBarController
	Count      int
}

// MenuBarItems renders the entries of a bar inside a Kitex bar. Each entry is
// built by the bar controller of p, so it uses the renderer the app passed and
// is bound to the controller's dropdown, hover and keyboard handling.
func MenuBarItems(p chrome.MenuBarProps) kitex.Node {
	return menuBarItems.Props(menuBarItemsProps{Controller: p.Controller, Count: len(p.Items)})
}

var menuBarItems = kitex.FC("MenuBarItems", func(p menuBarItemsProps) kitex.Node {
	return kitex.Map(make([]struct{}, p.Count), func(_ struct{}, i int) kitex.Node {
		return menuBarEntry.Props(menuBarEntryProps{Controller: p.Controller, Index: i})
	})
})

type menuBarEntryProps struct {
	Controller chrome.MenuBarController
	Index      int
}

var menuBarEntry = kitex.FC("MenuBarEntry", func(p menuBarEntryProps) kitex.Node {
	host := kitex.UseRef[*element.ViewElement](nil)
	kitex.UseLayoutEffectCleanup(func() func() {
		parent := host.Current
		if parent == nil {
			return func() {}
		}
		entry := p.Controller.CreateBarItem(p.Index)
		if entry == nil {
			return func() {}
		}
		parent.AppendChild(entry)
		return func() { parent.RemoveChild(entry) }
	}, p.Controller, p.Index)
	return View(ViewProps{
		Style: style.S().Display(style.DisplayFlex).Flex(0, 0, style.Auto),
		Ref: refCallback(func(n kitex.HostNode) {
			if v, ok := n.(*element.ViewElement); ok {
				host.Current = v
			}
		}),
	})
})

// KitexMenuButtonRenderer is the Kitex twin of [chrome.MenuButtonRenderer]:
// Button draws the compact trigger. Embed [DefaultKitexMenuButtonRenderer]
// and override only what should differ. Wrap it with [KitexMenuButton] to pass
// it where a [chrome.MenuButtonRenderer] is expected.
type KitexMenuButtonRenderer interface {
	// Button draws the button.
	Button(p chrome.MenuButtonProps) kitex.Node
}

// KitexMenuButton adapts a [KitexMenuButtonRenderer] to the imperative
// [chrome.MenuButtonRenderer]. The adapter holds r, so it stays comparable
// and can be used in props.
func KitexMenuButton(r KitexMenuButtonRenderer) chrome.MenuButtonRenderer {
	return &kitexMenuButtonAdapter{r: r}
}

type kitexMenuButtonAdapter struct {
	r KitexMenuButtonRenderer
}

var _ chrome.MenuButtonRenderer = (*kitexMenuButtonAdapter)(nil)

func (a *kitexMenuButtonAdapter) CreateButton(p chrome.MenuButtonProps) dom.Element {
	host := adapterHost(p.Env.Document)
	host.SetStyle(style.S().Display(style.DisplayFlex).Flex(0, 0, style.Auto))
	Render(a.r.Button(p), host)
	return host
}

func (a *kitexMenuButtonAdapter) UpdateButton(el dom.Element, p chrome.MenuButtonProps) {
	Render(a.r.Button(p), el)
}

// DefaultKitexMenuButtonRenderer is Kite's built-in menu button look as a
// [KitexMenuButtonRenderer].
type DefaultKitexMenuButtonRenderer struct{}

var _ KitexMenuButtonRenderer = (*DefaultKitexMenuButtonRenderer)(nil)

// Button draws the button: the icon (or a hamburger glyph) and the label.
func (*DefaultKitexMenuButtonRenderer) Button(p chrome.MenuButtonProps) kitex.Node {
	pal := menuOverlayThemeFor(p.Env.Traits, p.Env.Theme, p.Env.BackdropActive)
	glyph := p.Icon
	size := pal.IconSize
	if glyph == nil && p.Label == "" {
		ink := pal.Text
		if p.Env.Traits.TranslucentToolbarInk {
			ink.A = 210
		}
		glyph = shell.TintHamburger(ink)
		size = 16
	}
	return Button(ButtonProps{ID: "kite-menubutton", Style: chrome.DefaultMenuButtonStyle(p)},
		kitex.If(glyph != nil, func() kitex.Node {
			return Image(ImageProps{
				Source: glyph,
				Style:  style.S().Width(style.Px(size)).Height(style.Px(size)),
			})
		}),
		kitex.If(p.Label != "", func() kitex.Node { return kitex.Text(p.Label) }),
	)
}
