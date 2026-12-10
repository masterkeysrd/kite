package main

import (
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// wellSurface is the recessed fill used by inset wells and previews.
var wellSurface = style.S().
	Background(demoutil.SubtleBg).
	Border(style.BorderRounded(1, demoutil.Line, 8)).
	Media(darkQ, style.S().
		Background(demoutil.DarkSubtleBg).
		Border(style.BorderRounded(1, demoutil.DarkLine, 8))).
	Media(glassQ, style.S().
		Background(style.RGBA(15, 23, 42, 16)).
		Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 26), 8))).
	Media(darkGlassQ, style.S().
		Background(style.RGBA(255, 255, 255, 16)).
		Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 28), 8)))

// mutedText is the secondary text color, legible over glass in both schemes.
var mutedText = style.S().
	FontSize(12).
	Color(demoutil.Muted).
	Media(darkQ, style.S().Color(demoutil.DarkMuted)).
	Media(glassQ, style.S().Color(demoutil.Slate)).
	Media(darkGlassQ, style.S().Color(demoutil.DarkText))

type choice[T comparable] struct {
	ID    string
	Label string
	Value T
}

type chipSpec struct {
	ID       string
	Label    string
	Active   bool
	Disabled bool
	OnPress  func()
}

func disabledWhen(chips []chipSpec, off bool) []chipSpec {
	for i := range chips {
		chips[i].Disabled = off
	}

	return chips
}

func chipsOf[T comparable](choices []choice[T], current T, set func(T)) []chipSpec {
	chips := make([]chipSpec, len(choices))
	for i, c := range choices {
		chips[i] = chipSpec{
			ID:     c.ID,
			Label:  c.Label,
			Active: c.Value == current,
			OnPress: func() {
				set(c.Value)
			},
		}
	}

	return chips
}

// ButtonStyle holds the styles of Action and ChipButton.
type ButtonStyle struct {
	Primary, Quiet, On, Chip, ChipActive style.Style
}

var buttonStyle = newButtonStyle()

func newButtonStyle() ButtonStyle {
	hover := style.S().Background(demoutil.HoverBg)
	darkHover := style.S().Background(demoutil.DarkHoverBg)
	glassHover := style.S().Background(style.RGBA(255, 255, 255, 150))
	darkGlassHover := style.S().Background(style.RGBA(255, 255, 255, 38))
	accentHover := style.S().Background(demoutil.AccentHover)
	skyHover := style.S().Background(style.Hex("#7dd3fc"))

	primary := style.S().
		Color(demoutil.White).
		Background(demoutil.Accent).
		Border(style.BorderRounded(1, demoutil.Accent, 7)).
		Padding(6, 12).
		FontSize(13).
		FocusVisible(&demoutil.FocusRing).
		Hover(&accentHover).
		Disabled(&demoutil.Disabled).
		Media(darkQ, style.S().
			Color(demoutil.SkyInk).
			Background(demoutil.Sky).
			Border(style.BorderRounded(1, demoutil.Sky, 7)).
			Hover(&skyHover))

	quiet := style.S().
		Color(demoutil.Ink).
		Background(demoutil.SurfaceBg).
		Border(style.BorderRounded(1, demoutil.Line, 7)).
		Padding(6, 11).
		FontSize(13).
		FocusVisible(&demoutil.FocusRing).
		Hover(&hover).
		Disabled(&demoutil.Disabled).
		Media(darkQ, style.S().
			Color(demoutil.DarkText).
			Background(demoutil.DarkSurfaceBg).
			Border(style.BorderRounded(1, demoutil.DarkLine, 7)).
			Hover(&darkHover)).
		Media(glassQ, style.S().
			Background(style.RGBA(255, 255, 255, 108)).
			Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 34), 7)).
			Hover(&glassHover)).
		Media(darkGlassQ, style.S().
			Background(style.RGBA(255, 255, 255, 24)).
			Color(demoutil.DarkInk).
			Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 38), 7)).
			Hover(&darkGlassHover))

	chip := style.S().
		Padding(4, 9).
		FontSize(12).
		Color(demoutil.Muted).
		Background(demoutil.SubtleBg).
		Border(style.BorderRounded(1, demoutil.Line, 6)).
		FocusVisible(&demoutil.FocusRing).
		Hover(&hover).
		Media(darkQ, style.S().
			Color(demoutil.DarkMuted).
			Background(demoutil.DarkSubtleBg).
			Border(style.BorderRounded(1, demoutil.DarkLine, 6)).
			Hover(&darkHover)).
		Media(glassQ, style.S().
			Background(style.RGBA(255, 255, 255, 96)).
			Color(demoutil.Ink).
			Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 32), 6)).
			Hover(&glassHover)).
		Media(darkGlassQ, style.S().
			Background(style.RGBA(255, 255, 255, 22)).
			Color(demoutil.DarkText).
			Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 34), 6)).
			Hover(&darkGlassHover))

	chipActive := style.S().
		Padding(4, 9).
		FontSize(12).
		FontWeight(style.FontWeightBold).
		Color(demoutil.Accent).
		Background(demoutil.AccentSoft).
		Border(style.BorderRounded(1, demoutil.Accent, 6)).
		FocusVisible(&demoutil.FocusRing).
		Media(darkQ, style.S().
			Color(demoutil.Sky).
			Background(demoutil.SkySoft).
			Border(style.BorderRounded(1, demoutil.Sky, 6)))

	return ButtonStyle{
		Primary:    primary,
		Quiet:      quiet,
		On:         chipActive.Padding(6, 11).FontSize(13),
		Chip:       chip,
		ChipActive: chipActive,
	}
}

