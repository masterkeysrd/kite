package gfx

import (
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	"github.com/masterkeysrd/kite/kitex"
)

const contextMenuBaseZIndex = 3000

func menuOverlayTheme(tr platform.Traits, scheme event.ColorScheme) menuOverlayPalette {
	return menuOverlayThemeFor(tr, Theme{SystemScheme: scheme, Scheme: scheme}.Normalized(), false)
}

// AttachContextMenuFallback registers Kite's built-in overlay menu as the
// context menu fallback handler on eng. The menu is drawn by the renderer the
// opener passed, or by [chrome.DefaultMenuRenderer].
//
// [Window], [TrayPanel], and [App] attach this fallback automatically; call
// AttachContextMenuFallback directly only when building a [Headless] or [Custom]
// host that should render context menus with Kite's overlay UI.
func AttachContextMenuFallback(eng *Engine) {
	if eng == nil {
		return
	}
	var active *shell.Stack
	overlay := shell.NewOverlay(
		func() shell.Env { return overlayEnv(eng) },
		contextMenuBaseZIndex,
		eng.PostMacro,
	)
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnContextMenuFallback = func(m menu.Menu, x, y float32, opts shell.Options) {
			if active != nil {
				active.CloseSilently()
				active = nil
			}
			if m.IsEmpty() {
				eng.CloseContextMenu()
				return
			}
			var renderer chrome.MenuRenderer = &chrome.DefaultMenuRenderer{}
			if opts.Renderer != nil {
				renderer = opts.Renderer
			}
			anchor := opts.Anchor
			if anchor.Size == (geom.Size{}) {
				anchor = geom.Rect{
					Origin: geom.Point{X: max(0, x), Y: max(0, y)},
					Size:   geom.Size{Width: 1, Height: 1},
				}
			}
			stack := shell.NewStack(overlay, renderer, eng.CloseContextMenu)
			active = stack
			if !stack.Open(m, anchor, opts.Placement) {
				active = nil
				eng.CloseContextMenu()
			}
		}
		h.OnContextMenuClose = func() {
			if active != nil {
				active.CloseSilently()
				active = nil
			}
		}
	})
}

func overlayEnv(eng *Engine) shell.Env {
	w, h, _ := engine.ViewportSize(eng)
	return shell.Env{
		Document:       eng.Document(),
		Traits:         eng.Traits(),
		Theme:          eng.Theme(),
		BackdropActive: eng.BackdropActive(),
		Viewport:       geom.Size{Width: w, Height: h},
	}
}

// MenuBarProps configures the declarative in-window [MenuBar] component.
type MenuBarProps struct {
	ID    string
	Menu  menu.Menu
	Style style.Style
}

type refCallback func(kitex.HostNode)

func (fn refCallback) SetHostRef(n kitex.HostNode) { fn(n) }

type menuBarInteractionState struct {
	mouseDownHandled bool
	mouseDownAt      time.Time
	lastDismissIdx   int
	lastDismissAt    time.Time
}

