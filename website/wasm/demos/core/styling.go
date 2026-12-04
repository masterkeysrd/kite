package core

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/ports/tui/terminal"
	"github.com/masterkeysrd/kite/website/wasm/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:    "doc-styling",
		Rows:    5,
		Element: SaveButton,
	})
	demo.Register(demo.Spec{
		Name:    "doc-styling-when",
		Cols:    23,
		Rows:    5,
		Element: ConditionalStyles,
	})
	demo.Register(demo.Spec{
		Name:    "doc-styling-borders",
		Cols:    47,
		Rows:    5,
		Element: BorderPresets,
	})
	demo.Register(demo.Spec{
		Name:    "doc-styling-scheme",
		Cols:    24,
		Rows:    5,
		Element: ColorSchemePanel,
	})
}

func SaveButton() dom.Element {
	//snippet:start doc-styling
	c := demo.Default.Colors

	base := style.S().
		Padding(0, 1).
		Background(c.Surface).
		Foreground(c.Text).
		Border(style.RoundedBorder().Color(c.Border)).
		Reverse(false)

	hover := style.S().
		Background(c.AccentSoft).
		Foreground(style.Hex("#f8fafc")).
		Bold(true).
		Reverse(false)

	focus := style.S().
		Border(style.DoubleBorder().Color(c.Accent)).
		Background(c.AccentSoft).
		Reverse(false)

	active := style.S().
		Background(style.Hex("#1e496e")).
		Foreground(c.Accent).
		Bold(true).
		Reverse(false)

	save := element.Button("Save").Style(
		base.
			Hover(hover).
			Focus(focus).
			Active(active).
			Disabled(style.S().Foreground(c.Muted)),
	)
	//snippet:end

	return element.Box(save).Style(
		demo.Default.Container.
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignStart),
	)
}

func ConditionalStyles() dom.Element {
	//snippet:start doc-styling-when
	c := demo.Default.Colors
	active := false

	label := element.Text("Build passing")
	base := style.S().
		Padding(0, 1).
		Merge(style.S().Bold(true).Background(c.SuccessBg))
	warning := style.S().
		Background(c.WarnBg).
		Foreground(c.Warn)
	badge := element.Box(label).Style(base)

	toggle := element.Button("Toggle failure").
		Style(demo.Default.Button).
		OnPress(func() {
			active = !active
			badge.Style(base.When(active, warning))
			if active {
				label.SetData("Build failed")
			} else {
				label.SetData("Build passing")
			}
		})
	//snippet:end

	return element.Box(badge, toggle).Style(demo.Default.Column())
}

func BorderPresets() dom.Element {
	//snippet:start doc-styling-borders
	c := demo.Default.Colors
	card := func(name string, border style.Border) *element.BoxElement {
		return element.Box(name).Style(
			style.S().
				Border(border).
				Background(c.CardBg).
				Padding(0, 1),
		)
	}

	row := element.Box(
		card("Single", style.SingleBorder().Color(c.Accent)),
		card("Rounded", style.RoundedBorder().Color(c.Success)),
		card("Double", style.DoubleBorder().Color(c.Warn)),
		card("Empty", style.EmptyBorder()),
	).Style(demo.Default.ButtonRow)
	//snippet:end

	return element.Box(row).Style(demo.Default.Container)
}

func simulateColorScheme(el dom.Element, scheme style.ColorScheme) {
	doc := el.OwnerDocument()
	if doc == nil {
		return
	}
	term := terminal.FromDocument(doc)
	if term == nil {
		return
	}
	type schemeSetter interface {
		SetColorScheme(style.ColorScheme)
	}
	if s, ok := term.Window().(schemeSetter); ok {
		s.SetColorScheme(scheme)
	}
}

func ColorSchemePanel() dom.Element {
	//snippet:start doc-styling-scheme
	c := demo.Default.Colors
	dark := style.S().Background(c.CardBg).Foreground(c.Text)
	light := style.S().Background(style.Hex("#fafafa")).Foreground(style.Hex("#222"))

	label := element.Text("Panel")
	preferLight := style.Query().ColorScheme(style.ColorSchemeLight)
	panel := element.Box(label).Style(
		dark.Padding(0, 2).Media(preferLight, light),
	)

	choice := func(name string, scheme style.ColorScheme) *element.ButtonElement {
		return element.Button(name).
			Style(demo.Default.Button).
			OnPress(func() {
				simulateColorScheme(panel, scheme)
				label.SetData(name + " panel")
			})
	}

	buttons := element.Box(
		choice("Dark", style.ColorSchemeDark),
		choice("Light", style.ColorSchemeLight),
	).Style(demo.Default.ButtonRow)
	//snippet:end

	return element.Box(panel, buttons).Style(demo.Default.Column())
}
