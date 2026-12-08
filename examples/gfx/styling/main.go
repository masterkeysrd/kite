package main

import (
	"fmt"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

var (
	white  = style.Hex("#ffffff")
	ink    = style.Hex("#11262d")
	muted  = style.Hex("#486670")
	teal   = style.Hex("#116f73")
	ocean  = style.Hex("#1f6f8b")
	amber  = style.Hex("#d97706")
	coral  = style.Hex("#e11d48")
	indigo = style.Hex("#4338ca")
	forest = style.Hex("#15803d")
	line   = style.Hex("#c9d9df")
	paper  = style.Hex("#f6fafb")
	bgPage = style.Hex("#edf3f5")

	ring   = style.S().Outline(style.Outline{Width: 2, Offset: 2, Color: style.Hex("#f1ae58")})
	navHv  = style.S().Background(style.Hex("#1b3f49"))
	chipHv = style.S().Background(style.Hex("#dce9ee"))
	priHv  = style.S().Background(style.Hex("#0a5559"))
)

var (
	page = style.S().
		Display(style.DisplayFlex).
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Background(bgPage).
		Color(ink)

	sidebar = style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Px(204)).
		Height(style.Percent(100)).
		Padding(18, 16).
		Background(style.Hex("#0f2a31")).
		Color(style.Hex("#b9d0d6"))

	eyebrow = style.S().FontSize(11).FontWeight(style.FontWeightBold).Color(style.Hex("#f1ae58"))
	brand   = style.S().FontSize(22).FontWeight(style.FontWeightBold).Color(white).MarginTop(2)
	navList = style.S().
		MarginTop(20).
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(4)
	navBtn = style.S().
		Display(style.DisplayBlock).
		Width(style.Percent(100)).
		TextAlign(style.TextAlignLeft).
		Padding(9, 12).
		Border(style.BorderRounded(0, style.Transparent, 8)).
		FocusVisible(&ring).
		Hover(&navHv)
	navActive = navBtn.Background(style.Hex("#1f4955")).Color(white)
	sideHint  = style.S().FontSize(12).Color(style.Hex("#8eb0b8")).MarginTop(20)

	mainPane = style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Flex(1, 1, style.Px(0)).
		MinWidth(style.Px(0)).
		Height(style.Percent(100))

	topBar = style.S().
		Display(style.DisplayFlex).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignCenter).
		Padding(20, 24, 14, 24)
	heading  = style.S().FontSize(24).FontWeight(style.FontWeightBold)
	subhead  = style.S().FontSize(13).Color(muted).MarginTop(2)
	bodyArea = style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(16).
		Flex(1, 1, style.Px(0)).
		Width(style.Percent(100)).
		MinWidth(style.Px(0)).
		Padding(0, 24, 20, 24).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden)

	card = style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Percent(100)).
		MinWidth(style.Px(0)).
		RowGap(10).
		Padding(16).
		Background(white).
		Border(style.BorderRounded(1, line, 12)).
		BoxShadow(style.BoxShadow{OffsetY: 2, Blur: 8, Color: style.RGBA(17, 38, 45, 22)})
	cardHeader = style.S().
		Display(style.DisplayFlex).
		FlexWrap(style.FlexWrapOn).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignCenter).
		Gap(8)
	cardTitle = style.S().FontSize(16).FontWeight(style.FontWeightBold)
	cardNote  = style.S().FontSize(12).Color(muted)
	stage     = style.S().
		Padding(12).
		Background(paper).
		Border(style.BorderRounded(1, line, 8))

	controls = style.S().
		Display(style.DisplayFlex).
		FlexWrap(style.FlexWrapOn).
		AlignItems(style.AlignCenter).
		Gap(6)
	pill = style.S().
		Padding(5, 10).
		FontSize(12).
		FontWeight(style.FontWeightMedium).
		Background(style.Hex("#e7f0f3")).
		Color(ink).
		Border(style.BorderRounded(1, line, 6)).
		FocusVisible(&ring).
		Hover(&chipHv)
	pillOn = pill.
		Background(teal).
		Color(white).
		Border(style.BorderRounded(1, teal, 6)).
		Hover(&priHv)
	pillLabel = style.S().FontSize(12).FontWeight(style.FontWeightBold).Color(muted)
)

type section struct {
	id      string
	label   string
	title   string
	summary string
}

var sections = []section{
	{"opacity", "1. Opacity", "RGBA Blending & Subtree Opacity", "Interactive alpha presets, tint picker, Bg/Fg RGBA bands, subtree opacity ladder, and scrim overlay."},
	{"filters", "2. Filters & Blend", "BackdropFilter & MixBlendMode", "GPU Gaussian blur + 7 color-space filters, live frosted modal backdrop, and all 12 CSS blend modes."},
	{"overlays", "3. Overlays", "Modal Dialogs & Anchored Popovers", "Top-layer frosted Dialog scrims and anchored Overlay popovers with placement switching."},
	{"surfaces", "4. Surfaces", "Borders, Shadows, Outlines & Scroll", "Corner radii, elevation shadows, layout-neutral outlines, and custom styled scrollbars."},
	{"pseudo", "5. Pseudo & Themes", "Pseudo-States & Theme Context", "Interactive :hover/:active/:focus-visible/:disabled/:checked, live Kitex themes, and inheritance."},
	{"motion", "6. Motion", "Transforms & Animations", "Paint-only Transform translations (hit-testable) and declarative visibility-gated Animation."},
}

type colorBand struct {
	id    string
	label string
	bg    style.Color
	fg    style.Color
}

