package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

const (
	mainWindowWidth  = 960
	mainWindowHeight = 680
	trayPanelWidth   = 360
	trayPanelHeight  = 260
	trayPanelMinH    = 200
	trayPanelMaxH    = 420
	maxLogEntries    = 24
)

// palette matches Kite's light and dark theme tokens so future capabilities
// tabs (Clipboard, Open, Theme/Backdrops) share one visual system.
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

// Styles holds the theme-derived styles for both the main capabilities window
// and the floating tray panel.
type Styles struct {
	Page, ScrollBody, Header, HeaderMeta      style.Style
	Eyebrow, Title, Subtitle, Pill, PillMuted style.Style
	Tabs, Tab, TabActive                      style.Style
	Grid, Card, CardHeader, CardTitle, Body   style.Style
	Row, WrapRow, Spacer, Divider             style.Style
	Primary, Quiet, Chip, ChipActive          style.Style
	ContextZone, ContextHint                  style.Style
	PreviewBox, TrayPreviewImg, Mono          style.Style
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

// --- Procedural Icons --------------------------------------------------------

type trayBadgeState int

const (
	badgeIdle trayBadgeState = iota
	badgeActive
	badgeAlert
)

func (b trayBadgeState) String() string {
	switch b {
	case badgeActive:
		return "active"
	case badgeAlert:
		return "alert"
	default:
		return "idle"
	}
}

func (b trayBadgeState) Label() string {
	switch b {
	case badgeActive:
		return "Active"
	case badgeAlert:
		return "Alert"
	default:
		return "Idle"
	}
}

func (b trayBadgeState) Next() trayBadgeState {
	switch b {
	case badgeIdle:
		return badgeActive
	case badgeActive:
		return badgeAlert
	default:
		return badgeIdle
	}
}

// Pre-synthesized icon instances preserve pointer identity across renders so
// declarative hooks like gfx.UseTrayIcon only push OS updates when the state changes.
var (
	trayIcons = map[trayBadgeState]tray.Icon{
		badgeIdle:   synthesizeTrayIcon(badgeIdle),
		badgeActive: synthesizeTrayIcon(badgeActive),
		badgeAlert:  synthesizeTrayIcon(badgeAlert),
	}
	trayPreviewLight = map[trayBadgeState]image.Image{
		badgeIdle:   synthesizeTrayPreviewIcon(badgeIdle, color.NRGBA{R: 17, G: 24, B: 39, A: 255}),
		badgeActive: synthesizeTrayIcon(badgeActive).Image,
		badgeAlert:  synthesizeTrayIcon(badgeAlert).Image,
	}
	trayPreviewDark = map[trayBadgeState]image.Image{
		badgeIdle:   synthesizeTrayPreviewIcon(badgeIdle, color.NRGBA{R: 232, G: 241, B: 243, A: 255}),
		badgeActive: synthesizeTrayIcon(badgeActive).Image,
		badgeAlert:  synthesizeTrayIcon(badgeAlert).Image,
	}
	actionIcons = map[string]image.Image{
		"kite":    synthesizeActionIcon("kite", true),
		"refresh": synthesizeActionIcon("refresh", false),
		"layers":  synthesizeActionIcon("layers", true),
		"badge":   synthesizeActionIcon("badge", false),
		"panel":   synthesizeActionIcon("panel", true),
		"bolt":    synthesizeActionIcon("bolt", false),
	}
)

func trayIconFor(state trayBadgeState) tray.Icon {
	if ic, ok := trayIcons[state]; ok {
		return ic
	}
	return trayIcons[badgeIdle]
}

func previewTrayIconFor(state trayBadgeState, pal palette) image.Image {
	if pal.Name == "dark" {
		if img, ok := trayPreviewDark[state]; ok {
			return img
		}
		return trayPreviewDark[badgeIdle]
	}
	if img, ok := trayPreviewLight[state]; ok {
		return img
	}
	return trayPreviewLight[badgeIdle]
}

func synthesizeTrayPreviewIcon(state trayBadgeState, kiteRGB color.NRGBA) image.Image {
	const size = 22
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	cx, cy := 10.5, 9.5
	rx, ry := 7.0, 8.0
	for y := range size {
		for x := range size {
			px, py := float64(x)+0.5, float64(y)+0.5
			dx := math.Abs(px-cx) / rx
			dy := math.Abs(py-cy) / ry
			alpha := smoothCoverage((dx + dy - 1.0) * 5.2)
			if alpha > 0 {
				onVert := math.Abs(px-cx) < 0.7 && py >= cy-4.0 && py <= cy+4.5
				onHoriz := math.Abs(py-cy) < 0.7 && px >= cx-3.8 && px <= cx+3.8
				if onVert || onHoriz {
					alpha *= 0.25
				}
			}
			tailDist := pointToSegmentDist(px, py, cx, cy+ry-0.8, cx+2.4, cy+ry+2.4) - 0.85
			if tailCov := smoothCoverage(tailDist); tailCov > alpha {
				alpha = tailCov
			}
			if alpha > 0 {
				blendPixel(img, x, y, kiteRGB.R, kiteRGB.G, kiteRGB.B, alpha)
			}
		}
	}
	return img
}

func synthesizeTrayIcon(state trayBadgeState) tray.Icon {
	const size = 22
	img := image.NewRGBA(image.Rect(0, 0, size, size))

	kiteRGB := color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	template := state == badgeIdle
	if !template {
		kiteRGB = color.NRGBA{R: 17, G: 111, B: 115, A: 255}
	}

	cx, cy := 10.5, 9.5
	rx, ry := 7.0, 8.0
	for y := range size {
		for x := range size {
			px, py := float64(x)+0.5, float64(y)+0.5

			// Kite diamond body.
			dx := math.Abs(px-cx) / rx
			dy := math.Abs(py-cy) / ry
			distDiamond := (dx + dy - 1.0) * 5.2
			alpha := smoothCoverage(distDiamond)

			// Crisp inner spar cutout on template/idle icon for contrast.
			if alpha > 0 {
				onVert := math.Abs(px-cx) < 0.7 && py >= cy-4.0 && py <= cy+4.5
				onHoriz := math.Abs(py-cy) < 0.7 && px >= cx-3.8 && px <= cx+3.8
				if onVert || onHoriz {
					alpha *= 0.25
				}
			}

			// Small kite tail notch below the bottom vertex.
			tailDist := pointToSegmentDist(px, py, cx, cy+ry-0.8, cx+2.4, cy+ry+2.4) - 0.85
			if tailCov := smoothCoverage(tailDist); tailCov > alpha {
				alpha = tailCov
			}

			if alpha > 0 {
				blendPixel(img, x, y, kiteRGB.R, kiteRGB.G, kiteRGB.B, alpha)
			}
		}
	}

	if state != badgeIdle {
		dotColor := color.NRGBA{R: 21, G: 156, B: 108, A: 255}
		if state == badgeAlert {
			dotColor = color.NRGBA{R: 224, G: 72, B: 62, A: 255}
		}
		dx, dy := 16.5, 16.5
		for y := range size {
			for x := range size {
				px, py := float64(x)+0.5, float64(y)+0.5
				d := math.Hypot(px-dx, py-dy)
				if ringCov := smoothCoverage(d - 4.5); ringCov > 0 {
					blendPixel(img, x, y, 255, 255, 255, ringCov)
				}
				if dotCov := smoothCoverage(d - 3.2); dotCov > 0 {
					blendPixel(img, x, y, dotColor.R, dotColor.G, dotColor.B, dotCov)
				}
			}
		}
	}

	return tray.Icon{
		Image:    img,
		Template: template,
	}
}

func synthesizeActionIcon(kind string, template bool) image.Image {
	const size = 16
	img := image.NewRGBA(image.Rect(0, 0, size, size))

	ink := color.NRGBA{R: 17, G: 111, B: 115, A: 255}
	accent := color.NRGBA{R: 241, G: 174, B: 88, A: 255}
	if template {
		ink = color.NRGBA{R: 0, G: 0, B: 0, A: 255}
		accent = ink
	}

	for y := range size {
		for x := range size {
			px, py := float64(x)+0.5, float64(y)+0.5
			switch kind {
			case "kite":
				d := (math.Abs(px-8)/5.5 + math.Abs(py-8)/5.5 - 1.0) * 4.0
				if cov := smoothCoverage(d); cov > 0 {
					blendPixel(img, x, y, ink.R, ink.G, ink.B, cov)
				}
			case "refresh":
				r := math.Hypot(px-8, py-8)
				ring := math.Abs(r-4.8) - 1.1
				angle := math.Atan2(py-8, px-8)
				if angle > -0.4 && angle < 0.7 {
					ring = 1.0
				}
				if cov := smoothCoverage(ring); cov > 0 {
					blendPixel(img, x, y, ink.R, ink.G, ink.B, cov)
				}
				if cov := smoothCoverage(math.Hypot(px-12.5, py-5.2) - 1.7); cov > 0 {
					blendPixel(img, x, y, accent.R, accent.G, accent.B, cov)
				}
			case "layers":
				top := math.Abs(py-4.5) - 1.1
				mid := math.Abs(py-8.0) - 1.1
				bot := math.Abs(py-11.5) - 1.1
				if px >= 3 && px <= 13 {
					cov := max(smoothCoverage(top), max(smoothCoverage(mid), smoothCoverage(bot)))
					if cov > 0 {
						blendPixel(img, x, y, ink.R, ink.G, ink.B, cov)
					}
				}
			case "badge":
				if cov := smoothCoverage(math.Hypot(px-7.5, py-8.5) - 4.6); cov > 0 {
					blendPixel(img, x, y, ink.R, ink.G, ink.B, cov)
				}
				if cov := smoothCoverage(math.Hypot(px-12.0, py-4.0) - 2.4); cov > 0 {
					blendPixel(img, x, y, accent.R, accent.G, accent.B, cov)
				}
			case "panel":
				inBox := px >= 2.5 && px <= 13.5 && py >= 2.5 && py <= 13.5
				border := min(min(px-2.5, 13.5-px), min(py-2.5, 13.5-py))
				if inBox && (border < 1.5 || py < 6.0) {
					blendPixel(img, x, y, ink.R, ink.G, ink.B, 0.95)
				}
			default: // "bolt"
				d := math.Abs((px-8)+(py-8)*0.45) - 1.6
				if py >= 2.5 && py <= 13.5 {
					if cov := smoothCoverage(d); cov > 0 {
						blendPixel(img, x, y, accent.R, accent.G, accent.B, cov)
					}
				}
			}
		}
	}
	return img
}

func smoothCoverage(sd float64) float64 {
	if sd >= 0.75 {
		return 0
	}
	if sd <= -0.75 {
		return 1
	}
	return 0.5 - sd/1.5
}

func pointToSegmentDist(px, py, ax, ay, bx, by float64) float64 {
	abx, aby := bx-ax, by-ay
	apx, apy := px-ax, py-ay
	denom := abx*abx + aby*aby
	if denom == 0 {
		return math.Hypot(apx, apy)
	}
	t := math.Max(0, math.Min(1, (apx*abx+apy*aby)/denom))
	return math.Hypot(px-(ax+t*abx), py-(ay+t*aby))
}

func blendPixel(img *image.RGBA, x, y int, r, g, b uint8, alpha float64) {
	if alpha <= 0 {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	cur := img.RGBAAt(x, y)
	srcA := alpha
	dstA := float64(cur.A) / 255.0
	outA := srcA + dstA*(1-srcA)
	if outA <= 0 {
		return
	}
	srcR := float64(r) * srcA
	srcG := float64(g) * srcA
	srcB := float64(b) * srcA
	outR := srcR + float64(cur.R)*(1-srcA)
	outG := srcG + float64(cur.G)*(1-srcA)
	outB := srcB + float64(cur.B)*(1-srcA)
	img.SetRGBA(x, y, color.RGBA{
		R: uint8(math.Round(min(255, outR))),
		G: uint8(math.Round(min(255, outG))),
		B: uint8(math.Round(min(255, outB))),
		A: uint8(math.Round(min(255, outA*255.0))),
	})
}

// --- Shared Capabilities State -----------------------------------------------

var (
	trayTitles = []string{"Kite", "Kite: Ready", "Kite (2)", "Kite: Busy"}
	trayTips   = []string{
		"Kite Capabilities — Click to toggle panel",
		"Kite Capabilities — Live tray telemetry active",
		"Kite Capabilities — Right-click for quick actions",
	}
)

type sectionTab string

const (
	tabAll        sectionTab = "all"
	tabMenus      sectionTab = "menus"
	tabTray       sectionTab = "tray"
	tabAppearance sectionTab = "appearance"
)

type surfaceOpacity string

const (
	surfaceUltra    surfaceOpacity = "ultra"
	surfaceGlass    surfaceOpacity = "glass"
	surfaceBalanced surfaceOpacity = "balanced"
	surfaceSolid    surfaceOpacity = "solid"
)

type appMenuPref uint8

const (
	appMenuAuto appMenuPref = iota
	appMenuNative
	appMenuCustom
)

func (p appMenuPref) String() string {
	switch p {
	case appMenuNative:
		return "Native"
	case appMenuCustom:
		return "Custom"
	default:
		return "Auto"
	}
}

type capabilitiesSnapshot struct {
	Badge           trayBadgeState
	TitleIdx        int
	TooltipIdx      int
	InWindowBar     bool
	AppMenuHosted   bool
	AppMenuPref     appMenuPref
	ContextMenuPref gfx.ContextMenuPreference
	Pinned          bool
	PanelVisible    bool
	PanelOpens      int
	PanelNotes      []string
	PanelBackdrop   gfx.Backdrop
	SurfaceOpacity  surfaceOpacity
	ActiveTab       sectionTab
	LastMenuEvent   string
	Events          []string
}

func (s capabilitiesSnapshot) TrayTitle() string {
	return trayTitles[s.TitleIdx%len(trayTitles)]
}

func (s capabilitiesSnapshot) TrayTooltip() string {
	return trayTips[s.TooltipIdx%len(trayTips)]
}

func (s capabilitiesSnapshot) TrayIcon() tray.Icon {
	return trayIconFor(s.Badge)
}

type capabilitiesStore struct {
	mu   sync.Mutex
	snap capabilitiesSnapshot
	subs map[int]func(capabilitiesSnapshot)
	next int
}

func newCapabilitiesStore() *capabilitiesStore {
	return &capabilitiesStore{
		snap: capabilitiesSnapshot{
			Badge:          badgeIdle,
			PanelNotes:     []string{"Menu shortcuts & OS roles ready"},
			PanelBackdrop:  gfx.BackdropPanel,
			SurfaceOpacity: surfaceBalanced,
			ActiveTab:      tabAll,
			LastMenuEvent:  "Ready — trigger any menu item, context action, or tray control.",
			Events:         []string{"Initialized Kite desktop capabilities."},
		},
		subs: make(map[int]func(capabilitiesSnapshot)),
	}
}

func (s *capabilitiesStore) snapshot() capabilitiesSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.snap
	out.PanelNotes = slices.Clone(s.snap.PanelNotes)
	out.Events = slices.Clone(s.snap.Events)
	return out
}

func (s *capabilitiesStore) subscribe(fn func(capabilitiesSnapshot)) func() {
	s.mu.Lock()
	id := s.next
	s.next++
	s.subs[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.subs, id)
		s.mu.Unlock()
	}
}

