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

var AppearanceSection = kitex.FC("AppearanceSection", func(p AppearanceSectionProps) kitex.Node {
	s := p.Styles
	cssGlassOpen, setCSSGlassOpen := kitex.UseState(false)
	cssBlur, setCSSBlur := kitex.UseState(float32(14))
	cssAlpha, setCSSAlpha := kitex.UseState(uint8(92))
	winOpacity := gfx.UseWindowOpacity()

	opacitySteps := []struct {
		value float32
		id    string
		label string
	}{
		{1.0, "btn-opacity-100", "100%"},
		{0.9, "btn-opacity-90", "90%"},
		{0.75, "btn-opacity-75", "75%"},
		{0.5, "btn-opacity-50", "50%"},
	}
	opacityBtns := make([]kitex.Node, 0, len(opacitySteps))
	for _, os := range opacitySteps {
		value, id := os.value, os.id
		btnStyle := s.Chip
		if winOpacity == value {
			btnStyle = s.ChipActive
		}
		opacityBtns = append(opacityBtns, gfx.Button(gfx.ButtonProps{
			ID:      id,
			Style:   btnStyle,
			OnPress: func() { p.SetMainOpacity(value) },
		}, kitex.Text(os.label)))
	}

	winBackdrops := []struct {
		kind  gfx.Backdrop
		label string
	}{
		{gfx.BackdropNone, "None"},
		{gfx.BackdropWindow, "Window"},
		{gfx.BackdropSidebar, "Sidebar"},
		{gfx.BackdropPanel, "Panel"},
	}
	winBtns := make([]kitex.Node, 0, len(winBackdrops))
	for _, bd := range winBackdrops {
		kind := bd.kind
		btnStyle := s.Chip
		if p.MainBackdrop == kind {
			btnStyle = s.ChipActive
		}
		winBtns = append(winBtns, gfx.Button(gfx.ButtonProps{
			ID:      "btn-win-backdrop-" + kind.String(),
			Style:   btnStyle,
			OnPress: func() { p.SetMainBackdrop(kind) },
		}, kitex.Text(bd.label)))
	}

	panelBackdrops := []struct {
		kind  gfx.Backdrop
		label string
	}{
		{gfx.BackdropNone, "None"},
		{gfx.BackdropPanel, "Panel"},
		{gfx.BackdropWindow, "Window"},
	}
	panelBtns := make([]kitex.Node, 0, len(panelBackdrops))
	for _, bd := range panelBackdrops {
		kind := bd.kind
		btnStyle := s.Chip
		if p.Snap.PanelBackdrop == kind {
			btnStyle = s.ChipActive
		}
		panelBtns = append(panelBtns, gfx.Button(gfx.ButtonProps{
			ID:      "btn-panel-backdrop-" + kind.String(),
			Style:   btnStyle,
			OnPress: func() { p.SetPanelBackdrop(kind) },
		}, kitex.Text(bd.label)))
	}

	titleBarModes := []struct {
		custom bool
		id     string
		label  string
	}{
		{false, "btn-titlebar-native", "Native"},
		{true, "btn-titlebar-custom", "Custom (≡)"},
	}
	titleBarBtns := make([]kitex.Node, 0, len(titleBarModes))
	for _, tm := range titleBarModes {
		custom := tm.custom
		btnStyle := s.Chip
		if p.Snap.CustomTitleBar == custom {
			btnStyle = s.ChipActive
		}
		titleBarBtns = append(titleBarBtns, gfx.Button(gfx.ButtonProps{
			ID:      tm.id,
			Style:   btnStyle,
			OnPress: func() { p.SetCustomTitleBar(custom) },
		}, kitex.Text(tm.label)))
	}

	surfaces := []struct {
		op    surfaceOpacity
		label string
	}{
		{surfaceUltra, "Ultra (15%)"},
		{surfaceGlass, "Glass (30%)"},
		{surfaceBalanced, "Balanced (50%)"},
		{surfaceSolid, "Solid (95%)"},
	}
	surfaceBtns := make([]kitex.Node, 0, len(surfaces))
	for _, sf := range surfaces {
		op := sf.op
		btnStyle := s.Chip
		if p.Snap.SurfaceOpacity == op {
			btnStyle = s.ChipActive
		}
		surfaceBtns = append(surfaceBtns, gfx.Button(gfx.ButtonProps{
			ID:    "btn-surface-" + string(op),
			Style: btnStyle,
			OnPress: func() {
				p.Store.update(func(st *capabilitiesSnapshot) {
					st.SurfaceOpacity = op
					msg := "Appearance: card surface -> " + string(op)
					st.LastMenuEvent = msg
					p.Store.appendLogLocked(st, msg)
				})
			},
		}, kitex.Text(sf.label)))
	}

	bgSteps := []struct {
		op    bgOpacity
		id    string
		label string
	}{
		{bgOpacityAuto, "btn-bg-opacity-auto", "Auto"},
		{bgOpacity100, "btn-bg-opacity-100", "100%"},
		{bgOpacity85, "btn-bg-opacity-85", "85%"},
		{bgOpacity65, "btn-bg-opacity-65", "65%"},
		{bgOpacity40, "btn-bg-opacity-40", "40%"},
		{bgOpacity0, "btn-bg-opacity-0", "0%"},
	}
	bgBtns := make([]kitex.Node, 0, len(bgSteps))
	for _, bs := range bgSteps {
		op, id := bs.op, bs.id
		btnStyle := s.Chip
		if p.Snap.BgOpacity == op {
			btnStyle = s.ChipActive
		}
		bgBtns = append(bgBtns, gfx.Button(gfx.ButtonProps{
			ID:      id,
			Style:   btnStyle,
			OnPress: func() { setBgOpacity(p.Store, op) },
		}, kitex.Text(bs.label)))
	}

	accentHex := "default"
	accentColor := demoutil.Accent
	if p.Theme.HasAccent() {
		ac := p.Theme.Accent
		accentHex = fmt.Sprintf("#%02x%02x%02x", ac.R, ac.G, ac.B)
		accentColor = style.ColorFromStd(ac)
	}
	readout := fmt.Sprintf("OS: %s • Active: %s • Accent: %s • RM=%v HC=%v RT=%v",
		p.Theme.SystemScheme, p.Theme.Scheme, accentHex,
		p.Theme.ReducedMotion, p.Theme.HighContrast, p.Theme.ReducedTransparency)

	var cssGlassModal kitex.Node = kitex.Empty()
	if cssGlassOpen() {
		scrim := style.S().Background(style.RGBA(15, 23, 42, 42))
		if b := cssBlur(); b > 0 {
			scrim = scrim.BackdropFilter(style.BackdropBlur(b).Saturate(1.25))
		}
		modalBg := style.RGBA(255, 255, 255, cssAlpha())
		modalBorder := demoutil.LightGlassBorder
		modalShadow := demoutil.LightGlassCardShadow
		modalText := demoutil.Ink
		if p.Theme.Scheme == gfx.ColorSchemeDark {
			modalBg = style.RGBA(20, 27, 42, cssAlpha())
			modalBorder = demoutil.DarkGlassBorder
			modalShadow = demoutil.DarkGlassCardShadow
			modalText = demoutil.DarkInk
		}

		blurSteps := []struct {
			px    float32
			label string
		}{
			{0, "0px"},
			{8, "8px"},
			{14, "14px"},
			{24, "24px"},
		}
		blurBtns := make([]kitex.Node, 0, len(blurSteps))
		for _, bs := range blurSteps {
			px := bs.px
			st := s.Chip
			if cssBlur() == px {
				st = s.ChipActive
			}
			blurBtns = append(blurBtns, gfx.Button(gfx.ButtonProps{
				ID:      fmt.Sprintf("btn-css-blur-%.0f", px),
				Style:   st,
				OnPress: func() { setCSSBlur(px) },
			}, kitex.Text(bs.label)))
		}

		alphaSteps := []struct {
			a     uint8
			label string
		}{
			{46, "18%"},
			{92, "36%"},
			{168, "66%"},
		}
		alphaBtns := make([]kitex.Node, 0, len(alphaSteps))
		for _, as := range alphaSteps {
			a := as.a
			st := s.Chip
			if cssAlpha() == a {
				st = s.ChipActive
			}
			alphaBtns = append(alphaBtns, gfx.Button(gfx.ButtonProps{
				ID:      fmt.Sprintf("btn-css-alpha-%d", a),
				Style:   st,
				OnPress: func() { setCSSAlpha(a) },
			}, kitex.Text(as.label)))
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
		if b := cssBlur(); b > 0 {
			modalCard = modalCard.BackdropFilter(style.BackdropBlur(b * 1.25).Saturate(1.35))
		}

		cssGlassModal = gfx.Dialog(gfx.DialogProps{
			ID:              "css-glass-dialog",
			AccessibleLabel: "CSS BackdropFilter glass overlay",
			Style:           scrim,
			OnCancel:        func() { setCSSGlassOpen(false) },
		}, gfx.View(gfx.ViewProps{Style: modalCard},
			gfx.View(gfx.ViewProps{Style: s.CardHeader},
				gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("Layered Glass Preview")),
				gfx.View(gfx.ViewProps{Style: s.Pill}, kitex.Text(backdropDisplayLabel(p.MainBackdrop))),
			),
			gfx.View(gfx.ViewProps{Style: s.Body},
				kitex.Text("OS Backdrop blurs the desktop behind the window, while CSS BackdropFilter blurs Kite's own cards behind this floating modal."),
			),
			gfx.View(gfx.ViewProps{Style: s.WrapRow},
				gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("CSS Blur:")),
				gfx.View(gfx.ViewProps{Style: s.WrapRow}, blurBtns...),
			),
			gfx.View(gfx.ViewProps{Style: s.WrapRow},
				gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("Card Alpha:")),
				gfx.View(gfx.ViewProps{Style: s.WrapRow}, alphaBtns...),
			),
			gfx.View(gfx.ViewProps{Style: s.Row},
				gfx.Button(gfx.ButtonProps{
					ID:      "btn-close-css-glass",
					Style:   s.Primary,
					OnPress: func() { setCSSGlassOpen(false) },
				}, kitex.Text("Close Overlay")),
			),
		))
	}

	bgOpacityText := p.Snap.BgOpacity.readoutLabel()

	return gfx.View(gfx.ViewProps{ID: "card-appearance", Style: s.Card},
		gfx.View(gfx.ViewProps{Style: s.CardHeader},
			gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("Appearance & Backdrops")),
			gfx.View(gfx.ViewProps{Style: s.PillMuted}, kitex.Text("Per-Surface Live")),
		),
		gfx.View(gfx.ViewProps{Style: s.Body},
			kitex.Text("Switch main window and tray panel backdrops independently. Selecting Sidebar keeps only the left navigation vibrant while the main pane stays opaque via style.Q().Backdrop(BackdropSidebar)."),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("Main Window:")),
			gfx.View(gfx.ViewProps{Style: s.WrapRow}, winBtns...),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("Tray Panel:")),
			gfx.View(gfx.ViewProps{Style: s.WrapRow}, panelBtns...),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("TitleBar:")),
			gfx.View(gfx.ViewProps{Style: s.WrapRow}, titleBarBtns...),
			gfx.Button(gfx.ButtonProps{
				ID:      "btn-open-custom-titlebar",
				Style:   s.Quiet,
				OnPress: func() { p.ShowCustomWindow() },
			}, kitex.Text("Open Custom Titlebar Window")),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("Window Opacity:")),
			gfx.View(gfx.ViewProps{Style: s.WrapRow}, opacityBtns...),
			gfx.View(gfx.ViewProps{ID: "window-opacity-readout", Style: s.Mono}, kitex.Text(fmt.Sprintf("%.0f%%", winOpacity*100))),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("Background Opacity:")),
			gfx.View(gfx.ViewProps{Style: s.WrapRow}, bgBtns...),
			gfx.View(gfx.ViewProps{ID: "bg-opacity-readout", Style: s.Mono}, kitex.Text(bgOpacityText)),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("Card Surface:")),
			gfx.View(gfx.ViewProps{Style: s.WrapRow}, surfaceBtns...),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("In-Window Glass:")),
			gfx.Button(gfx.ButtonProps{
				ID:    "btn-toggle-css-glass",
				Style: s.Quiet,
				OnPress: func() {
					setCSSGlassOpen(true)
					p.Store.log("Appearance: opened CSS BackdropFilter overlay")
				},
			}, kitex.Text("Preview CSS BackdropFilter Overlay")),
		),
		gfx.View(gfx.ViewProps{Style: s.PreviewBox},
			gfx.View(gfx.ViewProps{
				Style: style.S().
					Width(style.Px(14)).
					Height(style.Px(14)).
					Background(accentColor).
					Border(style.BorderRounded(1, demoutil.Line, 4)),
			}),
			gfx.View(gfx.ViewProps{ID: "appearance-theme-readout", Style: s.Mono}, kitex.Text(readout)),
		),
		cssGlassModal,
	)
})