// MenuBar renders an in-viewport horizontal menu bar with dropdown overlays for
// top-level submenus (useful on Linux, Web, and headless environments).
var MenuBar = kitex.FC("MenuBar", func(props MenuBarProps) kitex.Node {
	openIdx, setOpenIdx := kitex.UseState(-1)
	floatingActive, setFloatingActive := kitex.UseState(false)
	getDoc := UseDocument()
	hosted := UseWindowState(appMenuHostedOf)
	engineMenu := useEngineAppMenu()
	barRef := kitex.UseRef[*element.ViewElement](nil)
	btnRefs := kitex.UseRef[*map[int]*element.ButtonElement](nil)
	if btnRefs.Current == nil {
		m := make(map[int]*element.ButtonElement)
		btnRefs.Current = &m
	}
	interactRef := kitex.UseRef[*menuBarInteractionState](nil)
	if interactRef.Current == nil {
		interactRef.Current = &menuBarInteractionState{lastDismissIdx: -1}
	}
	effectiveMenu := props.Menu
	if effectiveMenu.IsEmpty() {
		effectiveMenu = engineMenu
	}
	// Rules of Hooks: every hook above and below runs unconditionally on every
	// render, even while the bar is hidden.
	suppressedByButton := false
	if eng := boundEngine(getDoc()); eng != nil {
		suppressedByButton = !engine.AppMenuCustom(eng) && engine.InWindowAppMenuSuppressed(eng)
	}
	// Hide while the OS global menu bar hosts the AppMenu (macOS NSMenu, KDE
	// Global Menu), while an AppMenu-hosting MenuButton is mounted, or when no
	// menu is available: the framework coordinates exactly one active
	// presentation.
	hidden := hosted || suppressedByButton || effectiveMenu.IsEmpty()

	openSubmenuItem := func(idx int, it menu.Item) {
		if it.Disabled || it.Kind != menu.KindSubmenu {
			return
		}
		doc := getDoc()
		floatingEntry, hasFloating := lookupFloatingDropdown(doc)
		if hasFloating {
			anchor := (*btnRefs.Current)[idx]
			if anchor != nil {
				if ar, okA := anchor.GetBoundingClientRect(); okA {
					y := ar.Origin.Y + ar.Size.Height + 5
					if barRef.Current != nil {
						if br, okB := barRef.Current.GetBoundingClientRect(); okB {
							y = br.Origin.Y + br.Size.Height + 2
						}
					}
					dismissIdx := idx
					if floatingEntry.open(it.Submenu, ar.Origin.X, y, func() {
						interactRef.Current.mouseDownHandled = false
						interactRef.Current.lastDismissIdx = dismissIdx
						interactRef.Current.lastDismissAt = time.Now()
						setOpenIdx(-1)
						setFloatingActive(false)
					}) {
						setFloatingActive(true)
						setOpenIdx(idx)
						return
					}
				}
			}
			setFloatingActive(false)
		}
		setOpenIdx(idx)
	}

	kitex.UseEffectCleanup(func() func() {
		if hidden || openIdx() < 0 {
			return nil
		}
		doc := getDoc()
		if doc == nil {
			return nil
		}
		keySub := doc.AddEventListener(event.EventKeyDown, func(ev event.Event) {
			if ke, ok := ev.(*event.KeyEvent); ok && ke.MatchString("escape") {
				setOpenIdx(-1)
				setFloatingActive(false)
				if fe, ok := lookupFloatingDropdown(doc); ok && fe.close != nil {
					fe.close()
				}
				ke.PreventDefault()
				ke.StopPropagation()
			}
		}, event.Capture())
		clickSub := doc.AddEventListener(event.EventMouseDown, func(ev event.Event) {
			target, _ := ev.Target().(dom.Node)
			if !withinNode(barRef.Current, target) {
				setOpenIdx(-1)
				setFloatingActive(false)
				if fe, ok := lookupFloatingDropdown(doc); ok && fe.close != nil {
					fe.close()
				}
			}
		}, event.Capture())

		var hoverSubs []event.Subscription
		for i, rawItem := range effectiveMenu.Items {
			idx := i
			it := rawItem
			if it.Kind != menu.KindSubmenu || it.Disabled {
				continue
			}
			btn := (*btnRefs.Current)[idx]
			if btn == nil {
				continue
			}
			hoverSubs = append(hoverSubs, btn.AddEventListener(event.EventMouseEnter, func(event.Event) {
				if openIdx() < 0 || openIdx() == idx {
					return
				}
				openSubmenuItem(idx, it)
			}))
		}

		return func() {
			keySub.Cancel()
			clickSub.Cancel()
			for _, sub := range hoverSubs {
				sub.Cancel()
			}
		}
	}, hidden, openIdx(), len(effectiveMenu.Items))

	th := UseTheme()
	backdropActive := UseWindowState(backdropActiveOf)
	tr := UseTraits()
	pal := menuOverlayThemeFor(tr, th, backdropActive)

	if hidden {
		return kitex.Empty()
	}

	barStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		Gap(4).
		Width(style.Pct(100)).
		Padding(2, 6).
		Background(pal.BarBg).
		Color(pal.Text).
		Border(style.Border{
			Widths: style.Edges{Bottom: 1},
			Color:  pal.BarBorder,
		}).
		Merge(props.Style)

	items := make([]kitex.Node, 0, len(effectiveMenu.Items))
	for i, rawItem := range effectiveMenu.Items {
		idx := i
		it := rawItem
		if it.Kind == menu.KindSeparator {
			items = append(items, View(ViewProps{
				Role:  "separator",
				Style: style.S().Width(style.Px(1)).Height(style.Px(16)).Background(pal.DividerBg).Margin(0, 3),
			}))
			continue
		}

		hover := pal.HoverStyle
		// Resting buttons carry a 1px transparent border so KDE Breeze's
		// 1px accent hover/focus border only swaps color, never grows the
		// button by 2px and shifts window content downward. Padding is
		// reduced by the same 1px per axis to keep the resting visual
		// height identical to the borderless 5/11 geometry.
		btnStyle := style.S().
			Padding(4, 10).
			Color(pal.Text).
			FontSize(13).
			Border(style.BorderRounded(1, style.Transparent, pal.RowRadius)).
			Hover(&hover)
		if openIdx() == idx {
			btnStyle = btnStyle.Merge(pal.FocusStyle)
		}

		floatingEntry, hasFloating := lookupFloatingDropdown(getDoc())

		var dropdown kitex.Node
		if !floatingActive() && it.Kind == menu.KindSubmenu && openIdx() == idx {
			if anchor := (*btnRefs.Current)[idx]; anchor != nil {
				offsetY := float32(3)
				if barRef.Current != nil {
					if br, okB := barRef.Current.GetBoundingClientRect(); okB {
						if ar, okA := anchor.GetBoundingClientRect(); okA {
							if d := (br.Origin.Y + br.Size.Height) - (ar.Origin.Y + ar.Size.Height); d > 0 {
								offsetY = d
							}
						}
					}
				}
				dropdown = Overlay(
					OverlayProps{
						Config: element.OverlayConfig{
							Anchor:    anchor,
							Placement: geom.PlacementBottom,
							Flip:      true,
							ZIndex:    contextMenuBaseZIndex,
						},
					},
					menuBarDropdown.Props(menuBarDropdownProps{
						Menu:       it.Submenu,
						Palette:    pal,
						ShortcutOS: tr.ShortcutOS,
						ZIndex:     contextMenuBaseZIndex,
						MarginTop:  offsetY + 2,
						OnClose:    func() { setOpenIdx(-1) },
					}),
				)
			}
		}

		activateItem := func() {
			if it.Disabled {
				return
			}
			if it.Kind == menu.KindSubmenu {
				if openIdx() == idx {
					setOpenIdx(-1)
					setFloatingActive(false)
					if hasFloating && floatingEntry.close != nil {
						floatingEntry.close()
					}
					return
				}
				st := interactRef.Current
				if hasFloating && st.lastDismissIdx == idx && time.Since(st.lastDismissAt) < 120*time.Millisecond {
					st.lastDismissIdx = -1
					return
				}
				openSubmenuItem(idx, it)
				return
			}
			setOpenIdx(-1)
			setFloatingActive(false)
			if it.OnClick != nil {
				it.OnClick()
			}
		}

		var itemID string
		if it.ID != "" {
			itemID = "kite-menubar-item-" + it.ID
		}
		items = append(items, View(
			ViewProps{Style: style.S().Display(style.DisplayInlineBlock)},
			Button(
				ButtonProps{
					ID:       itemID,
					Role:     "menuitem",
					Disabled: it.Disabled,
					Ref: refCallback(func(n kitex.HostNode) {
						if btn, ok := n.(*element.ButtonElement); ok {
							(*btnRefs.Current)[idx] = btn
						} else if n == nil {
							delete(*btnRefs.Current, idx)
						}
					}),
					Style: btnStyle,
					OnMouseDown: func(ev *event.MouseEvent) {
						if ev.Button != event.ButtonLeft || it.Disabled || it.Kind != menu.KindSubmenu || !hasFloating {
							return
						}
						interactRef.Current.mouseDownHandled = true
						interactRef.Current.mouseDownAt = time.Now()
						activateItem()
					},
					OnPress: func() {
						if interactRef.Current.mouseDownHandled {
							recent := time.Since(interactRef.Current.mouseDownAt) < 500*time.Millisecond
							interactRef.Current.mouseDownHandled = false
							if recent {
								return
							}
						}
						activateItem()
					},
				},
				kitex.Text(it.Label),
			),
			dropdown,
		))
	}

	return View(ViewProps{
		ID:    props.ID,
		Role:  "menubar",
		Ref:   barRef,
		Style: barStyle,
	}, items...)
})