func (s *capabilitiesStore) update(fn func(*capabilitiesSnapshot)) capabilitiesSnapshot {
	s.mu.Lock()
	fn(&s.snap)
	out := s.snap
	out.PanelNotes = slices.Clone(s.snap.PanelNotes)
	out.Events = slices.Clone(s.snap.Events)
	subs := make([]func(capabilitiesSnapshot), 0, len(s.subs))
	for _, sub := range s.subs {
		subs = append(subs, sub)
	}
	s.mu.Unlock()

	for _, sub := range subs {
		sub(out)
	}
	return out
}

func (s *capabilitiesStore) appendLogLocked(snap *capabilitiesSnapshot, msg string) {
	snap.Events = append(snap.Events, msg)
	if len(snap.Events) > maxLogEntries {
		snap.Events = snap.Events[len(snap.Events)-maxLogEntries:]
	}
}

func (s *capabilitiesStore) log(msg string) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) clearLog() {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.Events = nil
		snap.LastMenuEvent = "Event log cleared."
	})
}

func (s *capabilitiesStore) setBadge(b trayBadgeState, source string) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.Badge = b
		msg := fmt.Sprintf("%s: tray badge -> %s (template=%v)", source, b.Label(), b == badgeIdle)
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) cycleIcon(source string) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.Badge = snap.Badge.Next()
		msg := fmt.Sprintf("%s: tray icon -> %s (template=%v)", source, snap.Badge.Label(), snap.Badge == badgeIdle)
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) cycleTitle(source string) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.TitleIdx = (snap.TitleIdx + 1) % len(trayTitles)
		msg := fmt.Sprintf("%s: tray title -> %q", source, snap.TrayTitle())
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) cycleTooltip(source string) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.TooltipIdx = (snap.TooltipIdx + 1) % len(trayTips)
		msg := fmt.Sprintf("%s: tray tooltip updated", source)
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) toggleInWindowBar(source string) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.InWindowBar = !snap.InWindowBar
		msg := fmt.Sprintf("%s: In-Window MenuBar = %v", source, snap.InWindowBar)
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) setPinned(pinned bool, source string) {
	s.update(func(snap *capabilitiesSnapshot) {
		snap.Pinned = pinned
		msg := fmt.Sprintf("%s: tray panel pinned = %v", source, pinned)
		snap.LastMenuEvent = msg
		s.appendLogLocked(snap, msg)
	})
}

