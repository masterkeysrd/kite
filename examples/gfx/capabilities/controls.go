package main

import (
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
)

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

// ChipButtonProps configures a ChipButton.
type ChipButtonProps struct {
	Key    string
	Styles Styles
	Spec   chipSpec
}

// ChipButton is a selectable chip drawn with the themed chip styles.
var ChipButton = kitex.FC("ChipButton", func(p ChipButtonProps) kitex.Node {
	s := p.Styles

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

// ControlRowProps configures a ControlRow.
type ControlRowProps struct {
	Styles Styles
	Label  string
}

// ControlRow is a wrapping row that starts with a small label.
var ControlRow = kitex.FCC("ControlRow", func(p ControlRowProps, body ...kitex.Node) kitex.Node {
	s := p.Styles

	return gfx.View.Style(s.WrapRow,
		gfx.View.Style(s.ContextHint,
			kitex.Text(p.Label),
		),
		kitex.Fragment(body...),
	)
})

// ChipRowProps configures a ChipRow.
type ChipRowProps struct {
	Styles Styles
	Label  string
	Chips  []chipSpec
}

// ChipRow is a labelled row of chips; extra children follow the chips.
var ChipRow = kitex.FCC("ChipRow", func(p ChipRowProps, extra ...kitex.Node) kitex.Node {
	s := p.Styles

	return ControlRow.Props(ControlRowProps{Styles: s, Label: p.Label},
		gfx.View.Style(s.WrapRow,
			kitex.Map(p.Chips, func(c chipSpec, _ int) kitex.Node {
				return ChipButton.Props(ChipButtonProps{Key: c.ID, Styles: s, Spec: c})
			}),
		),
		kitex.Fragment(extra...),
	)
})

// CardHeaderProps configures a CardHeader.
type CardHeaderProps struct {
	Styles Styles
	Title  string
	Pill   kitex.Node
}

// CardHeader is the title row of a capabilities card.
var CardHeader = kitex.FC("CardHeader", func(p CardHeaderProps) kitex.Node {
	s := p.Styles

	return gfx.View.Style(s.CardHeader,
		gfx.View.Style(s.CardTitle,
			kitex.Text(p.Title),
		),
		p.Pill,
	)
})
