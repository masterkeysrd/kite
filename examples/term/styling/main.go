package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
)

var tabs = []demoutil.TabSpec{
	{ID: "opacity", Label: "1: Opacity"},
	{ID: "overlays", Label: "2: Overlays"},
	{ID: "borders", Label: "3: Borders"},
	{ID: "pseudo", Label: "4: Pseudo"},
	{ID: "themes", Label: "5: Themes"},
	{ID: "filters", Label: "6: Filters"},
	{ID: "motion", Label: "7: Motion"},
}

func chip(id, label string, active bool, onPress func()) kx.Node {
	s := demoutil.BtnStyle
	if active {
		s = demoutil.BtnActiveStyle
	}
	return term.Button(term.ButtonProps{
		Key:     id,
		ID:      id,
		Style:   s,
		OnPress: onPress,
	}, kx.Text(label))
}

// --- 1. Opacity & Colors Tab ---

var (
	opacityHoverBtn = st.S().
		Width(st.Pct(100)).
		Border(st.EmptyBorder()).
		Padding(0, 2).
		TextAlign(st.TextAlignCenter).
		Background(color.Transparent).
		Foreground(demoutil.White).
		Hover(st.S().Background(st.RGBA(255, 255, 255, 70)))
)

type colorBandSpec struct {
	id    string
	label string
	bg    color.Color
	fg    color.Color
}

var colorBands = []colorBandSpec{
	{id: "band-red", label: "RED BAND", bg: st.RGB(190, 48, 48), fg: demoutil.White},
	{id: "band-green", label: "GREEN BAND", bg: st.RGB(44, 155, 58), fg: demoutil.White},
	{id: "band-blue", label: "BLUE BAND", bg: st.RGB(48, 72, 195), fg: demoutil.White},
	{id: "band-amber", label: "AMBER BAND", bg: st.RGB(205, 175, 45), fg: demoutil.Black},
}

func hoverSwatch(label string, baseBg color.Color) kx.Node {
	return term.Box.Style(
		st.S().
			Flex(1).
			Padding(0, 1).
			Border(st.SingleBorder().Color(st.RGBA(255, 255, 255, 80))).
			Background(baseBg),
		term.Button(term.ButtonProps{Style: opacityHoverBtn}, kx.Text(label)),
	)
}

var OpacityTab = kx.FC("OpacityTab", func(kx.NoProps) kx.Node {
	alpha, setAlpha := kx.UseState(140)
	tint, setTint := kx.UseState("white")
	backdropOpen, setBackdropOpen := kx.UseState(false)

	adjustAlpha := func(delta int) {
		setAlpha(max(0, min(255, alpha()+delta)))
	}

	term.UseKeyboard(func(e event.KeyEvent) {
		switch {
		case e.MatchString("o"):
			setBackdropOpen(!backdropOpen())
		case e.MatchString("esc") && backdropOpen():
			setBackdropOpen(false)
		case e.Text == "+" || e.Code == '+' || e.MatchString("=", "kpplus"):
			adjustAlpha(25)
		case e.Text == "-" || e.Code == '-' || e.MatchString("-", "kpminus"):
			adjustAlpha(-25)
		}
	}, alpha(), backdropOpen())

	opacityVal := float32(alpha()) / 255.0

	var tintR, tintG, tintB uint8
	var scrimFg color.Color = demoutil.White
	switch tint() {
	case "black":
		tintR, tintG, tintB = 0, 0, 0
		scrimFg = demoutil.White
	case "cyan":
		tintR, tintG, tintB = 40, 220, 245
		if alpha() >= 140 {
			scrimFg = demoutil.InkDark
		}
	case "rose":
		tintR, tintG, tintB = 240, 80, 130
		scrimFg = demoutil.White
	default:
		tintR, tintG, tintB = 255, 255, 255
		if alpha() >= 120 {
			scrimFg = demoutil.InkDark
		}
	}
	scrimColor := st.RGBA(tintR, tintG, tintB, uint8(alpha()))

	bandNodes := make([]kx.Node, 0, len(colorBands))
	for _, band := range colorBands {
		bandNodes = append(bandNodes, term.Box(term.BoxProps{
			Key: band.id,
			ID:  band.id,
			Style: st.S().
				Display(st.DisplayFlex).
				FlexDirection(st.FlexRow).
				AlignItems(st.AlignCenter).
				Width(st.Pct(100)).
				Height(st.Cells(2)).
				Padding(0, 1).
				Gap(0, 2).
				Background(band.bg).
				Foreground(band.fg),
		},
			term.Span.Style(st.S().Width(st.Cells(11)).Bold(true), kx.Text(band.label)),
			term.Box.Style(st.S().Flex(1).Padding(0, 1).Background(scrimColor).Foreground(scrimFg).Bold(true),
				kx.Textf("Bg RGBA(%d)", alpha())),
			term.Box.Style(st.S().Flex(1).Padding(0, 1).Foreground(scrimColor).Bold(true),
				kx.Textf("Fg RGBA(%d)", alpha())),
			term.Box.Style(st.S().Flex(1).Padding(0, 1).Background(st.RGB(44, 34, 86)).Foreground(demoutil.White).Opacity(opacityVal),
				kx.Textf("Opacity(%.2f)", opacityVal)),
		))
	}

	opacityStep := func(id, title, badge string, op float32) kx.Node {
		return term.Box(term.BoxProps{
			ID: id,
			Style: st.S().
				Flex(1).
				Display(st.DisplayFlex).
				FlexDirection(st.FlexColumn).
				Padding(0, 1).
				Border(st.RoundedBorder(), demoutil.Amber).
				Background(st.RGB(44, 36, 78)).
				Foreground(demoutil.White).
				Opacity(op),
		},
			term.Span.Style(st.S().Bold(true), kx.Text(title)),
			term.Span.Style(st.S().Padding(0, 1).Background(demoutil.Cyan).Foreground(demoutil.InkDark).Bold(true),
				kx.Text(badge)),
		)
	}

	return term.Box(term.BoxProps{ID: "tab-panel-opacity", Style: demoutil.PanelStyle.Padding(0, 2).Gap(1, 0)},
		demoutil.SectionCard("styling-opacity-card", "RGBA Color Blending & Scrim Tints", "RGBA · Bg/Fg Blend",
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
				term.Button(term.ButtonProps{
					ID:      "opacity-minus",
					Style:   demoutil.BtnStyle,
					OnPress: func() { adjustAlpha(-25) },
				}, kx.Text("- Alpha")),
				term.Button(term.ButtonProps{
					ID:      "opacity-plus",
					Style:   demoutil.BtnStyle,
					OnPress: func() { adjustAlpha(25) },
				}, kx.Text("+ Alpha")),
				chip("opacity-p25", "25%", alpha() >= 55 && alpha() <= 75, func() { setAlpha(64) }),
				chip("opacity-p50", "55%", alpha() >= 120 && alpha() <= 150, func() { setAlpha(140) }),
				chip("opacity-p80", "80%", alpha() >= 195 && alpha() <= 215, func() { setAlpha(204) }),
				chip("opacity-p100", "100%", alpha() == 255, func() { setAlpha(255) }),
				term.Span(term.SpanProps{ID: "opacity-readout", Style: st.S().Foreground(demoutil.Amber).Padding(0, 1)},
					kx.Textf("Alpha: %d/255 · Opacity: %.2f", alpha(), opacityVal)),
			),
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
				term.Span.Style(demoutil.LabelStyle, kx.Text("Tint:")),
				chip("tint-white", "White", tint() == "white", func() { setTint("white") }),
				chip("tint-black", "Black", tint() == "black", func() { setTint("black") }),
				chip("tint-cyan", "Cyan", tint() == "cyan", func() { setTint("cyan") }),
				chip("tint-rose", "Rose", tint() == "rose", func() { setTint("rose") }),
				chip("opacity-backdrop-btn", "Backdrop [o]", backdropOpen(), func() { setBackdropOpen(!backdropOpen()) }),
			),
			term.Box(term.BoxProps{ID: "opacity-bands-stage", Style: demoutil.StageStyle.Padding(0, 0).Gap(0, 0)},
				bandNodes...,
			),
		),
		demoutil.SectionCard("styling-colors-card", "Subtree Opacity & Hover Alpha Blends", "Opacity(v) · RGBA Hover",
			term.Box.Style(demoutil.RowStyle,
				opacityStep("opacity-step-100", "Opacity 1.00", "CHILD BADGE", 1.0),
				opacityStep("opacity-step-live", fmt.Sprintf("Live %.2f", opacityVal), "CHILD BADGE", opacityVal),
				opacityStep("opacity-step-035", "Opacity 0.35", "CHILD BADGE", 0.35),
				opacityStep("opacity-step-000", "Opacity 0.00", "KEEPS SPACE", 0.0),
			),
			term.Box.Style(demoutil.RowStyle,
				hoverSwatch("Blue Hover", st.RGB(30, 60, 180)),
				hoverSwatch("Green Hover", st.RGB(30, 150, 60)),
				hoverSwatch("Purple Hover", st.RGB(120, 30, 150)),
			),
		),
		kx.If(backdropOpen(), func() kx.Node {
			return term.Dialog(term.DialogProps{
				ID:     "opacity-backdrop-dialog",
				Style:  st.S().Background(scrimColor),
				ZIndex: 120,
			},
				term.Box.Style(st.S().
					Width(st.Cells(52)).
					Padding(1, 2).
					Border(st.DoubleBorder().Color(demoutil.White)).
					Background(demoutil.HeaderBg).
					Foreground(demoutil.White),
					term.Box.Style(st.S().Margin(0, 0, 1, 0).Bold(true).TextAlign(st.TextAlignCenter),
						kx.Text("Translucent Backdrop Overlay")),
					term.Box.Style(st.S().Foreground(demoutil.Cyan),
						kx.Textf("Backdrop: RGBA(%d, %d, %d, %d)", tintR, tintG, tintB, alpha())),
					term.Box.Style(st.S().Margin(0, 0, 1, 0),
						kx.Text("Blends bands, borders, and text underneath.")),
					term.Box.Style(demoutil.RowStyle,
						term.Button(term.ButtonProps{
							ID:      "opacity-backdrop-minus",
							Style:   demoutil.BtnStyle,
							OnPress: func() { adjustAlpha(-25) },
						}, kx.Text("- Alpha")),
						term.Button(term.ButtonProps{
							ID:      "opacity-backdrop-plus",
							Style:   demoutil.BtnStyle,
							OnPress: func() { adjustAlpha(25) },
						}, kx.Text("+ Alpha")),
						term.Button(term.ButtonProps{
							ID:      "opacity-backdrop-close",
							Style:   demoutil.BtnPrimaryStyle,
							OnPress: func() { setBackdropOpen(false) },
						}, kx.Text("Close [o]")),
					),
				),
			)
		}),
	)
})