func (s *capabilitiesStore) setPanelVisible(visible bool) {
	s.update(func(snap *capabilitiesSnapshot) {
		if snap.PanelVisible == visible {
			return
		}
		snap.PanelVisible = visible
		if visible {
			snap.PanelOpens++
			s.appendLogLocked(snap, fmt.Sprintf("Tray Panel: opened (#%d)", snap.PanelOpens))
		} else {
			s.appendLogLocked(snap, "Tray Panel: hidden (work paused)")
		}
	})
}

func (s *capabilitiesStore) addPanelNote() {
	s.update(func(snap *capabilitiesSnapshot) {
		idx := len(snap.PanelNotes) + 1
		snap.PanelNotes = append(snap.PanelNotes, fmt.Sprintf("Auto-height status item #%d", idx))
		s.appendLogLocked(snap, fmt.Sprintf("Tray Panel: added row #%d", idx))
	})
}

func (s *capabilitiesStore) removePanelNote() {
	s.update(func(snap *capabilitiesSnapshot) {
		if len(snap.PanelNotes) == 0 {
			return
		}
		snap.PanelNotes = snap.PanelNotes[:len(snap.PanelNotes)-1]
		s.appendLogLocked(snap, fmt.Sprintf("Tray Panel: removed row (remaining=%d)", len(snap.PanelNotes)))
	})
}

func useCapabilitiesStore(store *capabilitiesStore) capabilitiesSnapshot {
	snap, setSnap := kitex.UseState(store.snapshot())
	kitex.UseEffectCleanup(func() func() {
		if cur := store.snapshot(); !snapshotsEqual(cur, snap()) {
			setSnap(cur)
		}
		return store.subscribe(func(next capabilitiesSnapshot) {
			setSnap(next)
		})
	}, store)
	return snap()
}

func snapshotsEqual(a, b capabilitiesSnapshot) bool {
	return a.Badge == b.Badge &&
		a.TitleIdx == b.TitleIdx &&
		a.TooltipIdx == b.TooltipIdx &&
		a.InWindowBar == b.InWindowBar &&
		a.AppMenuHosted == b.AppMenuHosted &&
		a.ContextMenuPref == b.ContextMenuPref &&
		a.Pinned == b.Pinned &&
		a.PanelVisible == b.PanelVisible &&
		a.PanelOpens == b.PanelOpens &&
		a.PanelBackdrop == b.PanelBackdrop &&
		a.SurfaceOpacity == b.SurfaceOpacity &&
		a.ActiveTab == b.ActiveTab &&
		a.LastMenuEvent == b.LastMenuEvent &&
		slices.Equal(a.PanelNotes, b.PanelNotes) &&
		slices.Equal(a.Events, b.Events)
}

// --- Host Action Contracts ---------------------------------------------------

type contextMenuHost interface {
	ShowContextMenu(m menu.Menu, x, y float32)
}

type hostActions struct {
	ShowMainWindow           func()
	HideMainWindow           func()
	TogglePanel              func()
	HidePanel                func()
	SetPanelPinned           func(bool)
	SetContextMenuPreference func(gfx.ContextMenuPreference) gfx.ContextMenuPreference
	SetColorSchemePreference func(gfx.Preference)
	SetMainBackdrop          func(gfx.Backdrop) bool
	SetPanelBackdrop         func(gfx.Backdrop) bool
	UpdateTray               func(capabilitiesSnapshot)
	Quit                     func()
}

// --- Menu Builders -----------------------------------------------------------

func buildMainMenuBar(store *capabilitiesStore, snap capabilitiesSnapshot, actions hostActions) menu.Menu {
	return menu.New(
		menu.Item{
			ID:    "file",
			Label: "File",
			Submenu: menu.New(
				menu.Item{
					ID:       "file-new",
					Label:    "New Workspace",
					Icon:     menu.TemplateIcon(actionIcons["kite"]),
					Shortcut: "primary+n",
					OnClick:  func() { store.log("MenuBar: New Workspace") },
				},
				menu.Item{
					ID:       "file-refresh",
					Label:    "Refresh Capabilities",
					Icon:     menu.ImageIcon(actionIcons["refresh"]),
					Shortcut: "primary+r",
					OnClick:  func() { store.log("MenuBar: Refresh Capabilities") },
				},
				menu.Separator(),
				menu.Item{
					Role: menu.RoleClose,
					OnClick: func() {
						store.log("MenuBar: Close Window")
						if actions.HideMainWindow != nil {
							actions.HideMainWindow()
						}
					},
				},
				menu.Item{
					Role:    menu.RoleMinimize,
					OnClick: func() { store.log("MenuBar: Minimize Window") },
				},
				menu.Separator(),
				menu.Item{
					Role:    menu.RoleAbout,
					OnClick: func() { store.log("MenuBar: About Kite Capabilities") },
				},
				menu.Item{
					Role: menu.RoleQuit,
					OnClick: func() {
						store.log("MenuBar: Quit")
						if actions.Quit != nil {
							actions.Quit()
						}
					},
				},
			),
		},
		menu.Item{
			ID:    "edit",
			Label: "Edit",
			Submenu: menu.New(
				menu.Item{Role: menu.RoleCut, OnClick: func() { store.log("MenuBar: Cut") }},
				menu.Item{Role: menu.RoleCopy, OnClick: func() { store.log("MenuBar: Copy") }},
				menu.Item{Role: menu.RolePaste, OnClick: func() { store.log("MenuBar: Paste") }},
				menu.Separator(),
				menu.Item{
					ID:       "edit-clear-log",
					Label:    "Clear Event Log",
					Shortcut: "primary+k",
					OnClick:  func() { store.clearLog() },
				},
			),
		},
		menu.Item{
			ID:    "view",
			Label: "View",
			Submenu: menu.New(
				menu.Item{
					ID:        "view-menubar",
					Label:     "Show In-Window Menu Bar",
					Checkable: true,
					Checked:   snap.InWindowBar,
					OnClick:   func() { store.toggleInWindowBar("MenuBar") },
				},
				menu.Item{
					ID:        "view-pin-panel",
					Label:     "Pin Tray Panel",
					Checkable: true,
					Checked:   snap.Pinned,
					Shortcut:  "primary+shift+p",
					OnClick: func() {
						next := !store.snapshot().Pinned
						store.setPinned(next, "MenuBar")
						if actions.SetPanelPinned != nil {
							actions.SetPanelPinned(next)
						}
					},
				},
				menu.Separator(),
				menu.Item{
					ID:       "view-disabled",
					Label:    "Experimental Feature (Disabled)",
					Disabled: true,
					OnClick:  func() { store.log("MenuBar: unreachable disabled item") },
				},
			),
		},
		menu.Item{
			ID:    "actions",
			Label: "Actions",
			Submenu: menu.New(
				menu.Item{
					ID:       "act-cycle-icon",
					Label:    "Cycle Tray Icon",
					Icon:     menu.ImageIcon(actionIcons["badge"]),
					Shortcut: "primary+1",
					OnClick: func() {
						store.cycleIcon("MenuBar")
						syncTrayWithHost(store.snapshot(), actions, nil)
					},
				},
				menu.Item{
					ID:       "act-cycle-title",
					Label:    "Cycle Tray Title",
					Icon:     menu.TemplateIcon(actionIcons["layers"]),
					Shortcut: "primary+2",
					OnClick: func() {
						store.cycleTitle("MenuBar")
						syncTrayWithHost(store.snapshot(), actions, nil)
					},
				},
				menu.Item{
					ID:       "act-toggle-panel",
					Label:    "Toggle Tray Panel",
					Icon:     menu.TemplateIcon(actionIcons["panel"]),
					Shortcut: "primary+p",
					OnClick: func() {
						store.log("MenuBar: Toggle Tray Panel")
						if actions.TogglePanel != nil {
							actions.TogglePanel()
						}
					},
				},
				menu.Separator(),
				menu.Submenu("Tray Badge",
					menu.Item{
						ID:        "menu-badge-idle",
						Label:     "Idle (Template)",
						Checkable: true,
						Checked:   snap.Badge == badgeIdle,
						OnClick: func() {
							store.setBadge(badgeIdle, "MenuBar")
							syncTrayWithHost(store.snapshot(), actions, nil)
						},
					},
					menu.Item{
						ID:        "menu-badge-active",
						Label:     "Active (Green Dot)",
						Checkable: true,
						Checked:   snap.Badge == badgeActive,
						OnClick: func() {
							store.setBadge(badgeActive, "MenuBar")
							syncTrayWithHost(store.snapshot(), actions, nil)
						},
					},
					menu.Item{
						ID:        "menu-badge-alert",
						Label:     "Alert (Red Dot)",
						Checkable: true,
						Checked:   snap.Badge == badgeAlert,
						OnClick: func() {
							store.setBadge(badgeAlert, "MenuBar")
							syncTrayWithHost(store.snapshot(), actions, nil)
						},
					},
				),
			),
		},
	)
}