type actionKind int

const (
	actionQuiet actionKind = iota
	actionPrimary
	actionOn
	actionChip
)

// ActionProps configures an Action.
type ActionProps struct {
	Key      string
	ID       string
	Label    string
	Kind     actionKind
	Disabled bool
	OnPress  func()
}

// Action is a push button; Kind picks its emphasis.
var Action = kitex.FC("Action", func(p ActionProps) kitex.Node {
	s := buttonStyle

	look := s.Quiet
	switch p.Kind {
	case actionPrimary:
		look = s.Primary
	case actionOn:
		look = s.On
	case actionChip:
		look = s.Chip
	}

	return gfx.Button(gfx.ButtonProps{
		ID:       p.ID,
		Style:    look,
		Disabled: p.Disabled,
		OnPress:  p.OnPress,
	},
		kitex.Text(p.Label),
	)
})

// ChipButtonProps configures a ChipButton.
type ChipButtonProps struct {
	Key  string
	Spec chipSpec
}

// ChipButton is a selectable chip.
var ChipButton = kitex.FC("ChipButton", func(p ChipButtonProps) kitex.Node {
	s := buttonStyle

	look := s.Chip
	if p.Spec.Active {
		look = s.ChipActive
	}

	return gfx.Button(gfx.ButtonProps{
		ID:       p.Spec.ID,
		Style:    look,
		Disabled: p.Spec.Disabled,
		OnPress:  p.Spec.OnPress,
	},
		kitex.Text(p.Spec.Label),
	)
})

// ControlStyle holds the styles of the control rows.
type ControlStyle struct {
	Wrap, Label style.Style
}

var controlStyle = ControlStyle{
	Wrap: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		FlexWrap(style.FlexWrapOn).
		AlignItems(style.AlignCenter).
		Gap(6),
	Label: mutedText,
}

// ButtonRow lays out buttons and chips in a wrapping row.
var ButtonRow = kitex.FCC("ButtonRow", func(_ kitex.NoProps, body ...kitex.Node) kitex.Node {
	s := controlStyle

	return gfx.View.Style(s.Wrap,
		kitex.Fragment(body...),
	)
})

// ControlRowProps configures a ControlRow.
type ControlRowProps struct {
	Label string
}

