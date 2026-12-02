//go:build js && wasm

package main

import (
	"strings"
	"time"

	"github.com/masterkeysrd/kite"
	"github.com/masterkeysrd/kite/animation"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/extras/form"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/style"
)

func mountDocAnimation(eng *kite.Engine) {
	panel := element.Box("Loading").Style(style.S().
		Width(style.Cells(8)).
		Background(style.Hex("#0f766e")).
		Foreground(style.Hex("#f8fafc")).
		Bold(true))
	animID := 0
	replay := func() {
		animID++
		current := animID
		panel.Style(panel.RawStyle().Width(style.Cells(8)))
		grow := animation.Int(8, 32, 1200*time.Millisecond, func(width int) {
			if current == animID {
				panel.Style(panel.RawStyle().Width(style.Cells(width)))
			}
		})
		eng.RegisterAnimation(grow)
	}
	button := element.Button("Replay").Style(primaryButtonStyle).OnPress(replay)
	root := element.Box(panel, button).Style(demoContainerStyle.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignStart).
		Gap(1, 0))
	eng.Mount(root)
	replay()
}

func preferences(notify func(bool), frequency, region func(string)) *element.BoxElement {
	return element.Box(
		element.Label(element.Checkbox(false).OnChange(notify), " Email notifications"),
		element.RadioGroup(
			element.Label(element.Radio("daily"), " Daily"),
			element.Label(element.Radio("weekly"), " Weekly"),
		).DefaultValue("daily").OnChange(frequency),
		element.Label("Region: ", element.Select(
			element.Option("Europe", "eu"),
			element.Option("North America", "na"),
		).OnChange(region)),
	).Style(demoContainerStyle.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignStart).
		Gap(1, 0))
}

func mountDocStyling(eng *kite.Engine) {
	base := style.S().
		Padding(0, 1).
		Background(colorSurfaceBg).
		Foreground(colorText).
		Border(style.RoundedBorder().Color(colorBorder)).
		Reverse(false)

	save := element.Button("Save").Style(base.
		Hover(style.S().
			Background(colorAccentSoft).
			Foreground(style.Hex("#f8fafc")).
			Bold(true).
			Reverse(false)).
		Focus(style.S().
			Border(style.DoubleBorder().Color(colorAccent)).
			Background(colorAccentSoft).
			Reverse(false)).
		Active(style.S().
			Background(style.Hex("#1e496e")).
			Foreground(colorAccent).
			Bold(true).
			Reverse(false)).
		Disabled(style.S().Foreground(colorMuted)))
	eng.Mount(element.Box(save).Style(demoContainerStyle.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignStart)))
}

func mountDocLayoutGrid(eng *kite.Engine) {
	columns := style.S().
		Display(style.DisplayGrid).
		GridTemplateColumns(style.Cells(18), style.Fr(2), style.Fr(1)).
		GridColumnGap(1)
	jobs := element.Box(
		element.Box("Job"),
		element.Box("Details").Style(style.S().GridColumn(style.GridLine(2))),
		element.Box("Status"),
		element.Box("Build"),
		element.Box("Waiting for a runner").Style(style.S().GridColumn(style.Span(2))),
	).Style(columns)
	eng.Mount(element.Box(jobs).Style(demoContainerStyle))
}

func mountDocLayoutTable(eng *kite.Engine) {
	cell := func(text string) *element.TableCellElement {
		return element.TD(text).Style(style.S().
			Border(style.SingleBorder().Color(colorBorder)).
			Background(colorCardBg).
			Foreground(colorText).
			Padding(0, 1))
	}
	runs := element.Table(element.TBody(
		element.TR(cell("Queue").SetColSpan(2)),
		element.TR(cell("Release").SetRowSpan(2), cell("Build")),
		element.TR(cell("Publish")),
	))
	eng.Mount(element.Box(runs).Style(demoContainerStyle))
}

func mountDocLayoutScroll(eng *kite.Engine) {
	logPane := element.Box(
		element.Box("Queued"), element.Box("Building"),
		element.Box("Testing"), element.Box("Done"),
	).Style(style.S().
		Height(style.Cells(4)).
		Border(style.SingleBorder().Color(colorBorder)).
		Background(colorCardBg).
		Foreground(colorText).
		Padding(0, 1).
		OverflowY(style.OverflowAuto).
		ScrollbarY(true))
	viewer := element.Box(
		logPane,
		element.Box(
			element.Button("Next line").Style(primaryButtonStyle).OnPress(func() { logPane.ScrollBy(0, 1) }),
			element.Button("Back to top").Style(buttonStyle).OnPress(func() { logPane.ScrollTo(0, 0) }),
		).Style(buttonRowStyle),
	).Style(demoContainerStyle.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Gap(1, 0))
	eng.Mount(viewer)
}