var colorBands = []colorBand{
	{"band-teal", "TEAL BAND", teal, white},
	{"band-coral", "CORAL BAND", coral, white},
	{"band-amber", "AMBER BAND", amber, white},
	{"band-indigo", "INDIGO BAND", indigo, white},
}

func chip(id, label string, active bool, onPress func()) kitex.Node {
	s := pill
	if active {
		s = pillOn
	}
	return gfx.Button(gfx.ButtonProps{ID: id, Style: s, OnPress: onPress}, kitex.Text(label))
}

// --- 1. Opacity & RGBA Tab ---

var OpacityTab = kitex.FC("OpacityTab", func(kitex.NoProps) kitex.Node {
	alpha, setAlpha := kitex.UseState(140)
	tint, setTint := kitex.UseState("white")
	scrimOpen, setScrimOpen := kitex.UseState(false)

	var tintR, tintG, tintB uint8
	var scrimFg = white
	switch tint() {
	case "dark":
		tintR, tintG, tintB = 15, 32, 42
		scrimFg = white
	case "cyan":
		tintR, tintG, tintB = 34, 211, 238
		if alpha() >= 130 {
			scrimFg = ink
		}
	case "rose":
		tintR, tintG, tintB = 244, 63, 94
		scrimFg = white
	default:
		tintR, tintG, tintB = 255, 255, 255
		if alpha() >= 110 {
			scrimFg = ink
		}
	}
	scrimColor := style.RGBA(tintR, tintG, tintB, uint8(alpha()))
	opacityVal := float32(alpha()) / 255.0

	bandRows := make([]kitex.Node, 0, len(colorBands))
	for _, b := range colorBands {
		bandRows = append(bandRows, gfx.View(gfx.ViewProps{
			Key: b.id,
			ID:  b.id,
			Style: style.S().
				Display(style.DisplayFlex).
				AlignItems(style.AlignCenter).
				Width(style.Percent(100)).
				Padding(8, 12).
				ColumnGap(10).
				Background(b.bg).
				Color(b.fg).
				Border(style.BorderRounded(0, style.Transparent, 6)),
		},
			gfx.View(gfx.ViewProps{Style: style.S().Width(style.Px(100)).FontSize(12).FontWeight(style.FontWeightBold)},
				kitex.Text(b.label)),
			gfx.View(gfx.ViewProps{
				Style: style.S().Flex(1, 1, style.Px(0)).Padding(5, 10).
					Background(scrimColor).Color(scrimFg).FontSize(12).FontWeight(style.FontWeightBold).
					Border(style.BorderRounded(0, style.Transparent, 5)),
			}, kitex.Textf("Bg RGBA(%d)", alpha())),
			gfx.View(gfx.ViewProps{
				Style: style.S().Flex(1, 1, style.Px(0)).Padding(5, 10).
					Color(scrimColor).FontSize(12).FontWeight(style.FontWeightBold),
			}, kitex.Textf("Fg RGBA(%d)", alpha())),
			gfx.View(gfx.ViewProps{
				Style: style.S().Flex(1, 1, style.Px(0)).Padding(5, 10).
					Background(style.Hex("#1e1b4b")).Color(white).FontSize(12).FontWeight(style.FontWeightBold).
					Border(style.BorderRounded(0, style.Transparent, 5)).
					Opacity(opacityVal),
			}, kitex.Textf("Opacity(%.2f)", opacityVal)),
		))
	}

	stepCard := func(id, title, badge string, op float32) kitex.Node {
		return gfx.View(gfx.ViewProps{
			ID: id,
			Style: style.S().
				Flex(1, 1, style.Px(0)).
				Padding(10).
				Background(teal).
				Color(white).
				Border(style.BorderRounded(1, amber, 8)).
				Opacity(op),
		},
			gfx.View(gfx.ViewProps{Style: style.S().FontSize(12).FontWeight(style.FontWeightBold)}, kitex.Text(title)),
			gfx.View(gfx.ViewProps{
				Style: style.S().MarginTop(6).Padding(3, 6).Background(style.RGBA(255, 255, 255, 45)).
					FontSize(11).Border(style.BorderRounded(0, style.Transparent, 4)),
			}, kitex.Text(badge)),
		)
	}

	hoverTint := style.S().Background(style.RGBA(255, 255, 255, 65))
	swatch := func(label string, bg style.Color) kitex.Node {
		return gfx.Button(gfx.ButtonProps{
			Style: style.S().
				Flex(1, 1, style.Px(0)).
				Padding(8, 10).
				Background(bg).
				Color(white).
				FontSize(12).
				FontWeight(style.FontWeightBold).
				Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 70), 6)).
				Hover(&hoverTint),
		}, kitex.Text(label))
	}

	children := []kitex.Node{
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("RGBA Color Blending & Scrim Tints")),
				gfx.View(gfx.ViewProps{ID: "opacity-status", Style: cardNote},
					kitex.Textf("Alpha: %d/255 · Opacity: %.2f", alpha(), opacityVal)),
			),
			gfx.View(gfx.ViewProps{Style: controls},
				gfx.View(gfx.ViewProps{Style: pillLabel}, kitex.Text("Alpha:")),
				chip("op-p0", "0%", alpha() == 0, func() { setAlpha(0) }),
				chip("op-p25", "25%", alpha() == 64, func() { setAlpha(64) }),
				chip("op-p55", "55%", alpha() == 140, func() { setAlpha(140) }),
				chip("op-p85", "85%", alpha() == 217, func() { setAlpha(217) }),
				chip("op-p100", "100%", alpha() == 255, func() { setAlpha(255) }),
				gfx.View(gfx.ViewProps{Style: pillLabel}, kitex.Text("Tint:")),
				chip("tint-white", "White", tint() == "white", func() { setTint("white") }),
				chip("tint-dark", "Dark", tint() == "dark", func() { setTint("dark") }),
				chip("tint-cyan", "Cyan", tint() == "cyan", func() { setTint("cyan") }),
				chip("tint-rose", "Rose", tint() == "rose", func() { setTint("rose") }),
				chip("op-scrim-open", "Preview Scrim", scrimOpen(), func() { setScrimOpen(true) }),
			),
			gfx.View(gfx.ViewProps{Style: stage.Display(style.DisplayFlex).FlexDirection(style.FlexColumn).RowGap(6)},
				bandRows...,
			),
		),
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Subtree Opacity Ladder & Hover Alpha")),
			gfx.View(gfx.ViewProps{Style: stage.Display(style.DisplayFlex).ColumnGap(10)},
				stepCard("op-step-100", "Opacity 1.00", "FULL", 1.00),
				stepCard("op-step-075", "Opacity 0.75", "CHILD", 0.75),
				stepCard("op-step-050", "Opacity 0.50", "CHILD", 0.50),
				stepCard("op-step-025", "Opacity 0.25", "CHILD", 0.25),
				stepCard("op-step-000", "Opacity 0.00", "KEEPS SPACE", 0.00),
			),
			gfx.View(gfx.ViewProps{Style: style.S().Display(style.DisplayFlex).ColumnGap(8)},
				swatch("Hover Teal", teal),
				swatch("Hover Coral", coral),
				swatch("Hover Indigo", indigo),
			),
		),
	}

	if scrimOpen() {
		children = append(children, gfx.Dialog(gfx.DialogProps{
			ID:              "opacity-scrim-dialog",
			AccessibleLabel: "Translucent backdrop preview",
			Style:           style.S().Background(scrimColor),
			OnCancel:        func() { setScrimOpen(false) },
		}, gfx.View(gfx.ViewProps{
			Style: style.S().
				Width(style.Px(340)).
				Padding(20).
				Background(white).
				Border(style.BorderRounded(1, line, 12)).
				BoxShadow(style.BoxShadow{OffsetY: 8, Blur: 24, Color: style.RGBA(15, 42, 49, 60)}),
		},
			gfx.View(gfx.ViewProps{Style: style.S().FontSize(16).FontWeight(style.FontWeightBold)},
				kitex.Text("Translucent Scrim Overlay")),
			gfx.View(gfx.ViewProps{Style: style.S().FontSize(12).Color(muted).Margin(6, 0, 14, 0)},
				kitex.Textf("Backdrop: RGBA(%d, %d, %d, %d)", tintR, tintG, tintB, alpha())),
			gfx.Button(gfx.ButtonProps{
				ID:      "op-scrim-close",
				Style:   pillOn,
				OnPress: func() { setScrimOpen(false) },
			}, kitex.Text("Close")),
		)))
	}

	return gfx.View(gfx.ViewProps{
		ID:    "panel-opacity",
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).Width(style.Percent(100)).RowGap(16),
	}, children...)
})

