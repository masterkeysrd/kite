package gfx

import (
	"image"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	windowhost "github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	popupmenu "github.com/masterkeysrd/kite/internal/gfx/shell/popup"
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

type adapterView struct {
	*element.ViewElement
	root *kitex.Root
}

var _ dom.Element = (*adapterView)(nil)
var _ dom.Lifecycle = (*adapterView)(nil)

// OnConnected preserves the existing root across moves.
func (v *adapterView) OnConnected() {}

// OnDisconnected runs before IsConnected changes. Defer the check until the
// move finishes and the enclosing commit releases the reconciler lock.
func (v *adapterView) OnDisconnected() {
	if win, ok := dom.HostAs[*windowhost.Window](v.OwnerDocument()); ok {
		win.PostMacro(func() {
			if !v.IsConnected() {
				v.root.Unmount()
			}
		})
		return
	}

	// Standalone documents have no host queue.
	v.root.Unmount()
}

func adapterHost(doc dom.Document) *adapterView {
	host := &adapterView{ViewElement: element.NewView(doc)}
	host.root = CreateRoot(host)
	host.SetStyle(style.S().Display(style.DisplayBlock))
	return host
}

func (a *kitexMenuAdapter) CreateFace(p chrome.MenuFaceProps) dom.Element {
	host := adapterHost(p.Env.Document)
	host.root.Render(a.r.Face(p))
	return host
}

func (a *kitexMenuAdapter) UpdateFace(el dom.Element, p chrome.MenuFaceProps) {
	el.(*adapterView).root.Render(a.r.Face(p))
}

func (a *kitexMenuAdapter) CreateItem(p chrome.MenuItemProps) dom.Element {
	host := adapterHost(p.Env.Document)
	host.root.Render(a.r.Item(p))
	return host
}

func (a *kitexMenuAdapter) UpdateItem(el dom.Element, p chrome.MenuItemProps) {
	el.(*adapterView).root.Render(a.r.Item(p))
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
	pal := menuOverlayThemeFor(p.Env.Traits, p.Env.Theme, p.Env.MaterialActive)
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
		TextProps{Style: style.S().Color(pal.ShortcutInk).FontSize(shell.ShortcutFontSize)},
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
		if eng, ok := dom.HostAs[*windowhost.Window](getDoc()); ok && eng != nil {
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
	host.root.Render(a.r.Bar(p))
	return host
}

func (a *kitexMenuBarAdapter) UpdateBar(el dom.Element, p chrome.MenuBarProps) {
	el.(*adapterView).root.Render(a.r.Bar(p))
}

func (a *kitexMenuBarAdapter) CreateBarItem(p chrome.MenuBarItemProps) dom.Element {
	host := adapterHost(p.Env.Document)
	host.SetStyle(style.S().Display(style.DisplayFlex).Flex(0, 0, style.Auto))
	host.root.Render(a.r.BarItem(p))
	return host
}

func (a *kitexMenuBarAdapter) UpdateBarItem(el dom.Element, p chrome.MenuBarItemProps) {
	el.(*adapterView).root.Render(a.r.BarItem(p))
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
		pal := menuOverlayThemeFor(p.Env.Traits, p.Env.Theme, p.Env.MaterialActive)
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
	host.root.Render(a.r.Button(p))
	return host
}

func (a *kitexMenuButtonAdapter) UpdateButton(el dom.Element, p chrome.MenuButtonProps) {
	el.(*adapterView).root.Render(a.r.Button(p))
}

// DefaultKitexMenuButtonRenderer is Kite's built-in menu button look as a
// [KitexMenuButtonRenderer].
type DefaultKitexMenuButtonRenderer struct{}

var _ KitexMenuButtonRenderer = (*DefaultKitexMenuButtonRenderer)(nil)

// Button draws the button: the icon (or a hamburger glyph) and the label.
func (*DefaultKitexMenuButtonRenderer) Button(p chrome.MenuButtonProps) kitex.Node {
	pal := menuOverlayThemeFor(p.Env.Traits, p.Env.Theme, p.Env.MaterialActive)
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

// AttachContextMenuFallback installs the built-in overlay menu on a headless
// window. App windows and panels already have this fallback.
func AttachContextMenuFallback(w Window) {
	if w == nil || w.Body() == nil {
		return
	}
	if eng, ok := dom.HostAs[*windowhost.Window](w.Body().OwnerDocument()); ok {
		attachMenuFallback(eng)
	}
}

func attachMenuFallback(eng *windowhost.Window) {
	popupmenu.AttachContextMenuFallback(eng)
}

type menuOverlayPalette = shell.Palette

func menuOverlayThemeFor(tr backend.Traits, th Theme, materialActive bool) menuOverlayPalette {
	return shell.PaletteFor(tr, th, materialActive)
}

func menuChevronIcon(disabled bool, pal menuOverlayPalette) image.Image {
	return shell.ChevronIcon(disabled, pal)
}

func menuCheckIcon(disabled bool, pal menuOverlayPalette) image.Image {
	return shell.CheckIcon(disabled, pal)
}

func menuCheckSlotStyle(checkable, checked, disabled bool, pal menuOverlayPalette) style.Style {
	return shell.CheckSlotStyle(checkable, checked, disabled, pal)
}

func resolveMenuIconImage(icon menu.Icon, disabled bool, pal menuOverlayPalette) image.Image {
	return shell.MenuIconImage(icon, disabled, pal)
}

type refCallback func(kitex.HostNode)

func (fn refCallback) SetHostRef(n kitex.HostNode) { fn(n) }
