package core

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name: "doc-styling",
		Rows: 5,
		Node: func() kitex.Node { return SaveButton() },
	})
	demo.Register(demo.Spec{
		Name: "doc-styling-when",
		Cols: 23,
		Rows: 5,
		Node: func() kitex.Node { return ConditionalStyles() },
	})
	demo.Register(demo.Spec{
		Name: "doc-styling-borders",
		Cols: 47,
		Rows: 5,
		Node: func() kitex.Node { return BorderPresets() },
	})
	demo.Register(demo.Spec{
		Name: "doc-styling-scheme",
		Cols: 24,
		Rows: 5,
		Node: func() kitex.Node { return ColorSchemePanel() },
	})
}

var stylingStyles = struct {
	Container style.Style
	Column    style.Style
	Row       style.Style
	Button    style.Style
}{
	Container: demo.Default.Container,
	Column:    demo.Default.Column(),
	Row:       demo.Default.ButtonRow,
	Button:    demo.Default.Button,
}

//snippet:start doc-styling-reactive
var SaveButton = kitex.FC("SaveButton", func(_ kitex.NoProps) kitex.Node {
	base := style.S().
		Padding(0, 1).
		Background(style.Hex("#182235")).
		Foreground(style.Hex("#e2e8f0")).
		Border(style.RoundedBorder().Color(style.Hex("#334866"))).
		Reverse(false)

	hover := style.S().
		Background(style.Hex("#163a59")).
		Foreground(style.Hex("#f8fafc")).
		Bold(true).
		Reverse(false)

	focus := style.S().
		Border(style.DoubleBorder().Color(style.Hex("#38bdf8"))).
		Background(style.Hex("#163a59")).
		Reverse(false)

	active := style.S().
		Background(style.Hex("#1e496e")).
		Foreground(style.Hex("#38bdf8")).
		Bold(true).
		Reverse(false)

	saveStyle := base.
		Hover(hover).
		Focus(focus).
		Active(active).
		Disabled(style.S().Foreground(style.Hex("#8ca0ba")))

	return term.Box.Style(stylingStyles.Column,
		term.Button(term.ButtonProps{
			Style: saveStyle,
		}, kitex.Text("Save")),
	)
})

//snippet:end

//snippet:start doc-styling-imperative
func SaveButtonElement() dom.Element {
	base := style.S().
		Padding(0, 1).
		Background(style.Hex("#182235")).
		Foreground(style.Hex("#e2e8f0")).
		Border(style.RoundedBorder().Color(style.Hex("#334866"))).
		Reverse(false)

	hover := style.S().
		Background(style.Hex("#163a59")).
		Foreground(style.Hex("#f8fafc")).
		Bold(true).
		Reverse(false)

	focus := style.S().
		Border(style.DoubleBorder().Color(style.Hex("#38bdf8"))).
		Background(style.Hex("#163a59")).
		Reverse(false)

	active := style.S().
		Background(style.Hex("#1e496e")).
		Foreground(style.Hex("#38bdf8")).
		Bold(true).
		Reverse(false)

	saveStyle := base.
		Hover(hover).
		Focus(focus).
		Active(active).
		Disabled(style.S().Foreground(style.Hex("#8ca0ba")))

	return element.Box(stylingStyles.Column,
		element.Button(saveStyle, "Save"),
	)
}

//snippet:end

//snippet:start doc-styling-when-reactive
var ConditionalStyles = kitex.FC("ConditionalStyles", func(_ kitex.NoProps) kitex.Node {
	failed, setFailed := kitex.UseState(false)

	base := style.S().
		Padding(0, 1).
		Merge(style.S().Bold(true).Background(style.Hex("#12352c")))
	warning := style.S().
		Background(style.Hex("#362b14")).
		Foreground(style.Hex("#fbbf24"))

	label := "Build passing"
	if failed() {
		label = "Build failed"
	}

	handleToggle := func() {
		setFailed.Update(func(v bool) bool { return !v })
	}

	return term.Box.Style(stylingStyles.Column,
		term.Box.Style(base.When(failed(), warning), kitex.Text(label)),
		term.Button(term.ButtonProps{
			Style:   stylingStyles.Button,
			OnPress: handleToggle,
		}, kitex.Text("Toggle failure")),
	)
})

//snippet:end

//snippet:start doc-styling-when-imperative
func ConditionalStylesElement() dom.Element {
	var (
		badge  *element.BoxElement
		toggle *element.ButtonElement
	)

	base := style.S().
		Padding(0, 1).
		Merge(style.S().Bold(true).Background(style.Hex("#12352c")))
	warning := style.S().
		Background(style.Hex("#362b14")).
		Foreground(style.Hex("#fbbf24"))

	root := element.Box(stylingStyles.Column,
		element.Box(base, "Build passing").
			Ref(&badge),
		element.Button(stylingStyles.Button, "Toggle failure").
			Ref(&toggle),
	)

	failed := false
	toggle.OnPress(func() {
		failed = !failed
		badge.SetStyle(base.When(failed, warning))
		if failed {
			badge.SetText("Build failed")
		} else {
			badge.SetText("Build passing")
		}
	})

	return root
}

