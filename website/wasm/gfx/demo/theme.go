package demo

import (
	"github.com/masterkeysrd/kite/gfx/style"
)

// Palette defines the color tokens used to construct a demo Theme.
type Palette struct {
	CanvasBg     style.Color
	CardBg       style.Color
	Surface      style.Color
	SurfaceHover style.Color
	Border       style.Color
	Text         style.Color
	Muted        style.Color
	Accent       style.Color
	AccentSoft   style.Color
	AccentHover  style.Color
	PrimaryBg    style.Color
	PrimaryHover style.Color
	Success      style.Color
	SuccessBg    style.Color
	Warn         style.Color
	WarnBg       style.Color
	Danger       style.Color
	DangerBg     style.Color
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

// LightPalette is the default light color palette for the website GFX demos.
var LightPalette = Palette{
	CanvasBg:     style.Hex("#edf3f5"),
	CardBg:       style.Hex("#ffffff"),
	Surface:      style.Hex("#f6fafb"),
	SurfaceHover: style.Hex("#e6eff2"),
	Border:       style.Hex("#c9d9df"),
	Text:         style.Hex("#142e37"),
	Muted:        style.Hex("#486670"),
	Accent:       style.Hex("#116f73"),
	AccentSoft:   style.Hex("#dff2f2"),
	AccentHover:  style.Hex("#cde8e8"),
	PrimaryBg:    style.Hex("#116f73"),
	PrimaryHover: style.Hex("#0a5559"),
	Success:      style.Hex("#0f766e"),
	SuccessBg:    style.Hex("#e6f6f2"),
	Warn:         style.Hex("#b45309"),
	WarnBg:       style.Hex("#fef3c7"),
	Danger:       style.Hex("#b91c1c"),
	DangerBg:     style.Hex("#fef2f2"),
}

// Default is the default light theme used across website GFX demos.
var Default = NewTheme(LightPalette)

var focusRing = style.S().Outline(style.Outline{
	Width:  2,
	Offset: 1,
	Color:  style.Hex("#f1ae58"),
})

// SelectedButtonStyle builds a padded button style with explicit hover, focus,
// and active states.
func SelectedButtonStyle(fg, bg, hoverBg, activeBg style.Color) style.Style {
	tone := style.S().
		Display(style.DisplayInlineBlock).
		Padding(6, 12).
		FontSize(13).
		FontWeight(style.FontWeightBold).
		Color(fg).
		Border(style.BorderRounded(1, fg, 6)).
		Cursor(style.CursorPointer)

	hover := tone.Background(hoverBg)
	active := tone.Background(activeBg)

	return tone.
		Background(bg).
		Hover(&hover).
		FocusVisible(&focusRing).
		Active(&active)
}

// SelectedButton builds a selected/tinted button style using the receiver theme.
func (t Theme) SelectedButton(fg, bg, hoverBg, activeBg style.Color) style.Style {
	return SelectedButtonStyle(fg, bg, hoverBg, activeBg)
}

// Column returns Container configured as a start-aligned vertical flex column.
func (t Theme) Column() style.Style {
	return t.Container.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignStart).
		Gap(8)
}

// Row returns Container configured as a center-aligned horizontal flex row.
func (t Theme) Row() style.Style {
	return t.Container.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		Gap(8)
}

// NewTheme builds a Theme from the supplied color Palette.
func NewTheme(p Palette) Theme {
	btnHover := style.S().
		Background(p.SurfaceHover)

	btnActive := style.S().
		Background(p.AccentSoft).
		Color(p.Accent)

	button := style.S().
		Display(style.DisplayInlineBlock).
		Padding(6, 12).
		FontSize(13).
		FontWeight(style.FontWeightMedium).
		Color(p.Text).
		Background(p.Surface).
		Border(style.BorderRounded(1, p.Border, 6)).
		Cursor(style.CursorPointer).
		Hover(&btnHover).
		FocusVisible(&focusRing).
		Active(&btnActive)

	activeButton := SelectedButtonStyle(
		p.Accent,
		p.AccentSoft,
		p.AccentHover,
		p.AccentSoft,
	)

	primaryHover := style.S().
		Background(p.PrimaryHover)

	primaryActive := style.S().
		Background(style.Hex("#084447"))

	primaryButton := style.S().
		Display(style.DisplayInlineBlock).
		Padding(6, 12).
		FontSize(13).
		FontWeight(style.FontWeightBold).
		Color(style.White).
		Background(p.PrimaryBg).
		Border(style.BorderRounded(1, p.PrimaryBg, 6)).
		Cursor(style.CursorPointer).
		Hover(&primaryHover).
		FocusVisible(&focusRing).
		Active(&primaryActive)

	inputFocus := style.S().
		Border(style.BorderRounded(1, p.Accent, 6)).
		Outline(style.Outline{Width: 1, Color: p.Accent})

	input := style.S().
		Padding(6, 10).
		FontSize(13).
		Color(p.Text).
		Background(p.CardBg).
		Border(style.BorderRounded(1, p.Border, 6)).
		Focus(&inputFocus)

	return Theme{
		Colors: p,
		Container: style.S().
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Padding(12, 16).
			Background(p.CanvasBg).
			Color(p.Text).
			FontSize(13),
		Card: style.S().
			Border(style.BorderRounded(1, p.Border, 8)).
			Background(p.CardBg).
			Padding(12, 16),
		SectionLabel: style.S().
			Color(p.Accent).
			FontSize(13).
			FontWeight(style.FontWeightBold).
			Margin(0, 0, 4, 0),
		ButtonRow: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			FlexWrap(style.FlexWrapOn).
			Gap(8),
		Button:        button,
		ActiveButton:  activeButton,
		PrimaryButton: primaryButton,
		Input:         input,
		MutedText:     style.S().FontSize(13).Color(p.Muted),
		StatusSuccess: style.S().FontSize(13).Color(p.Success).FontWeight(style.FontWeightBold),
		StatusWarn:    style.S().FontSize(13).Color(p.Warn).FontWeight(style.FontWeightBold),
		StatusDanger:  style.S().FontSize(13).Color(p.Danger).FontWeight(style.FontWeightBold),
	}
}