func buildContextMenu(store *capabilitiesStore, snap capabilitiesSnapshot, actions hostActions, tr tray.Tray) menu.Menu {
	return menu.New(
		menu.Item{
			ID:       "ctx-cycle-icon",
			Label:    "Cycle Tray Icon",
			Icon:     menu.ImageIcon(actionIcons["badge"]),
			Shortcut: "primary+1",
			OnClick: func() {
				store.cycleIcon("ContextMenu")
				syncTrayWithHost(store.snapshot(), actions, tr)
			},
		},
		menu.Item{
			ID:        "ctx-pin-panel",
			Label:     "Pin Tray Panel",
			Icon:      menu.TemplateIcon(actionIcons["refresh"]),
			Checkable: true,
			Checked:   snap.Pinned,
			OnClick: func() {
				next := !store.snapshot().Pinned
				store.setPinned(next, "ContextMenu")
				if actions.SetPanelPinned != nil {
					actions.SetPanelPinned(next)
				}
			},
		},
		menu.Item{
			ID:    "ctx-toggle-panel",
			Label: "Toggle Tray Panel",
			Icon:  menu.TemplateIcon(actionIcons["panel"]),
			OnClick: func() {
				store.log("ContextMenu: Toggle Tray Panel")
				if actions.TogglePanel != nil {
					actions.TogglePanel()
				}
			},
		},
		menu.Separator(),
		menu.Submenu("Set Tray Badge",
			menu.Item{
				ID:        "ctx-badge-idle",
				Label:     "Idle (Monochrome)",
				Checkable: true,
				Checked:   snap.Badge == badgeIdle,
				OnClick: func() {
					store.setBadge(badgeIdle, "ContextMenu")
					syncTrayWithHost(store.snapshot(), actions, tr)
				},
			},
			menu.Item{
				ID:        "ctx-badge-active",
				Label:     "Active",
				Checkable: true,
				Checked:   snap.Badge == badgeActive,
				OnClick: func() {
					store.setBadge(badgeActive, "ContextMenu")
					syncTrayWithHost(store.snapshot(), actions, tr)
				},
			},
			menu.Item{
				ID:        "ctx-badge-alert",
				Label:     "Alert",
				Checkable: true,
				Checked:   snap.Badge == badgeAlert,
				OnClick: func() {
					store.setBadge(badgeAlert, "ContextMenu")
					syncTrayWithHost(store.snapshot(), actions, tr)
				},
			},
		),
		menu.Item{
			ID:       "ctx-disabled",
			Label:    "Unavailable Action",
			Disabled: true,
		},
		menu.Separator(),
		menu.Item{
			ID:      "ctx-clear-log",
			Label:   "Clear Event Log",
			Icon:    menu.TemplateIcon(actionIcons["kite"]),
			OnClick: func() { store.clearLog() },
		},
	)
}

func buildTrayMenu(store *capabilitiesStore, snap capabilitiesSnapshot, actions hostActions, trayOnly bool) menu.Menu {
	var items []menu.Item
	if !trayOnly {
		items = append(items, menu.Item{
			ID:    "tray-show-main",
			Label: "Show Main Window",
			Icon:  menu.TemplateIcon(actionIcons["kite"]),
			OnClick: func() {
				store.log("TrayMenu: Show Main Window")
				if actions.ShowMainWindow != nil {
					actions.ShowMainWindow()
				}
			},
		})
	}
	items = append(items,
		menu.Item{
			ID:    "tray-toggle-panel",
			Label: "Toggle Tray Panel",
			Icon:  menu.TemplateIcon(actionIcons["panel"]),
			OnClick: func() {
				store.log("TrayMenu: Toggle Tray Panel")
				if actions.TogglePanel != nil {
					actions.TogglePanel()
				}
			},
		},
		menu.Separator(),
		menu.Item{
			ID:        "tray-badge-idle",
			Label:     "Badge: Idle",
			Checkable: true,
			Checked:   snap.Badge == badgeIdle,
			OnClick: func() {
				store.setBadge(badgeIdle, "TrayMenu")
				syncTrayWithHost(store.snapshot(), actions, nil)
			},
		},
		menu.Item{
			ID:        "tray-badge-active",
			Label:     "Badge: Active",
			Checkable: true,
			Checked:   snap.Badge == badgeActive,
			OnClick: func() {
				store.setBadge(badgeActive, "TrayMenu")
				syncTrayWithHost(store.snapshot(), actions, nil)
			},
		},
		menu.Item{
			ID:        "tray-badge-alert",
			Label:     "Badge: Alert",
			Checkable: true,
			Checked:   snap.Badge == badgeAlert,
			OnClick: func() {
				store.setBadge(badgeAlert, "TrayMenu")
				syncTrayWithHost(store.snapshot(), actions, nil)
			},
		},
		menu.Separator(),
		menu.Item{
			Role: menu.RoleQuit,
			OnClick: func() {
				store.log("TrayMenu: Quit")
				if actions.Quit != nil {
					actions.Quit()
				}
			},
		},
	)
	return menu.New(items...)
}

func syncTrayWithHost(snap capabilitiesSnapshot, actions hostActions, directTray tray.Tray) {
	if actions.UpdateTray != nil {
		actions.UpdateTray(snap)
	}
	if directTray != nil {
		directTray.SetIcon(snap.TrayIcon())
		directTray.SetTitle(snap.TrayTitle())
		directTray.SetTooltip(snap.TrayTooltip())
	}
}

// --- Main Window Components --------------------------------------------------

type AppProps struct {
	Store   *capabilitiesStore
	Actions hostActions
}

var capabilitySections = []demoutil.NavItem{
	{
		ID:      string(tabAll),
		Label:   "1. Overview",
		Title:   "Desktop Capabilities",
		Summary: "Menus, Context Menu, System Tray, Floating Panel & Native Backdrops.",
	},
	{
		ID:      string(tabMenus),
		Label:   "2. Menus",
		Title:   "Menus & Context Menu",
		Summary: "Declarative menu bars, portable shortcuts, and native or overlay context menus.",
	},
	{
		ID:      string(tabTray),
		Label:   "3. Tray & Panel",
		Title:   "System Tray & Panel",
		Summary: "Dynamic tray icon, title, tooltip updates, and auto-height floating tray panel.",
	},
	{
		ID:      string(tabAppearance),
		Label:   "4. Appearance",
		Title:   "Theme & Native Backdrops",
		Summary: "App color-scheme overrides, per-surface OS backdrops, and declarative style.Q().Backdrop() rules.",
	},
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
	s.LogWell = s.LogWell.Media(q, lightWell).Media(darkQ, darkWell)
	s.Chip = s.Chip.Media(q, lightChipGlass).Media(darkQ, darkChipGlass)
	s.Quiet = s.Quiet.Media(q, lightQuietGlass).Media(darkQ, darkQuietGlass)
	s.PillMuted = s.PillMuted.Media(q, lightPillMuted).Media(darkQ, darkPillMuted)
	s.Body = s.Body.Media(q, style.S().Color(demoutil.Slate)).Media(darkQ, style.S().Color(demoutil.DarkText))
	s.ContextHint = s.ContextHint.Media(q, style.S().Color(demoutil.Slate)).Media(darkQ, style.S().Color(demoutil.DarkText))
	s.LogLine = s.LogLine.Media(q, style.S().Color(demoutil.Slate)).Media(darkQ, style.S().Color(demoutil.DarkText))
	return s
}

