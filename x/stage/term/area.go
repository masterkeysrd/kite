package term

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rivo/uniseg"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/x/stage"
)

const panelHeight = 10

var panelList = list.MinHeight(style.Cells(0)).ScrollbarY(true)

type playableAreaStyle struct {
	Root, Toolbar, Breadcrumb, Canvas, Details, Panel, Header, List style.Style
}

var defaultPlayableAreaStyle = playableAreaStyle{
	Root: column.
		Width(style.Pct(75)).
		Height(style.Pct(100)).
		MinWidth(style.Cells(0)),
	Toolbar: row.
		AlignItems(style.AlignCenter).
		Padding(0, 2).
		Gap(0, 2).
		Height(style.Cells(2)),
	Breadcrumb: style.S().
		Flex(1).
		MinWidth(style.Cells(0)).
		Height(style.Cells(1)).
		Overflow(style.OverflowHidden),
	Canvas: row.
		Flex(1).
		MinHeight(style.Cells(0)).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Overflow(style.OverflowAuto),
	Details: row.
		Width(style.Pct(100)).
		Height(style.Cells(panelHeight)).
		MinHeight(style.Cells(6)).
		Media(style.Q().MaxHeight(2*panelHeight-1), style.S().Height(style.Pct(50))),
	Panel: column.
		Width(style.Pct(50)).
		Height(style.Pct(100)).
		MinWidth(style.Cells(0)).
		Padding(1, 2),
	Header: style.S().MarginBottom(1),
	List:   column.Merge(panelList).Gap(1, 0),
}

type PlayableAreaProps struct {
	Key          string
	Scene        *stage.Scene
	Decorator    func(*stage.Context, kitex.Node) kitex.Node
	Globals      []stage.Control
	GlobalValues map[string]any
	SetGlobalVal func(string, any)
}

var PlayableArea = kitex.FC("PlayableArea", func(p PlayableAreaProps) kitex.Node {
	s := defaultPlayableAreaStyle
	view := kitex.UseContext(workbench)
	values, setValues := kitex.UseState(map[string]any{})
	logs, setLogs := kitex.UseState([]stage.ActionLog{})

	globals := make(map[string]stage.Control)
	for _, ctrl := range p.Globals {
		globals[ctrl.Name] = ctrl
	}
	change := func(name string, value any) {
		next := maps.Clone(values())
		next[name] = value
		setValues(next)
	}

	var ctx *stage.Context
	updateLogs := func() {
		entries := ctx.Logs()
		if len(entries) == 0 {
			setLogs(nil)
			return
		}
		latest := entries[len(entries)-1]
		setLogs.Update(func(history []stage.ActionLog) []stage.ActionLog {
			return append([]stage.ActionLog{latest}, history...)
		})
	}

	ctx = stage.NewContext(values(), change, updateLogs).WithGlobals(globals, p.GlobalValues)
	scene := p.Scene.Render(ctx)
	if scene != nil && p.Decorator != nil {
		scene = p.Decorator(ctx, scene)
	}
	controls := ctx.Controls()
	slices.SortFunc(controls, func(a, b stage.Control) int {
		return strings.Compare(a.Name, b.Name)
	})
	c := view.colors
	prefix := view.path
	if prefix != "" {
		prefix += " › "
	}
	toolbar := s.Toolbar.BorderBottom(true, style.BorderSingle, c.line)
	labelWidth := 0
	for _, ctrl := range controls {
		labelWidth = max(labelWidth, uniseg.StringWidth(ctrl.Name))
	}
	details := s.Details.
		Background(c.canvas).
		BorderTop(true, style.BorderSingle, c.line)
	panel := s.Panel.Background(c.panel).BorderRight(true, style.BorderSingle, c.line)

	clearLogs := func(*event.MouseEvent) {
		ctx.ClearLogs()
	}

	return term.Box.Style(s.Root.Background(c.panel),
		term.Box.Style(toolbar,
			term.Box.Style(s.Breadcrumb.Foreground(c.muted),
				kitex.Text(prefix),
				term.Span.Style(style.S().Foreground(c.soft),
					kitex.Text(p.Scene.Name),
				),
			),
			kitex.Map(p.Globals, func(ctrl stage.Control, _ int) kitex.Node {
				return controlRow.Props(controlProps{
					Control: ctrl, Values: p.GlobalValues, OnChange: p.SetGlobalVal,
				})
			}),
		),
		term.Box.Style(s.Canvas.Background(c.canvas),
			kitex.IfElse(scene != nil, scene, kitex.Text("Select a scene to start")),
		),
		term.Box.Style(details,
			term.Box.Style(panel,
				term.Box.Style(s.Header.Foreground(c.muted),
					kitex.Text("CONTROLS"),
				),
				term.Box(term.BoxProps{
					Style:     s.List.ScrollbarColor(c.muted, c.line),
					OnFocusIn: revealControl,
				},
					kitex.Map(controls, func(ctrl stage.Control, _ int) kitex.Node {
						return controlRow.Props(controlProps{
							Control:    ctrl,
							Values:     values(),
							OnChange:   change,
							LabelWidth: labelWidth + 2,
						})
					}),
				),
			),
			actionLog.Props(logProps{Entries: logs(), OnClear: clearLogs}),
		),
	)
})

