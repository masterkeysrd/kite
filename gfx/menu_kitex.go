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

// ContextMenuOptions configure how a context menu opens and looks. It is
// [chrome.ContextMenuOptions].
type ContextMenuOptions = chrome.ContextMenuOptions

// KitexMenuRenderer is the Kitex twin of [chrome.MenuRenderer]: Face draws one
// menu level and Item draws one row. Embed [DefaultKitexMenuRenderer] and
// override only the method that should differ. Wrap it with [KitexMenu] to
// pass it where a [chrome.MenuRenderer] is expected.
//
// Every face and every row is rendered into its own Kitex root, so hooks
// inside renderers are safe.
type KitexMenuRenderer interface {
	// Face draws one whole level. Build rows with [MenuRows].
	Face(p chrome.MenuFaceProps) kitex.Node
	// Item draws one row.
	Item(p chrome.MenuItemProps) kitex.Node
}

// KitexMenu adapts a [KitexMenuRenderer] to the imperative
// [chrome.MenuRenderer]. The adapter holds r, so it stays comparable and can
// be used in props.
func KitexMenu(r KitexMenuRenderer) chrome.MenuRenderer {
	return &kitexMenuAdapter{r: r}
}

type kitexMenuAdapter struct {
	r KitexMenuRenderer
}

var _ chrome.MenuRenderer = (*kitexMenuAdapter)(nil)

func adapterHost(doc dom.Document) *element.ViewElement {
	host := element.NewView(doc)
	host.SetStyle(style.S().Display(style.DisplayBlock))
	return host
}

func (a *kitexMenuAdapter) CreateFace(p chrome.MenuFaceProps) dom.Element {
	host := adapterHost(p.Env.Document)
	Render(a.r.Face(p), host)
	return host
}

func (a *kitexMenuAdapter) UpdateFace(el dom.Element, p chrome.MenuFaceProps) {
	Render(a.r.Face(p), el)
}

func (a *kitexMenuAdapter) CreateItem(p chrome.MenuItemProps) dom.Element {
	host := adapterHost(p.Env.Document)
	Render(a.r.Item(p), host)
	return host
}

func (a *kitexMenuAdapter) UpdateItem(el dom.Element, p chrome.MenuItemProps) {
	Render(a.r.Item(p), el)
}

// DefaultKitexMenuRenderer is Kite's built-in menu look as a
// [KitexMenuRenderer]. Embed it and override only some methods; its Face
// builds rows through the menu controller, so overriding only Item changes
// the rows of the default face.
type DefaultKitexMenuRenderer struct{}

var _ KitexMenuRenderer = (*DefaultKitexMenuRenderer)(nil)

// Face draws a level: a column holding one row per item.
func (*DefaultKitexMenuRenderer) Face(p chrome.MenuFaceProps) kitex.Node {
	return View(ViewProps{Role: "menu", Style: chrome.DefaultMenuFaceStyle(p)},
		MenuRows(p),
	)
}

// Item draws a row, or a separator for separator items.
func (*DefaultKitexMenuRenderer) Item(p chrome.MenuItemProps) kitex.Node {
	if p.Item.Kind == menu.KindSeparator {
		return View(ViewProps{Role: "separator", Style: chrome.DefaultMenuSeparatorStyle(p)})
	}
	pal := menuOverlayThemeFor(p.Env.Traits, p.Env.Theme, p.Env.BackdropActive)
	return View(ViewProps{Style: chrome.DefaultMenuItemStyle(p)},
		defaultKitexRowLeft(p, pal),
		menuRowRight.Props(menuRowRightProps{
			Item:     p.Item,
			Shortcut: p.Shortcut,
			Columns:  p.Columns,
			Palette:  pal,
		}),
	)
}

type menuRowRightProps struct {
	Item     menu.Item
	Shortcut string
	Columns  chrome.MenuColumns
	Palette  menuOverlayPalette
}

var menuRowRight = kitex.FC("MenuRowRight", func(p menuRowRightProps) kitex.Node {
	pal := p.Palette
	isSubmenu := p.Item.Kind == menu.KindSubmenu
	shortcut := p.Shortcut
	if isSubmenu {
		shortcut = ""
	}
	chevron := Image(ImageProps{
		Source: menuChevronIcon(p.Item.Disabled, pal),
		Style:  style.S().Width(style.Px(11)).Height(style.Px(11)),
	})
	shortcutText := Text(
		TextProps{Style: style.S().Color(pal.ShortcutInk).FontSize(12)},
		kitex.Text(shortcut),
	)
	split := pal.SeparateChevronCol && (p.Columns.ShortcutWidth > 0 || p.Columns.Submenus)
	slot := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter)
	return kitex.IfElse(
		split,
		View(ViewProps{Style: slot.Gap(10)},
			kitex.If(p.Columns.ShortcutWidth > 0, func() kitex.Node {
				return View(ViewProps{
					Style: slot.
						JustifyContent(style.JustifyEnd).
						MinWidth(style.Px(p.Columns.ShortcutWidth)).
						WhiteSpace(style.WhiteSpaceNoWrap),
				},
					kitex.If(shortcut != "", func() kitex.Node { return shortcutText }),
				)
			}),
			kitex.If(p.Columns.Submenus, func() kitex.Node {
				return View(ViewProps{
					Style: slot.JustifyContent(style.JustifyEnd).Width(style.Px(14)),
				},
					kitex.If(isSubmenu, func() kitex.Node { return chevron }),
				)
			}),
		),
		kitex.If(p.Columns.RightWidth > 0, func() kitex.Node {
			align := style.JustifyStart
			if isSubmenu {
				align = style.JustifyEnd
			}
			return View(ViewProps{
				Style: slot.
					JustifyContent(align).
					MinWidth(style.Px(p.Columns.RightWidth)).
					WhiteSpace(style.WhiteSpaceNoWrap),
			},
				kitex.If(isSubmenu, func() kitex.Node { return chevron }),
				kitex.If(!isSubmenu && shortcut != "", func() kitex.Node { return shortcutText }),
			)
		}),
	)
})

