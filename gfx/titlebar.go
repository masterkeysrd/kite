package gfx

import (
	"image"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/kitex"
)

// --- MenuButton ----------------------------------------------------------------

// MenuButtonProps configures the declarative [MenuButton] hamburger component.
type MenuButtonProps struct {
	ID    string
	Menu  menu.Menu
	Label string
	Icon  image.Image
	Style style.Style
	// HostAppMenu declares that this button hosts the engine's registered
	// AppMenu, suppressing the OS global menu bar while mounted. It is implied
	// automatically when Menu is empty and the button falls back to the
	// registered AppMenu.
	HostAppMenu bool
}

type menuButtonInteractionState struct {
	mouseDownHandled bool
	mouseDownAt      time.Time
	lastDismissAt    time.Time
}

// menuToolbarInk is the macOS toolbar icon color: a slightly softened window
// label (#1d1d1f light / #f5f5f7 dark).
func menuToolbarInk(dark bool) style.Color {
	if dark {
		return style.Hex("#f5f5f7")
	}
	return style.Hex("#1d1d1f")
}

// menuButtonBarStyle renders the native macOS toolbar button chrome: a subtle
// neutral hover pill and a slightly stronger active/open fill instead of the
// blue accent menu-row highlight used for dropdown items.
func menuButtonBarStyle(dark bool, isOpen bool) style.Style {
	var hover, open style.Color
	if dark {
		hover = style.RGBA(255, 255, 255, 24)
		open = style.RGBA(255, 255, 255, 36)
	} else {
		hover = style.RGBA(0, 0, 0, 16)
		open = style.RGBA(0, 0, 0, 26)
	}
	hoverStyle := style.S().Background(hover)
	openStyle := style.S().Background(open)
	s := style.S().Hover(&hoverStyle).Active(&openStyle)
	if isOpen {
		s = s.Background(open)
	}
	return s
}