var App = kitex.FC("CapabilitiesApp", func(p AppProps) kitex.Node {
	store := p.Store
	if store == nil {
		store = kitex.UseMemo(newCapabilitiesStore)
	}
	snap := useCapabilitiesStore(store)
	th := gfx.UseTheme()
	effectiveBackdrop := gfx.UseBackdrop()
	pal := resolveThemePalette(th)
	s := themed(pal)

	// Declarative backdrop rules: transparent page under any active backdrop,
	// frosted glass cards & inner wells under full-window/panel backdrops
	// (automatically solid under Sidebar or None).
	s.Page = s.Page.Media(style.Q().Backdrop(), style.S().Background(style.Transparent))
	fullBackdropQ := style.Q().Backdrop(style.BackdropWindow, style.BackdropPanel)
	darkFullBackdropQ := style.Q().Dark().Backdrop(style.BackdropWindow, style.BackdropPanel)
	s = applyGlassBackdropStyles(s, snap.SurfaceOpacity, fullBackdropQ, darkFullBackdropQ)

	tr := gfx.UseTray()
	getDoc := gfx.UseDocument()
	appMenuHosted := gfx.UseAppMenuHosted()

	kitex.UseEffect(func() {
		store.update(func(st *capabilitiesSnapshot) {
			st.AppMenuHosted = appMenuHosted
			if st.AppMenuPref == appMenuCustom {
				st.InWindowBar = true
			} else {
				st.InWindowBar = !appMenuHosted
			}
		})
	}, appMenuHosted)

	appMenu := buildMainMenuBar(store, snap, p.Actions)
	gfx.UseAppMenu(appMenu)

	// Push initial/updated tray metadata when mounted directly on a single engine (e.g. gfxtest).
	kitex.UseEffect(func() {
		if tr != nil {
			tr.SetIcon(snap.TrayIcon())
			tr.SetTitle(snap.TrayTitle())
			tr.SetTooltip(snap.TrayTooltip())
		}
	}, tr, snap.Badge, snap.TitleIdx, snap.TooltipIdx)

	showContextMenu := func(x, y float32) {
		doc := getDoc()
		if doc == nil {
			return
		}
		if host, ok := dom.HostAs[contextMenuHost](doc); ok {
			ctxMenu := buildContextMenu(store, store.snapshot(), p.Actions, tr)
			host.ShowContextMenu(ctxMenu, x, y)
			store.log(fmt.Sprintf("ContextMenu: opened at (%.0f, %.0f)", x, y))
		}
	}

	setThemePref := func(pref gfx.Preference) {
		store.log("Theme: preference -> " + pref.String())
		if p.Actions.SetColorSchemePreference != nil {
			p.Actions.SetColorSchemePreference(pref)
			return
		}
		if doc := getDoc(); doc != nil {
			if host, ok := dom.HostAs[interface{ SetColorSchemePreference(gfx.Preference) }](doc); ok {
				host.SetColorSchemePreference(pref)
			}
		}
	}

	setMainBackdrop := func(b gfx.Backdrop) {
		active := false
		if p.Actions.SetMainBackdrop != nil {
			active = p.Actions.SetMainBackdrop(b)
		} else if doc := getDoc(); doc != nil {
			if host, ok := dom.HostAs[interface{ SetBackdrop(gfx.Backdrop) bool }](doc); ok {
				active = host.SetBackdrop(b)
			}
		}
		store.log(fmt.Sprintf("MainWindow: backdrop -> %s (active=%v)", b, active))
	}

	setPanelBackdrop := func(b gfx.Backdrop) {
		active := false
		if p.Actions.SetPanelBackdrop != nil {
			active = p.Actions.SetPanelBackdrop(b)
		}
		store.update(func(st *capabilitiesSnapshot) {
			st.PanelBackdrop = b
			msg := fmt.Sprintf("TrayPanel: backdrop -> %s (active=%v)", b, active)
			st.LastMenuEvent = msg
			store.appendLogLocked(st, msg)
		})
	}

	var topBar kitex.Node = kitex.Empty()
	if snap.InWindowBar {
		topBar = gfx.MenuBar.Props(gfx.MenuBarProps{
			ID:   "window-menubar",
			Menu: appMenu,
		})
	}

	curSection := capabilitySections[0]
	for _, sec := range capabilitySections {
		if sec.ID == string(snap.ActiveTab) {
			curSection = sec
			break
		}
	}

	var cards []kitex.Node
	if snap.ActiveTab == tabAll || snap.ActiveTab == tabMenus {
		cards = append(cards,
			MenusSection.Props(SectionProps{Store: store, Snap: snap, Styles: s, Palette: pal, Actions: p.Actions}),
			ContextMenuSection.Props(ContextSectionProps{
				Store:           store,
				Snap:            snap,
				Styles:          s,
				Actions:         p.Actions,
				ShowContextMenu: showContextMenu,
			}),
		)
	}
	if snap.ActiveTab == tabAll || snap.ActiveTab == tabTray {
		cards = append(cards,
			TraySection.Props(TraySectionProps{
				Store:   store,
				Snap:    snap,
				Styles:  s,
				Palette: pal,
				Actions: p.Actions,
				Tray:    tr,
			}),
			TrayPanelSection.Props(TraySectionProps{
				Store:   store,
				Snap:    snap,
				Styles:  s,
				Actions: p.Actions,
				Tray:    tr,
			}),
		)
	}
	var appearanceNode kitex.Node = kitex.Empty()
	if snap.ActiveTab == tabAll || snap.ActiveTab == tabAppearance {
		appearanceNode = AppearanceSection.Props(AppearanceSectionProps{
			Store:            store,
			Snap:             snap,
			Styles:           s,
			Theme:            th,
			MainBackdrop:     effectiveBackdrop,
			SetThemePref:     setThemePref,
			SetMainBackdrop:  setMainBackdrop,
			SetPanelBackdrop: setPanelBackdrop,
		})
	}

	var gridNode kitex.Node = kitex.Empty()
	if len(cards) > 0 {
		gridNode = gfx.View(gfx.ViewProps{ID: "sections-grid", Style: s.Grid}, cards...)
	}

	prefDefs := []struct {
		pref  gfx.Preference
		label string
	}{
		{gfx.PreferenceSystem, "System"},
		{gfx.PreferenceLight, "Light"},
		{gfx.PreferenceDark, "Dark"},
	}
	headerControls := make([]kitex.Node, 0, len(prefDefs)+1)
	for _, pd := range prefDefs {
		pref := pd.pref
		btnStyle := s.Chip
		if th.Preference == pref {
			btnStyle = s.ChipActive
		}
		headerControls = append(headerControls, gfx.Button(gfx.ButtonProps{
			ID:      "cap-pref-" + pref.String(),
			Style:   btnStyle,
			OnPress: func() { setThemePref(pref) },
		}, kitex.Text(pd.label)))
	}

	headerControls = append(headerControls,
		gfx.View(gfx.ViewProps{ID: "cap-backdrop-pill", Style: s.Pill}, kitex.Text(backdropDisplayLabel(effectiveBackdrop))),
	)

	return gfx.View(gfx.ViewProps{ID: "page", Style: s.Page},
		topBar,
		gfx.View(gfx.ViewProps{
			Style: style.S().
				Flex(1, 1, style.Px(0)).
				Width(style.Pct(100)).
				MinHeight(style.Px(0)),
		},
			demoutil.Showcase.Props(demoutil.ShowcaseProps{
				Brand:        "Capabilities",
				Eyebrow:      "KITE  /  GFX",
				SidebarWidth: 204,
				Hint:         "Menus, Context Menu, System Tray, Floating Panel & Native Backdrops (" + pal.Name + " theme).",
				Items:        capabilitySections,
				ActiveID:     curSection.ID,
				OnSelect:     func(id string) { store.update(func(st *capabilitiesSnapshot) { st.ActiveTab = sectionTab(id) }) },
				Title:        curSection.Title,
				Summary:      curSection.Summary,
				HeaderExtra:  gfx.View(gfx.ViewProps{Style: s.WrapRow}, headerControls...),
			},
				gridNode,
				appearanceNode,
				EventLogSection.Props(SectionProps{Store: store, Snap: snap, Styles: s, Palette: pal}),
			),
		),
	)
})

type SectionProps struct {
	Store   *capabilitiesStore
	Snap    capabilitiesSnapshot
	Styles  Styles
	Palette palette
	Actions hostActions
}