// --- 2. Filters & Blend Tab ---

type gfxFilterPreset struct {
	id     string
	label  string
	filter style.BackdropFilter
	scrim  style.Color
}

var gfxFilterPresets = []gfxFilterPreset{
	{"gfx-bf-frosted", "Frosted 10px", style.BackdropBlur(10).Saturate(1.3).Brightness(1.06), style.RGBA(255, 255, 255, 105)},
	{"gfx-bf-dark", "Dark Glass", style.BackdropBlur(8).Brightness(0.62).Contrast(1.15), style.RGBA(15, 42, 49, 125)},
	{"gfx-bf-gray", "Gray + Blur", style.BackdropBlur(6).Grayscale(1), style.RGBA(255, 255, 255, 95)},
	{"gfx-bf-sepia", "Sepia", style.BackdropSepia(1), style.RGBA(255, 248, 235, 55)},
	{"gfx-bf-invert", "Invert", style.BackdropInvert(1), style.RGBA(255, 255, 255, 20)},
	{"gfx-bf-contrast", "Contrast", style.BackdropContrast(1.6), style.RGBA(255, 255, 255, 40)},
	{"gfx-bf-hue", "Hue 140°", style.BackdropHueRotate(140), style.RGBA(255, 255, 255, 45)},
	{"gfx-bf-none", "None", style.BackdropFilter{}, style.RGBA(255, 255, 255, 105)},
}

type gfxBlendPreset struct {
	id    string
	label string
	mode  style.MixBlendMode
}

var gfxBlendPresets = []gfxBlendPreset{
	{"gfx-bm-normal", "normal", style.BlendNormal},
	{"gfx-bm-multiply", "multiply", style.BlendMultiply},
	{"gfx-bm-screen", "screen", style.BlendScreen},
	{"gfx-bm-overlay", "overlay", style.BlendOverlay},
	{"gfx-bm-darken", "darken", style.BlendDarken},
	{"gfx-bm-lighten", "lighten", style.BlendLighten},
	{"gfx-bm-dodge", "dodge", style.BlendColorDodge},
	{"gfx-bm-burn", "burn", style.BlendColorBurn},
	{"gfx-bm-hard", "hard-light", style.BlendHardLight},
	{"gfx-bm-soft", "soft-light", style.BlendSoftLight},
	{"gfx-bm-diff", "difference", style.BlendDifference},
	{"gfx-bm-excl", "exclusion", style.BlendExclusion},
}