// --- 2. Overlays Tab ---

var (
	centeredDialogStyle = st.S().
				Background(st.RGBA(10, 14, 24, 170))

	centeredDialogCardStyle = st.S().
				Width(st.Cells(48)).
				Padding(1, 2).
				Border(st.DoubleBorder().Color(demoutil.Rose)).
				Background(st.RGB(58, 28, 38)).
				Foreground(demoutil.White)

	anchorStyle = st.S().
			Width(st.Cells(14)).
			Padding(1, 2).
			Border(st.SingleBorder().Color(demoutil.White)).
			Background(st.RGB(28, 120, 72)).
			Foreground(demoutil.White).
			Bold(true)

	anchoredOverlayStyle = st.S().
				Padding(0, 1).
				Border(st.DoubleBorder().Color(demoutil.Cyan)).
				Background(st.RGB(110, 28, 42)).
				Foreground(demoutil.White)
)

func placementLabel(p geom.Placement) string {
	switch p {
	case geom.PlacementTop:
		return "Top"
	case geom.PlacementBottom:
		return "Bottom"
	case geom.PlacementLeft:
		return "Left"
	case geom.PlacementRight:
		return "Right"
	default:
		return ""
	}
}

var OverlaysTab = kx.FC("OverlaysTab", func(kx.NoProps) kx.Node {
	anchorRef := kx.UseRef[dom.Element](nil)

	centeredOpen, setCenteredOpen := kx.UseState(false)
	anchoredOpen, setAnchoredOpen := kx.UseState(true)
	placement, setPlacement := kx.UseState(geom.PlacementBottom)
	flip, setFlip := kx.UseState(true)
	edgeAnchor, setEdgeAnchor := kx.UseState(false)
	mounted, setMounted := kx.UseState(false)

	kx.UseLayoutEffect(func() {
		if !mounted() {
			setMounted(true)
		}
	})

	term.UseKeyboard(func(e event.KeyEvent) {
		switch {
		case e.MatchString("o"):
			setCenteredOpen(!centeredOpen())
		case e.MatchString("a"):
			setAnchoredOpen(!anchoredOpen())
		case e.MatchString("t"):
			setPlacement(geom.PlacementTop)
		case e.MatchString("b"):
			setPlacement(geom.PlacementBottom)
		case e.MatchString("l"):
			setPlacement(geom.PlacementLeft)
		case e.MatchString("r"):
			setPlacement(geom.PlacementRight)
		case e.MatchString("f"):
			setFlip(!flip())
		case e.MatchString("e"):
			setEdgeAnchor(!edgeAnchor())
		}
	}, centeredOpen(), anchoredOpen(), flip(), edgeAnchor())

	var anchoredNode kx.Node = kx.Empty()
	if anchoredOpen() && mounted() && anchorRef.Current != nil {
		anchoredNode = term.Overlay(term.OverlayProps{
			ID:        "overlay-anchored",
			Anchor:    anchorRef.Current,
			Placement: placement(),
			Flip:      flip(),
			ZIndex:    100,
		},
			term.Box.Style(anchoredOverlayStyle,
				term.Box.Style(st.S().Bold(true), kx.Text("I am an Overlay")),
				term.Box(term.BoxProps{}, kx.Text("Smart flip on edge!")),
			),
		)
	}

	placementBtn := func(id, label string, p geom.Placement) kx.Node {
		return chip(id, label, placement() == p, func() { setPlacement(p) })
	}

	stageStyle := demoutil.StageStyle.
		Height(st.Cells(15)).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter)
	anchorMode := "Center"
	if edgeAnchor() {
		stageStyle = demoutil.StageStyle.
			Height(st.Cells(15)).
			JustifyContent(st.JustifyEnd).
			AlignItems(st.AlignEnd)
		anchorMode = "Right Edge"
	}

	return term.Box(term.BoxProps{ID: "tab-panel-overlays", Style: demoutil.PanelStyle},
		demoutil.SectionCard("styling-overlays-card", "Top-Layer Dialog & Anchored Overlays", "term.Dialog · term.Overlay",
			term.Box(term.BoxProps{ID: "overlay-status", Style: st.S().Foreground(demoutil.Amber).Bold(true)},
				kx.Textf("Anchor: %s | Placement: %s | Flip: %v", anchorMode, placementLabel(placement()), flip())),
			term.Box.Style(demoutil.HintStyle,
				kx.Text("Keys: [o] dialog · [t/b/l/r] placement · [e] edge anchor (tests Flip on Right) · [f] flip · [a] anchored")),
			term.Box.Style(demoutil.ToolbarStyle,
				chip("overlay-centered-btn", "Centered Dialog", centeredOpen(), func() { setCenteredOpen(!centeredOpen()) }),
				placementBtn("overlay-top", "Top", geom.PlacementTop),
				placementBtn("overlay-bottom", "Bottom", geom.PlacementBottom),
				placementBtn("overlay-left", "Left", geom.PlacementLeft),
				placementBtn("overlay-right", "Right", geom.PlacementRight),
				chip("overlay-edge", "Right Edge", edgeAnchor(), func() { setEdgeAnchor(!edgeAnchor()) }),
				chip("overlay-flip", "Flip", flip(), func() { setFlip(!flip()) }),
				chip("overlay-anchored-toggle", "Anchored", anchoredOpen(), func() { setAnchoredOpen(!anchoredOpen()) }),
			),
			term.Box.Style(stageStyle,
				term.Box(term.BoxProps{ID: "overlay-anchor", Ref: anchorRef, Style: anchorStyle}, kx.Text("ANCHOR")),
			),
		),
		kx.If(centeredOpen(), func() kx.Node {
			return term.Dialog(term.DialogProps{ID: "overlay-centered-dialog", Style: centeredDialogStyle, ZIndex: 120},
				term.Box.Style(centeredDialogCardStyle,
					term.Box.Style(st.S().Margin(0, 0, 1, 0).Bold(true).TextAlign(st.TextAlignCenter),
						kx.Text("I am a Top-Layer Dialog!")),
					term.Span(term.SpanProps{}, kx.Text("Rendered in the top layer with a translucent RGBA backdrop and focus trap.")),
					term.Box.Style(st.S().Margin(1, 0, 0, 0).Display(st.DisplayFlex).FlexDirection(st.FlexRow).AlignItems(st.AlignCenter).Gap(0, 2),
						term.Span.Style(st.S().Bold(true), kx.Text("[o] close")),
						term.Button(term.ButtonProps{
							ID:      "overlay-dialog-close",
							Style:   demoutil.BtnPrimaryStyle,
							OnPress: func() { setCenteredOpen(false) },
						}, kx.Text("Close Overlay")),
					),
				),
			)
		}),
		anchoredNode,
	)
})