type menuBarDropdownProps struct {
	Menu       menu.Menu
	Palette    menuOverlayPalette
	ShortcutOS string
	ZIndex     int
	MarginTop  float32
	MarginLeft float32
	OnClose    func()
}

var menuBarDropdown kitex.Component[menuBarDropdownProps]

func init() {
	menuBarDropdown = kitex.FC("MenuBarDropdown", renderMenuBarDropdownComponent)
}

func renderMenuBarDropdownComponent(p menuBarDropdownProps) kitex.Node {
	openSubIdx, setOpenSubIdx := kitex.UseState(-1)
	rowRefs := kitex.UseRef[*map[int]*element.ButtonElement](nil)
	if rowRefs.Current == nil {
		m := make(map[int]*element.ButtonElement)
		rowRefs.Current = &m
	}

	kitex.UseEffectCleanup(func() func() {
		var subs []event.Subscription
		for i, rawItem := range p.Menu.Items {
			idx := i
			it := rawItem
			btn := (*rowRefs.Current)[idx]
			if btn == nil {
				continue
			}
			subs = append(subs, btn.AddEventListener(event.EventMouseEnter, func(event.Event) {
				if it.Kind == menu.KindSubmenu && !it.Disabled {
					setOpenSubIdx(idx)
				} else {
					setOpenSubIdx(-1)
				}
			}))
		}
		return func() {
			for _, sub := range subs {
				sub.Cancel()
			}
		}
	}, len(p.Menu.Items))

	pal := p.Palette
	panelStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		MinWidth(style.Px(pal.MinWidth)).
		Padding(4).
		MarginTop(p.MarginTop).
		MarginLeft(p.MarginLeft).
		Background(pal.PopupBg).
		Color(pal.Text).
		Border(pal.PopupBorder).
		BoxShadow(pal.Shadow)

	hasIcons := menuHasIcons(p.Menu)
	hasChecks := menuHasChecks(p.Menu)
	hasSubmenus := menuHasSubmenus(p.Menu)
	shortcutColW := menuShortcutColumnWidth(p.Menu, p.ShortcutOS)
	rightColW := menuRightColumnWidth(p.Menu, p.ShortcutOS)
	children := make([]kitex.Node, 0, len(p.Menu.Items))
	for i, rawItem := range p.Menu.Items {
		idx := i
		it := rawItem
		if it.Kind == menu.KindSeparator {
			children = append(children, View(ViewProps{
				Role:  "separator",
				Style: style.S().Height(style.Px(1)).Margin(pal.SepMarginV, pal.SepMarginH).Background(pal.DividerBg),
			}))
			continue
		}
		hover := pal.HoverStyle
		disabled := pal.Disabled
		rowPadL := pal.RowPadRight
		if hasChecks {
			rowPadL = pal.RowPadLeft
		}
		rowStyle := style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyBetween).
			Gap(20).
			Width(style.Pct(100)).
			Padding(pal.RowPadV, pal.RowPadRight, pal.RowPadV, rowPadL).
			FontSize(pal.FontSize).
			Color(pal.Text).
			Border(style.BorderRounded(1, style.Transparent, pal.RowRadius)).
			Disabled(&disabled)
		if !it.Disabled {
			rowStyle = rowStyle.Hover(&hover)
		}
		if openSubIdx() == idx {
			rowStyle = rowStyle.Merge(pal.FocusStyle)
		}

		var rowID string
		if it.ID != "" {
			rowID = "kite-menubar-item-" + it.ID
		}

		leftChildren := make([]kitex.Node, 0, 3)
		if hasChecks {
			var checkContent = kitex.Empty()
			if it.Checked {
				checkContent = Image(ImageProps{
					Source: menuCheckIcon(it.Disabled, pal),
					Style:  style.S().Width(style.Px(11)).Height(style.Px(11)),
				})
			}
			leftChildren = append(leftChildren, View(ViewProps{
				Style: menuCheckSlotStyle(it.IsCheckable(), it.Checked, it.Disabled, pal),
			}, checkContent))
		}
		if hasIcons {
			if iconImg := resolveMenuIconImage(it.Icon, it.Disabled, pal); iconImg != nil {
				leftChildren = append(leftChildren, Image(ImageProps{
					Source: iconImg,
					Style:  style.S().Width(style.Px(pal.IconSize)).Height(style.Px(pal.IconSize)),
				}))
			} else {
				leftChildren = append(leftChildren, View(ViewProps{
					Style: style.S().Width(style.Px(pal.IconSize)).Height(style.Px(pal.IconSize)),
				}))
			}
		}
		leftChildren = append(leftChildren, Text(TextProps{
			Style: style.S().WhiteSpace(style.WhiteSpaceNoWrap),
		}, kitex.Text(it.Label)))
		leftNode := View(ViewProps{
			Style: style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				Flex(1, 0, style.Auto).
				Gap(pal.LeftGap),
		}, leftChildren...)

		rightNode := renderMenuRightColumn(it, pal, p.ShortcutOS, hasSubmenus, shortcutColW, rightColW)

		var subOverlay kitex.Node
		if it.Kind == menu.KindSubmenu && openSubIdx() == idx {
			if anchor := (*rowRefs.Current)[idx]; anchor != nil {
				subOverlay = Overlay(
					OverlayProps{
						Config: element.OverlayConfig{
							Anchor:    anchor,
							Placement: geom.PlacementRight,
							Flip:      true,
							ZIndex:    p.ZIndex + 1,
						},
					},
					menuBarDropdown.Props(menuBarDropdownProps{
						Menu:       it.Submenu,
						Palette:    pal,
						ShortcutOS: p.ShortcutOS,
						ZIndex:     p.ZIndex + 1,
						MarginLeft: -4,
						OnClose:    p.OnClose,
					}),
				)
			}
		}

		children = append(children, View(
			ViewProps{Style: style.S().Width(style.Pct(100))},
			Button(
				ButtonProps{
					ID:       rowID,
					Role:     "menuitem",
					Disabled: it.Disabled,
					Ref: refCallback(func(n kitex.HostNode) {
						if btn, ok := n.(*element.ButtonElement); ok {
							(*rowRefs.Current)[idx] = btn
						} else if n == nil {
							delete(*rowRefs.Current, idx)
						}
					}),
					Style: rowStyle,
					OnPress: func() {
						if it.Disabled {
							return
						}
						if it.Kind == menu.KindSubmenu {
							setOpenSubIdx(idx)
							return
						}
						if p.OnClose != nil {
							p.OnClose()
						}
						if it.OnClick != nil {
							it.OnClick()
						}
					},
				},
				leftNode,
				rightNode,
			),
			subOverlay,
		))
	}

	return View(ViewProps{Role: "menu", Style: panelStyle}, children...)
}

