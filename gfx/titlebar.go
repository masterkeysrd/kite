package gfx

import (
	"image"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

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

	bg := pal.BarBg
	if backdropActive {
		bg = style.Transparent
	}

	titleColor := pal.Text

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
		Color(pal.Text).
		Border(style.Border{
			Widths: style.Edges{Bottom: 1},
			Color:  pal.BarBorder,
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
		Class: chrome.TitleBarClass,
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