var MenusSection = kitex.FC("MenusSection", func(p SectionProps) kitex.Node {
	s := p.Styles
	hostLabel := "Host: In-Window MenuBar"
	hostPill := s.PillMuted
	if p.Snap.AppMenuHosted {
		hostLabel = "Host: OS Global Bar"
		hostPill = s.Pill
	}

	appMenuModes := []struct {
		pref  appMenuPref
		id    string
		label string
	}{
		{appMenuAuto, "btn-appmenu-auto", "Auto"},
		{appMenuNative, "btn-appmenu-native", "Native"},
		{appMenuCustom, "btn-appmenu-custom", "Custom"},
	}
	appMenuBtns := make([]kitex.Node, 0, len(appMenuModes))
	for _, m := range appMenuModes {
		mode := m.pref
		btnStyle := s.Chip
		if p.Snap.AppMenuPref == mode {
			btnStyle = s.ChipActive
		}
		appMenuBtns = append(appMenuBtns, gfx.Button(gfx.ButtonProps{
			ID:    m.id,
			Style: btnStyle,
			OnPress: func() {
				p.Store.update(func(st *capabilitiesSnapshot) {
					st.AppMenuPref = mode
					switch mode {
					case appMenuCustom:
						st.InWindowBar = true
						st.LastMenuEvent = "AppMenu: Custom (in-window MenuBar shown)"
					case appMenuNative:
						st.InWindowBar = !st.AppMenuHosted
						if st.AppMenuHosted {
							st.LastMenuEvent = "AppMenu: Native (OS global bar active)"
						} else {
							st.LastMenuEvent = "AppMenu: Native requested (no OS global bar — using in-window MenuBar)"
						}
					default:
						st.InWindowBar = !st.AppMenuHosted
						st.LastMenuEvent = "AppMenu: Auto (OS global bar when hosted, in-window MenuBar otherwise)"
					}
					p.Store.appendLogLocked(st, st.LastMenuEvent)
				})
			},
		}, kitex.Text(m.label)))
	}

	ctxMenuModes := []struct {
		pref  gfx.ContextMenuPreference
		id    string
		label string
	}{
		{gfx.ContextMenuAuto, "btn-ctxmenu-auto", "Auto"},
		{gfx.ContextMenuNative, "btn-ctxmenu-native", "Native"},
		{gfx.ContextMenuCustom, "btn-ctxmenu-custom", "Custom"},
	}
	ctxMenuBtns := make([]kitex.Node, 0, len(ctxMenuModes))
	for _, m := range ctxMenuModes {
		mode := m.pref
		btnStyle := s.Chip
		if p.Snap.ContextMenuPref == mode {
			btnStyle = s.ChipActive
		}
		ctxMenuBtns = append(ctxMenuBtns, gfx.Button(gfx.ButtonProps{
			ID:    m.id,
			Style: btnStyle,
			OnPress: func() {
				effective := mode
				if p.Actions.SetContextMenuPreference != nil {
					effective = p.Actions.SetContextMenuPreference(mode)
				}
				p.Store.update(func(st *capabilitiesSnapshot) {
					st.ContextMenuPref = effective
					switch effective {
					case gfx.ContextMenuCustom:
						st.LastMenuEvent = "ContextMenu: Custom (Kite GPU popups)"
					case gfx.ContextMenuNative:
						st.LastMenuEvent = "ContextMenu: Native (OS NSMenu on macOS, Kite GPU popups elsewhere)"
					default:
						st.LastMenuEvent = "ContextMenu: Auto (OS-native where modern, Kite GPU popups elsewhere)"
					}
					p.Store.appendLogLocked(st, st.LastMenuEvent)
				})
			},
		}, kitex.Text(m.label)))
	}

	shortcutRefresh := menu.FormatShortcut("primary+r", runtime.GOOS)
	shortcutPanel := menu.FormatShortcut("primary+p", runtime.GOOS)

	return gfx.View(gfx.ViewProps{ID: "card-menus", Style: s.Card},
		gfx.View(gfx.ViewProps{Style: s.CardHeader},
			gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("Menus & Shortcuts")),
			gfx.View(gfx.ViewProps{Style: s.WrapRow},
				gfx.View(gfx.ViewProps{ID: "appmenu-host-pill", Style: hostPill}, kitex.Text(hostLabel)),
				gfx.View(gfx.ViewProps{Style: s.Pill}, kitex.Text(shortcutRefresh+" / "+shortcutPanel)),
			),
		),
		gfx.View(gfx.ViewProps{Style: s.Body},
			kitex.Text("Declarative AppMenu with OS roles, icons, disabled items, and portable shortcuts. Global bar is OS-hosted on macOS & KDE; in-window MenuBar renders elsewhere."),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("App Menu:")),
			gfx.View(gfx.ViewProps{Style: s.WrapRow}, appMenuBtns...),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.View(gfx.ViewProps{Style: s.ContextHint}, kitex.Text("Context Menu:")),
			gfx.View(gfx.ViewProps{Style: s.WrapRow}, ctxMenuBtns...),
		),
		gfx.View(gfx.ViewProps{ID: "menu-status", Style: s.Mono}, kitex.Text(p.Snap.LastMenuEvent)),
	)
})

type ContextSectionProps struct {
	Store           *capabilitiesStore
	Snap            capabilitiesSnapshot
	Styles          Styles
	Actions         hostActions
	ShowContextMenu func(x, y float32)
}

type buttonRefFn func(kitex.HostNode)

func (fn buttonRefFn) SetHostRef(n kitex.HostNode) { fn(n) }

var ContextMenuSection = kitex.FC("ContextMenuSection", func(p ContextSectionProps) kitex.Node {
	s := p.Styles
	btnRef := kitex.UseRef[*element.ButtonElement](nil)

	ctxMode := "Auto"
	switch p.Snap.ContextMenuPref {
	case gfx.ContextMenuNative:
		ctxMode = "Native"
	case gfx.ContextMenuCustom:
		ctxMode = "Custom"
	}

	return gfx.View(gfx.ViewProps{ID: "card-context", Style: s.Card},
		gfx.View(gfx.ViewProps{Style: s.CardHeader},
			gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("Context Menu")),
			gfx.View(gfx.ViewProps{ID: "context-pref-pill", Style: s.PillMuted}, kitex.Text(ctxMode+" / Popup")),
		),
		gfx.View(gfx.ViewProps{Style: s.Body},
			kitex.Text("Uses native NSMenu on macOS (unless Custom) and Kite's OS-styled floating GPU popups on Windows 11, Linux, Web & headless."),
		),
		gfx.View(gfx.ViewProps{
			ID:    "context-zone",
			Style: s.ContextZone,
			OnMouseDown: func(ev *event.MouseEvent) {
				if ev.Button == event.ButtonRight && p.ShowContextMenu != nil {
					ev.PreventDefault()
					ev.StopPropagation()
					p.ShowContextMenu(ev.Screen.X, ev.Screen.Y)
				}
			},
		},
			gfx.Text(gfx.TextProps{Style: s.CardTitle}, kitex.Text("Right-click target area")),
			gfx.Text(gfx.TextProps{Style: s.ContextHint}, kitex.Text("Right-click here or press Show Context Menu")),
		),
		gfx.View(gfx.ViewProps{Style: s.Row},
			gfx.Button(gfx.ButtonProps{
				ID:    "btn-context-menu",
				Style: s.Primary,
				Ref: buttonRefFn(func(n kitex.HostNode) {
					btn, _ := n.(*element.ButtonElement)
					btnRef.Current = btn
				}),
				OnPress: func() {
					x, y := float32(420), float32(250)
					if btnRef.Current != nil {
						if r, ok := btnRef.Current.GetBoundingClientRect(); ok {
							x = r.Origin.X
							y = r.Origin.Y + r.Size.Height + 4
						}
					}
					if p.ShowContextMenu != nil {
						p.ShowContextMenu(x, y)
					}
				},
			}, kitex.Text("Show Context Menu")),
		),
	)
})

type TraySectionProps struct {
	Store   *capabilitiesStore
	Snap    capabilitiesSnapshot
	Styles  Styles
	Palette palette
	Actions hostActions
	Tray    tray.Tray
}

var TraySection = kitex.FC("TraySection", func(p TraySectionProps) kitex.Node {
	s := p.Styles
	icon := p.Snap.TrayIcon()
	modeLabel := "Template: true"
	if !icon.Template {
		modeLabel = "Template: false"
	}

	return gfx.View(gfx.ViewProps{ID: "card-tray", Style: s.Card},
		gfx.View(gfx.ViewProps{Style: s.CardHeader},
			gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("System Tray & Dynamic Icon")),
			gfx.View(gfx.ViewProps{ID: "tray-badge-pill", Style: s.Pill}, kitex.Text(p.Snap.Badge.Label())),
		),
		gfx.View(gfx.ViewProps{Style: s.PreviewBox},
			gfx.Image(gfx.ImageProps{ID: "tray-preview-img", Source: previewTrayIconFor(p.Snap.Badge, p.Palette), Style: s.TrayPreviewImg}),
			gfx.View(gfx.ViewProps{},
				gfx.View(gfx.ViewProps{ID: "tray-title-readout", Style: s.Mono},
					kitex.Text("Title: "+p.Snap.TrayTitle()+" ("+modeLabel+")"),
				),
				gfx.View(gfx.ViewProps{ID: "tray-tooltip-readout", Style: s.ContextHint},
					kitex.Text(p.Snap.TrayTooltip()),
				),
			),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.Button(gfx.ButtonProps{
				ID:    "btn-cycle-icon",
				Style: s.Primary,
				OnPress: func() {
					p.Store.cycleIcon("MainWindow")
					syncTrayWithHost(p.Store.snapshot(), p.Actions, p.Tray)
				},
			}, kitex.Text("Cycle Icon")),
			gfx.Button(gfx.ButtonProps{
				ID:    "btn-cycle-title",
				Style: s.Quiet,
				OnPress: func() {
					p.Store.cycleTitle("MainWindow")
					syncTrayWithHost(p.Store.snapshot(), p.Actions, p.Tray)
				},
			}, kitex.Text("Cycle Title")),
			gfx.Button(gfx.ButtonProps{
				ID:    "btn-cycle-tooltip",
				Style: s.Quiet,
				OnPress: func() {
					p.Store.cycleTooltip("MainWindow")
					syncTrayWithHost(p.Store.snapshot(), p.Actions, p.Tray)
				},
			}, kitex.Text("Update Tooltip")),
		),
	)
})