func renderMenuRightColumn(it menu.Item, pal menuOverlayPalette, shortcutOS string, hasSubmenus bool, shortcutColW, rightColW float32) kitex.Node {
	if pal.SeparateChevronCol && (shortcutColW > 0 || hasSubmenus) {
		var cols []kitex.Node
		if shortcutColW > 0 {
			var scContent = kitex.Empty()
			if it.Kind != menu.KindSubmenu && it.Shortcut != "" {
				if formatted := menu.FormatShortcut(it.Shortcut, shortcutOS); formatted != "" {
					scContent = Text(TextProps{Style: style.S().Color(pal.ShortcutInk).FontSize(12)}, kitex.Text(formatted))
				}
			}
			cols = append(cols, View(ViewProps{
				Style: style.S().
					Display(style.DisplayFlex).
					FlexDirection(style.FlexRow).
					AlignItems(style.AlignCenter).
					JustifyContent(style.JustifyEnd).
					MinWidth(style.Px(shortcutColW)).
					WhiteSpace(style.WhiteSpaceNoWrap),
			}, scContent))
		}
		if hasSubmenus {
			var chevContent = kitex.Empty()
			if it.Kind == menu.KindSubmenu {
				chevContent = Image(ImageProps{
					Source: menuChevronIcon(it.Disabled, pal),
					Style:  style.S().Width(style.Px(11)).Height(style.Px(11)),
				})
			}
			cols = append(cols, View(ViewProps{
				Style: style.S().
					Display(style.DisplayFlex).
					AlignItems(style.AlignCenter).
					JustifyContent(style.JustifyEnd).
					Width(style.Px(14)),
			}, chevContent))
		}
		return View(ViewProps{
			Style: style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				Gap(10),
		}, cols...)
	}
	if rightColW <= 0 {
		return nil
	}
	rightStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		MinWidth(style.Px(rightColW)).
		WhiteSpace(style.WhiteSpaceNoWrap)
	var rightContent = kitex.Empty()
	if it.Kind == menu.KindSubmenu {
		rightStyle = rightStyle.JustifyContent(style.JustifyEnd)
		rightContent = Image(ImageProps{
			Source: menuChevronIcon(it.Disabled, pal),
			Style:  style.S().Width(style.Px(11)).Height(style.Px(11)),
		})
	} else if it.Shortcut != "" {
		rightStyle = rightStyle.JustifyContent(style.JustifyStart)
		if formatted := menu.FormatShortcut(it.Shortcut, shortcutOS); formatted != "" {
			rightContent = Text(TextProps{Style: style.S().Color(pal.ShortcutInk).FontSize(12)}, kitex.Text(formatted))
		}
	}
	return View(ViewProps{Style: rightStyle}, rightContent)
}