// --- 3. Borders & Scroll Tab ---

var BordersScrollTab = kx.FC("BordersScrollTab", func(kx.NoProps) kx.Node {
	scrollRef := kx.UseRef[dom.Element](nil)
	scrollY, setScrollY := kx.UseState(0)
	collapseOn, setCollapseOn := kx.UseState(true)
	mixedBorders, setMixedBorders := kx.UseState(true)
	scrollTheme, setScrollTheme := kx.UseState("neon")

	borderChip := func(id, label string, s st.Style) kx.Node {
		return term.Box(term.BoxProps{
			ID: id,
			Style: st.S().
				MinWidth(st.Cells(10)).
				TextAlign(st.TextAlignCenter).
				Padding(0, 1).
				Background(demoutil.ControlBg).
				Foreground(demoutil.White).
				Merge(s),
		}, kx.Text(label))
	}

	customGlyphs := st.BorderGlyphs{
		H: "~", V: "!", TL: "+", TR: "+", BL: "+", BR: "+",
	}
	perEdgeStyle := st.S().
		Border(st.EmptyBorder()).
		BorderTop(true, st.BorderSingle, demoutil.Muted).
		BorderBottom(true, st.BorderDouble, demoutil.Cyan).
		BorderLeft(true, st.BorderThick, demoutil.Amber)

	collapseMode := st.BorderSeparate
	if collapseOn() {
		collapseMode = st.BorderCollapse
	}
	baseCell := st.S().Padding(0, 1).Border(st.SingleBorder().Color(demoutil.Cyan))
	winnerCell := baseCell
	if mixedBorders() {
		winnerCell = st.S().Padding(0, 1).Border(st.DoubleBorder().Color(demoutil.Amber))
	}

	var rows []kx.Node
	for i := 1; i <= 14; i++ {
		rows = append(rows, term.Box(term.BoxProps{
			Key: fmt.Sprintf("scroll-row-%d", i),
			Style: st.S().
				Padding(0, 1).
				Foreground(demoutil.White).
				Background(st.RGB(28, 32, 46)).
				When(i%2 == 0, st.S().Background(st.RGB(34, 40, 56))),
		}, kx.Textf("Log entry #%02d — overflow:auto clips cleanly to the styled scroll viewport", i)))
	}

	scrollBy := func(dy float32) {
		if scrollRef.Current != nil {
			scrollRef.Current.ScrollBy(0, dy)
			_, y := scrollRef.Current.Scroll()
			setScrollY(int(y))
		}
	}

	scrollTop := func() {
		if scrollRef.Current != nil {
			scrollRef.Current.ScrollTo(0, 0)
			_, y := scrollRef.Current.Scroll()
			setScrollY(int(y))
		}
	}

	scrollStyle := st.S().
		Width(st.Pct(100)).
		Height(st.Cells(5)).
		Border(st.RoundedBorder(), demoutil.Line).
		OverflowY(st.OverflowAuto).
		ScrollbarY(true)
	switch scrollTheme() {
	case "neon":
		scrollStyle = scrollStyle.
			ScrollbarColor(demoutil.Cyan, st.RGB(34, 44, 62)).
			ScrollbarThumbHover(demoutil.Amber).
			ScrollbarThumbActive(demoutil.White)
	case "glyphs":
		scrollStyle = scrollStyle.
			ScrollbarThumb('▓', demoutil.Mint).
			ScrollbarTrack('░', demoutil.Line).
			ScrollbarThumbHover(demoutil.Amber).
			ScrollbarThumbActive(demoutil.White)
	}

	return term.Box(term.BoxProps{ID: "tab-panel-borders", Style: demoutil.PanelStyle.Gap(1, 0)},
		demoutil.SectionCard("styling-borders-card", "Border Styles, Custom Glyphs & Precedence", "BorderStyle · BorderCollapse",
			term.Box.Style(demoutil.RowStyle,
				borderChip("border-single", "Single", st.S().Border(st.SingleBorder().Color(demoutil.Accent))),
				borderChip("border-rounded", "Rounded", st.S().Border(st.RoundedBorder().Color(demoutil.Cyan))),
				borderChip("border-double", "Double", st.S().Border(st.DoubleBorder().Color(demoutil.Amber))),
				borderChip("border-thick", "Thick", st.S().Border(st.SingleBorder().Style(st.BorderThick).Color(demoutil.Mint))),
				borderChip("border-ascii", "ASCII", st.S().Border(st.SingleBorder().Style(st.BorderASCII).Color(demoutil.Muted))),
				borderChip("border-custom", "Custom", st.S().Border(true, customGlyphs, demoutil.Rose)),
				borderChip("border-per-edge", "Per-Edge", perEdgeStyle),
			),
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
				chip("border-collapse-toggle", "BorderCollapse", collapseOn(), func() { setCollapseOn(!collapseOn()) }),
				chip("border-mixed-toggle", "Double > Single Precedence", mixedBorders(), func() { setMixedBorders(!mixedBorders()) }),
			),
			term.Table(term.TableProps{
				ID:    "borders-junction-table",
				Style: st.S().Border(st.SingleBorder().Color(demoutil.Cyan)).BorderCollapse(collapseMode),
			},
				term.TR(term.TRProps{},
					term.TD(term.TDProps{Style: winnerCell}, kx.Text("Top-Left (Double)")),
					term.TD(term.TDProps{Style: baseCell}, kx.Text("Top-Right Cell")),
				),
				term.TR(term.TRProps{},
					term.TD(term.TDProps{Style: baseCell}, kx.Text("Bottom-Left Cell")),
					term.TD(term.TDProps{Style: baseCell}, kx.Text("Bottom-Right Cell")),
				),
			),
		),
		demoutil.SectionCard("styling-scroll-card", "Custom Scrollbar Styling & Overflow Clipping", "ScrollbarColor · Thumb/Track",
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
				chip("scroll-theme-default", "Default", scrollTheme() == "default", func() { setScrollTheme("default") }),
				chip("scroll-theme-neon", "Neon", scrollTheme() == "neon", func() { setScrollTheme("neon") }),
				chip("scroll-theme-glyphs", "▓/░ Glyphs", scrollTheme() == "glyphs", func() { setScrollTheme("glyphs") }),
				term.Button(term.ButtonProps{
					ID:      "scroll-down-btn",
					Style:   demoutil.BtnPrimaryStyle,
					OnPress: func() { scrollBy(3) },
				}, kx.Text("Scroll Down")),
				term.Button(term.ButtonProps{
					ID:      "scroll-up-btn",
					Style:   demoutil.BtnStyle,
					OnPress: func() { scrollBy(-3) },
				}, kx.Text("Scroll Up")),
				term.Button(term.ButtonProps{
					ID:      "scroll-top-btn",
					Style:   demoutil.BtnStyle,
					OnPress: scrollTop,
				}, kx.Text("Top")),
				term.Span(term.SpanProps{ID: "scroll-readout", Style: st.S().Foreground(demoutil.Amber).Padding(0, 1)},
					kx.Textf("ScrollY: %d", scrollY())),
			),
			term.Box(term.BoxProps{
				ID:    "scroll-viewport",
				Ref:   scrollRef,
				Style: scrollStyle,
				OnScroll: func(*event.ScrollEvent) {
					if scrollRef.Current != nil {
						_, y := scrollRef.Current.Scroll()
						setScrollY(int(y))
					}
				},
			}, rows...),
		),
	)
})

