package main

import (
	"fmt"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// setBgOpacity records the selected background-opacity preset on the shared
// store and logs the change so every mounted view re-renders consistently.
func setBgOpacity(store *capabilitiesStore, op bgOpacity) {
	store.update(func(st *capabilitiesSnapshot) {
		st.BgOpacity = op
		msg := "Appearance: background opacity -> " + op.logLabel()
		st.LastMenuEvent = msg
		store.appendLogLocked(st, msg)
	})
}

type AppearanceSectionProps struct {
	Store             *capabilitiesStore
	Snap              capabilitiesSnapshot
	Styles            Styles
	Theme             gfx.Theme
	MainBackdrop      gfx.Backdrop
	SetThemePref      func(gfx.Preference)
	SetMainOpacity    func(float32)
	SetMainBackdrop   func(gfx.Backdrop)
	SetPanelBackdrop  func(gfx.Backdrop)
	SetCustomTitleBar func(bool)
	ShowCustomWindow  func()
}

// AppearanceSection is the card for theme, backdrop and opacity controls.
var AppearanceSection = kitex.FC("AppearanceSection", func(p AppearanceSectionProps) kitex.Node {
	s := p.Styles

	return gfx.View(gfx.ViewProps{ID: "card-appearance", Style: s.Card},
		CardHeader.Props(CardHeaderProps{
			Styles: s,
			Title:  "Appearance & Backdrops",
			Pill: gfx.View.Style(s.PillMuted,
				kitex.Text("Per-Surface Live"),
			),
		}),
		gfx.View.Style(s.Body,
			kitex.Text("Switch main window and tray panel backdrops independently. "+
				"Selecting Sidebar keeps only the left navigation vibrant while the "+
				"main pane stays opaque via style.Q().Backdrop(BackdropSidebar)."),
		),
		BackdropControls.Props(p),
		OpacityControls.Props(p),
		GlassControls.Props(GlassControlsProps{
			Store:        p.Store,
			Styles:       s,
			Theme:        p.Theme,
			MainBackdrop: p.MainBackdrop,
		}),
		ThemeReadout.Props(ThemeReadoutProps{Styles: s, Theme: p.Theme}),
	)
})

// BackdropControls picks the backdrops and the title bar mode.
var BackdropControls = kitex.FC("BackdropControls", func(p AppearanceSectionProps) kitex.Node {
	s := p.Styles

	showCustomWindow := func() {
		p.ShowCustomWindow()
	}

	return kitex.Fragment(
		ChipRow.Props(ChipRowProps{
			Styles: s,
			Label:  "Main Window:",
			Chips:  chipsOf(winBackdropChoices, p.MainBackdrop, p.SetMainBackdrop),
		}),
		ChipRow.Props(ChipRowProps{
			Styles: s,
			Label:  "Tray Panel:",
			Chips:  chipsOf(panelBackdropChoices, p.Snap.PanelBackdrop, p.SetPanelBackdrop),
		}),
		ChipRow.Props(ChipRowProps{
			Styles: s,
			Label:  "TitleBar:",
			Chips:  chipsOf(titleBarChoices, p.Snap.CustomTitleBar, p.SetCustomTitleBar),
		},
			gfx.Button(gfx.ButtonProps{
				ID:      "btn-open-custom-titlebar",
				Style:   s.Quiet,
				OnPress: showCustomWindow,
			},
				kitex.Text("Open Custom Titlebar Window"),
			),
		),
	)
})

// OpacityControls picks the window, background and card-surface opacity.
var OpacityControls = kitex.FC("OpacityControls", func(p AppearanceSectionProps) kitex.Node {
	s := p.Styles

	winOpacity := gfx.UseWindowOpacity()

	setBg := func(op bgOpacity) {
		setBgOpacity(p.Store, op)
	}

	setSurface := func(op surfaceOpacity) {
		p.Store.update(func(st *capabilitiesSnapshot) {
			st.SurfaceOpacity = op
			msg := "Appearance: card surface -> " + string(op)
			st.LastMenuEvent = msg
			p.Store.appendLogLocked(st, msg)
		})
	}

	return kitex.Fragment(
		ChipRow.Props(ChipRowProps{
			Styles: s,
			Label:  "Window Opacity:",
			Chips:  chipsOf(windowOpacityChoices, winOpacity, p.SetMainOpacity),
		},
			gfx.View(gfx.ViewProps{ID: "window-opacity-readout", Style: s.Mono},
				kitex.Textf("%.0f%%", winOpacity*100),
			),
		),
		ChipRow.Props(ChipRowProps{
			Styles: s,
			Label:  "Background Opacity:",
			Chips:  chipsOf(bgChoices, p.Snap.BgOpacity, setBg),
		},
			gfx.View(gfx.ViewProps{ID: "bg-opacity-readout", Style: s.Mono},
				kitex.Text(p.Snap.BgOpacity.readoutLabel()),
			),
		),
		ChipRow.Props(ChipRowProps{
			Styles: s,
			Label:  "Card Surface:",
			Chips:  chipsOf(surfaceChoices, p.Snap.SurfaceOpacity, setSurface),
		}),
	)
})

// GlassControlsProps configures GlassControls.
type GlassControlsProps struct {
	Store        *capabilitiesStore
	Styles       Styles
	Theme        gfx.Theme
	MainBackdrop gfx.Backdrop
}

// GlassControls opens the in-window glass preview and owns its settings.
var GlassControls = kitex.FC("GlassControls", func(p GlassControlsProps) kitex.Node {
	s := p.Styles

	open, setOpen := kitex.UseState(false)
	blur, setBlur := kitex.UseState(float32(14))
	alpha, setAlpha := kitex.UseState(uint8(92))

	openGlass := func() {
		setOpen(true)
		p.Store.log("Appearance: opened CSS BackdropFilter overlay")
	}

	closeGlass := func() {
		setOpen(false)
	}

	return kitex.Fragment(
		ControlRow.Props(ControlRowProps{Styles: s, Label: "In-Window Glass:"},
			gfx.Button(gfx.ButtonProps{
				ID:      "btn-toggle-css-glass",
				Style:   s.Quiet,
				OnPress: openGlass,
			},
				kitex.Text("Preview CSS BackdropFilter Overlay"),
			),
		),
		kitex.If(open(), func() kitex.Node {
			return GlassDialog.Props(GlassDialogProps{
				Styles:       s,
				Theme:        p.Theme,
				MainBackdrop: p.MainBackdrop,
				Blur:         blur(),
				Alpha:        alpha(),
				SetBlur:      setBlur,
				SetAlpha:     setAlpha,
				OnClose:      closeGlass,
			})
		}),
	)
})

// GlassDialogProps configures a GlassDialog.
type GlassDialogProps struct {
	Styles       Styles
	Theme        gfx.Theme
	MainBackdrop gfx.Backdrop
	Blur         float32
	Alpha        uint8
	SetBlur      func(float32)
	SetAlpha     func(uint8)
	OnClose      func()
}

// GlassDialog is a modal whose card blurs the app behind it.
var GlassDialog = kitex.FC("GlassDialog", func(p GlassDialogProps) kitex.Node {
	s := p.Styles

	scrim := style.S().Background(style.RGBA(15, 23, 42, 42))
	if p.Blur > 0 {
		scrim = scrim.BackdropFilter(style.BackdropBlur(p.Blur).Saturate(1.25))
	}

	modalBg := style.RGBA(255, 255, 255, p.Alpha)
	modalBorder := demoutil.LightGlassBorder
	modalShadow := demoutil.LightGlassCardShadow
	modalText := demoutil.Ink
	if p.Theme.Scheme == gfx.ColorSchemeDark {
		modalBg = style.RGBA(20, 27, 42, p.Alpha)
		modalBorder = demoutil.DarkGlassBorder
		modalShadow = demoutil.DarkGlassCardShadow
		modalText = demoutil.DarkInk
	}

	modalCard := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(10).
		Width(style.Px(420)).
		Padding(20).
		Background(modalBg).
		Color(modalText).
		Border(style.BorderRounded(1, modalBorder, 14)).
		BoxShadow(modalShadow)
	if p.Blur > 0 {
		modalCard = modalCard.BackdropFilter(style.BackdropBlur(p.Blur * 1.25).Saturate(1.35))
	}

	return gfx.Dialog(gfx.DialogProps{
		ID:              "css-glass-dialog",
		AccessibleLabel: "CSS BackdropFilter glass overlay",
		Style:           scrim,
		OnCancel:        p.OnClose,
	},
		gfx.View.Style(modalCard,
			CardHeader.Props(CardHeaderProps{
				Styles: s,
				Title:  "Layered Glass Preview",
				Pill: gfx.View.Style(s.Pill,
					kitex.Text(backdropDisplayLabel(p.MainBackdrop)),
				),
			}),
			gfx.View.Style(s.Body,
				kitex.Text("OS Backdrop blurs the desktop behind the window, while CSS "+
					"BackdropFilter blurs Kite's own cards behind this floating modal."),
			),
			ChipRow.Props(ChipRowProps{
				Styles: s,
				Label:  "CSS Blur:",
				Chips:  chipsOf(blurChoices, p.Blur, p.SetBlur),
			}),
			ChipRow.Props(ChipRowProps{
				Styles: s,
				Label:  "Card Alpha:",
				Chips:  chipsOf(alphaChoices, p.Alpha, p.SetAlpha),
			}),
			gfx.View.Style(s.Row,
				gfx.Button(gfx.ButtonProps{
					ID:      "btn-close-css-glass",
					Style:   s.Primary,
					OnPress: p.OnClose,
				},
					kitex.Text("Close Overlay"),
				),
			),
		),
	)
})

// ThemeReadoutProps configures a ThemeReadout.
type ThemeReadoutProps struct {
	Styles Styles
	Theme  gfx.Theme
}

// ThemeReadout shows the accent color and the OS theme flags as text.
var ThemeReadout = kitex.FC("ThemeReadout", func(p ThemeReadoutProps) kitex.Node {
	s := p.Styles

	accentHex := "default"
	accentColor := demoutil.Accent
	if p.Theme.HasAccent() {
		ac := p.Theme.Accent
		accentHex = fmt.Sprintf("#%02x%02x%02x", ac.R, ac.G, ac.B)
		accentColor = style.ColorFromStd(ac)
	}
	swatch := style.S().
		Width(style.Px(14)).
		Height(style.Px(14)).
		Background(accentColor).
		Border(style.BorderRounded(1, demoutil.Line, 4))

	return gfx.View.Style(s.PreviewBox,
		gfx.View.Style(swatch),
		gfx.View(gfx.ViewProps{ID: "appearance-theme-readout", Style: s.Mono},
			kitex.Textf("OS: %s • Active: %s • Accent: %s • RM=%v HC=%v RT=%v",
				p.Theme.SystemScheme, p.Theme.Scheme, accentHex,
				p.Theme.ReducedMotion, p.Theme.HighContrast, p.Theme.ReducedTransparency),
		),
	)
})

// CustomTitleBarWindowView renders the hidden companion window that showcases
// real OS custom titlebar chrome (TitleBarCustom) side by side with the
// Kite-drawn headerbar, live window-control status, and hamburger menu.
var CustomTitleBarWindowView = kitex.FC(
	"CustomTitleBarWindowView",
	func(p SectionProps) kitex.Node {
		store := p.Store
		snap := useCapabilitiesStore(store)
		th := gfx.UseTheme()
		pal := resolveThemePalette(th)
		s := themed(pal)
		s = applyPageBackgroundOpacity(s, pal, snap.BgOpacity)
		fullBackdropQ := style.Q().Backdrop(style.BackdropWindow, style.BackdropPanel)
		darkFullBackdropQ := style.Q().Dark().Backdrop(style.BackdropWindow, style.BackdropPanel)
		s = applyGlassBackdropStyles(s, snap.SurfaceOpacity, fullBackdropQ, darkFullBackdropQ)
		s = applyReducedTransparencyStyles(s, pal, snap.BgOpacity)

		effBackdrop := gfx.UseBackdrop()
		// The companion window mirrors the main window's registered AppMenu.
		gfx.UseAppMenu(buildMainMenuBar(store, snap, p.Actions))

		return gfx.View(gfx.ViewProps{ID: "custom-titlebar-page", Style: s.Page},
			gfx.TitleBar.Props(gfx.TitleBarProps{
				ID:    "custom-titlebar-bar",
				Title: "Kite Custom Titlebar",
				Leading: gfx.MenuButton.Props(gfx.MenuButtonProps{
					ID: "custom-titlebar-menu-btn",
				}),
				Trailing: gfx.View(gfx.ViewProps{ID: "custom-titlebar-pill", Style: s.Pill},
					kitex.Text(backdropDisplayLabel(effBackdrop)),
				),
			}),
			gfx.View.Style(s.Body,
				WindowControlsCard.Props(WindowControlsCardProps{
					Store:  store,
					Styles: s,
					Snap:   snap,
				}),
			),
		)
	},
)

// WindowControlsCardProps configures a WindowControlsCard.
type WindowControlsCardProps struct {
	Store  *capabilitiesStore
	Styles Styles
	Snap   capabilitiesSnapshot
}

// WindowControlsCard shows live window-control state for the companion window.
var WindowControlsCard = kitex.FC("WindowControlsCard", func(
	p WindowControlsCardProps,
) kitex.Node {
	s := p.Styles
	store := p.Store

	ctrl := gfx.UseWindowControls()
	effBackdrop := gfx.UseBackdrop()
	winOpacity := gfx.UseWindowOpacity()
	getDoc := gfx.UseDocument()

	setBackdrop := func(b gfx.Backdrop) {
		if doc := getDoc(); doc != nil {
			if eng, ok := dom.HostAs[*gfx.Engine](doc); ok {
				eng.SetBackdrop(b)
			}
		}
		store.log(fmt.Sprintf("CustomTitlebarWindow: backdrop -> %s", b))
	}

	setOpacity := func(v float32) {
		if doc := getDoc(); doc != nil {
			if eng, ok := dom.HostAs[*gfx.Engine](doc); ok {
				eng.SetOpacity(v)
			}
		}
		store.log(fmt.Sprintf("CustomTitlebarWindow: opacity -> %.0f%%", v*100))
	}

	setBg := func(op bgOpacity) {
		setBgOpacity(store, op)
	}

	statusText := fmt.Sprintf(
		"Maximized: %v   •   ControlsOnLeft: %v   •   "+
			"SafeInset: %.0f/%.0f/%.0f/%.0f   •   CustomTitleBar: %v",
		ctrl.Maximized, ctrl.ControlsOnLeft,
		ctrl.SafeInset.Top, ctrl.SafeInset.Right, ctrl.SafeInset.Bottom, ctrl.SafeInset.Left,
		ctrl.CustomTitleBar)

	return gfx.View(gfx.ViewProps{ID: "card-custom-titlebar", Style: s.Card},
		CardHeader.Props(CardHeaderProps{
			Styles: s,
			Title:  "Window Controls",
			Pill: gfx.View.Style(s.PillMuted,
				kitex.Text("Live Host State"),
			),
		}),
		gfx.View.Style(s.Body,
			kitex.Text("This window runs with OS-extended custom titlebar chrome "+
				"(TitleBarCustom). Drag the headerbar to move the window, double-click "+
				"to maximize, and right-click for the window menu. The Kite-drawn "+
				"TitleBar above mirrors the hamburger menu from the main window. With "+
				"Backdrop: None and Background Opacity below 100%, the desktop shows "+
				"straight through the window."),
		),
		ChipRow.Props(ChipRowProps{
			Styles: s,
			Label:  "Backdrop:",
			Chips:  chipsOf(customBackdropChoices, effBackdrop, setBackdrop),
		}),
		ChipRow.Props(ChipRowProps{
			Styles: s,
			Label:  "Window Opacity:",
			Chips:  chipsOf(customOpacityChoices, winOpacity, setOpacity),
		},
			gfx.View(gfx.ViewProps{ID: "custom-window-opacity-readout", Style: s.Mono},
				kitex.Textf("%.0f%%", winOpacity*100),
			),
		),
		ChipRow.Props(ChipRowProps{
			Styles: s,
			Label:  "Background Opacity:",
			Chips:  chipsOf(customBgChoices, p.Snap.BgOpacity, setBg),
		},
			gfx.View(gfx.ViewProps{ID: "custom-bg-opacity-readout", Style: s.Mono},
				kitex.Text(p.Snap.BgOpacity.readoutLabel()),
			),
		),
		gfx.View(gfx.ViewProps{ID: "custom-titlebar-status", Style: s.Mono},
			kitex.Text(statusText),
		),
	)
})

var winBackdropChoices = []choice[gfx.Backdrop]{
	{"btn-win-backdrop-" + gfx.BackdropNone.String(), "None", gfx.BackdropNone},
	{"btn-win-backdrop-" + gfx.BackdropWindow.String(), "Window", gfx.BackdropWindow},
	{"btn-win-backdrop-" + gfx.BackdropSidebar.String(), "Sidebar", gfx.BackdropSidebar},
	{"btn-win-backdrop-" + gfx.BackdropPanel.String(), "Panel", gfx.BackdropPanel},
}

var panelBackdropChoices = []choice[gfx.Backdrop]{
	{"btn-panel-backdrop-" + gfx.BackdropNone.String(), "None", gfx.BackdropNone},
	{"btn-panel-backdrop-" + gfx.BackdropPanel.String(), "Panel", gfx.BackdropPanel},
	{"btn-panel-backdrop-" + gfx.BackdropWindow.String(), "Window", gfx.BackdropWindow},
}

var titleBarChoices = []choice[bool]{
	{"btn-titlebar-native", "Native", false},
	{"btn-titlebar-custom", "Custom (≡)", true},
}

var windowOpacityChoices = []choice[float32]{
	{"btn-opacity-100", "100%", 1.0},
	{"btn-opacity-90", "90%", 0.9},
	{"btn-opacity-75", "75%", 0.75},
	{"btn-opacity-50", "50%", 0.5},
}

var surfaceChoices = []choice[surfaceOpacity]{
	{"btn-surface-" + string(surfaceUltra), "Ultra (15%)", surfaceUltra},
	{"btn-surface-" + string(surfaceGlass), "Glass (30%)", surfaceGlass},
	{"btn-surface-" + string(surfaceBalanced), "Balanced (50%)", surfaceBalanced},
	{"btn-surface-" + string(surfaceSolid), "Solid (95%)", surfaceSolid},
}

var bgChoices = bgChoicesFor("btn-bg-opacity-")

var customBgChoices = bgChoicesFor("custom-btn-bg-opacity-")

func bgChoicesFor(prefix string) []choice[bgOpacity] {
	return []choice[bgOpacity]{
		{prefix + "auto", "Auto", bgOpacityAuto},
		{prefix + "100", "100%", bgOpacity100},
		{prefix + "85", "85%", bgOpacity85},
		{prefix + "65", "65%", bgOpacity65},
		{prefix + "40", "40%", bgOpacity40},
		{prefix + "0", "0%", bgOpacity0},
	}
}

var blurChoices = []choice[float32]{
	{"btn-css-blur-0", "0px", 0},
	{"btn-css-blur-8", "8px", 8},
	{"btn-css-blur-14", "14px", 14},
	{"btn-css-blur-24", "24px", 24},
}

var alphaChoices = []choice[uint8]{
	{"btn-css-alpha-46", "18%", 46},
	{"btn-css-alpha-92", "36%", 92},
	{"btn-css-alpha-168", "66%", 168},
}

var customBackdropChoices = []choice[gfx.Backdrop]{
	{"custom-btn-backdrop-none", "None", gfx.BackdropNone},
	{"custom-btn-backdrop-window", "Window", gfx.BackdropWindow},
}

var customOpacityChoices = []choice[float32]{
	{"custom-btn-opacity-100", "100%", 1.0},
	{"custom-btn-opacity-75", "75%", 0.75},
	{"custom-btn-opacity-50", "50%", 0.5},
}