var FiltersBlendTab = kitex.FC("FiltersBlendTab", func(kitex.NoProps) kitex.Node {
	bfIdx, setBfIdx := kitex.UseState(0)
	bmIdx, setBmIdx := kitex.UseState(3) // overlay
	modalOpen, setModalOpen := kitex.UseState(false)

	cycleBF := func(delta int) {
		n := len(gfxFilterPresets)
		setBfIdx((bfIdx() + delta + n) % n)
	}

	activeBF := gfxFilterPresets[bfIdx()]
	activeBM := gfxBlendPresets[bmIdx()]

	bfBtns := make([]kitex.Node, 0, len(gfxFilterPresets)+1)
	for i, p := range gfxFilterPresets {
		idx := i
		bfBtns = append(bfBtns, chip(p.id, p.label, bfIdx() == idx, func() { setBfIdx(idx) }))
	}
	bfBtns = append(bfBtns, chip("gfx-bf-modal-open", "Full-Screen Backdrop", modalOpen(), func() { setModalOpen(true) }))

	bmBtns := make([]kitex.Node, len(gfxBlendPresets))
	for i, p := range gfxBlendPresets {
		idx := i
		bmBtns[i] = chip(p.id, p.label, bmIdx() == idx, func() { setBmIdx(idx) })
	}

	glassStyle := style.S().
		Width(style.Px(290)).
		Padding(14, 16).
		Background(activeBF.scrim).
		Color(ink).
		Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 195), 12)).
		BoxShadow(style.BoxShadow{OffsetY: 4, Blur: 14, Color: style.RGBA(17, 38, 45, 45)}).
		Transform(style.Translate(style.Px(0), style.Px(-74)))
	if activeBF.id == "gfx-bf-dark" {
		glassStyle = glassStyle.Color(white)
	}
	if !activeBF.filter.IsZero() {
		glassStyle = glassStyle.BackdropFilter(activeBF.filter)
	}

	stripeNodes := make([]kitex.Node, len(colorBands))
	for i, b := range colorBands {
		stripeNodes[i] = gfx.View(gfx.ViewProps{
			Key: b.id,
			Style: style.S().
				Flex(1, 1, style.Px(0)).
				Height(style.Px(96)).
				Padding(10).
				Background(b.bg).
				Color(b.fg).
				FontSize(12).
				FontWeight(style.FontWeightBold).
				Border(style.BorderRounded(0, style.Transparent, 8)),
		}, kitex.Text(b.label))
	}

	blendStripes := make([]kitex.Node, len(colorBands))
	for i, b := range colorBands {
		blendStripes[i] = gfx.View(gfx.ViewProps{
			Key: "bm-" + b.id,
			Style: style.S().
				Flex(1, 1, style.Px(0)).
				Padding(10).
				Background(b.bg).
				Border(style.BorderRounded(0, style.Transparent, 8)).
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				RowGap(8),
		},
			gfx.View(gfx.ViewProps{Style: style.S().FontSize(11).FontWeight(style.FontWeightBold).Color(white)}, kitex.Text(b.label)),
			gfx.View(gfx.ViewProps{
				Style: style.S().
					Padding(7, 10).
					Background(style.RGB(90, 210, 240)).
					Color(ink).
					FontSize(12).
					FontWeight(style.FontWeightBold).
					Border(style.BorderRounded(0, style.Transparent, 6)).
					MixBlendMode(activeBM.mode),
			}, kitex.Text("Cyan · "+activeBM.mode.String())),
			gfx.View(gfx.ViewProps{
				Style: style.S().
					Padding(7, 10).
					Background(style.RGB(244, 114, 182)).
					Color(white).
					FontSize(12).
					FontWeight(style.FontWeightBold).
					Border(style.BorderRounded(0, style.Transparent, 6)).
					MixBlendMode(activeBM.mode),
			}, kitex.Text("Rose · "+activeBM.mode.String())),
		)
	}

	children := []kitex.Node{
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("BackdropFilter (Blur + 7 Color-Space Ops)")),
				gfx.View(gfx.ViewProps{Style: controls}, bfBtns...),
			),
			gfx.View(gfx.ViewProps{
				Style: stage.
					Display(style.DisplayFlex).
					FlexDirection(style.FlexColumn).
					AlignItems(style.AlignCenter).
					Height(style.Px(140)).
					OverflowY(style.OverflowHidden).
					OverflowX(style.OverflowHidden),
			},
				gfx.View(gfx.ViewProps{Style: style.S().Display(style.DisplayFlex).Width(style.Percent(100)).ColumnGap(8)}, stripeNodes...),
				gfx.View(gfx.ViewProps{ID: "gfx-bf-card", Style: glassStyle},
					gfx.View(gfx.ViewProps{ID: "gfx-bf-label", Style: style.S().FontSize(14).FontWeight(style.FontWeightBold)},
						kitex.Textf("Backdrop: %s", activeBF.label)),
					gfx.View(gfx.ViewProps{Style: style.S().FontSize(12).MarginTop(4)},
						kitex.Text("Separable Gaussian blur + 4x5 color matrix on GPU.")),
				),
			),
		),
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("MixBlendMode (12 CSS Separable Modes)")),
				gfx.View(gfx.ViewProps{ID: "gfx-bm-badge", Style: cardNote}, kitex.Textf("Active: %s", activeBM.mode.String())),
			),
			gfx.View(gfx.ViewProps{Style: controls}, bmBtns...),
			gfx.View(gfx.ViewProps{Style: stage.Display(style.DisplayFlex).ColumnGap(10)}, blendStripes...),
		),
	}

	if modalOpen() {
		scrimStyle := style.S().Background(activeBF.scrim)
		if !activeBF.filter.IsZero() {
			scrimStyle = scrimStyle.BackdropFilter(activeBF.filter)
		}
		children = append(children, gfx.Dialog(gfx.DialogProps{
			ID:              "gfx-bf-modal",
			AccessibleLabel: "Filtered backdrop preview",
			Style:           scrimStyle,
			OnCancel:        func() { setModalOpen(false) },
		}, gfx.View(gfx.ViewProps{
			Style: style.S().
				Width(style.Px(360)).
				Padding(20).
				Background(style.RGBA(255, 255, 255, 232)).
				Border(style.BorderRounded(1, white, 14)).
				BoxShadow(style.BoxShadow{OffsetY: 10, Blur: 28, Color: style.RGBA(15, 42, 49, 75)}),
		},
			gfx.View(gfx.ViewProps{Style: style.S().FontSize(17).FontWeight(style.FontWeightBold)},
				kitex.Text("Filtered Backdrop Modal")),
			gfx.View(gfx.ViewProps{ID: "gfx-bf-modal-label", Style: style.S().FontSize(13).Color(muted).Margin(6, 0, 14, 0)},
				kitex.Textf("Active filter: %s", activeBF.label)),
			gfx.View(gfx.ViewProps{Style: controls},
				chip("gfx-bf-modal-prev", "Prev Filter", false, func() { cycleBF(-1) }),
				chip("gfx-bf-modal-next", "Next Filter", false, func() { cycleBF(1) }),
				chip("gfx-bf-modal-close", "Close", true, func() { setModalOpen(false) }),
			),
		)))
	}

	return gfx.View(gfx.ViewProps{
		ID:    "panel-filters",
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).Width(style.Percent(100)).RowGap(16),
	}, children...)
})