func revealControl(e *event.FocusEvent) {
	container, ok := e.CurrentTarget().(dom.Element)
	if !ok {
		return
	}
	control, ok := e.Target().(dom.Element)
	if !ok {
		return
	}
	viewport, visible := container.GetBoundingClientRect()
	bounds, laidOut := control.GetBoundingClientRect()
	if !visible || !laidOut {
		return
	}
	top := bounds.Origin.Y - viewport.Origin.Y
	bottom := top + bounds.Size.Height - viewport.Size.Height
	if top < 0 {
		container.ScrollBy(0, top)
	} else if bottom > 0 {
		container.ScrollBy(0, bottom)
	}
}

type actionLogStyle struct {
	Root, Header, Clear, List, Entry, Timestamp, Empty style.Style
}

var defaultActionLogStyle = actionLogStyle{
	Root:   defaultPlayableAreaStyle.Panel,
	Header: row.JustifyContent(style.JustifyBetween).MarginBottom(1),
	Clear: style.S().
		Border(false).
		Padding(0).
		FocusVisible(accent),
	List:      panelList,
	Entry:     row.Width(style.Pct(100)),
	Timestamp: style.S().Width(style.Cells(10)),
	Empty:     style.S(),
}

type logProps struct {
	Entries []stage.ActionLog
	OnClear func(*event.MouseEvent)
}

const feedbackDuration = 450 * time.Millisecond

var actionLog = kitex.FC("ActionLog", func(p logProps) kitex.Node {
	s := defaultActionLogStyle
	view := kitex.UseContext(workbench)
	history := kitex.UseRef[*element.BoxElement](nil)
	previous := kitex.UseRef(0)
	count := len(p.Entries)
	kitex.UseLayoutEffect(func() {
		added := count - previous.Current
		previous.Current = count
		box := history.Current
		if box == nil {
			return
		}
		if count == 0 {
			box.ScrollTo(0, 0)
		} else if _, y := box.Scroll(); y > 0 && added > 0 {
			box.ScrollBy(0, float32(added))
		}
	}, count)
	pulse, setPulse := kitex.UseState(0)
	warm, setWarm := kitex.UseState(view.switched)
	version := pulse()
	kitex.UseTimeout(func() {
		if pulse() == version && warm() {
			setWarm(false)
		}
	}, feedbackDuration, version)

	c := view.colors
	header := s.Header.Foreground(c.muted)
	if warm() {
		header = s.Header.Foreground(c.amber)
	}
	clearStyle := s.Clear.
		Foreground(c.muted).
		Background(c.panel).
		Hover(style.S().Foreground(c.text))

	clearLog := func(e *event.MouseEvent) {
		setPulse(pulse() + 1)
		setWarm(true)
		p.OnClear(e)
	}

	return term.Box.Style(s.Root.Background(c.panel),
		term.Box.Style(header,
			kitex.Text("ACTION LOG"),
			term.Button(term.ButtonProps{Style: clearStyle, OnClick: clearLog},
				kitex.Text("Clear"),
			),
		),
		term.Box(term.BoxProps{
			Ref:   history,
			Style: s.List.ScrollbarColor(c.muted, c.line),
		},
			kitex.If(len(p.Entries) == 0, func() kitex.Node {
				return term.Box.Style(s.Empty.Foreground(c.muted),
					kitex.Text("Actions from the scene appear here."),
				)
			}),
			kitex.Map(p.Entries, func(entry stage.ActionLog, _ int) kitex.Node {
				return term.Box.Style(s.Entry,
					term.Box.Style(s.Timestamp.Foreground(c.muted),
						kitex.Text(entry.Timestamp),
					),
					logMessage.Props(logMessageProps{Text: entry.Message}),
				)
			}),
		),
	)
})