// ControlRow is a wrapping row that starts with a small label.
var ControlRow = kitex.FCC("ControlRow", func(p ControlRowProps, body ...kitex.Node) kitex.Node {
	s := controlStyle

	return gfx.View.Style(s.Wrap,
		gfx.View.Style(s.Label,
			kitex.Text(p.Label),
		),
		kitex.Fragment(body...),
	)
})

// ChipRowProps configures a ChipRow.
type ChipRowProps struct {
	Label string
	Chips []chipSpec
}

// ChipRow is a labelled row of chips; extra children follow the chips.
var ChipRow = kitex.FCC("ChipRow", func(p ChipRowProps, extra ...kitex.Node) kitex.Node {
	s := controlStyle

	return ControlRow.Props(ControlRowProps{Label: p.Label},
		gfx.View.Style(s.Wrap,
			kitex.Map(p.Chips, func(c chipSpec, _ int) kitex.Node {
				return ChipButton.Props(ChipButtonProps{Key: c.ID, Spec: c})
			}),
		),
		kitex.Fragment(extra...),
	)
})

// CardStyle holds the styles of Card.
type CardStyle struct {
	Surface, Header, Title style.Style
}

var cardStyle = CardStyle{
	Surface: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		MinWidth(style.Px(0)).
		RowGap(10).
		Padding(14).
		Background(demoutil.SurfaceBg).
		Border(style.BorderRounded(1, demoutil.Line, 12)).
		BoxShadow(demoutil.CardShadow).
		Media(darkQ, style.S().
			Background(demoutil.DarkSurfaceBg).
			Border(style.BorderRounded(1, demoutil.DarkLine, 12)).
			BoxShadow(demoutil.DarkCardShadow)),
	Header: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyBetween).
		ColumnGap(8),
	Title: style.S().
		FontSize(15).
		FontWeight(style.FontWeightBold),
}

// CardProps configures a Card.
type CardProps struct {
	Key   string
	ID    string
	Title string
	Tag   kitex.Node
	Style style.Style
}

// Card is a titled surface whose glass follows the page background opacity.
var Card = kitex.FCC("Card", func(p CardProps, body ...kitex.Node) kitex.Node {
	s := cardStyle
	op := kitex.UseContext(bgOpacityCtx)

	return gfx.View(gfx.ViewProps{ID: p.ID, Style: cardSurfaceFor(op).Merge(p.Style)},
		gfx.View.Style(s.Header,
			gfx.View.Style(s.Title,
				kitex.Text(p.Title),
			),
			p.Tag,
		),
		kitex.Fragment(body...),
	)
})

// PillStyle holds the styles of Pill.
type PillStyle struct {
	Accent, Muted style.Style
}

var pillStyle = newPillStyle()

func newPillStyle() PillStyle {
	base := style.S().
		Padding(3, 8).
		FontSize(11).
		WhiteSpace(style.WhiteSpaceNoWrap)

	return PillStyle{
		Accent: base.
			FontWeight(style.FontWeightMedium).
			Color(demoutil.Accent).
			Background(demoutil.AccentSoft).
			Border(style.BorderRounded(1, demoutil.Line, 999)).
			Media(darkQ, style.S().
				Color(demoutil.Sky).
				Background(demoutil.SkySoft).
				Border(style.BorderRounded(1, demoutil.DarkLine, 999))),
		Muted: base.
			Color(demoutil.Muted).
			Background(demoutil.SubtleBg).
			Border(style.BorderRounded(1, demoutil.Line, 999)).
			Media(darkQ, style.S().
				Color(demoutil.DarkMuted).
				Background(demoutil.DarkSubtleBg).
				Border(style.BorderRounded(1, demoutil.DarkLine, 999))).
			Media(glassQ, style.S().
				Background(style.RGBA(15, 23, 42, 18)).
				Color(demoutil.Slate).
				Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 28), 999))).
			Media(darkGlassQ, style.S().
				Background(style.RGBA(255, 255, 255, 20)).
				Color(demoutil.DarkText).
				Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 32), 999))),
	}
}