// --- 3. Overlays Tab (Frosted Dialog + Anchored Overlay Popover) ---

var OverlaysTab = kitex.FC("OverlaysTab", func(kitex.NoProps) kitex.Node {
	anchorRef := kitex.UseRef[dom.Element](nil)
	modalOpen, setModalOpen := kitex.UseState(false)
	popoverOpen, setPopoverOpen := kitex.UseState(true)
	placement, setPlacement := kitex.UseState(geom.PlacementBottom)

	pLabel := func(p geom.Placement) string {
		switch p {
		case geom.PlacementTop:
			return "Top"
		case geom.PlacementLeft:
			return "Left"
		case geom.PlacementRight:
			return "Right"
		default:
			return "Bottom"
		}
	}

	children := []kitex.Node{
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Anchored Overlay Popover (Smart Flip)")),
				gfx.View(gfx.ViewProps{Style: controls},
					chip("ov-toggle", "Toggle Popover", popoverOpen(), func() { setPopoverOpen(!popoverOpen()) }),
					chip("ov-bottom", "Bottom", placement() == geom.PlacementBottom, func() { setPlacement(geom.PlacementBottom) }),
					chip("ov-top", "Top", placement() == geom.PlacementTop, func() { setPlacement(geom.PlacementTop) }),
					chip("ov-left", "Left", placement() == geom.PlacementLeft, func() { setPlacement(geom.PlacementLeft) }),
					chip("ov-right", "Right", placement() == geom.PlacementRight, func() { setPlacement(geom.PlacementRight) }),
				),
			),
			gfx.View(gfx.ViewProps{
				Style: stage.
					Display(style.DisplayFlex).
					JustifyContent(style.JustifyCenter).
					AlignItems(style.AlignCenter).
					Height(style.Px(160)),
			},
				gfx.Button(gfx.ButtonProps{
					ID:  "ov-anchor",
					Ref: anchorRef,
					Style: style.S().
						Padding(10, 18).
						Background(teal).
						Color(white).
						FontWeight(style.FontWeightBold).
						Border(style.BorderRounded(0, style.Transparent, 8)),
					OnPress: func() { setPopoverOpen(!popoverOpen()) },
				}, kitex.Text("Anchor Button")),
			),
		),
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Frosted-Glass Modal Dialog")),
				chip("open-frosted-modal", "Open Frosted Dialog", modalOpen(), func() { setModalOpen(true) }),
			),
			gfx.View(gfx.ViewProps{Style: cardNote},
				kitex.Text("Traps keyboard focus via focus.Scope and blurs the underlying scene via BackdropBlur(8).")),
		),
	}

	if popoverOpen() && anchorRef.Current != nil {
		children = append(children, gfx.Overlay(gfx.OverlayProps{
			ID:   "anchored-popover",
			Role: "tooltip",
			Config: element.OverlayConfig{
				Anchor:    anchorRef.Current,
				Placement: placement(),
				Flip:      true,
				ZIndex:    60,
			},
		}, gfx.View(gfx.ViewProps{
			Style: style.S().
				Padding(10, 14).
				Background(style.RGBA(15, 42, 49, 215)).
				Color(white).
				FontSize(12).
				Border(style.BorderRounded(1, style.Hex("#38bdf8"), 10)).
				BoxShadow(style.BoxShadow{OffsetY: 6, Blur: 16, Color: style.RGBA(15, 42, 49, 65)}).
				BackdropFilter(style.BackdropBlur(8)),
		}, kitex.Textf("Anchored popover (%s)", pLabel(placement())))))
	}

	if modalOpen() {
		children = append(children, gfx.Dialog(gfx.DialogProps{
			ID:              "frosted-dialog",
			AccessibleLabel: "Frosted dialog",
			Style: style.S().
				Background(style.RGBA(15, 42, 49, 95)).
				BackdropFilter(style.BackdropBlur(8).Brightness(0.8)),
			OnCancel: func() { setModalOpen(false) },
		}, gfx.View(gfx.ViewProps{
			Style: style.S().
				Width(style.Px(340)).
				Padding(20).
				Background(style.RGBA(255, 255, 255, 228)).
				Border(style.BorderRounded(1, white, 14)).
				BoxShadow(style.BoxShadow{OffsetY: 10, Blur: 28, Color: style.RGBA(15, 42, 49, 75)}).
				BackdropFilter(style.BackdropBlur(12).Saturate(1.2)),
		},
			gfx.View(gfx.ViewProps{Style: style.S().FontSize(17).FontWeight(style.FontWeightBold)},
				kitex.Text("Frosted Glass Modal")),
			gfx.View(gfx.ViewProps{Style: style.S().FontSize(13).Color(muted).Margin(8, 0, 16, 0)},
				kitex.Text("Both the scrim and panel use GPU BackdropFilter.")),
			gfx.Button(gfx.ButtonProps{
				ID:      "close-frosted-modal",
				Style:   pillOn,
				OnPress: func() { setModalOpen(false) },
			}, kitex.Text("Close")),
		)))
	}

	return gfx.View(gfx.ViewProps{
		ID:    "panel-overlays",
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).Width(style.Percent(100)).RowGap(16),
	}, children...)
})