// --- 4. Pseudo-States Tab ---

var PseudoStatesTab = kx.FC("PseudoStatesTab", func(kx.NoProps) kx.Node {
	presses, setPresses := kx.UseState(0)
	checked, setChecked := kx.UseState(false)
	targetDisabled, setTargetDisabled := kx.UseState(true)
	withinText, setWithinText := kx.UseState("")

	interactiveBtnStyle := st.S().
		Padding(0, 2).
		Border(st.RoundedBorder(), demoutil.Line).
		Background(demoutil.ControlBg).
		Foreground(demoutil.White).
		Hover(st.S().Background(st.RGB(56, 82, 130)).Border(st.RoundedBorder(), demoutil.Cyan)).
		Focus(st.S().Border(st.DoubleBorder(), demoutil.Amber).Bold(true)).
		Pseudo(st.PseudoHover|st.PseudoFocus, st.S().Background(st.RGB(72, 60, 128)).Border(st.DoubleBorder(), demoutil.Cyan)).
		Active(st.S().Background(demoutil.Mint).Foreground(demoutil.InkDark).Bold(true))

	focusVisibleBtnStyle := st.S().
		Padding(0, 2).
		Border(st.RoundedBorder(), demoutil.Line).
		Background(demoutil.ControlBg).
		Foreground(demoutil.White).
		Hover(st.S().Background(demoutil.ControlHover)).
		FocusVisible(st.S().Border(st.DoubleBorder(), demoutil.Mint).Foreground(demoutil.Mint).Bold(true)).
		Active(st.S().Background(demoutil.Accent).Foreground(demoutil.InkDark).Bold(true))

	focusWithinCard := demoutil.CardStyle.
		FocusWithin(st.S().Border(st.DoubleBorder(), demoutil.Cyan).Background(st.RGB(28, 36, 54)))

	disabledTargetStyle := st.S().
		Padding(0, 2).
		Border(st.RoundedBorder(), demoutil.Accent).
		Background(demoutil.Accent).
		Foreground(demoutil.InkDark).
		Bold(true).
		Disabled(st.S().Border(st.SingleBorder(), st.RGB(60, 64, 78)).Background(st.RGB(32, 34, 42)).Foreground(st.RGB(100, 106, 120)))

	checkboxStyle := st.S().
		Foreground(demoutil.Muted).
		Checked(st.S().Foreground(demoutil.Mint).Bold(true))

	return term.Box(term.BoxProps{ID: "tab-panel-pseudo", Style: demoutil.PanelStyle.Gap(1, 0)},
		demoutil.SectionCard("styling-pseudo-interactive", ":hover, :focus, :focus-visible & :active", "PseudoState · Pseudo()",
			term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
				kx.Text("Left uses :focus + :hover|:focus compound rule; right uses :focus-visible (Tab vs click).")),
			term.Box.Style(demoutil.RowStyle,
				term.Button(term.ButtonProps{
					ID:      "pseudo-action-btn",
					Style:   interactiveBtnStyle,
					OnPress: func() { setPresses(presses() + 1) },
				}, kx.Text("Hover / Focus / Press Me")),
				term.Button(term.ButtonProps{
					ID:      "pseudo-focus-visible-btn",
					Style:   focusVisibleBtnStyle,
					OnPress: func() { setPresses(presses() + 1) },
				}, kx.Text(":focus-visible Only (Tab)")),
				term.Span(term.SpanProps{ID: "pseudo-press-count", Style: st.S().Foreground(demoutil.Amber)},
					kx.Textf("Presses: %d", presses())),
			),
		),
		term.Box(term.BoxProps{ID: "styling-pseudo-within", Style: focusWithinCard},
			term.Box.Style(demoutil.CardHeadStyle,
				term.Span.Style(demoutil.CardTitleStyle, kx.Text(":focus-within Container")),
				term.Span.Style(demoutil.CardTagStyle, kx.Text("FocusWithin")),
			),
			term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
				kx.Text("Focus the input or button below to highlight this entire card border.")),
			term.Box.Style(demoutil.RowStyle,
				term.Input(term.InputProps{
					ID:            "pseudo-within-input",
					Value:         withinText(),
					Placeholder:   "Focus here to trigger :focus-within",
					Style:         demoutil.InputStyle.Width(st.Cells(38)),
					OnValueChange: setWithinText,
				}),
				term.Button(term.ButtonProps{
					ID:      "pseudo-within-btn",
					Style:   demoutil.BtnStyle,
					OnPress: func() { setWithinText("") },
				}, kx.Text("Clear")),
			),
		),
		demoutil.SectionCard("styling-pseudo-controls", ":disabled & :checked", "Disabled · Checked",
			term.Box.Style(demoutil.RowStyle,
				term.Button(term.ButtonProps{
					ID:       "pseudo-disabled-target",
					Disabled: targetDisabled(),
					Style:    disabledTargetStyle,
					OnPress:  func() { setPresses(presses() + 1) },
				}, kx.Text(func() string {
					if targetDisabled() {
						return "Disabled Action"
					}
					return "Enabled Action"
				}())),
				term.Button(term.ButtonProps{
					ID:      "pseudo-toggle-disabled",
					Style:   demoutil.BtnStyle,
					OnPress: func() { setTargetDisabled(!targetDisabled()) },
				}, kx.Text("Toggle Disabled")),
			),
			term.Box.Style(demoutil.RowStyle,
				term.Checkbox(term.CheckboxProps{
					ID:              "pseudo-checkbox",
					Checked:         checked(),
					Style:           checkboxStyle,
					OnCheckedChange: setChecked,
				}),
				term.Label(term.LabelProps{
					For:   "pseudo-checkbox",
					Style: st.S().Foreground(demoutil.White).When(checked(), st.S().Foreground(demoutil.Mint).Bold(true)),
				}, kx.Text(func() string {
					if checked() {
						return "Notifications enabled (:checked)"
					}
					return "Enable notifications"
				}())),
			),
		),
	)
})

