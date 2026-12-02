//go:build js && wasm

package main

import (
	"image/color"
	"time"

	"github.com/masterkeysrd/kite"
	"github.com/masterkeysrd/kite/animation"
	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/style"
)

var columnStyle = demoContainerStyle.
	Display(style.DisplayFlex).FlexDirection(style.FlexColumn).
	AlignItems(style.AlignStart).Gap(1, 0)

func mountLogin(eng *kite.Engine) {
	status := element.Text("Ready")
	password := element.Input("").WithName("password").WithPassword(true).
		WithPlaceholder("Type password").Style(inputStyle)
	submit := element.Button("Sign in").Style(primaryButtonStyle).Disabled(true)
	password.OnChange(func(value string) { submit.Disabled(value == "") })
	field := element.Box(element.Span("Password"), element.Br(), password)
	feedback := element.Box(status).Style(mutedTextStyle)
	login := element.Form(field, submit, feedback).WithID("login")
	login.Style(columnStyle)
	login.AddEventListener(event.EventSubmit, func(event.Event) {
		if !submit.IsDisabled() {
			status.SetData("Signed in")
		}
	})
	eng.Mount(login)
}

func mountLabels(eng *kite.Engine) {
	eng.Mount(element.Box(
		element.Label(element.Checkbox(false), " Send release notes"),
		element.Label("Your name").For("name"),
		element.Input("").WithID("name").WithPlaceholder("Type here").Style(inputStyle),
	).Style(columnStyle))
}

func mountDialog(eng *kite.Engine) {
	open := element.Button("About").Style(buttonStyle)
	root := element.Box(open).Style(columnStyle)
	closeButton := element.Button("Close").Style(primaryButtonStyle)
	panel := element.Box(element.Box("Release monitor"), closeButton)
	panel.Style(style.S().Background(colorCardBg).Padding(1, 2))
	dialog := element.Dialog(panel).Style(style.S().Background(colorCanvasBg))
	open.OnPress(func() { root.AddChild(dialog) })
	closeButton.OnPress(func() { root.RemoveChild(dialog) })
	eng.Mount(root)
}

func mountWhen(eng *kite.Engine) {
	active := false
	label := element.Text("Build passing")
	base := style.S().Padding(0, 1).Merge(style.S().Bold(true).Background(colorSuccessBg))
	warning := style.S().Background(colorWarnBg).Foreground(colorWarn)
	badge := element.Box(label).Style(base)
	toggle := element.Button("Toggle failure").Style(buttonStyle).OnPress(func() {
		active = !active
		badge.Style(base.When(active, warning))
		if active {
			label.SetData("Build failed")
		} else {
			label.SetData("Build passing")
		}
	})
	eng.Mount(element.Box(badge, toggle).Style(columnStyle))
}

func mountBorders(eng *kite.Engine) {
	card := func(name string, border style.Border) *element.BoxElement {
		return element.Box(name).Style(style.S().Border(border).Background(colorCardBg).Padding(0, 1))
	}
	eng.Mount(element.Box(element.Box(
		card("Single", style.SingleBorder().Color(colorAccent)),
		card("Rounded", style.RoundedBorder().Color(colorSuccess)),
		card("Double", style.DoubleBorder().Color(colorWarn)),
		card("Empty", style.EmptyBorder()),
	).Style(buttonRowStyle)).Style(demoContainerStyle))
}

func mountScheme(eng *kite.Engine) {
	dark := style.S().Background(colorCardBg).Foreground(colorText)
	light := style.S().Background(style.Hex("#fafafa")).Foreground(style.Hex("#222"))
	label := element.Text("Panel")
	preferLight := style.Query().ColorScheme(style.ColorSchemeLight)
	panel := element.Box(label).Style(dark.Padding(0, 2).Media(preferLight, light))
	choice := func(name string, scheme style.ColorScheme) *element.ButtonElement {
		return element.Button(name).Style(buttonStyle).OnPress(func() {
			eng.SetColorScheme(scheme)
			label.SetData(name + " panel")
		})
	}
	buttons := element.Box(choice("Dark", style.ColorSchemeDark), choice("Light", style.ColorSchemeLight))
	eng.Mount(element.Box(panel, buttons.Style(buttonRowStyle)).Style(columnStyle))
}

func mountFlex(eng *kite.Engine) {
	direction := style.FlexRow
	track := style.S().Display(style.DisplayFlex).Width(style.Cells(34)).Gap(1)
	status := element.Text("All changes saved")
	summary := element.Box(status).Style(style.S().Flex(2).Background(colorAccentSoft))
	publish := element.Button("Publish").Style(primaryButtonStyle.Flex(1)).OnPress(func() {
		status.SetData("Published")
	})
	toolbar := element.Box(summary, publish).Style(track.FlexDirection(direction))
	toggle := element.Button("Switch axis").Style(buttonStyle).OnPress(func() {
		if direction == style.FlexRow {
			direction = style.FlexColumn
		} else {
			direction = style.FlexRow
		}
		toolbar.Style(track.FlexDirection(direction))
	})
	eng.Mount(element.Box(toolbar, toggle).Style(columnStyle))
}