// --- 4. Surfaces Tab (Shadows, Radii, Outlines & Styled Scrollbar) ---

var SurfacesTab = kitex.FC("SurfacesTab", func(kitex.NoProps) kitex.Node {
	outlined, setOutlined := kitex.UseState(true)
	overlaySB, setOverlaySB := kitex.UseState(false)

	ringCardStyle := style.S().
		Flex(1, 1, style.Px(0)).
		Padding(14).
		Background(white).
		Border(style.BorderRounded(1, line, 10))
	if outlined() {
		ringCardStyle = ringCardStyle.Outline(style.Outline{Width: 3, Offset: 3, Color: teal})
	}

	sbMode := style.ScrollbarClassic
	if overlaySB() {
		sbMode = style.ScrollbarOverlay
	}
	rows := make([]kitex.Node, 14)
	for i := range rows {
		rows[i] = gfx.View(gfx.ViewProps{
			Key: fmt.Sprintf("sb-row-%d", i),
			Style: style.S().Padding(6, 10).MarginBottom(4).Background(white).
				Border(style.BorderRounded(1, line, 6)).FontSize(12),
		}, kitex.Textf("Styled scroll row #%02d", i+1))
	}

	return gfx.View(gfx.ViewProps{
		ID:    "panel-surfaces",
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).Width(style.Percent(100)).RowGap(16),
	},
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Elevation Shadows & Corner Radii")),
			gfx.View(gfx.ViewProps{Style: stage.Display(style.DisplayFlex).ColumnGap(16).Padding(18)},
				gfx.View(gfx.ViewProps{
					Style: style.S().Flex(1, 1, style.Px(0)).Padding(14).Background(white).
						Border(style.BorderRounded(1, line, 6)).
						BoxShadow(style.BoxShadow{OffsetY: 2, Blur: 6, Color: style.RGBA(17, 38, 45, 28)}),
				}, kitex.Text("Low · r=6")),
				gfx.View(gfx.ViewProps{
					Style: style.S().Flex(1, 1, style.Px(0)).Padding(14).Background(white).
						Border(style.BorderRounded(1, line, 14)).
						BoxShadow(style.BoxShadow{OffsetY: 6, Blur: 16, Color: style.RGBA(17, 38, 45, 44)}),
				}, kitex.Text("Medium · r=14")),
				gfx.View(gfx.ViewProps{
					Style: style.S().Flex(1, 1, style.Px(0)).Padding(14).Background(white).
						Border(style.BorderRounded(2, teal, 22)).
						BoxShadow(style.BoxShadow{OffsetY: 10, Blur: 24, Spread: 1, Color: style.RGBA(17, 111, 115, 55)}),
				}, kitex.Text("High · r=22")),
			),
		),
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Layout-Neutral Outline Rings")),
				chip("toggle-outline", fmt.Sprintf("Outline: %v", outlined()), outlined(), func() { setOutlined(!outlined()) }),
			),
			gfx.View(gfx.ViewProps{Style: stage.Display(style.DisplayFlex).ColumnGap(16).Padding(18)},
				gfx.View(gfx.ViewProps{ID: "outline-card", Style: ringCardStyle},
					kitex.Text("Toggling this 3px ring never shifts neighbors.")),
				gfx.View(gfx.ViewProps{
					ID: "outline-neighbor",
					Style: style.S().Flex(1, 1, style.Px(0)).Padding(14).Background(white).
						Border(style.BorderRounded(1, line, 10)),
				}, kitex.Text("Neighbor stays locked in place.")),
			),
		),
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Custom Scrollbar Styling")),
				gfx.View(gfx.ViewProps{Style: controls},
					chip("surf-sb-classic", "Classic", !overlaySB(), func() { setOverlaySB(false) }),
					chip("surf-sb-overlay", "Overlay", overlaySB(), func() { setOverlaySB(true) }),
				),
			),
			gfx.View(gfx.ViewProps{
				Style: stage.
					Height(style.Px(140)).
					OverflowY(style.OverflowAuto).
					OverflowX(style.OverflowHidden).
					Scrollbar(style.Scrollbar{
						Mode:             style.Some(sbMode),
						Width:            style.Some(float32(10)),
						Radius:           style.Some(float32(5)),
						TrackColor:       style.Some(style.Hex("#e0f2fe")),
						TrackBorderColor: style.Some(style.Hex("#bae6fd")),
						ThumbColor:       style.Some(ocean),
					}),
			}, rows...),
		),
	)
})