// MenuButton renders a compact theme-aware hamburger (or custom label/icon)
// button that opens m through the same floating popup pipeline as [MenuBar]
// (native xdg_popup on Wayland, floating popups elsewhere) with an in-viewport
// overlay fallback on Web, headless, and gfxtest environments. Presses stop
// propagating so placing a MenuButton inside a [TitleBar] never starts a
// window drag.
var MenuButton = kitex.FC("MenuButton", func(props MenuButtonProps) kitex.Node {
	open, setOpen := kitex.UseState(false)
	floatingActive, setFloatingActive := kitex.UseState(false)
	getDoc := UseDocument()
	engineMenu := useEngineAppMenu()
	hostsAppMenu := props.HostAppMenu || props.Menu.IsEmpty()
	effectiveMenu := props.Menu
	if effectiveMenu.IsEmpty() {
		effectiveMenu = engineMenu
	}
	// Mounting an AppMenu-hosting MenuButton suppresses the OS global menu bar
	// (macOS NSMenu, KDE Global Menu) while keeping registered shortcuts
	// active; unmounting restores it automatically.
	kitex.UseEffectCleanup(func() func() {
		if !hostsAppMenu {
			return nil
		}
		doc := getDoc()
		if doc == nil {
			return nil
		}
		eng := boundEngine(doc)
		if eng == nil {
			return nil
		}
		engine.AcquireInWindowAppMenu(eng)
		return func() { engine.ReleaseInWindowAppMenu(eng) }
	}, hostsAppMenu)
	btnRef := kitex.UseRef[*element.ButtonElement](nil)
	wrapperRef := kitex.UseRef[*element.ViewElement](nil)
	interactRef := kitex.UseRef[*menuButtonInteractionState](nil)
	if interactRef.Current == nil {
		interactRef.Current = &menuButtonInteractionState{}
	}

	openMenu := func() {
		doc := getDoc()
		btn := btnRef.Current
		if doc == nil || btn == nil {
			return
		}
		rect, ok := btn.GetBoundingClientRect()
		if !ok {
			return
		}
		x := rect.Origin.X
		y := rect.Origin.Y + rect.Size.Height + 4
		if fe, hasFloating := lookupFloatingDropdown(doc); hasFloating {
			if fe.open(effectiveMenu, x, y, func() {
				setOpen(false)
				setFloatingActive(false)
				interactRef.Current.lastDismissAt = time.Now()
			}) {
				setFloatingActive(true)
				setOpen(true)
				return
			}
		}
		setFloatingActive(false)
		setOpen(true)
	}

	closeMenu := func() {
		setOpen(false)
		setFloatingActive(false)
		if fe, ok := lookupFloatingDropdown(getDoc()); ok && fe.close != nil {
			fe.close()
		}
	}

	activate := func() {
		st := interactRef.Current
		if open() {
			if !floatingActive() && time.Since(st.lastDismissAt) < 200*time.Millisecond {
				st.lastDismissAt = time.Time{}
				return
			}
			closeMenu()
			return
		}
		// A floating popup may have auto-dismissed on this same outside
		// mousedown microseconds before OnMouseDown fired; suppress the
		// immediate reopen so one click does not toggle twice.
		if time.Since(st.lastDismissAt) < 200*time.Millisecond {
			st.lastDismissAt = time.Time{}
			return
		}
		openMenu()
	}

	kitex.UseEffectCleanup(func() func() {
		if !open() {
			return nil
		}
		doc := getDoc()
		if doc == nil {
			return nil
		}
		keySub := doc.AddEventListener(event.EventKeyDown, func(ev event.Event) {
			if ke, ok := ev.(*event.KeyEvent); ok && ke.MatchString("escape") {
				closeMenu()
				ke.PreventDefault()
				ke.StopPropagation()
			}
		}, event.Capture())
		clickSub := doc.AddEventListener(event.EventMouseDown, func(ev event.Event) {
			target, _ := ev.Target().(dom.Node)
			if withinNode(wrapperRef.Current, target) {
				return
			}
			closeMenu()
		}, event.Capture())
		return func() {
			keySub.Cancel()
			clickSub.Cancel()
		}
	}, open())

	th := UseTheme()
	backdropActive := UseWindowState(backdropActiveOf)
	tr := UseTraits()
	pal := menuOverlayThemeFor(tr, th, backdropActive)
	dark := th.Scheme == ColorSchemeDark

	iconOnly := props.Label == "" && props.Icon == nil
	btnStyle := style.S().
		Flex(0, 0, style.Auto).
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Merge(menuButtonBarStyle(dark, open()))
	if iconOnly {
		btnStyle = btnStyle.
			Width(style.Px(28)).
			Height(style.Px(26)).
			Padding(0, 0).
			Border(style.BorderRounded(0, style.Transparent, 6))
	} else {
		btnStyle = btnStyle.
			Height(style.Px(26)).
			Padding(0, 10).
			Color(pal.text).
			FontSize(pal.fontSize).
			Border(style.BorderRounded(0, style.Transparent, 6))
	}
	btnStyle = btnStyle.Merge(props.Style)

	var content kitex.Node
	switch {
	case props.Icon != nil:
		content = Image(ImageProps{
			Source: props.Icon,
			Style:  style.S().Width(style.Px(pal.iconSize)).Height(style.Px(pal.iconSize)),
		})
	case iconOnly:
		content = Image(ImageProps{
			Source: menuHamburgerIcon(tr, dark),
			Style:  style.S().Width(style.Px(16)).Height(style.Px(16)),
		})
	default:
		content = kitex.Text(props.Label)
	}

	var dropdown = kitex.Empty()
	if open() && !floatingActive() {
		if anchor := btnRef.Current; anchor != nil {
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
					Menu:       effectiveMenu,
					Palette:    pal,
					ShortcutOS: tr.ShortcutOS,
					ZIndex:     contextMenuBaseZIndex,
					MarginTop:  2,
					OnClose:    closeMenu,
				}),
			)
		}
	}

	return View(ViewProps{
		Style: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			Flex(0, 0, style.Auto),
		Ref: refCallback(func(n kitex.HostNode) { wrapperRef.Current, _ = n.(*element.ViewElement) }),
	}, Button(ButtonProps{
		ID:    props.ID,
		Role:  "menuitem",
		Ref:   refCallback(func(n kitex.HostNode) { btnRef.Current, _ = n.(*element.ButtonElement) }),
		Style: btnStyle,
		OnMouseDown: func(ev *event.MouseEvent) {
			ev.StopPropagation()
			if ev.Button != event.ButtonLeft {
				return
			}
			interactRef.Current.mouseDownHandled = true
			interactRef.Current.mouseDownAt = time.Now()
			activate()
		},
		OnPress: func() {
			st := interactRef.Current
			if st.mouseDownHandled {
				recent := time.Since(st.mouseDownAt) < 500*time.Millisecond
				st.mouseDownHandled = false
				if recent {
					return
				}
			}
			activate()
		},
	}, content), dropdown)
})

