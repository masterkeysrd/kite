package main

import (
	"fmt"

	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

type AppearanceSectionProps struct {
	Store            *capabilitiesStore
	Snap             capabilitiesSnapshot
	Styles           Styles
	Theme            gfx.Theme
	MainBackdrop     gfx.Backdrop
	SetThemePref     func(gfx.Preference)
	SetMainBackdrop  func(gfx.Backdrop)
	SetPanelBackdrop func(gfx.Backdrop)
}

var AppearanceSection = kitex.FC("AppearanceSection", func(p AppearanceSectionProps) kitex.Node {
	s := p.Styles
	cssGlassOpen, setCSSGlassOpen := kitex.UseState(false)
	cssBlur, setCSSBlur := kitex.UseState(float32(14))
	cssAlpha, setCSSAlpha := kitex.UseState(uint8(92))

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

	accentHex := "default"
	accentColor := demoutil.Accent
	if p.Theme.HasAccent() {
		ac := p.Theme.Accent
		accentHex = fmt.Sprintf("#%02x%02x%02x", ac.R, ac.G, ac.B)
		accentColor = style.ColorFromStd(ac)
	}
	readout := fmt.Sprintf("OS: %s • Active: %s • Accent: %s • RM=%v HC=%v",
		p.Theme.SystemScheme, p.Theme.Scheme, accentHex, p.Theme.ReducedMotion, p.Theme.HighContrast)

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