// --- 5. Themes & Cascade Tab ---

type demoTheme struct {
	Name   string
	Card   st.Style
	Badge  st.Style
	Button st.Style
}

func makeDemoTheme(name string, surface, border, text, accent, accentBg color.Color) demoTheme {
	return demoTheme{
		Name: name,
		Card: st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			Gap(0, 0).
			Padding(0, 2).
			Border(st.RoundedBorder(), border).
			Background(surface).
			Foreground(text),
		Badge: st.S().
			Padding(0, 1).
			Background(accentBg).
			Foreground(accent).
			Bold(true),
		Button: st.S().
			Border(st.EmptyBorder()).
			Padding(0, 1).
			Background(accent).
			Foreground(demoutil.InkDark).
			Bold(true).
			Hover(st.S().Background(text).Foreground(demoutil.InkDark)),
	}
}

var (
	themeMidnight = makeDemoTheme("Midnight", st.RGB(24, 32, 52), st.RGB(74, 98, 148), demoutil.White, demoutil.Cyan, st.RGB(22, 58, 90))
	themeOcean    = makeDemoTheme("Ocean", st.RGB(18, 52, 64), st.RGB(60, 150, 175), demoutil.White, demoutil.Mint, st.RGB(24, 78, 86))
	themeSunset   = makeDemoTheme("Sunset", st.RGB(58, 28, 42), st.RGB(190, 96, 120), demoutil.White, demoutil.Amber, st.RGB(98, 46, 54))

	demoThemeCtx = kx.CreateContext(themeMidnight)
)

var ThemedPreviewCard = kx.FC("ThemedPreviewCard", func(_ kx.NoProps) kx.Node {
	theme := kx.UseContext(demoThemeCtx)
	pings, setPings := kx.UseState(0)

	return term.Box(term.BoxProps{ID: "theme-preview-card", Style: theme.Card},
		term.Box.Style(demoutil.RowStyle,
			term.Span(term.SpanProps{ID: "theme-active-badge", Style: theme.Badge}, kx.Textf("Theme: %s", theme.Name)),
			term.Span.Style(st.S(), kx.Text("Descendants read styles via kitex.UseContext without prop drilling.")),
		),
		term.Box.Style(demoutil.RowStyle,
			term.Button(term.ButtonProps{
				ID:      "theme-ping-btn",
				Style:   theme.Button,
				OnPress: func() { setPings(pings() + 1) },
			}, kx.Text("Themed Action")),
			term.Span.Style(st.S(), kx.Textf("Pings: %d", pings())),
		),
	)
})

func colorSchemeLabel(s st.ColorScheme) string {
	switch s {
	case st.ColorSchemeDark:
		return "Dark"
	case st.ColorSchemeLight:
		return "Light"
	default:
		return "Unknown"
	}
}

func setHostColorScheme(doc dom.Document, scheme st.ColorScheme) {
	if doc == nil {
		return
	}
	t := term.TerminalFrom(doc)
	if t == nil {
		return
	}
	type schemeSetter interface {
		SetColorScheme(st.ColorScheme)
	}
	if s, ok := t.Window().(schemeSetter); ok {
		s.SetColorScheme(scheme)
	}
}

