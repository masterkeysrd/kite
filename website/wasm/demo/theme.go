package demo

import (
	"image/color"

	"github.com/masterkeysrd/kite/ports/tui/style"
)

// Palette defines the color tokens used to construct a demo Theme.
type Palette struct {
	CanvasBg     color.Color
	CardBg       color.Color
	Surface      color.Color
	SurfaceHover color.Color
	Border       color.Color
	Text         color.Color
	Muted        color.Color
	Accent       color.Color
	AccentSoft   color.Color
	AccentHover  color.Color
	PrimaryBg    color.Color
	PrimaryHover color.Color
	Success      color.Color
	SuccessBg    color.Color
	Warn         color.Color
	WarnBg       color.Color
	Danger       color.Color
	DangerBg     color.Color
}

// Theme provides prebuilt reusable styles derived from a Palette.
type Theme struct {
	Colors        Palette
	Container     style.Style
	Card          style.Style
	SectionLabel  style.Style
	ButtonRow     style.Style
	Button        style.Style
	ActiveButton  style.Style
	PrimaryButton style.Style
	Input         style.Style
	MutedText     style.Style
	StatusSuccess style.Style
	StatusWarn    style.Style
	StatusDanger  style.Style
}

// DarkPalette is the default dark color palette for the website WASM demos.
var DarkPalette = Palette{
	CanvasBg:     style.Hex("#0b1120"),
	CardBg:       style.Hex("#111a2e"),
	Surface:      style.Hex("#182235"),
	SurfaceHover: style.Hex("#24324d"),
	Border:       style.Hex("#334866"),
	Text:         style.Hex("#e2e8f0"),
	Muted:        style.Hex("#8ca0ba"),
	Accent:       style.Hex("#38bdf8"),
	AccentSoft:   style.Hex("#163a59"),
	AccentHover:  style.Hex("#1c486e"),
	PrimaryBg:    style.Hex("#133450"),
	PrimaryHover: style.Hex("#1a476d"),
	Success:      style.Hex("#34d399"),
	SuccessBg:    style.Hex("#12352c"),
	Warn:         style.Hex("#fbbf24"),
	WarnBg:       style.Hex("#362b14"),
	Danger:       style.Hex("#f87171"),
	DangerBg:     style.Hex("#3f1d24"),
}

// Default is the default dark theme used across website demos.
var Default = NewTheme(DarkPalette)

// SelectedButtonStyle builds a 1-row borderless padded button style with
// explicit hover, focus, and active states.
func SelectedButtonStyle(fg, bg, hoverBg, activeBg color.Color) style.Style {
	tone := style.S().
		Foreground(fg).
		Bold(true).
		Reverse(false)

	hover := tone.Background(hoverBg)
	active := tone.Background(activeBg)

	return tone.
		Background(bg).
		Border(style.EmptyBorder()).
		Padding(0, 1).
		Hover(hover).
		Focus(hover).
		Active(active)
}

// SelectedButton builds a selected/tinted button style using the receiver theme.
func (t Theme) SelectedButton(fg, bg, hoverBg, activeBg color.Color) style.Style {
	return SelectedButtonStyle(fg, bg, hoverBg, activeBg)
}

// Column returns Container configured as a start-aligned vertical flex column.
func (t Theme) Column() style.Style {
	return t.Container.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignStart).
		Gap(1, 0)
}

// NewTheme builds a Theme from the supplied color Palette.
func NewTheme(p Palette) Theme {
	btnHover := style.S().
		Background(p.SurfaceHover).
		Foreground(style.Hex("#f8fafc")).
		Bold(true).
		Reverse(false)

	btnActive := style.S().
		Background(p.AccentSoft).
		Foreground(p.Accent).
		Bold(true).
		Reverse(false)

	button := style.S().
		Border(style.EmptyBorder()).
		Padding(0, 1).
		Background(p.Surface).
		Foreground(p.Text).
		Reverse(false).
		Hover(btnHover).
		Focus(btnHover).
		Active(btnActive)

	activeButton := SelectedButtonStyle(
		p.Accent,
		p.AccentSoft,
		p.AccentHover,
		style.Hex("#122f49"),
	)

	primaryTone := style.S().
		Bold(true).
		Reverse(false)
	primaryHover := primaryTone.
		Background(p.PrimaryHover).
		Foreground(style.Hex("#ffffff"))
	primaryFocus := primaryHover.Foreground(p.Accent)
	primaryActive := primaryFocus.Background(style.Hex("#0e283e"))

	primaryButton := style.S().
		Border(style.EmptyBorder()).
		Padding(0, 1).
		Background(p.PrimaryBg).
		Foreground(style.Hex("#f8fafc")).
		Bold(true).
		Reverse(false).
		Hover(primaryHover).
		Focus(primaryFocus).
		Active(primaryActive)

	inputFocus := style.S().
		Background(style.Hex("#25354f")).
		Foreground(style.Hex("#ffffff"))

	input := style.S().
		Border(style.EmptyBorder()).
		Padding(0, 1).
		Background(style.Hex("#1e293b")).
		Foreground(p.Text).
		Focus(inputFocus)

	return Theme{
		Colors: p,
		Container: style.S().
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Padding(1, 2).
			Background(p.CanvasBg).
			Foreground(p.Text),
		Card: style.S().
			Border(style.SingleBorder().Color(p.Border)).
			Background(p.CardBg).
			Padding(1, 2),
		SectionLabel: style.S().
			Foreground(p.Accent).
			Bold(true).
			Margin(0, 0, 1, 0),
		ButtonRow: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			Gap(0, 1),
		Button:        button,
		ActiveButton:  activeButton,
		PrimaryButton: primaryButton,
		Input:         input,
		MutedText:     style.S().Foreground(p.Muted),
		StatusSuccess: style.S().Foreground(p.Success).Bold(true),
		StatusWarn:    style.S().Foreground(p.Warn).Bold(true),
		StatusDanger:  style.S().Foreground(p.Danger).Bold(true),
	}
}
