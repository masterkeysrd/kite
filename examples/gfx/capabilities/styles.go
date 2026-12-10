package main

import (
	"runtime"

	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
)

// palette matches Kite's light and dark theme tokens so all capabilities
// tabs (Menus, Tray, Appearance, Clipboard, Launcher) share one visual system.
type palette struct {
	Name                            string
	Page, Surface, Subtle, Well     style.Color
	Text, Muted, Border, Divider    style.Color
	Accent, AccentHover, AccentText style.Color
	Hover, Shadow, FocusRing        style.Color
	BadgeActive, BadgeAlert, TagBg  style.Color
}

var (
	light = palette{
		Name:        "light",
		Page:        demoutil.PageBg,
		Surface:     demoutil.SurfaceBg,
		Subtle:      demoutil.SubtleBg,
		Well:        demoutil.AccentSoft,
		Text:        demoutil.Ink,
		Muted:       demoutil.Muted,
		Border:      demoutil.Line,
		Divider:     style.RGBA(15, 23, 42, 16),
		Accent:      demoutil.Accent,
		AccentHover: demoutil.AccentHover,
		AccentText:  demoutil.White,
		Hover:       demoutil.HoverBg,
		Shadow:      demoutil.CardShadow.Color,
		FocusRing:   demoutil.FocusRingColor,
		BadgeActive: demoutil.Success,
		BadgeAlert:  demoutil.Danger,
		TagBg:       demoutil.AccentSoft,
	}
	dark = palette{
		Name:        "dark",
		Page:        demoutil.DarkPageBg,
		Surface:     demoutil.DarkSurfaceBg,
		Subtle:      demoutil.DarkSubtleBg,
		Well:        style.RGBA(56, 189, 248, 28),
		Text:        demoutil.DarkInk,
		Muted:       demoutil.DarkMuted,
		Border:      demoutil.DarkLine,
		Divider:     demoutil.DarkDivider,
		Accent:      demoutil.Sky,
		AccentHover: style.Hex("#7dd3fc"),
		AccentText:  demoutil.SkyInk,
		Hover:       demoutil.DarkHoverBg,
		Shadow:      demoutil.DarkCardShadow.Color,
		FocusRing:   demoutil.FocusRingColor,
		BadgeActive: demoutil.DarkSuccess,
		BadgeAlert:  demoutil.DarkDanger,
		TagBg:       demoutil.SkySoft,
	}
)

func resolvePalette(scheme gfx.ColorScheme) palette {
	if scheme == gfx.ColorSchemeDark {
		return dark
	}
	return light
}

func resolveThemePalette(th gfx.Theme) palette {
	pal := resolvePalette(th.Scheme)
	if th.HasAccent() {
		ac := style.ColorFromStd(th.Accent)
		pal.Accent = ac
		pal.AccentHover = ac
		luma := 0.299*float64(ac.R) + 0.587*float64(ac.G) + 0.114*float64(ac.B)
		if luma >= 165 {
			pal.AccentText = demoutil.Ink
		} else {
			pal.AccentText = demoutil.White
		}
	}
	return pal
}

type surfaceOpacity string

const (
	surfaceUltra    surfaceOpacity = "ultra"
	surfaceGlass    surfaceOpacity = "glass"
	surfaceBalanced surfaceOpacity = "balanced"
	surfaceSolid    surfaceOpacity = "solid"
)

// bgOpacity selects the root page background alpha for Ghostty/Alacritty-style
// background-only opacity: only the page background tint fades while text,
// cards, and UI controls stay fully crisp and opaque.
type bgOpacity string

const (
	// bgOpacityAuto keeps the historical behavior: the page background is
	// transparent whenever an OS backdrop is active, opaque otherwise.
	bgOpacityAuto bgOpacity = "auto"
	bgOpacity100  bgOpacity = "100"
	bgOpacity85   bgOpacity = "85"
	bgOpacity65   bgOpacity = "65"
	bgOpacity40   bgOpacity = "40"
	bgOpacity0    bgOpacity = "0"
)

// alpha maps each explicit background opacity preset to its 8-bit alpha.
func (o bgOpacity) alpha() uint8 {
	switch o {
	case bgOpacity100:
		return 255
	case bgOpacity85:
		return 217
	case bgOpacity65:
		return 166
	case bgOpacity40:
		return 102
	case bgOpacity0:
		return 0
	default:
		return 255
	}
}