func mountDocEvents(eng *kite.Engine) {
	trace := element.Text("Click Trace click to watch each phase.")
	button := element.Button("Trace click").Style(primaryButtonStyle)
	panel := element.Box(button).Style(style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignStart))

	var timers []*kite.Timer
	cancelTimers := func() {
		for _, t := range timers {
			t.Stop()
		}
		timers = nil
	}
	eng.OnStop(cancelTimers)

	var phases []string
	panel.AddEventListener(event.EventClick, func(event.Event) {
		cancelTimers()
		phases = []string{"1. Capture"}
		trace.SetData("1. Capture")
	}, event.Capture())
	button.OnClick(func(*event.MouseEvent) {
		phases = append(phases, "2. Target")
		snapshot := strings.Join(phases, " → ")
		timers = append(timers, eng.SetTimeout(func() {
			trace.SetData(snapshot)
		}, 450*time.Millisecond))
	})
	panel.OnClick(func(*event.MouseEvent) {
		phases = append(phases, "3. Bubble")
		snapshot := strings.Join(phases, " → ")
		timers = append(timers, eng.SetTimeout(func() {
			trace.SetData(snapshot)
		}, 900*time.Millisecond))
	})

	root := element.Box(
		panel,
		element.Box(trace).Style(style.S().Foreground(colorAccent)),
	).Style(demoContainerStyle.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignStart).
		Gap(1, 0))
	eng.Mount(root)
}

var preview = kitex.FC("Preview", func(kitex.NoProps) kitex.Node {
	failed, setFailed := kitex.UseState(false)
	if failed() {
		panic("preview failed")
	}
	return kitex.Button(kitex.ButtonProps{Style: primaryButtonStyle, OnPress: func() { setFailed(true) }},
		kitex.Text("Crash preview"))
})

func previewPane(documentID string, child kitex.Node, report func(any, []byte)) kitex.Node {
	return kitex.Box.Style(
		demoContainerStyle.
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignStart),
		kitex.ErrorBoundary(kitex.ErrorBoundaryProps{
			Key:       "preview",
			ResetKeys: []any{documentID},
			OnError:   report,
			Fallback: func(err any, reset func()) kitex.Node {
				return kitex.Button(kitex.ButtonProps{Style: primaryButtonStyle, OnPress: reset},
					kitex.Text("Retry preview"),
				)
			},
		}, child),
	)
}

type EditorProps struct {
	Save func(string)
	Quit func()
}

var editor = kitex.FC("Editor", func(p EditorProps) kitex.Node {
	draft, setDraft := kitex.UseState("")
	kitex.UseKey("ctrl+s", func() { p.Save(draft()) }, p.Save)
	kitex.UseKey("q", p.Quit, p.Quit)
	return kitex.Box.Style(
		style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			Gap(0, 1),
		kitex.Input(kitex.InputProps{
			Value:         draft(),
			Placeholder:   "Type here...",
			OnValueChange: setDraft,
			Style:         inputStyle.Width(style.Cells(22)),
		}),
		kitex.Button(kitex.ButtonProps{
			Style:   primaryButtonStyle,
			OnPress: func() { p.Save(draft()) },
		}, kitex.Text("Save")),
	)
})

var editorPreview = kitex.FC("EditorPreview", func(kitex.NoProps) kitex.Node {
	status, setStatus := kitex.UseState("Ready")
	return kitex.Box.Style(
		demoContainerStyle.
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Gap(1, 0),
		editor.Props(EditorProps{
			Save: func(text string) { setStatus("Saved: " + text) },
			Quit: func() { setStatus("Quit") },
		}),
		kitex.Box.Style(mutedTextStyle, kitex.Text(status())),
	)
})

type Draft struct {
	Title  string `form:"title"`
	Pinned bool   `form:"pinned"`
}

func check(d Draft) map[string]string {
	if strings.TrimSpace(d.Title) == "" {
		return map[string]string{"title": "Enter a title"}
	}
	return nil
}

type DraftEditorProps struct{ Save func(Draft) error }

var draftEditor = kitex.FC("DraftEditor", func(p DraftEditorProps) kitex.Node {
	initial := Draft{Title: "Review notes"}
	f := form.Use(form.Options[Draft]{InitialValues: initial, Validate: check})
	s := f.State()
	return kitex.Form(
		kitex.FormProps{
			Ref:      f.Ref,
			OnSubmit: f.HandleSubmit(p.Save),
			Style: demoContainerStyle.
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				Gap(1, 0),
		},
		kitex.Box.Style(
			style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				Gap(0, 1),
			kitex.Input(kitex.InputProps{
				Name:  "title",
				Value: initial.Title,
				Style: inputStyle.Width(style.Cells(22)),
			}),
			kitex.Label(
				kitex.LabelProps{
					Style: style.S().
						Display(style.DisplayFlex).
						FlexDirection(style.FlexRow).
						AlignItems(style.AlignCenter).
						Gap(0, 1).
						Foreground(colorText),
				},
				kitex.Checkbox(kitex.CheckboxProps{Name: "pinned", Checked: initial.Pinned}),
				kitex.Text("Pinned"),
			),
		),
		kitex.If(s.Errors["title"] != "", func() kitex.Node {
			return kitex.Box.Style(style.S().Foreground(colorWarn).Bold(true), kitex.Text(s.Errors["title"]))
		}),
		kitex.Box.Style(
			buttonRowStyle,
			kitex.Button(kitex.ButtonProps{
				Style: primaryButtonStyle, Type: "submit", Disabled: s.IsSubmitting,
			}, kitex.Text("Save")),
			kitex.Button(kitex.ButtonProps{Style: buttonStyle, Type: "reset"}, kitex.Text("Discard edits")),
		),
		kitex.If(s.Errors["root"] != "", func() kitex.Node {
			return kitex.Box.Style(style.S().Foreground(colorWarn), kitex.Text(s.Errors["root"]))
		}),
	)
})