// --- 5. Pseudo-States & Live Theme Context Tab ---

type demoTheme struct {
	name   string
	bg     style.Color
	panel  style.Color
	fg     style.Color
	accent style.Color
	border style.Color
}

var demoThemes = []demoTheme{
	{"Midnight", style.Hex("#0f172a"), style.Hex("#1e293b"), style.Hex("#f8fafc"), style.Hex("#38bdf8"), style.Hex("#334155")},
	{"Ocean", style.Hex("#082f49"), style.Hex("#0c4a6e"), style.Hex("#f0f9ff"), style.Hex("#2dd4bf"), style.Hex("#0369a1")},
	{"Forest", style.Hex("#052e16"), style.Hex("#14532d"), style.Hex("#f0fdf4"), style.Hex("#4ade80"), style.Hex("#166534")},
	{"Light", style.Hex("#f8fafc"), style.Hex("#ffffff"), style.Hex("#0f172a"), style.Hex("#0f766e"), style.Hex("#cbd5e1")},
}

var themeCtx = kitex.CreateContext(demoThemes[0])

var ThemedCard = kitex.FC("ThemedCard", func(kitex.NoProps) kitex.Node {
	th := kitex.UseContext(themeCtx)
	pings, setPings := kitex.UseState(0)

	return gfx.View(gfx.ViewProps{
		ID: "themed-surface",
		Style: style.S().
			Display(style.DisplayFlex).
			JustifyContent(style.JustifyBetween).
			AlignItems(style.AlignCenter).
			Padding(14, 16).
			Background(th.panel).
			Color(th.fg).
			Border(style.BorderRounded(1, th.border, 10)),
	},
		gfx.View(gfx.ViewProps{},
			gfx.View(gfx.ViewProps{ID: "theme-name", Style: style.S().FontSize(14).FontWeight(style.FontWeightBold)},
				kitex.Textf("Theme: %s", th.name)),
			gfx.View(gfx.ViewProps{Style: style.S().FontSize(12).Opacity(0.8).MarginTop(2)},
				kitex.Text("Provided via kitex.CreateContext + kitex.UseContext.")),
		),
		gfx.Button(gfx.ButtonProps{
			ID: "theme-ping-btn",
			Style: style.S().
				Padding(7, 14).
				Background(th.accent).
				Color(style.Hex("#0f172a")).
				FontWeight(style.FontWeightBold).
				Border(style.BorderRounded(0, style.Transparent, 7)),
			OnPress: func() { setPings(pings() + 1) },
		}, kitex.Textf("Pings: %d", pings())),
	)
})

var PseudoThemesTab = kitex.FC("PseudoThemesTab", func(kitex.NoProps) kitex.Node {
	presses, setPresses := kitex.UseState(0)
	disabled, setDisabled := kitex.UseState(false)
	checked, setChecked := kitex.UseState(true)
	themeIdx, setThemeIdx := kitex.UseState(0)

	hoverS := style.S().Background(style.Hex("#0d5c60"))
	activeS := style.S().Background(style.Hex("#073d40"))
	disS := style.S().Opacity(0.45)
	btnStyle := style.S().
		Padding(9, 16).
		Background(teal).
		Color(white).
		FontWeight(style.FontWeightBold).
		Border(style.BorderRounded(0, style.Transparent, 8)).
		Hover(&hoverS).
		Active(&activeS).
		FocusVisible(&ring).
		Disabled(&disS)

	themeBtns := make([]kitex.Node, len(demoThemes))
	for i, th := range demoThemes {
		idx := i
		themeBtns[i] = chip("theme-"+th.name, th.name, themeIdx() == idx, func() { setThemeIdx(idx) })
	}

	return gfx.View(gfx.ViewProps{
		ID:    "panel-pseudo",
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).Width(style.Percent(100)).RowGap(16),
	},
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Interactive Pseudo-States")),
				chip("pseudo-disable", "Toggle Disabled", disabled(), func() { setDisabled(!disabled()) }),
			),
			gfx.View(gfx.ViewProps{Style: stage.Display(style.DisplayFlex).AlignItems(style.AlignCenter).Gap(16)},
				gfx.Button(gfx.ButtonProps{
					ID:       "pseudo-action",
					Disabled: disabled(),
					Style:    btnStyle,
					OnPress:  func() { setPresses(presses() + 1) },
				}, kitex.Textf("Presses: %d", presses())),
				gfx.Label(gfx.LabelProps{
					Style: style.S().Display(style.DisplayFlex).AlignItems(style.AlignCenter).ColumnGap(8),
				},
					gfx.Checkbox(gfx.CheckboxProps{
						ID:       "pseudo-check",
						Checked:  checked(),
						OnChange: setChecked,
					}),
					kitex.Text("Checked state (:checked)"),
				),
			),
		),
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Theme Context Provider")),
				gfx.View(gfx.ViewProps{Style: controls}, themeBtns...),
			),
			gfx.View(gfx.ViewProps{
				Style: style.S().Padding(14).Background(demoThemes[themeIdx()].bg).
					Border(style.BorderRounded(1, demoThemes[themeIdx()].border, 10)),
			},
				themeCtx.Provider(demoThemes[themeIdx()], ThemedCard()),
			),
		),
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Cascade & Text Inheritance")),
			gfx.View(gfx.ViewProps{
				Style: stage.Color(teal).FontWeight(style.FontWeightBold).FontSize(13),
			},
				gfx.Span(gfx.SpanProps{}, kitex.Text("Parent sets Teal + Bold -> ")),
				gfx.Span(gfx.SpanProps{Style: style.S().Color(coral)}, kitex.Text("Child overrides Coral (inherits Bold) -> ")),
				gfx.Span(gfx.SpanProps{Style: style.S().Color(forest).FontWeight(style.FontWeightNormal)}, kitex.Text("Child resets Normal weight")),
			),
		),
	)
})