// readoutLabel formats the live Appearance readout for the preset.
func (o bgOpacity) readoutLabel() string {
	if o == bgOpacityAuto {
		return "Auto"
	}
	return string(o) + "% (text crisp)"
}

// logLabel formats the event-log label for the preset.
func (o bgOpacity) logLabel() string {
	if o == bgOpacityAuto {
		return "Auto"
	}
	return string(o) + "%"
}

// Styles holds the theme-derived styles for the main capabilities window,
// workbench sections, and the floating tray panel.
type Styles struct {
	Page, ScrollBody, Header, HeaderMeta      style.Style
	Eyebrow, Title, Subtitle, Pill, PillMuted style.Style
	Tabs, Tab, TabActive                      style.Style
	Grid, Card, CardHeader, CardTitle, Body   style.Style
	Row, WrapRow, Spacer, Divider             style.Style
	Primary, Quiet, Chip, ChipActive          style.Style
	ContextZone, ContextHint                  style.Style
	PreviewBox, TrayPreviewImg, Mono          style.Style
	Label, Field, Results, Well, Output       style.Style
	StatusBanner, ErrorBanner                 style.Style
	LogCard, LogHeader, LogWell, LogLine      style.Style
	PanelRoot, PanelCard, PanelHeader         style.Style
	PanelRow, PanelNoteRow, PanelFooter       style.Style
}