var TrayPanelSection = kitex.FC("TrayPanelSection", func(p TraySectionProps) kitex.Node {
	s := p.Styles
	pinLabel := "Pin Panel"
	pinStyle := s.Quiet
	if p.Snap.Pinned {
		pinLabel = "Unpin Panel"
		pinStyle = s.ChipActive
	}
	visLabel := "Hidden"
	if p.Snap.PanelVisible {
		visLabel = "Visible"
	}

	return gfx.View(gfx.ViewProps{ID: "card-panel", Style: s.Card},
		gfx.View(gfx.ViewProps{Style: s.CardHeader},
			gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("Tray Panel")),
			gfx.View(gfx.ViewProps{ID: "main-panel-status", Style: s.PillMuted},
				kitex.Text(fmt.Sprintf("%s • Opens: %d", visLabel, p.Snap.PanelOpens)),
			),
		),
		gfx.View(gfx.ViewProps{Style: s.Body},
			kitex.Text("Persistent floating panel bound to the tray icon with auto-height sizing, Escape/blur hide, and pin control."),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.Button(gfx.ButtonProps{
				ID:    "btn-toggle-panel",
				Style: s.Primary,
				OnPress: func() {
					p.Store.log("MainWindow: Toggle Tray Panel")
					if p.Actions.TogglePanel != nil {
						p.Actions.TogglePanel()
					}
				},
			}, kitex.Text("Toggle Tray Panel")),
			gfx.Button(gfx.ButtonProps{
				ID:    "btn-toggle-pin",
				Style: pinStyle,
				OnPress: func() {
					next := !p.Store.snapshot().Pinned
					p.Store.setPinned(next, "MainWindow")
					if p.Actions.SetPanelPinned != nil {
						p.Actions.SetPanelPinned(next)
					}
				},
			}, kitex.Text(pinLabel)),
		),
		gfx.View(gfx.ViewProps{Style: s.ContextHint},
			kitex.Text("Run with --tray-only for accessory mode (no Dock icon)."),
		),
	)
})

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

var EventLogSection = kitex.FC("EventLogSection", func(p SectionProps) kitex.Node {
	s := p.Styles
	lines := make([]kitex.Node, 0, len(p.Snap.Events))
	for _, ev := range slices.Backward(p.Snap.Events) {
		lines = append(lines, gfx.View(gfx.ViewProps{Style: s.LogLine}, kitex.Text(ev)))
	}
	if len(lines) == 0 {
		lines = append(lines, gfx.View(gfx.ViewProps{Style: s.LogLine}, kitex.Text("No events recorded.")))
	}

	return gfx.View(gfx.ViewProps{ID: "card-log", Style: s.LogCard},
		gfx.View(gfx.ViewProps{Style: s.LogHeader},
			gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("Event Log")),
			gfx.Button(gfx.ButtonProps{
				ID:      "btn-clear-log",
				Style:   s.Chip,
				OnPress: func() { p.Store.clearLog() },
			}, kitex.Text("Clear")),
		),
		gfx.View(gfx.ViewProps{ID: "event-log", Style: s.LogWell}, lines...),
	)
})

// --- Tray Panel Component ----------------------------------------------------

type TrayPanelProps struct {
	Store    *capabilitiesStore
	Actions  hostActions
	TrayOnly bool
}

var TrayPanelView = kitex.FC("TrayPanelView", func(p TrayPanelProps) kitex.Node {
	store := p.Store
	if store == nil {
		store = kitex.UseMemo(newCapabilitiesStore)
	}
	snap := useCapabilitiesStore(store)
	th := gfx.UseTheme()
	pal := resolveThemePalette(th)
	s := themed(pal)
	panelQ := style.Q().Backdrop()
	darkPanelQ := style.Q().Dark().Backdrop()
	s = applyGlassBackdropStyles(s, surfaceGlass, panelQ, darkPanelQ)
	lightPanelBorder := style.BorderRounded(1, demoutil.LightGlassBorder, 10)
	darkPanelBorder := style.BorderRounded(1, demoutil.DarkGlassBorder, 10)
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		// On macOS (NSGlassEffectView) and Windows 11 (DWM DWMWCP_ROUND), the OS
		// compositor provides the rounded silhouette and window border.
		lightPanelBorder = style.BorderRounded(0, style.Transparent, 0)
		darkPanelBorder = style.BorderRounded(0, style.Transparent, 0)
	}
	s.PanelRoot = s.PanelRoot.
		Media(panelQ, style.S().
			Background(style.RGBA(255, 255, 255, 115)).
			Border(lightPanelBorder)).
		Media(darkPanelQ, style.S().
			Background(style.RGBA(22, 26, 36, 28)).
			Border(darkPanelBorder))
	s.PanelRow = s.PanelRow.
		Media(panelQ, style.S().
			Background(style.RGBA(255, 255, 255, 86)).
			Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 22), 8))).
		Media(darkPanelQ, style.S().
			Background(style.RGBA(255, 255, 255, 20)).
			Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 28), 8)))
	s.PanelNoteRow = s.PanelNoteRow.
		Media(panelQ, style.S().
			Background(style.RGBA(255, 255, 255, 72)).
			Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 20), 7))).
		Media(darkPanelQ, style.S().
			Background(style.RGBA(255, 255, 255, 16)).
			Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 24), 7)))
	lightPanelQ := style.Q().Light().Backdrop()
	s.Chip = s.Chip.
		Media(lightPanelQ, style.S().
			Background(style.RGBA(255, 255, 255, 155)).
			Color(demoutil.Ink).
			Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 28), 6)))
	s.Quiet = s.Quiet.
		Media(lightPanelQ, style.S().
			Background(style.RGBA(255, 255, 255, 165)).
			Color(demoutil.Ink).
			Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 30), 7)))

	visible := gfx.UseVisible()
	kitex.UseEffect(func() {
		store.setPanelVisible(visible)
	}, visible)

	// Declaratively bind tray metadata and context menu from the panel component.
	gfx.UseTrayIcon(snap.TrayIcon())
	gfx.UseTrayTitle(snap.TrayTitle())
	gfx.UseTrayTooltip(snap.TrayTooltip())
	gfx.UseTrayMenu(buildTrayMenu(store, snap, p.Actions, p.TrayOnly))

	visSummary := "Paused while hidden"
	if visible {
		visSummary = "Active (visible)"
	}

	badgeButtons := make([]kitex.Node, 0, 3)
	for _, b := range []trayBadgeState{badgeIdle, badgeActive, badgeAlert} {
		btnStyle := s.Chip
		if snap.Badge == b {
			btnStyle = s.ChipActive
		}
		badge := b
		badgeButtons = append(badgeButtons, gfx.Button(gfx.ButtonProps{
			ID:    "panel-badge-" + badge.String(),
			Style: btnStyle,
			OnPress: func() {
				store.setBadge(badge, "TrayPanel")
				syncTrayWithHost(store.snapshot(), p.Actions, nil)
			},
		}, kitex.Text(badge.Label())))
	}

	noteNodes := make([]kitex.Node, 0, len(snap.PanelNotes))
	for i, note := range snap.PanelNotes {
		noteNodes = append(noteNodes, gfx.View(gfx.ViewProps{
			Key:   fmt.Sprintf("note-%d", i),
			Style: s.PanelNoteRow,
		},
			gfx.Text(gfx.TextProps{Style: s.Mono}, kitex.Text(note)),
		))
	}

	pinLabel := "Pin"
	pinStyle := s.Quiet
	if snap.Pinned {
		pinLabel = "Unpin"
		pinStyle = s.ChipActive
	}

	var showMainBtn kitex.Node = kitex.Empty()
	if !p.TrayOnly {
		showMainBtn = gfx.Button(gfx.ButtonProps{
			ID:    "panel-show-main",
			Style: s.Primary,
			OnPress: func() {
				store.log("TrayPanel: Show Main Window")
				if p.Actions.ShowMainWindow != nil {
					p.Actions.ShowMainWindow()
				}
			},
		}, kitex.Text("Show Main"))
	}

	return gfx.View(gfx.ViewProps{ID: "panel-root", Style: s.PanelRoot},
		gfx.View(gfx.ViewProps{Style: s.PanelCard},
			gfx.View(gfx.ViewProps{Style: s.PanelHeader},
				gfx.View(gfx.ViewProps{Style: s.Row},
					gfx.Image(gfx.ImageProps{Source: previewTrayIconFor(snap.Badge, pal), Style: s.TrayPreviewImg}),
					gfx.View(gfx.ViewProps{},
						gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("Tray Panel")),
						gfx.View(gfx.ViewProps{ID: "panel-vis-state", Style: s.ContextHint}, kitex.Text(visSummary)),
					),
				),
				gfx.View(gfx.ViewProps{Style: s.Row},
					gfx.View(gfx.ViewProps{ID: "panel-open-count", Style: s.Pill},
						kitex.Text(fmt.Sprintf("Opens: %d", snap.PanelOpens)),
					),
					gfx.Button(gfx.ButtonProps{
						ID:    "panel-close",
						Style: s.Chip,
						OnPress: func() {
							store.log("TrayPanel: Close")
							if p.Actions.HidePanel != nil {
								p.Actions.HidePanel()
							}
						},
					}, kitex.Text("Close")),
				),
			),
			gfx.View(gfx.ViewProps{Style: s.PanelRow},
				gfx.Text(gfx.TextProps{Style: s.ContextHint}, kitex.Text("Badge")),
				gfx.View(gfx.ViewProps{Style: s.Row}, badgeButtons...),
			),
			gfx.View(gfx.ViewProps{Style: s.PanelRow},
				gfx.Text(gfx.TextProps{Style: s.ContextHint},
					kitex.Text(fmt.Sprintf("Auto-height rows (%d)", len(snap.PanelNotes))),
				),
				gfx.View(gfx.ViewProps{Style: s.Row},
					gfx.Button(gfx.ButtonProps{
						ID:      "panel-add-row",
						Style:   s.Chip,
						OnPress: func() { store.addPanelNote() },
					}, kitex.Text("+ Row")),
					gfx.Button(gfx.ButtonProps{
						ID:       "panel-remove-row",
						Style:    s.Chip,
						Disabled: len(snap.PanelNotes) == 0,
						OnPress:  func() { store.removePanelNote() },
					}, kitex.Text("- Row")),
				),
			),
			gfx.View(gfx.ViewProps{
				ID: "panel-notes",
				Style: style.S().
					Display(style.DisplayFlex).
					FlexDirection(style.FlexColumn).
					RowGap(6).
					MaxHeight(style.Px(140)).
					OverflowY(style.OverflowAuto).
					OverflowX(style.OverflowHidden).
					ScrollbarY(true),
			}, noteNodes...),
			gfx.View(gfx.ViewProps{Style: s.Divider}),
			gfx.View(gfx.ViewProps{Style: s.PanelFooter},
				gfx.View(gfx.ViewProps{Style: s.Row},
					gfx.Button(gfx.ButtonProps{
						ID:    "panel-pin",
						Style: pinStyle,
						OnPress: func() {
							next := !store.snapshot().Pinned
							store.setPinned(next, "TrayPanel")
							if p.Actions.SetPanelPinned != nil {
								p.Actions.SetPanelPinned(next)
							}
						},
					}, kitex.Text(pinLabel)),
					showMainBtn,
				),
				gfx.Button(gfx.ButtonProps{
					ID:    "panel-quit",
					Style: s.Quiet,
					OnPress: func() {
						if p.Actions.Quit != nil {
							p.Actions.Quit()
						}
					},
				}, kitex.Text("Quit")),
			),
		),
	)
})