var ThemesCascadeTab = kx.FC("ThemesCascadeTab", func(_ kx.NoProps) kx.Node {
	themeID, setThemeID := kx.UseState("midnight")
	alertMode, setAlertMode := kx.UseState(false)
	scheme := term.UseColorScheme()
	getDoc := term.UseDocument()

	selectedTheme := themeMidnight
	switch themeID() {
	case "ocean":
		selectedTheme = themeOcean
	case "sunset":
		selectedTheme = themeSunset
	}

	mediaCardStyle := st.S().
		Padding(0, 2).
		Border(st.RoundedBorder(), demoutil.Line).
		Background(st.RGB(20, 24, 36)).
		Foreground(demoutil.White).
		Media(st.Q().Dark(),
			st.S().Background(st.RGB(17, 26, 46)).Border(st.RoundedBorder(), demoutil.Cyan).Foreground(st.Hex("#e2e8f0"))).
		Media(st.Q().Light(),
			st.S().Background(st.Hex("#f1f5f9")).Border(st.RoundedBorder(), st.RGB(50, 90, 160)).Foreground(st.Hex("#1e293b")))

	statusBadgeStyle := st.S().
		Padding(0, 1).
		Background(st.RGB(32, 98, 68)).
		Foreground(demoutil.White).
		Bold(true).
		When(alertMode(), st.S().Background(st.RGB(185, 58, 72)).Foreground(demoutil.White))

	inheritParentStyle := st.S().
		Padding(0, 1).
		Border(st.SingleBorder(), demoutil.Line).
		Background(demoutil.StageBg).
		Foreground(demoutil.Cyan).
		Bold(true).
		Italic(true)

	return term.Box(term.BoxProps{ID: "tab-panel-themes", Style: demoutil.PanelStyle.Padding(0, 2).Gap(1, 0)},
		demoutil.SectionCard("styling-theme-ctx", "Theme Context Provider", "kitex.CreateContext",
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
				chip("theme-midnight", "Midnight", themeID() == "midnight", func() { setThemeID("midnight") }),
				chip("theme-ocean", "Ocean", themeID() == "ocean", func() { setThemeID("ocean") }),
				chip("theme-sunset", "Sunset", themeID() == "sunset", func() { setThemeID("sunset") }),
			),
			demoThemeCtx.Provider(selectedTheme, ThemedPreviewCard()),
		),
		demoutil.SectionCard("styling-color-scheme", "Host ColorScheme Media Rules", "MediaQuery.ColorScheme",
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
				chip("scheme-dark", "Simulate Dark", scheme == st.ColorSchemeDark, func() {
					setHostColorScheme(getDoc(), st.ColorSchemeDark)
				}),
				chip("scheme-light", "Simulate Light", scheme == st.ColorSchemeLight, func() {
					setHostColorScheme(getDoc(), st.ColorSchemeLight)
				}),
				term.Span(term.SpanProps{ID: "scheme-readout", Style: st.S().Foreground(demoutil.Amber).Padding(0, 1)},
					kx.Textf("Host Scheme: %s", colorSchemeLabel(scheme))),
			),
			term.Box(term.BoxProps{ID: "scheme-preview-box", Style: mediaCardStyle},
				kx.Textf("Media(ColorScheme) adaptive panel — active scheme: %s", colorSchemeLabel(scheme)),
			),
		),
		demoutil.SectionCard("styling-cascade-card", "Cascade, Inheritance & Conditional Merge", "Inherit · When · Optional",
			term.Box.Style(demoutil.RowStyle,
				chip("cascade-alert-toggle", "Alert Mode (.When)", alertMode(), func() { setAlertMode(!alertMode()) }),
				term.Span(term.SpanProps{ID: "cascade-status-badge", Style: statusBadgeStyle},
					kx.Text(func() string {
						if alertMode() {
							return "BUILD FAILED (When=true)"
						}
						return "BUILD PASSING (When=false)"
					}())),
			),
			term.Box.Style(inheritParentStyle,
				term.Span.Style(st.S(), kx.Text("Parent sets Cyan + Bold + Italic -> ")),
				term.Span.Style(st.S().Foreground(demoutil.Mint), kx.Text("Child overrides Mint (inherits Bold+Italic) -> ")),
				term.Span.Style(st.S().Foreground(demoutil.White).Bold(false).Italic(false), kx.Text("Child resets Bold(false)+Italic(false)")),
			),
		),
	)
})

// --- 6. BackdropFilter & MixBlendMode Tab ---

type termFilterPreset struct {
	id     string
	label  string
	filter st.BackdropFilter
}

var termFilterPresets = []termFilterPreset{
	{"bf-none", "None", st.BF()},
	{"bf-dim", "Dim 0.5", st.BackdropBrightness(0.5)},
	{"bf-gray", "Gray", st.BackdropGrayscale(1)},
	{"bf-sepia", "Sepia", st.BackdropSepia(1)},
	{"bf-invert", "Invert", st.BackdropInvert(1)},
	{"bf-contrast", "Contrast", st.BackdropContrast(1.6)},
	{"bf-saturate", "Saturate", st.BackdropSaturate(2.0)},
	{"bf-hue", "Hue 140°", st.BackdropHueRotate(140)},
	{"bf-chain", "Dim+Gray", st.BF().Brightness(0.6).Grayscale(0.8)},
}

type termBlendPreset struct {
	id    string
	label string
	mode  st.MixBlendMode
}

var termBlendPresets = []termBlendPreset{
	{"bm-normal", "normal", st.BlendNormal},
	{"bm-multiply", "multiply", st.BlendMultiply},
	{"bm-screen", "screen", st.BlendScreen},
	{"bm-overlay", "overlay", st.BlendOverlay},
	{"bm-darken", "darken", st.BlendDarken},
	{"bm-lighten", "lighten", st.BlendLighten},
	{"bm-dodge", "dodge", st.BlendColorDodge},
	{"bm-burn", "burn", st.BlendColorBurn},
	{"bm-hard", "hard-light", st.BlendHardLight},
	{"bm-soft", "soft-light", st.BlendSoftLight},
	{"bm-diff", "difference", st.BlendDifference},
	{"bm-excl", "exclusion", st.BlendExclusion},
}