func themed(p palette) Styles {
	ring := style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: p.FocusRing})
	hover := style.S().Background(p.Hover)
	accentHover := style.S().Background(p.AccentHover)
	disabled := style.S().Opacity(0.5)

	quietBtn := style.S().
		Color(p.Text).
		Background(p.Surface).
		Border(style.BorderRounded(1, p.Border, 7)).
		Padding(6, 11).
		FontSize(13).
		FocusVisible(&ring).
		Hover(&hover).
		Disabled(&disabled)

	primaryBtn := style.S().
		Color(p.AccentText).
		Background(p.Accent).
		Border(style.BorderRounded(1, p.Accent, 7)).
		Padding(6, 12).
		FontSize(13).
		FocusVisible(&ring).
		Hover(&accentHover).
		Disabled(&disabled)

	tab := style.S().
		Padding(5, 11).
		FontSize(12).
		FontWeight(style.FontWeightMedium).
		Color(p.Muted).
		Background(p.Surface).
		Border(style.BorderRounded(1, p.Border, 7)).
		FocusVisible(&ring).
		Hover(&hover)

	panelRootStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(10).
		Width(style.Pct(100)).
		Padding(14).
		Background(p.Surface).
		Color(p.Text)
	if runtime.GOOS == "windows" {
		panelRootStyle = panelRootStyle.Border(style.Border{
			Widths: style.Edges{Top: 1, Right: 1, Bottom: 1, Left: 1},
			Color:  p.Border,
		})
	} else {
		panelRootStyle = panelRootStyle.Border(style.BorderRounded(1, p.Border, 10))
	}

	statusBanner := style.S().
		Color(p.Accent).
		Background(p.Well).
		Border(style.BorderRounded(1, p.Border, 7)).
		Padding(7, 10).
		FontSize(12)

	errorColor := style.Hex("#b91c1c")
	errorBg := style.Hex("#fef2f2")
	errorBorder := style.Hex("#fecaca")
	if p.Name == "dark" {
		errorColor = style.Hex("#fca5a5")
		errorBg = style.RGBA(239, 68, 68, 32)
		errorBorder = style.RGBA(239, 68, 68, 70)
	}

	return Styles{
		Page: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Pct(100)).
			Height(style.Pct(100)).
			Background(p.Page).
			Color(p.Text),
		ScrollBody: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Flex(1, 1, style.Px(0)).
			Width(style.Pct(100)).
			Padding(16, 20).
			RowGap(12).
			OverflowY(style.OverflowAuto).
			OverflowX(style.OverflowHidden).
			ScrollbarY(true),
		Header: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyBetween).
			ColumnGap(12),
		HeaderMeta: style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			ColumnGap(8),
		Eyebrow: style.S().
			FontSize(11).
			FontWeight(style.FontWeightBold).
			Color(p.Accent),
		Title: style.S().
			FontSize(22).
			FontWeight(style.FontWeightBold),
		Subtitle: style.S().
			FontSize(12).
			Color(p.Muted),
		Pill: style.S().
			Padding(3, 8).
			FontSize(11).
			FontWeight(style.FontWeightMedium).
			WhiteSpace(style.WhiteSpaceNoWrap).
			Color(p.Accent).
			Background(p.Well).
			Border(style.BorderRounded(1, p.Border, 999)),
		PillMuted: style.S().
			Padding(3, 8).
			FontSize(11).
			WhiteSpace(style.WhiteSpaceNoWrap).
			Color(p.Muted).
			Background(p.Subtle).
			Border(style.BorderRounded(1, p.Border, 999)),
		Tabs: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			ColumnGap(6),
		Tab: tab,
		TabActive: tab.
			Color(p.AccentText).
			Background(p.Accent).
			Border(style.BorderRounded(1, p.Accent, 7)).
			Hover(&accentHover),
		Grid: style.S().
			Display(style.DisplayGrid).
			GridTemplateColumns(style.Fr(1), style.Fr(1)).
			GridGap(12),
		Card: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			MinWidth(style.Px(0)).
			RowGap(8).
			Padding(14).
			Background(p.Surface).
			Border(style.BorderRounded(1, p.Border, 12)).
			BoxShadow(style.BoxShadow{OffsetY: 3, Blur: 10, Color: p.Shadow}),
		CardHeader: style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyBetween).
			ColumnGap(8),
		CardTitle: style.S().
			FontSize(15).
			FontWeight(style.FontWeightBold),
		Body: style.S().
			FontSize(12).
			Color(p.Muted),
		Row: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			ColumnGap(8),
		WrapRow: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			FlexWrap(style.FlexWrapOn).
			AlignItems(style.AlignCenter).
			Gap(6),
		Spacer: style.S().Flex(1, 1, style.Px(0)),
		Divider: style.S().
			Height(style.Px(1)).
			Width(style.Pct(100)).
			Background(p.Divider),
		Primary: primaryBtn,
		Quiet:   quietBtn,
		Chip: style.S().
			Padding(4, 9).
			FontSize(12).
			Color(p.Muted).
			Background(p.Subtle).
			Border(style.BorderRounded(1, p.Border, 6)).
			FocusVisible(&ring).
			Hover(&hover),
		ChipActive: style.S().
			Padding(4, 9).
			FontSize(12).
			FontWeight(style.FontWeightBold).
			Color(p.Accent).
			Background(p.Well).
			Border(style.BorderRounded(1, p.Accent, 6)).
			FocusVisible(&ring),
		ContextZone: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyCenter).
			RowGap(2).
			Padding(12).
			Background(p.Subtle).
			Border(style.BorderRounded(1, p.Border, 8)),
		ContextHint: style.S().
			FontSize(12).
			Color(p.Muted),
		PreviewBox: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			ColumnGap(10).
			Padding(8, 10).
			Background(p.Subtle).
			Border(style.BorderRounded(1, p.Border, 8)),
		TrayPreviewImg: style.S().
			Width(style.Px(22)).
			Height(style.Px(22)),
		Mono: style.S().
			FontFamily("monospace").
			FontSize(12).
			Color(p.Text),
		Label: style.S().
			FontSize(12).
			FontWeight(style.FontWeightBold).
			Color(p.Text),
		Field: style.S().
			Display(style.DisplayBlock).
			Width(style.Pct(100)).
			MinWidth(style.Px(0)),
		Results: style.S().
			Display(style.DisplayGrid).
			GridTemplateColumns(style.Fr(1), style.Fr(1)).
			GridGap(10),
		Well: style.S().
			MinWidth(style.Px(0)).
			Height(style.Px(74)).
			Padding(8, 10).
			Background(p.Subtle).
			Border(style.BorderRounded(1, p.Border, 8)).
			OverflowY(style.OverflowAuto).
			OverflowX(style.OverflowHidden).
			ScrollbarY(true),
		Output: style.S().
			FontFamily("monospace").
			FontSize(12).
			Color(p.Text).
			WhiteSpace(style.WhiteSpacePreWrap),
		StatusBanner: statusBanner,
		ErrorBanner: statusBanner.
			Color(errorColor).
			Background(errorBg).
			Border(style.BorderRounded(1, errorBorder, 7)),
		LogCard: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(8).
			Padding(12, 14).
			Background(p.Surface).
			Border(style.BorderRounded(1, p.Border, 12)).
			BoxShadow(style.BoxShadow{OffsetY: 3, Blur: 10, Color: p.Shadow}),
		LogHeader: style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyBetween),
		LogWell: style.S().
			Height(style.Px(88)).
			Padding(8, 10).
			Background(p.Subtle).
			Border(style.BorderRounded(1, p.Divider, 8)).
			OverflowY(style.OverflowAuto).
			OverflowX(style.OverflowHidden).
			ScrollbarY(true),
		LogLine: style.S().
			FontFamily("monospace").
			FontSize(11).
			Color(p.Muted),

		PanelRoot: panelRootStyle,
		PanelCard: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(10).
			Width(style.Pct(100)),
		PanelHeader: style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyBetween).
			ColumnGap(8),
		PanelRow: style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyBetween).
			Padding(6, 8).
			Background(p.Subtle).
			Border(style.BorderRounded(1, p.Divider, 7)),
		PanelNoteRow: style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyBetween).
			Padding(7, 10).
			Background(p.Well).
			Border(style.BorderRounded(1, p.Border, 7)),
		PanelFooter: style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyBetween).
			ColumnGap(6),
	}
}