func defaultKitexRowLeft(p chrome.MenuItemProps, pal menuOverlayPalette) kitex.Node {
	it := p.Item
	iconSize := style.S().Width(style.Px(pal.IconSize)).Height(style.Px(pal.IconSize))
	return View(ViewProps{
		Style: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			Flex(1, 0, style.Auto).
			Gap(pal.LeftGap),
	},
		kitex.If(p.Columns.Checks, func() kitex.Node {
			return View(ViewProps{
				Style: menuCheckSlotStyle(it.IsCheckable(), it.Checked, it.Disabled, pal),
			},
				kitex.If(it.Checked, func() kitex.Node {
					return Image(ImageProps{
						Source: menuCheckIcon(it.Disabled, pal),
						Style:  style.S().Width(style.Px(11)).Height(style.Px(11)),
					})
				}),
			)
		}),
		kitex.If(p.Columns.Icons, func() kitex.Node {
			icon := resolveMenuIconImage(it.Icon, it.Disabled, pal)
			return kitex.IfElse(
				icon != nil,
				Image(ImageProps{Source: icon, Style: iconSize}),
				View(ViewProps{Style: iconSize}),
			)
		}),
		Text(TextProps{Style: style.S().WhiteSpace(style.WhiteSpaceNoWrap)},
			kitex.Text(it.Label),
		),
	)
}

type menuRowsProps struct {
	Controller chrome.MenuController
	Count      int
}

// MenuRows renders the rows of a level inside a Kitex face. Each row is built
// by the menu controller of p, so it uses the renderer the app passed, and is
// bound to the controller's hover, click and role handling.
func MenuRows(p chrome.MenuFaceProps) kitex.Node {
	return menuRows.Props(menuRowsProps{Controller: p.Controller, Count: len(p.Items)})
}

var menuRows = kitex.FC("MenuRows", func(p menuRowsProps) kitex.Node {
	return kitex.Map(make([]struct{}, p.Count), func(_ struct{}, i int) kitex.Node {
		return menuRow.Props(menuRowProps{Controller: p.Controller, Index: i})
	})
})

type menuRowProps struct {
	Controller chrome.MenuController
	Index      int
}

var menuRow = kitex.FC("MenuRow", func(p menuRowProps) kitex.Node {
	host := kitex.UseRef[*element.ViewElement](nil)
	kitex.UseLayoutEffectCleanup(func() func() {
		parent := host.Current
		if parent == nil {
			return func() {}
		}
		row := p.Controller.CreateItem(p.Index)
		if row == nil {
			return func() {}
		}
		parent.AppendChild(row)
		return func() { parent.RemoveChild(row) }
	}, p.Controller, p.Index)
	return View(ViewProps{
		Ref: refCallback(func(n kitex.HostNode) {
			if v, ok := n.(*element.ViewElement); ok {
				host.Current = v
			}
		}),
	})
})

// ContextMenuProps configures the [ContextMenu] component.
type ContextMenuProps struct {
	// ID is the wrapper element's ID.
	ID string
	// Menu is the menu to open.
	Menu menu.Menu
	// Renderer draws the menu. Nil uses the built-in look. Providing one
	// resolves an automatic presentation to Kite-handled menus.
	Renderer chrome.MenuRenderer
	// Style styles the wrapper element.
	Style style.Style
}

// ContextMenu opens Menu as a context menu when the user right-clicks its
// child, presses the Menu key or presses Shift+F10 while it has focus. It is
// [chrome.AttachContextMenu] on a wrapper element.
var ContextMenu = kitex.FCC("ContextMenu", renderContextMenu)

func renderContextMenu(p ContextMenuProps, children ...kitex.Node) kitex.Node {
	wrapper := kitex.UseRef[*element.ViewElement](nil)
	kitex.UseLayoutEffectEveryRenderCleanup(func() func() {
		el := wrapper.Current
		if el == nil {
			return func() {}
		}
		opts := chrome.ContextMenuOptions{Renderer: p.Renderer}
		return chrome.AttachContextMenu(el, p.Menu, opts)
	})
	return View(ViewProps{
		ID:    p.ID,
		Style: p.Style,
		Ref: refCallback(func(n kitex.HostNode) {
			if v, ok := n.(*element.ViewElement); ok {
				wrapper.Current = v
			}
		}),
	}, children...)
}

// UseContextMenu returns a function that opens m as a context menu in the
// window or panel the component is rendered into, at the given position in
// window coordinates. Use it for custom triggers; [ContextMenu] covers the
// usual ones. It is [chrome.ContextMenuOptions] applied by
// [WindowHandle.ShowContextMenu].
func UseContextMenu(m menu.Menu, opts ContextMenuOptions) func(at Point) {
	getDoc := UseDocument()
	return func(at Point) {
		if eng, ok := dom.HostAs[*Engine](getDoc()); ok && eng != nil {
			eng.ShowContextMenuWith(m, at.X, at.Y, shell.Options{
				Renderer:  opts.Renderer,
				Placement: opts.Placement,
			})
		}
	}
}

// UseMenuTrigger returns a function that opens m below the element held by
// ref, as a [chrome.MenuTrigger] does.
func UseMenuTrigger(
	ref kitex.Ref[dom.Element],
	m menu.Menu,
	opts chrome.MenuTriggerOptions,
) func() {
	return func() {
		chrome.OpenMenu(ref.Current, m, opts)
	}
}