// --- Entrypoints -------------------------------------------------------------

func runTrayOnly(store *capabilitiesStore) error {
	var eng *gfx.Engine
	actions := hostActions{
		HidePanel: func() {
			if eng != nil {
				eng.SetVisible(false)
			}
		},
		Quit: func() {
			if eng != nil {
				eng.Close()
			}
		},
	}

	cfg := gfx.TrayPanelConfig{
		Panel: gfx.PanelConfig{
			Width:      trayPanelWidth,
			Height:     trayPanelHeight,
			AutoHeight: gfx.HeightRange{Min: trayPanelMinH, Max: trayPanelMaxH},
			Backdrop:   gfx.BackdropPanel,
		},
		Tray: gfx.TrayConfig{
			Icon:    trayIconFor(badgeIdle),
			Title:   trayTitles[0],
			Tooltip: "Kite Capabilities (Tray Only)",
			Menu:    buildTrayMenu(store, store.snapshot(), actions, true),
		},
	}
	if runtime.GOOS == "js" {
		cfg.Tray.Backend = tray.NewMemoryTray()
	}

	eng = gfx.New(gfx.TrayPanel(cfg))
	gfx.CreateRoot(eng).Render(TrayPanelView.Props(TrayPanelProps{
		Store:    store,
		Actions:  actions,
		TrayOnly: true,
	}))
	return eng.Run(context.Background())
}

func runMultiSurface(store *capabilitiesStore, customMenus bool) error {
	app := gfx.NewApp()

	var mainWin *gfx.WindowHandle
	var panel *gfx.PanelHandle
	var trayHandle *gfx.TrayHandle

	actions := hostActions{
		ShowMainWindow: func() {
			if mainWin != nil {
				mainWin.Show()
			}
		},
		HideMainWindow: func() {
			if mainWin != nil {
				mainWin.Hide()
			}
		},
		TogglePanel: func() {
			if panel != nil {
				panel.Toggle()
			}
		},
		HidePanel: func() {
			if panel != nil {
				panel.Hide()
			}
		},
		SetPanelPinned: func(v bool) {
			if panel != nil {
				panel.SetPinned(v)
			}
		},
		SetContextMenuPreference: func(p gfx.ContextMenuPreference) gfx.ContextMenuPreference {
			if mainWin != nil {
				mainWin.SetContextMenuPreference(p)
				return mainWin.ContextMenuPreference()
			}
			return p
		},
		SetColorSchemePreference: func(pref gfx.Preference) {
			app.SetColorSchemePreference(pref)
		},
		SetMainBackdrop: func(b gfx.Backdrop) bool {
			if mainWin != nil {
				return mainWin.SetBackdrop(b)
			}
			return false
		},
		SetPanelBackdrop: func(b gfx.Backdrop) bool {
			if panel != nil {
				return panel.SetBackdrop(b)
			}
			return false
		},
		UpdateTray: func(snap capabilitiesSnapshot) {
			if trayHandle != nil {
				trayHandle.SetIcon(snap.TrayIcon())
				trayHandle.SetTitle(snap.TrayTitle())
				trayHandle.SetTooltip(snap.TrayTooltip())
			}
		},
		Quit: func() {
			app.Quit()
		},
	}

	initialSnap := store.snapshot()
	ctxPref := gfx.ContextMenuAuto
	if customMenus {
		ctxPref = gfx.ContextMenuCustom
	}
	mainWin = app.AddWindow(gfx.WindowConfig{
		Title:                 "Kite Capabilities",
		Width:                 mainWindowWidth,
		Height:                mainWindowHeight,
		Backdrop:              gfx.BackdropWindow,
		ContextMenuPreference: ctxPref,
		AppMenu:               buildMainMenuBar(store, initialSnap, actions),
	})
	mainWin.SetCloseHides(true)

	panel = app.AddPanel(gfx.PanelConfig{
		Width:      trayPanelWidth,
		Height:     trayPanelHeight,
		AutoHeight: gfx.HeightRange{Min: trayPanelMinH, Max: trayPanelMaxH},
		Backdrop:   gfx.BackdropPanel,
	})

	trayCfg := gfx.TrayConfig{
		Icon:    initialSnap.TrayIcon(),
		Title:   initialSnap.TrayTitle(),
		Tooltip: initialSnap.TrayTooltip(),
		Menu:    buildTrayMenu(store, initialSnap, actions, false),
		OnClick: func(ev tray.ClickEvent) {
			store.log(fmt.Sprintf("Tray: click (button=%v)", ev.Button))
		},
	}
	if runtime.GOOS == "js" {
		trayCfg.Backend = tray.NewMemoryTray()
	}
	trayHandle = app.AddTray(trayCfg)
	trayHandle.BindPanel(panel)

	gfx.CreateRoot(mainWin.Engine()).Render(App.Props(AppProps{
		Store:   store,
		Actions: actions,
	}))
	gfx.CreateRoot(panel.Engine()).Render(TrayPanelView.Props(TrayPanelProps{
		Store:    store,
		Actions:  actions,
		TrayOnly: false,
	}))

	return app.Run(context.Background())
}

func main() {
	trayOnly := flag.Bool("tray-only", false, "run as a tray-panel-only accessory app without a main window")
	customMenus := flag.Bool("custom-menus", false, "prefer Kite GPU floating popups for context menus instead of OS-native context menus")
	flag.Parse()

	store := newCapabilitiesStore()
	if *customMenus {
		store.update(func(st *capabilitiesSnapshot) {
			st.ContextMenuPref = gfx.ContextMenuCustom
		})
	}
	var err error
	if *trayOnly {
		err = runTrayOnly(store)
	} else {
		err = runMultiSurface(store, *customMenus)
	}
	if err != nil && !errors.Is(err, gfx.ErrUnsupportedPlatform) {
		log.Fatal(err)
	}
	if errors.Is(err, gfx.ErrUnsupportedPlatform) {
		snap := store.snapshot()
		fmt.Printf("Kite Capabilities: unsupported native platform (%s/%s); badge=%s title=%q\n",
			runtime.GOOS, runtime.GOARCH, snap.Badge.Label(), snap.TrayTitle())
	}
}