func backdropDisplayLabel(b gfx.Backdrop) string {
	switch b {
	case gfx.BackdropWindow:
		return "Backdrop: Window"
	case gfx.BackdropSidebar:
		return "Backdrop: Sidebar"
	case gfx.BackdropPanel:
		return "Backdrop: Panel"
	default:
		return "Backdrop: Opaque"
	}
}

func cardBackdropAlpha(op surfaceOpacity, dark bool) uint8 {
	switch op {
	case surfaceUltra:
		if dark {
			return 32
		}
		return 46
	case surfaceGlass:
		if dark {
			return 64
		}
		return 88
	case surfaceSolid:
		if dark {
			return 238
		}
		return 244
	default:
		if dark {
			return 118
		}
		return 140
	}
}

func applyGlassBackdropStyles(s Styles, op surfaceOpacity, q, darkQ style.MediaQuery) Styles {
	lightCardBg := style.RGBA(255, 255, 255, cardBackdropAlpha(op, false))
	darkCardBg := style.RGBA(20, 27, 42, cardBackdropAlpha(op, true))

	lightCardGlass := style.S().
		Background(lightCardBg).
		Border(style.BorderRounded(1, demoutil.LightGlassBorder, 12)).
		BoxShadow(demoutil.LightGlassCardShadow)
	darkCardGlass := style.S().
		Background(darkCardBg).
		Border(style.BorderRounded(1, demoutil.DarkGlassBorder, 12)).
		BoxShadow(demoutil.DarkGlassCardShadow)

	lightWell := style.S().
		Background(style.RGBA(15, 23, 42, 16)).
		Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 26), 8))
	darkWell := style.S().
		Background(style.RGBA(255, 255, 255, 16)).
		Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 28), 8))

	lightControlHover := style.S().Background(style.RGBA(255, 255, 255, 150))
	darkControlHover := style.S().Background(style.RGBA(255, 255, 255, 38))

	lightChipGlass := style.S().
		Background(style.RGBA(255, 255, 255, 96)).
		Color(demoutil.Ink).
		Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 32), 6)).
		Hover(&lightControlHover)
	darkChipGlass := style.S().
		Background(style.RGBA(255, 255, 255, 22)).
		Color(demoutil.DarkText).
		Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 34), 6)).
		Hover(&darkControlHover)

	lightQuietGlass := style.S().
		Background(style.RGBA(255, 255, 255, 108)).
		Color(demoutil.Ink).
		Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 34), 7)).
		Hover(&lightControlHover)
	darkQuietGlass := style.S().
		Background(style.RGBA(255, 255, 255, 24)).
		Color(demoutil.DarkInk).
		Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 38), 7)).
		Hover(&darkControlHover)

	lightPillMuted := style.S().
		Background(style.RGBA(15, 23, 42, 18)).
		Color(demoutil.Slate).
		Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 28), 999))
	darkPillMuted := style.S().
		Background(style.RGBA(255, 255, 255, 20)).
		Color(demoutil.DarkText).
		Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 32), 999))

	s.Card = s.Card.Media(q, lightCardGlass).Media(darkQ, darkCardGlass)
	s.LogCard = s.LogCard.Media(q, lightCardGlass).Media(darkQ, darkCardGlass)
	s.ContextZone = s.ContextZone.Media(q, lightWell).Media(darkQ, darkWell)
	s.PreviewBox = s.PreviewBox.Media(q, lightWell).Media(darkQ, darkWell)
	s.Well = s.Well.Media(q, lightWell).Media(darkQ, darkWell)
	s.LogWell = s.LogWell.Media(q, lightWell).Media(darkQ, darkWell)
	s.Chip = s.Chip.Media(q, lightChipGlass).Media(darkQ, darkChipGlass)
	s.Quiet = s.Quiet.Media(q, lightQuietGlass).Media(darkQ, darkQuietGlass)
	s.PillMuted = s.PillMuted.Media(q, lightPillMuted).Media(darkQ, darkPillMuted)
	s.Body = s.Body.
		Media(q, style.S().Color(demoutil.Slate)).
		Media(darkQ, style.S().Color(demoutil.DarkText))
	s.ContextHint = s.ContextHint.
		Media(q, style.S().Color(demoutil.Slate)).
		Media(darkQ, style.S().Color(demoutil.DarkText))
	s.LogLine = s.LogLine.
		Media(q, style.S().Color(demoutil.Slate)).
		Media(darkQ, style.S().Color(demoutil.DarkText))
	return s
}