// --- 6. Motion Tab (Transforms & Declarative Animations) ---

var pulseAnim = &style.Animation{
	From:      style.S().Opacity(0.55).Transform(style.Translate(style.Px(0), style.Px(0))),
	To:        style.S().Opacity(1.0).Transform(style.Translate(style.Px(36), style.Px(0))),
	Duration:  1200 * time.Millisecond,
	Direction: style.AnimationAlternate,
	Infinite:  true,
}

var MotionTab = kitex.FC("MotionTab", func(kitex.NoProps) kitex.Node {
	offsetX, setOffsetX := kitex.UseState(float32(0))
	hits, setHits := kitex.UseState(0)

	return gfx.View(gfx.ViewProps{
		ID:    "panel-motion",
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).Width(style.Percent(100)).RowGap(16),
	},
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Paint-Only Transform (Unified Hit-Testing)")),
				gfx.View(gfx.ViewProps{Style: controls},
					chip("tx-0", "0 px", offsetX() == 0, func() { setOffsetX(0) }),
					chip("tx-80", "+80 px", offsetX() == 80, func() { setOffsetX(80) }),
					chip("tx-180", "+180 px", offsetX() == 180, func() { setOffsetX(180) }),
				),
			),
			gfx.View(gfx.ViewProps{Style: stage.Padding(16)},
				gfx.Button(gfx.ButtonProps{
					ID: "transformed-btn",
					Style: style.S().
						Width(style.Px(240)).
						Padding(10, 16).
						Background(ocean).
						Color(white).
						FontWeight(style.FontWeightBold).
						Border(style.BorderRounded(0, style.Transparent, 8)).
						Transform(style.Translate(style.Px(offsetX()), style.Px(0))),
					OnPress: func() { setHits(hits() + 1) },
				}, kitex.Textf("Click transformed button (%d)", hits())),
			),
		),
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Declarative Visibility-Gated Animation")),
			gfx.View(gfx.ViewProps{Style: stage.Padding(16)},
				gfx.View(gfx.ViewProps{
					ID: "animated-pill",
					Style: style.S().
						Width(style.Px(180)).
						Padding(10, 14).
						Background(amber).
						Color(white).
						FontWeight(style.FontWeightBold).
						Border(style.BorderRounded(0, style.Transparent, 20)).
						Animation(pulseAnim),
				}, kitex.Text("Paint-only glide")),
			),
		),
	)
})

var App = kitex.FC("StylingShowcase", func(kitex.NoProps) kitex.Node {
	active, setActive := kitex.UseState("opacity")

	cur := sections[0]
	navItems := make([]kitex.Node, len(sections))
	for i, sec := range sections {
		s := navBtn
		if sec.id == active() {
			s = navActive
			cur = sec
		}
		id := sec.id
		navItems[i] = gfx.Button(gfx.ButtonProps{
			Key:     id,
			ID:      "nav-" + id,
			Style:   s,
			OnPress: func() { setActive(id) },
		}, kitex.Text(sec.label))
	}

	var body kitex.Node
	switch active() {
	case "filters":
		body = FiltersBlendTab()
	case "overlays":
		body = OverlaysTab()
	case "surfaces":
		body = SurfacesTab()
	case "pseudo":
		body = PseudoThemesTab()
	case "motion":
		body = MotionTab()
	default:
		body = OpacityTab()
	}

	return gfx.View(gfx.ViewProps{Style: page},
		gfx.View(gfx.ViewProps{Style: sidebar},
			gfx.View(gfx.ViewProps{Style: eyebrow}, kitex.Text("KITE  /  GFX")),
			gfx.View(gfx.ViewProps{Style: brand}, kitex.Text("Styling")),
			gfx.View(gfx.ViewProps{Style: navList}, navItems...),
			gfx.View(gfx.ViewProps{Style: sideHint},
				kitex.Text("Six live tabs for RGBA opacity, GPU BackdropFilter, MixBlendMode, Overlays, Themes, and Motion.")),
		),
		gfx.View(gfx.ViewProps{Style: mainPane},
			gfx.View(gfx.ViewProps{Style: topBar},
				gfx.View(gfx.ViewProps{},
					gfx.View(gfx.ViewProps{ID: "section-title", Style: heading}, kitex.Text(cur.title)),
					gfx.View(gfx.ViewProps{Style: subhead}, kitex.Text(cur.summary)),
				),
			),
			gfx.View(gfx.ViewProps{Style: bodyArea}, body),
		),
	)
})

func main() {
	preview.Run("Styling & compositing", 960, 680, App())
}