const textControlWidth = 24

type controlRowStyle struct {
	Root, Label, GlobalLabel, Input, Button style.Style
}

var defaultControlRowStyle = controlRowStyle{
	Root:        row.AlignItems(style.AlignCenter).MinHeight(style.Cells(1)),
	Label:       style.S().MinWidth(style.Cells(0)),
	GlobalLabel: style.S().MarginRight(1),
	Input:       field.Width(style.Cells(textControlWidth)).MinWidth(style.Cells(0)),
	Button:      field.Border(false),
}

type controlProps struct {
	Control    stage.Control
	Values     map[string]any
	OnChange   func(string, any)
	LabelWidth int
}

var controlRow = kitex.FC("ControlRow", func(p controlProps) kitex.Node {
	s := defaultControlRowStyle
	c := kitex.UseContext(workbench).colors
	ctrl := p.Control
	value := controlValue(ctrl, p.Values)
	text, _ := value.(string)
	checked, _ := value.(bool)
	number, _ := value.(int)
	if f, ok := value.(float64); ok {
		number = int(f)
	}
	label, labelStyle := ctrl.Name, s.Label.Width(style.Cells(p.LabelWidth))
	if p.LabelWidth == 0 {
		label, labelStyle = label+":", s.GlobalLabel
	}
	input := s.Input.Background(c.field).Foreground(c.green)
	button := s.Button.Background(c.field).Foreground(c.text)
	caption := text + " ▾"
	if text == "" {
		caption = "select..."
	}
	if ctrl.Type == stage.ControlTypeBool {
		caption = "[ ]"
		button = button.Foreground(c.muted)
		if checked {
			caption = "[✓]"
			button = button.Foreground(c.green)
		}
	}

	edit := func(e *event.InputEvent) {
		p.OnChange(ctrl.Name, e.Value)
	}

	cycle := func(*event.MouseEvent) {
		if ctrl.Type == stage.ControlTypeBool {
			p.OnChange(ctrl.Name, !checked)
		} else if len(ctrl.Options) > 0 {
			next := (slices.Index(ctrl.Options, text) + 1) % len(ctrl.Options)
			p.OnChange(ctrl.Name, ctrl.Options[next])
		}
	}

	return term.Box.Style(s.Root,
		term.Box.Style(labelStyle.Foreground(c.muted),
			kitex.Text(label),
		),
		kitex.If(ctrl.Type == stage.ControlTypeText, func() kitex.Node {
			return term.Input(term.InputProps{Style: input, Value: text, OnInput: edit})
		}),
		kitex.If(ctrl.Type == stage.ControlTypeInt, func() kitex.Node {
			return stepper.Props(stepperProps{Name: ctrl.Name, Value: number, OnChange: p.OnChange})
		}),
		kitex.If(ctrl.Type == stage.ControlTypeBool || ctrl.Type == stage.ControlTypeSelect,
			func() kitex.Node {
				return term.Button(term.ButtonProps{Style: button, OnClick: cycle},
					kitex.Text(caption),
				)
			}),
	)
})

type stepperStyle struct {
	Root, Button, Value style.Style
}

var defaultStepperStyle = stepperStyle{
	Root:   row.Gap(0, 1),
	Button: style.S().Border(false).Padding(0).FocusVisible(accent),
	Value:  style.S(),
}

type stepperProps struct {
	Name     string
	Value    int
	OnChange func(string, any)
}

var stepper = kitex.FC("Stepper", func(p stepperProps) kitex.Node {
	s := defaultStepperStyle
	c := kitex.UseContext(workbench).colors
	button := s.Button.Foreground(c.text).Background(c.field)

	decrement := func(*event.MouseEvent) {
		p.OnChange(p.Name, p.Value-1)
	}

	increment := func(*event.MouseEvent) {
		p.OnChange(p.Name, p.Value+1)
	}

	return term.Box.Style(s.Root,
		term.Button(term.ButtonProps{Style: button, OnClick: decrement},
			kitex.Text("[−]"),
		),
		term.Box.Style(s.Value.Foreground(c.amber),
			kitex.Text(strconv.Itoa(p.Value)),
		),
		term.Button(term.ButtonProps{Style: button, OnClick: increment},
			kitex.Text("[+]"),
		),
	)
})

func controlValue(ctrl stage.Control, values map[string]any) any {
	if value, ok := values[ctrl.Name]; ok {
		return value
	}
	return ctrl.Default
}