// --- TitleBar ------------------------------------------------------------------

// TitleBarProps configures the declarative [TitleBar] headerbar component.
type TitleBarProps struct {
	ID           string
	Title        string
	Leading      kitex.Node
	Center       kitex.Node
	Trailing     kitex.Node
	Height       float32
	ShowControls *bool
	Style        style.Style
}

type titleBarPressState struct {
	lastLeftAt  time.Time
	lastLeftX   float32
	lastLeftY   float32
	hasLastLeft bool
}

// titleBarInteractiveTag reports whether a DOM tag hosts interactive controls
// that should suppress titlebar drag handling.
func titleBarInteractiveTag(tag string) bool {
	switch tag {
	case "button", "input", "textarea", "select", "checkbox", "radio", "textinput":
		return true
	}
	return false
}

// titleBarOnInteractive reports whether n sits inside (or is) an interactive
// element up to the titlebar root.
func titleBarOnInteractive(root dom.Element, n dom.Node) bool {
	for cur := n; cur != nil; {
		if el, ok := cur.(dom.Element); ok {
			if titleBarInteractiveTag(el.TagName()) {
				return true
			}
			if root != nil && dom.Node(root) == cur {
				return false
			}
		}
		cur = cur.Parent()
	}
	return false
}

// TitleBar renders a customizable headerbar for custom-titlebar windows with
// Leading, Center, and Trailing slots. It automatically handles drag-to-move,
// double-click maximize, right-click ShowWindowMenu, OS caption buttons on
// Linux/Windows, and the traffic-light inset on macOS.
var TitleBar = kitex.FC("TitleBar", func(props TitleBarProps) kitex.Node {
	ctrl := UseWindowControls()
	win := UseWindowState(wholeState)
	th := UseTheme()
	backdropActive := win.Backdrop != BackdropNone
	getDoc := UseDocument()
	tr := UseTraits()
	pal := menuOverlayThemeFor(tr, th, backdropActive)
	rootRef := kitex.UseRef[*element.ViewElement](nil)
	pressRef := kitex.UseRef[*titleBarPressState](nil)
	if pressRef.Current == nil {
		pressRef.Current = &titleBarPressState{}
	}

	bg := pal.barBg
	if backdropActive {
		bg = style.Transparent
	}

	// macOS window-title ink: crisp #1d1d1f in light mode, #f5f5f7 in dark.
	titleColor := menuToolbarInk(th.Scheme == ColorSchemeDark)

	height := props.Height
	if height <= 0 {
		height = max(38, win.SafeInset.Top)
	}

	showControls := props.ShowControls
	if showControls == nil {
		auto := win.ControlsSide != ControlsLeft
		showControls = &auto
	}

	chromeKind := tr.TitleBarChrome
	captionPreset := titleBarCaptionPresetFor(chromeKind, th.Scheme == ColorSchemeDark, height)

	barStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyBetween).
		Flex(0, 0, style.Auto).
		Width(style.Pct(100)).
		Height(style.Px(height)).
		Padding(0, 10).
		Background(bg).
		Color(pal.text).
		Border(style.Border{
			Widths: style.Edges{Bottom: 1},
			Color:  pal.barBorder,
		}).
		Merge(props.Style)
	if *showControls && captionPreset.flushRight {
		// Windows 11 Fluent caption buttons paint their own full-height fill;
		// keep the Close button flush against the top-right window corner.
		barStyle = barStyle.PaddingRight(0)
	}

	handleMouseDown := func(ev *event.MouseEvent) {
		target, _ := ev.Target().(dom.Node)
		if titleBarOnInteractive(rootRef.Current, target) {
			return
		}
		switch ev.Button {
		case event.ButtonLeft:
			// A custom titlebar drag must never start DOM text selection.
			ev.PreventDefault()
			st := pressRef.Current
			now := time.Now()
			if st.hasLastLeft && now.Sub(st.lastLeftAt) <= 400*time.Millisecond {
				dx := ev.Screen.X - st.lastLeftX
				dy := ev.Screen.Y - st.lastLeftY
				if dx*dx+dy*dy <= 25 {
					st.hasLastLeft = false
					ctrl.ToggleMaximize()
					return
				}
			}
			st.hasLastLeft = true
			st.lastLeftAt = now
			st.lastLeftX = ev.Screen.X
			st.lastLeftY = ev.Screen.Y
			ctrl.StartDrag()
		case event.ButtonRight:
			ctrl.ShowWindowMenu(ev.Screen.X, ev.Screen.Y)
		}
	}

	captionBtn := func(id string, icon image.Image, onPress func(), btnStyle style.Style) kitex.Node {
		return Button(ButtonProps{
			ID:    id,
			Style: btnStyle,
			OnMouseDown: func(ev *event.MouseEvent) {
				ev.StopPropagation()
			},
			OnPress: func() {
				if onPress != nil {
					onPress()
				}
			},
		}, Image(ImageProps{
			Source: icon,
			Style: style.S().
				Width(style.Px(float32(captionPreset.icons.iconSize))).
				Height(style.Px(float32(captionPreset.icons.iconSize))),
		}))
	}

	// captionBtnStyle assembles one caption button's chrome from the active
	// OS/DE preset, optionally with a local hover state so the Close button
	// can swap to a pure-white icon on its red hover fill.
	captionBtnStyle := func(hovered bool, closeHover bool) style.Style {
		hoverFill := captionPreset.hoverFill
		if closeHover {
			hoverFill = captionPreset.closeHoverFill
		}
		restFill := captionPreset.restFill
		if hovered {
			restFill = hoverFill
		}
		hoverState := style.S().Background(hoverFill)
		btnHeight := captionPreset.height
		if btnHeight <= 0 {
			btnHeight = height
		}
		return style.S().
			Flex(0, 0, style.Auto).
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyCenter).
			Width(style.Px(captionPreset.width)).
			Height(style.Px(btnHeight)).
			Padding(0, 0).
			Background(restFill).
			Border(style.BorderRounded(0, style.Transparent, captionPreset.radius)).
			Hover(&hoverState)
	}

	// captionIcon tints a glyph template with the resting ink, or pure white
	// on the Close button's red hover fill.
	captionIcon := func(tmpl *image.NRGBA, closeHover bool) image.Image {
		ink := titleBarInk(th.Scheme == ColorSchemeDark)
		if closeHover {
			ink = style.Hex("#ffffff")
		}
		return tintTemplateImage(tmpl, ink)
	}

	closeHovered, setCloseHovered := kitex.UseState(false)

	baseID := props.ID
	if baseID == "" {
		baseID = "titlebar"
	}

	var leadingChildren []kitex.Node
	if win.ControlsSide == ControlsLeft && win.SafeInset.Left > 0 {
		// Symmetric root padding cannot cover the traffic lights on macOS, so
		// prepend a spacer that pushes Leading content past SafeInset.Left
		// without shifting the centered Center slot off-axis.
		leadingChildren = append(leadingChildren, View(ViewProps{
			Style: style.S().
				Width(style.Px(max(0, win.SafeInset.Left-10))).
				Height(style.Px(1)).
				Flex(0, 0, style.Auto),
		}))
	}
	if props.Leading != nil {
		leadingChildren = append(leadingChildren, props.Leading)
	}
	var centerChildren []kitex.Node
	if props.Center != nil {
		centerChildren = append(centerChildren, props.Center)
	} else if props.Title != "" {
		centerChildren = append(centerChildren, Text(TextProps{
			ID: baseID + "-title",
			Style: style.S().
				FontSize(13).
				FontWeight(style.FontWeightSemiBold).
				Color(titleColor).
				WhiteSpace(style.WhiteSpaceNoWrap),
		}, kitex.Text(props.Title)))
	}
	var trailingChildren []kitex.Node
	if props.Trailing != nil {
		trailingChildren = append(trailingChildren, props.Trailing)
	}
	// The trailing group's flex-row gap; caption buttons override it with the
	// active OS/DE preset's spacing when controls are shown.
	trailingGroupStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyEnd).
		Flex(1, 1, style.Px(0)).
		MinWidth(style.Px(0)).
		Gap(6)
	if *showControls {
		icons := captionPreset.icons
		maxTmpl := icons.maximize
		if win.Maximized {
			maxTmpl = icons.restore
		}
		closeBtn := captionBtn(baseID+"-close",
			captionIcon(icons.close, closeHovered()),
			ctrl.Close,
			captionBtnStyle(closeHovered(), true),
		)
		closeBtn = View(ViewProps{
			Style: style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				Flex(0, 0, style.Auto),
			Ref: refCallback(func(n kitex.HostNode) {
				el, ok := n.(*element.ViewElement)
				if !ok {
					return
				}
				doc := getDoc()
				if doc == nil {
					return
				}
				el.AddEventListener(event.EventMouseEnter, func(event.Event) { setCloseHovered(true) })
				el.AddEventListener(event.EventMouseLeave, func(event.Event) { setCloseHovered(false) })
			}),
		}, closeBtn)
		trailingChildren = append(trailingChildren,
			captionBtn(baseID+"-minimize", captionIcon(icons.minimize, false), ctrl.Minimize, captionBtnStyle(false, false)),
			captionBtn(baseID+"-maximize", captionIcon(maxTmpl, false), ctrl.ToggleMaximize, captionBtnStyle(false, false)),
			closeBtn,
		)
		// Windows caption buttons sit flush against the top-right corner, so
		// the trailing group carries no inter-button gap.
		if captionPreset.gap > 0 {
			trailingGroupStyle = trailingGroupStyle.Gap(captionPreset.gap)
		} else {
			trailingGroupStyle = trailingGroupStyle.Gap(0)
		}
	}

	return View(ViewProps{
		ID:    props.ID,
		Role:  "banner",
		Ref:   rootRef,
		Style: barStyle,
		OnMouseDown: func(ev *event.MouseEvent) {
			handleMouseDown(ev)
		},
	},
		View(ViewProps{
			Style: style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				JustifyContent(style.JustifyStart).
				Flex(1, 1, style.Px(0)).
				MinWidth(style.Px(0)).
				Gap(6),
		}, leadingChildren...),
		View(ViewProps{
			Style: style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				JustifyContent(style.JustifyCenter).
				Flex(0, 1, style.Auto).
				MinWidth(style.Px(0)),
		}, centerChildren...),
		View(ViewProps{
			Style: trailingGroupStyle,
		}, trailingChildren...),
	)
})