var FiltersBlendTab = kx.FC("FiltersBlendTab", func(_ kx.NoProps) kx.Node {
	filterIdx, setFilterIdx := kx.UseState(2) // Grayscale default
	blendIdx, setBlendIdx := kx.UseState(3)   // Overlay default
	backdropOpen, setBackdropOpen := kx.UseState(false)

	cycleFilter := func(delta int) {
		n := len(termFilterPresets)
		setFilterIdx((filterIdx() + delta + n) % n)
	}

	term.UseKeyboard(func(e event.KeyEvent) {
		switch {
		case e.MatchString("f"):
			setBackdropOpen(!backdropOpen())
		case e.MatchString("esc") && backdropOpen():
			setBackdropOpen(false)
		}
	}, backdropOpen())

	activeFilter := termFilterPresets[filterIdx()]
	activeBlend := termBlendPresets[blendIdx()]

	filterBtns := make([]kx.Node, 0, len(termFilterPresets)+1)
	for i, p := range termFilterPresets {
		idx := i
		filterBtns = append(filterBtns, chip(p.id, p.label, filterIdx() == idx, func() { setFilterIdx(idx) }))
	}
	filterBtns = append(filterBtns, chip("bf-backdrop-open", "Overlay [f]", backdropOpen(), func() { setBackdropOpen(!backdropOpen()) }))

	blendBtns := make([]kx.Node, len(termBlendPresets))
	for i, p := range termBlendPresets {
		idx := i
		blendBtns[i] = chip(p.id, p.label, blendIdx() == idx, func() { setBlendIdx(idx) })
	}

	filterStyle := st.S().
		Flex(1).
		Padding(0, 1).
		Border(st.RoundedBorder().Color(demoutil.Cyan)).
		Background(st.RGBA(20, 28, 36, 60)).
		Foreground(demoutil.White)
	if !activeFilter.filter.IsZero() {
		filterStyle = filterStyle.BackdropFilter(activeFilter.filter)
	}

	filterBands := make([]kx.Node, 0, len(colorBands))
	for _, band := range colorBands {
		filterBands = append(filterBands, term.Box.Style(
			st.S().
				Display(st.DisplayFlex).
				FlexDirection(st.FlexRow).
				AlignItems(st.AlignCenter).
				Width(st.Pct(100)).
				Padding(0, 1).
				Gap(0, 2).
				Background(band.bg).
				Foreground(band.fg),
			term.Span.Style(st.S().Width(st.Cells(11)).Bold(true), kx.Text(band.label)),
			term.Box(term.BoxProps{ID: "bf-preview-" + band.id, Style: filterStyle},
				kx.Textf("Backdrop: %s", activeFilter.label)),
		))
	}

	blendBands := make([]kx.Node, 0, len(colorBands))
	for _, band := range colorBands {
		blendBands = append(blendBands, term.Box.Style(
			st.S().
				Display(st.DisplayFlex).
				FlexDirection(st.FlexRow).
				AlignItems(st.AlignCenter).
				Width(st.Pct(100)).
				Padding(0, 1).
				Gap(0, 2).
				Background(band.bg).
				Foreground(band.fg),
			term.Span.Style(st.S().Width(st.Cells(11)).Bold(true), kx.Text(band.label)),
			term.Box.Style(
				st.S().
					Flex(1).
					Padding(0, 1).
					Background(st.RGB(70, 190, 235)).
					Foreground(demoutil.White).
					MixBlendMode(activeBlend.mode).
					Bold(true),
				kx.Textf("Cyan (%s)", activeBlend.mode.String()),
			),
			term.Box.Style(
				st.S().
					Flex(1).
					Padding(0, 1).
					Background(st.RGB(235, 95, 145)).
					Foreground(demoutil.White).
					MixBlendMode(activeBlend.mode).
					Bold(true),
				kx.Textf("Rose (%s)", activeBlend.mode.String()),
			),
		))
	}

	return term.Box.Style(st.S().Display(st.DisplayFlex).FlexDirection(st.FlexColumn).Width(st.Pct(100)).Gap(1, 0),
		demoutil.SectionCard("styling-backdrop-filter-card", "Cell-Level BackdropFilter (7 Color-Space Ops)", activeFilter.label,
			term.Box.Style(st.S().Display(st.DisplayFlex).FlexDirection(st.FlexRow).FlexWrap(st.FlexWrapOn).Gap(0, 1),
				filterBtns...,
			),
			term.Box.Style(st.S().Display(st.DisplayFlex).FlexDirection(st.FlexColumn).Width(st.Pct(100)),
				filterBands...,
			),
		),
		demoutil.SectionCard("styling-blend-mode-card", "CSS MixBlendMode (12 Separable Modes)", activeBlend.mode.String(),
			term.Box.Style(st.S().Display(st.DisplayFlex).FlexDirection(st.FlexRow).FlexWrap(st.FlexWrapOn).Gap(0, 1),
				blendBtns...,
			),
			term.Box.Style(st.S().Display(st.DisplayFlex).FlexDirection(st.FlexColumn).Width(st.Pct(100)),
				blendBands...,
			),
		),
		kx.If(backdropOpen(), func() kx.Node {
			dialogStyle := st.S().Background(st.RGBA(12, 18, 26, 70))
			if !activeFilter.filter.IsZero() {
				dialogStyle = dialogStyle.BackdropFilter(activeFilter.filter)
			}
			return term.Dialog(term.DialogProps{
				ID:     "bf-backdrop-dialog",
				Style:  dialogStyle,
				ZIndex: 120,
			},
				term.Box.Style(st.S().
					Width(st.Cells(56)).
					Padding(1, 2).
					Border(st.DoubleBorder().Color(demoutil.Cyan)).
					Background(demoutil.HeaderBg).
					Foreground(demoutil.White),
					term.Box.Style(st.S().Margin(0, 0, 1, 0).Bold(true).TextAlign(st.TextAlignCenter),
						kx.Text("Filtered Backdrop Overlay")),
					term.Box.Style(st.S().Foreground(demoutil.Cyan),
						kx.Textf("Active Filter: %s (%s)", activeFilter.label, activeFilter.filter.String())),
					term.Box.Style(st.S().Margin(0, 0, 1, 0),
						kx.Text("Transforms underlying bands, borders, and glyphs live.")),
					term.Box.Style(demoutil.RowStyle,
						term.Button(term.ButtonProps{
							ID:      "bf-backdrop-prev",
							Style:   demoutil.BtnStyle,
							OnPress: func() { cycleFilter(-1) },
						}, kx.Text("Prev Filter")),
						term.Button(term.ButtonProps{
							ID:      "bf-backdrop-next",
							Style:   demoutil.BtnStyle,
							OnPress: func() { cycleFilter(1) },
						}, kx.Text("Next Filter")),
						term.Button(term.ButtonProps{
							ID:      "bf-backdrop-close",
							Style:   demoutil.BtnPrimaryStyle,
							OnPress: func() { setBackdropOpen(false) },
						}, kx.Text("Close [f]")),
					),
				),
			)
		}),
	)
})

// --- 7. Motion (Transform & Declarative Animation) Tab ---

type transformPreset struct {
	id        string
	label     string
	transform st.Transform
}

var transformPresets = []transformPreset{
	{id: "motion-tr-none", label: "Reset (0, 0)", transform: st.TransformNone},
	{id: "motion-tr-right", label: "Cells(+4, 0)", transform: st.TranslateX(st.Cells(4))},
	{id: "motion-tr-pct", label: "Percent(+50%, 0)", transform: st.TranslateX(st.Pct(50))},
	{id: "motion-tr-float", label: "Float(+6, -1)", transform: st.Translate(st.Cells(6), st.Cells(-1))},
}

var (
	motionShimmerAnim = &st.Animation{
		From:      st.S().TranslateX(st.Pct(0)).Opacity(0.45),
		To:        st.S().TranslateX(st.Pct(220)).Opacity(1.0),
		Duration:  1200 * time.Millisecond,
		Ease:      animation.EaseInOutCubic,
		Direction: st.AnimationAlternate,
		Infinite:  true,
	}
	motionPulseAnim = &st.Animation{
		From: st.S().
			Background(st.RGB(36, 62, 110)).
			Border(st.RoundedBorder().Color(demoutil.Cyan)).
			Opacity(0.6),
		To: st.S().
			Background(st.RGB(84, 52, 138)).
			Border(st.RoundedBorder().Color(demoutil.Amber)).
			Opacity(1.0),
		Duration:  900 * time.Millisecond,
		Ease:      animation.EaseOutQuad,
		Direction: st.AnimationAlternate,
		Infinite:  true,
	}
	motionKeyframeAnim = &st.Animation{
		Keyframes: []st.Keyframe{
			{Offset: 0.0, Style: st.S().TranslateX(st.Cells(0)).Foreground(demoutil.Cyan)},
			{Offset: 0.5, Style: st.S().TranslateX(st.Cells(10)).Foreground(demoutil.Amber)},
			{Offset: 1.0, Style: st.S().TranslateX(st.Cells(0)).Foreground(demoutil.Mint)},
		},
		Duration: 1500 * time.Millisecond,
		Ease:     animation.EaseInOutCubic,
		Infinite: true,
	}
)