// PillProps configures a Pill.
type PillProps struct {
	ID    string
	Text  string
	Muted bool
}

// Pill is a small status tag.
var Pill = kitex.FC("Pill", func(p PillProps) kitex.Node {
	s := pillStyle

	look := s.Accent
	if p.Muted {
		look = s.Muted
	}

	return gfx.View(gfx.ViewProps{ID: p.ID, Style: look},
		kitex.Text(p.Text),
	)
})

// NoteProps configures a Note.
type NoteProps struct {
	ID   string
	Text string
}

// Note is a line of secondary text.
var Note = kitex.FC("Note", func(p NoteProps) kitex.Node {
	return gfx.View(gfx.ViewProps{ID: p.ID, Style: mutedText},
		kitex.Text(p.Text),
	)
})

// ReadoutStyle holds the styles of Readout.
type ReadoutStyle struct {
	Mono style.Style
}

var readoutStyle = ReadoutStyle{
	Mono: style.S().
		FontFamily("monospace").
		FontSize(12),
}

// ReadoutProps configures a Readout.
type ReadoutProps struct {
	ID   string
	Text string
}

// Readout shows a live value in monospace.
var Readout = kitex.FC("Readout", func(p ReadoutProps) kitex.Node {
	s := readoutStyle

	return gfx.View(gfx.ViewProps{ID: p.ID, Style: s.Mono},
		kitex.Text(p.Text),
	)
})

// BannerStyle holds the styles of Banner.
type BannerStyle struct {
	Status, Error style.Style
}

var bannerStyle = newBannerStyle()

func newBannerStyle() BannerStyle {
	base := style.S().
		Padding(7, 10).
		FontSize(12)

	return BannerStyle{
		Status: base.
			Color(demoutil.Accent).
			Background(demoutil.AccentSoft).
			Border(style.BorderRounded(1, demoutil.Line, 7)).
			Media(darkQ, style.S().
				Color(demoutil.Sky).
				Background(demoutil.SkySoft).
				Border(style.BorderRounded(1, demoutil.DarkLine, 7))),
		Error: base.
			Color(style.Hex("#b91c1c")).
			Background(style.Hex("#fef2f2")).
			Border(style.BorderRounded(1, style.Hex("#fecaca"), 7)).
			Media(darkQ, style.S().
				Color(style.Hex("#fca5a5")).
				Background(style.RGBA(239, 68, 68, 32)).
				Border(style.BorderRounded(1, style.RGBA(239, 68, 68, 70), 7))),
	}
}

// BannerProps configures a Banner.
type BannerProps struct {
	ID     string
	Text   string
	Failed bool
}

// Banner reports the outcome of the last action.
var Banner = kitex.FC("Banner", func(p BannerProps) kitex.Node {
	s := bannerStyle

	look := s.Status
	if p.Failed {
		look = s.Error
	}

	return gfx.View(gfx.ViewProps{ID: p.ID, Style: look},
		kitex.Text(p.Text),
	)
})

// FormStyle holds the styles of the clipboard and launcher forms.
type FormStyle struct {
	Label, Field, Well, Output, Divider, Column style.Style
}

var formStyle = FormStyle{
	Label: style.S().
		FontSize(12).
		FontWeight(style.FontWeightBold),
	Field: style.S().
		Display(style.DisplayBlock).
		Width(style.Pct(100)).
		MinWidth(style.Px(0)),
	Well: wellSurface.
		MinWidth(style.Px(0)).
		Height(style.Px(74)).
		Padding(8, 10).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden).
		ScrollbarY(true),
	Output: style.S().
		FontFamily("monospace").
		FontSize(12).
		WhiteSpace(style.WhiteSpacePreWrap),
	Divider: style.S().
		Height(style.Px(1)).
		Width(style.Pct(100)).
		Background(demoutil.Line).
		Media(darkQ, style.S().Background(demoutil.DarkDivider)),
	Column: style.S().MinWidth(style.Px(0)),
}