func mountList(eng *kite.Engine) {
	kinds := []style.ListStyleType{style.ListStyleDisc, style.ListStyleCircle, style.ListStyleDecimal}
	index := 0
	checks := func(kind style.ListStyleType) dom.Node {
		lint, test := element.LI("Lint"), element.LI("Test")
		if kind == style.ListStyleDecimal {
			return element.OL(lint, test)
		}
		return element.UL(lint, test).Style(style.S().ListStyleType(kind))
	}
	list := element.Box(checks(kinds[index]))
	truncate := style.S().Width(style.Cells(17)).
		WhiteSpace(style.WhiteSpaceNoWrap).TextOverflow(style.TextOverflowEllipsis)
	title := element.Box("Continuous integration checks").Style(truncate)
	toggle := element.Button("Next marker").Style(buttonStyle).OnPress(func() {
		index = (index + 1) % len(kinds)
		list.RemoveChild(list.FirstChild())
		list.AddChild(checks(kinds[index]))
	})
	eng.Mount(element.Box(title, list, toggle).Style(columnStyle))
}

func mountKeys(eng *kite.Engine) {
	status := element.Text("Press Enter or Esc")
	search := element.Input("").WithPlaceholder("Search").Style(inputStyle)
	search.OnKey("esc", func(e *event.KeyEvent) {
		status.SetData("Matched Esc")
		e.StopPropagation()
	})
	search.OnKey("enter", func(e *event.KeyEvent) {
		status.SetData("Matched Enter")
		e.PreventDefault()
	})
	clear := element.Button("Clear").Style(buttonStyle).OnPress(func() {
		search.SetValue("")
		status.SetData("Cleared")
	})
	eng.Mount(element.Box(search, clear, element.Box(status)).Style(columnStyle))
}

func mountFocus(eng *kite.Engine) {
	doc := eng.Document()
	open := element.Button("Open drawer").Style(primaryButtonStyle)
	status := element.Text("Drawer closed")
	root := element.Box(open, status).Style(columnStyle)
	confirm := element.Button("Confirm").Style(buttonStyle).OnPress(func() { status.SetData("Confirmed") })
	cancel := element.Button("Cancel").Style(buttonStyle)
	drawer := element.Box(confirm, cancel).Style(buttonRowStyle)
	open.OnPress(func() {
		if drawer.IsConnected() {
			return
		}
		root.AddChild(drawer)
		doc.PushScope(&dom.FocusScope{Root: drawer, Autofocus: confirm})
		status.SetData("Drawer open")
	})
	cancel.OnPress(func() {
		doc.PopScope()
		root.RemoveChild(drawer)
		status.SetData("Drawer closed")
	})
	eng.Mount(root)
}

func mountColor(eng *kite.Engine) {
	label := element.Text("Ready")
	badge := element.Box(label).Style(style.S().Background(colorAccentSoft).Padding(0, 1))
	replay := element.Button("Replay").Style(buttonStyle)
	replay.OnPress(func() {
		replay.Disabled(true)
		label.SetData("Deploying...")
		update := func(c color.Color) {
			badge.Style(badge.RawStyle().Background(c))
		}
		tint := animation.NewTween(colorAccentSoft, style.Hex("#0f766e"), 1200*time.Millisecond,
			animation.EaseInOutCubic, animation.ColorInterpolator, update,
		).OnComplete(func() {
			label.SetData("Deployment complete")
			replay.Disabled(false)
		})
		eng.RegisterAnimation(tint)
	})
	eng.Mount(element.Box(badge, replay).Style(columnStyle))
}

func mountTrackTween(eng *kite.Engine) {
	from := []style.GridTrackSize{style.Cells(7), style.Fr(1)}
	to := []style.GridTrackSize{style.Cells(18), style.Fr(1)}
	sidebar := element.Box("Sidebar").Style(style.S().Background(colorAccentSoft))
	tracks := style.S().Width(style.Cells(30)).Display(style.DisplayGrid).GridTemplateColumns(from...)
	grid := element.Box(sidebar, element.Box("Content")).Style(tracks)
	toggle := element.Button("Toggle").Style(buttonStyle)
	toggle.OnPress(func() {
		toggle.Disabled(true)
		update := func(tracks []style.GridTrackSize) {
			grid.Style(grid.RawStyle().GridTemplateColumns(tracks...))
		}
		tween := animation.NewTween(from, to, 1000*time.Millisecond,
			animation.EaseOutQuad, animation.InterpolateGridTracks, update,
		).OnComplete(func() {
			from, to = to, from
			toggle.Disabled(false)
		})
		eng.RegisterAnimation(tween)
	})
	eng.Mount(element.Box(grid, toggle).Style(columnStyle))
}