var MotionTab = kx.FC("MotionTab", func(kx.NoProps) kx.Node {
	presetIdx, setPresetIdx := kx.UseState(0)
	hits, setHits := kx.UseState(0)
	playing, setPlaying := kx.UseState(true)
	animMode, setAnimMode := kx.UseState("shimmer")

	activePreset := transformPresets[presetIdx()]

	presetBtns := make([]kx.Node, 0, len(transformPresets))
	for i, p := range transformPresets {
		idx := i
		presetBtns = append(presetBtns, chip(p.id, p.label, presetIdx() == idx, func() {
			setPresetIdx(idx)
		}))
	}

	var activeAnim *st.Animation
	if playing() {
		switch animMode() {
		case "pulse":
			activeAnim = motionPulseAnim
		case "keyframes":
			activeAnim = motionKeyframeAnim
		default:
			activeAnim = motionShimmerAnim
		}
	}

	barStyle := st.S().
		Width(st.Cells(16)).
		Padding(0, 1).
		Border(st.RoundedBorder().Color(demoutil.Cyan)).
		Background(st.RGB(42, 72, 118)).
		Foreground(demoutil.White).
		Bold(true)
	if activeAnim != nil {
		barStyle = barStyle.Animation(activeAnim)
	}

	animStateLabel := "Playing"
	if !playing() {
		animStateLabel = "Paused"
	}

	return term.Box(term.BoxProps{ID: "tab-panel-motion", Style: demoutil.PanelStyle.Padding(0, 2).Gap(1, 0)},
		demoutil.SectionCard("styling-motion-transform-card", "Paint-Only Transform (Zero Layout Shift & Border Isolation)", activePreset.transform.String(),
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0), presetBtns...),
			term.Box.Style(st.S().
				Display(st.DisplayFlex).
				FlexDirection(st.FlexRow).
				AlignItems(st.AlignCenter).
				Gap(0, 2).
				Padding(1, 1).
				Border(st.SingleBorder().Color(demoutil.Muted)),
				term.Box(term.BoxProps{
					ID: "motion-anchor-box",
					Style: st.S().
						Width(st.Cells(18)).
						Padding(0, 1).
						Border(st.SingleBorder().Color(demoutil.Muted)).
						Background(st.RGB(28, 34, 48)).
						Foreground(demoutil.White),
				}, kx.Text("Static Sibling")),
				term.Button(term.ButtonProps{
					ID: "motion-target-btn",
					Style: st.S().
						Width(st.Cells(18)).
						Padding(0, 1).
						Border(st.SingleBorder().Color(demoutil.Cyan)).
						Background(st.RGB(26, 68, 96)).
						Foreground(demoutil.White).
						Bold(true).
						Transform(activePreset.transform).
						Hover(st.S().Background(st.RGB(38, 98, 136))),
					OnPress: func() { setHits(hits() + 1) },
				}, kx.Textf("Hit Me (%d)", hits())),
				term.Box(term.BoxProps{
					ID: "motion-trailing-box",
					Style: st.S().
						Width(st.Cells(18)).
						Padding(0, 1).
						Border(st.SingleBorder().Color(demoutil.Muted)).
						Background(st.RGB(28, 34, 48)).
						Foreground(demoutil.White),
				}, kx.Text("Unshifted Right")),
			),
			term.Box.Style(st.S().Foreground(demoutil.Muted),
				kx.Textf("Transform: %s · Hits: %d (click at translated bounds; borders stay isolated)", activePreset.transform.String(), hits())),
		),
		demoutil.SectionCard("styling-motion-anim-card", "Declarative Visibility-Gated style.Animation", fmt.Sprintf("%s · %s", animMode(), animStateLabel),
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
				chip("motion-anim-shimmer", "Shimmer", animMode() == "shimmer", func() { setAnimMode("shimmer") }),
				chip("motion-anim-pulse", "Pulse", animMode() == "pulse", func() { setAnimMode("pulse") }),
				chip("motion-anim-keyframes", "Keyframes", animMode() == "keyframes", func() { setAnimMode("keyframes") }),
				term.Button(term.ButtonProps{
					ID:      "motion-anim-toggle",
					Style:   demoutil.BtnPrimaryStyle,
					OnPress: func() { setPlaying(!playing()) },
				}, kx.Text(animStateLabel)),
			),
			term.Box(term.BoxProps{
				ID: "motion-anim-track",
				Style: st.S().
					Width(st.Pct(100)).
					Padding(0, 1).
					OverflowX(st.OverflowHidden).
					Border(st.SingleBorder().Color(demoutil.Muted)).
					Background(st.RGB(22, 26, 38)),
			},
				term.Box(term.BoxProps{
					ID:    "motion-anim-bar",
					Style: barStyle,
				}, kx.Text("Animated Bar")),
			),
			term.Box.Style(st.S().Foreground(demoutil.Muted),
				kx.Text("Offscreen or hidden elements skip animation frames automatically (zero idle CPU).")),
		),
	)
})

// App is the portable Kitex root component for the terminal styling & layers showcase.
var App = kx.FC("StylingShowcase", func(_ kx.NoProps) kx.Node {
	activeTab, setActiveTab := kx.UseState(0)
	demoutil.UseTabKeys(len(tabs), setActiveTab)

	var content kx.Node
	switch activeTab() {
	case 0:
		content = OpacityTab()
	case 1:
		content = OverlaysTab()
	case 2:
		content = BordersScrollTab()
	case 3:
		content = PseudoStatesTab()
	case 4:
		content = ThemesCascadeTab()
	case 5:
		content = FiltersBlendTab()
	case 6:
		content = MotionTab()
	}

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix:  "styling",
		Title:     "Kite Term Styling",
		Subtitle:  "RGBA Blending · Overlays · Borders · Pseudo · Themes · Filters · Motion",
		Badge:     "STYLING",
		Tabs:      tabs,
		ActiveTab: activeTab(),
		OnTab:     setActiveTab,
	}, content)
})

// AppWithBar wraps App with the shared DevTools and exit shortcut bar.
func AppWithBar() kx.Node {
	return demoutil.KitexWithExitBar(App(),
		demoutil.H("1–7", "switch tab"),
		demoutil.H("Tab", "focus"),
		demoutil.H("Ctrl+Shift+C", "pick"),
		demoutil.H("Ctrl+C", "quit"),
	)
}

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b, term.WithMouseMode(term.MouseModeTrack))

	kx.EnableDevMode = true
	root := term.CreateRoot(eng)
	defer root.Unmount()
	root.Render(AppWithBar())

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "ctrl+c")
	defer cancel()

	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	kitexdt.Register(insp)

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