// applyPageBackgroundOpacity chains the root page background rule for the
// selected background-opacity preset. bgOpacityAuto preserves the historical
// behavior (transparent page under any active OS backdrop). Explicit presets
// tint the page background with the palette page color at the preset alpha so
// text, cards, and controls stay crisp, and override the backdrop branch so
// the tint works both over an OS blur backdrop and over a raw transparent
// desktop (BackdropNone + Transparent window).
func applyPageBackgroundOpacity(s Styles, pal palette, op bgOpacity) Styles {
	if op == bgOpacityAuto {
		s.Page = s.Page.Media(style.Q().Backdrop(), style.S().Background(style.Transparent))
		return s
	}
	tinted := style.RGBA(pal.Page.R, pal.Page.G, pal.Page.B, op.alpha())
	s.Page = s.Page.Background(tinted).
		Media(style.Q().Backdrop(), style.S().Background(tinted))
	return s
}

// applyReducedTransparencyStyles chains declarative style.Q().ReducedTransparency()
// rules so that when the OS reduce-transparency preference is active, the frosted
// translucent glass cards adapt to crisp opaque surfaces. The page background is
// intentionally left untouched so backdrop transparency keeps working, unless an
// explicit background-opacity preset is active — then the reduce-transparency
// preference snaps the tinted page background to an opaque palette surface.
func applyReducedTransparencyStyles(s Styles, pal palette, op bgOpacity) Styles {
	reduceQ := style.Q().ReducedTransparency()
	darkReduceQ := style.Q().Dark().ReducedTransparency()
	opaque := style.S().Background(demoutil.SurfaceBg)
	opaqueDark := style.S().Background(demoutil.DarkSurfaceBg)

	s.Card = s.Card.Media(reduceQ, opaque).Media(darkReduceQ, opaqueDark)
	s.LogCard = s.LogCard.Media(reduceQ, opaque).Media(darkReduceQ, opaqueDark)

	if op != bgOpacityAuto {
		pageOpaque := style.S().Background(pal.Page)
		if pal.Name == "dark" {
			pageOpaque = style.S().Background(demoutil.DarkPageBg)
		}
		darkPageOpaque := style.S().Background(demoutil.DarkPageBg)
		s.Page = s.Page.Media(reduceQ, pageOpaque).Media(darkReduceQ, darkPageOpaque)
	}
	return s
}