//snippet:end

//snippet:start doc-styling-borders-reactive
var BorderPresets = kitex.FC("BorderPresets", func(_ kitex.NoProps) kitex.Node {
	card := func(name string, border style.Border) kitex.Node {
		s := style.S().
			Border(border).
			Background(style.Hex("#111a2e")).
			Padding(0, 1)
		return term.Box.Style(s, kitex.Text(name))
	}

	return term.Box.Style(stylingStyles.Container,
		term.Box.Style(stylingStyles.Row,
			card("Single", style.SingleBorder().Color(style.Hex("#38bdf8"))),
			card("Rounded", style.RoundedBorder().Color(style.Hex("#34d399"))),
			card("Double", style.DoubleBorder().Color(style.Hex("#fbbf24"))),
			card("Empty", style.EmptyBorder()),
		),
	)
})

//snippet:end

//snippet:start doc-styling-borders-imperative
func BorderPresetsElement() dom.Element {
	card := func(name string, border style.Border) *element.BoxElement {
		s := style.S().
			Border(border).
			Background(style.Hex("#111a2e")).
			Padding(0, 1)
		return element.Box(s, name)
	}

	return element.Box(stylingStyles.Container,
		element.Box(stylingStyles.Row,
			card("Single", style.SingleBorder().Color(style.Hex("#38bdf8"))),
			card("Rounded", style.RoundedBorder().Color(style.Hex("#34d399"))),
			card("Double", style.DoubleBorder().Color(style.Hex("#fbbf24"))),
			card("Empty", style.EmptyBorder()),
		),
	)
}

//snippet:end

func simulateColorScheme(doc dom.Document, scheme style.ColorScheme) {
	if doc == nil {
		return
	}
	t := term.TerminalFrom(doc)
	if t == nil {
		return
	}
	type schemeSetter interface {
		SetColorScheme(style.ColorScheme)
	}
	if s, ok := t.Window().(schemeSetter); ok {
		s.SetColorScheme(scheme)
	}
}

//snippet:start doc-styling-scheme-reactive
var ColorSchemePanel = kitex.FC("ColorSchemePanel", func(_ kitex.NoProps) kitex.Node {
	label, setLabel := kitex.UseState("Panel")
	getDoc := term.UseDocument()

	dark := style.S().
		Background(style.Hex("#111a2e")).
		Foreground(style.Hex("#e2e8f0"))
	light := style.S().
		Background(style.Hex("#fafafa")).
		Foreground(style.Hex("#222"))

	preferLight := style.Query().ColorScheme(style.ColorSchemeLight)
	panelStyle := dark.Padding(0, 2).Media(preferLight, light)

	handleDark := func() {
		simulateColorScheme(getDoc(), style.ColorSchemeDark)
		setLabel("Dark panel")
	}
	handleLight := func() {
		simulateColorScheme(getDoc(), style.ColorSchemeLight)
		setLabel("Light panel")
	}

	return term.Box.Style(stylingStyles.Column,
		term.Box.Style(panelStyle, kitex.Text(label())),
		term.Box.Style(stylingStyles.Row,
			term.Button(term.ButtonProps{
				Style:   stylingStyles.Button,
				OnPress: handleDark,
			}, kitex.Text("Dark")),
			term.Button(term.ButtonProps{
				Style:   stylingStyles.Button,
				OnPress: handleLight,
			}, kitex.Text("Light")),
		),
	)
})

//snippet:end

//snippet:start doc-styling-scheme-imperative
func ColorSchemePanelElement() dom.Element {
	var (
		panel    *element.BoxElement
		darkBtn  *element.ButtonElement
		lightBtn *element.ButtonElement
	)

	dark := style.S().
		Background(style.Hex("#111a2e")).
		Foreground(style.Hex("#e2e8f0"))
	light := style.S().
		Background(style.Hex("#fafafa")).
		Foreground(style.Hex("#222"))

	preferLight := style.Query().ColorScheme(style.ColorSchemeLight)
	panelStyle := dark.Padding(0, 2).Media(preferLight, light)

	root := element.Box(stylingStyles.Column,
		element.Box(panelStyle, "Panel").
			Ref(&panel),
		element.Box(stylingStyles.Row,
			element.Button(stylingStyles.Button, "Dark").
				Ref(&darkBtn),
			element.Button(stylingStyles.Button, "Light").
				Ref(&lightBtn),
		),
	)

	darkBtn.OnPress(func() {
		simulateColorScheme(panel.OwnerDocument(), style.ColorSchemeDark)
		panel.SetText("Dark panel")
	})

	lightBtn.OnPress(func() {
		simulateColorScheme(panel.OwnerDocument(), style.ColorSchemeLight)
		panel.SetText("Light panel")
	})

	return root
}

//snippet:end