// CustomTitleBarWindowView renders the hidden companion window that showcases
// real OS custom titlebar chrome (TitleBarCustom) side by side with the
// Kite-drawn headerbar, live window-control status, and hamburger menu.
var CustomTitleBarWindowView = kitex.FC("CustomTitleBarWindowView", func(p SectionProps) kitex.Node {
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

	ctrl := gfx.UseWindowControls()
	effBackdrop := gfx.UseBackdrop()
	winOpacity := gfx.UseWindowOpacity()
	// The companion window mirrors the main window's registered AppMenu.
	gfx.UseAppMenu(buildMainMenuBar(store, snap, p.Actions))

	getDoc := gfx.UseDocument()
	setCustomWinOpacity := func(v float32) {
		if doc := getDoc(); doc != nil {
			if eng, ok := dom.HostAs[*gfx.Engine](doc); ok {
				eng.SetOpacity(v)
			}
		}
		store.log(fmt.Sprintf("CustomTitlebarWindow: opacity -> %.0f%%", v*100))
	}

	setCustomWinBackdrop := func(b gfx.Backdrop) {
		if doc := getDoc(); doc != nil {
			if eng, ok := dom.HostAs[*gfx.Engine](doc); ok {
				eng.SetBackdrop(b)
			}
		}
		store.log(fmt.Sprintf("CustomTitlebarWindow: backdrop -> %s", b))
	}

	customBackdrops := []struct {
		kind  gfx.Backdrop
		id    string
		label string
	}{
		{gfx.BackdropNone, "custom-btn-backdrop-none", "None"},
		{gfx.BackdropWindow, "custom-btn-backdrop-window", "Window"},
	}
	customBackdropBtns := make([]kitex.Node, 0, len(customBackdrops))
	for _, bd := range customBackdrops {
		kind, id := bd.kind, bd.id
		btnStyle := s.Chip
		if effBackdrop == kind {
			btnStyle = s.ChipActive
		}
		customBackdropBtns = append(customBackdropBtns, gfx.Button(gfx.ButtonProps{
			ID:      id,
			Style:   btnStyle,
			OnPress: func() { setCustomWinBackdrop(kind) },
		}, kitex.Text(bd.label)))
	}

	winOpacitySteps := []struct {
		value float32
		id    string
		label string
	}{
		{1.0, "custom-btn-opacity-100", "100%"},
		{0.75, "custom-btn-opacity-75", "75%"},
		{0.5, "custom-btn-opacity-50", "50%"},
	}
	customOpacityBtns := make([]kitex.Node, 0, len(winOpacitySteps))
	for _, os := range winOpacitySteps {
		value, id := os.value, os.id
		btnStyle := s.Chip
		if winOpacity == value {
			btnStyle = s.ChipActive
		}
		customOpacityBtns = append(customOpacityBtns, gfx.Button(gfx.ButtonProps{
			ID:      id,
			Style:   btnStyle,
			OnPress: func() { setCustomWinOpacity(value) },
		}, kitex.Text(os.label)))
	}

	bgSteps := []struct {
		op    bgOpacity
		id    string
		label string
	}{
		{bgOpacityAuto, "custom-btn-bg-opacity-auto", "Auto"},
		{bgOpacity100, "custom-btn-bg-opacity-100", "100%"},
		{bgOpacity85, "custom-btn-bg-opacity-85", "85%"},
		{bgOpacity65, "custom-btn-bg-opacity-65", "65%"},
		{bgOpacity40, "custom-btn-bg-opacity-40", "40%"},
		{bgOpacity0, "custom-btn-bg-opacity-0", "0%"},
	}
	customBgBtns := make([]kitex.Node, 0, len(bgSteps))
	for _, bs := range bgSteps {
		op, id := bs.op, bs.id
		btnStyle := s.Chip
		if snap.BgOpacity == op {
			btnStyle = s.ChipActive
		}
		customBgBtns = append(customBgBtns, gfx.Button(gfx.ButtonProps{
			ID:      id,
			Style:   btnStyle,
			OnPress: func() { setBgOpacity(store, op) },
		}, kitex.Text(bs.label)))
	}

	statusText := fmt.Sprintf("Maximized: %v   •   ControlsOnLeft: %v   •   SafeInset: %.0f/%.0f/%.0f/%.0f   •   CustomTitleBar: %v",
		ctrl.Maximized, ctrl.ControlsOnLeft,
		ctrl.SafeInset.Top, ctrl.SafeInset.Right, ctrl.SafeInset.Bottom, ctrl.SafeInset.Left,
		ctrl.CustomTitleBar)

	return gfx.View(gfx.ViewProps{ID: "custom-titlebar-page", Style: s.Page},
		gfx.TitleBar.Props(gfx.TitleBarProps{
			ID:    "custom-titlebar-bar",
			Title: "Kite Custom Titlebar",
			Leading: gfx.MenuButton.Props(gfx.MenuButtonProps{
				ID: "custom-titlebar-menu-btn",
			}),
			Trailing: gfx.View(gfx.ViewProps{ID: "custom-titlebar-pill", Style: s.Pill}, kitex.Text(backdropDisplayLabel(effBackdrop))),
		}),
		gfx.View(gfx.ViewProps{Style: s.Body},
			gfx.View(gfx.ViewProps{ID: "card-custom-titlebar", Style: s.Card},
				gfx.View(gfx.ViewProps{Style: s.CardHeader},
					gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("Window Controls")),
					gfx.View(gfx.ViewProps{Style: s.PillMuted}, kitex.Text("Live Host State")),
				),
				gfx.View(gfx.ViewProps{Style: s.Body},
					kitex.Text("This window runs with OS-extended custom titlebar chrome (TitleBarCustom). Drag the headerbar to move the window, double-click to maximize, and right-click for the window menu. The Kite-drawn TitleBar above mirrors the hamburger menu from the main window. With Backdrop: None and Background Opacity below 100%, the desktop shows straight through the window."),
				),
				gfx.View(gfx.ViewProps{Style: s.WrapRow},
					gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("Backdrop:")),
					gfx.View(gfx.ViewProps{Style: s.WrapRow}, customBackdropBtns...),
				),
				gfx.View(gfx.ViewProps{Style: s.WrapRow},
					gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("Window Opacity:")),
					gfx.View(gfx.ViewProps{Style: s.WrapRow}, customOpacityBtns...),
					gfx.View(gfx.ViewProps{ID: "custom-window-opacity-readout", Style: s.Mono}, kitex.Text(fmt.Sprintf("%.0f%%", winOpacity*100))),
				),
				gfx.View(gfx.ViewProps{Style: s.WrapRow},
					gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("Background Opacity:")),
					gfx.View(gfx.ViewProps{Style: s.WrapRow}, customBgBtns...),
					gfx.View(gfx.ViewProps{ID: "custom-bg-opacity-readout", Style: s.Mono}, kitex.Text(snap.BgOpacity.readoutLabel())),
				),
				gfx.View(gfx.ViewProps{ID: "custom-titlebar-status", Style: s.Mono}, kitex.Text(statusText)),
			),
		),
	)
})
