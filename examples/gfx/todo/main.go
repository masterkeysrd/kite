package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

type Styles struct {
	Page, Card, Eyebrow, Title, NewRow     style.Style
	NewInput, Primary, Toolbar, Filter     style.Style
	FilterOn, Left, List, Row, Check       style.Style
	CheckOn, CheckMark, Label, LabelDone   style.Style
	RowInput, Quiet, Footer, Empty, Spacer style.Style
}

var (
	teal      = style.Hex("#116f73")
	line      = style.Hex("#c9d9df")
	muted     = style.Hex("#7c9099")
	focusRing = style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: style.Hex("#f1ae58")})
	tealHover = style.S().Background(style.Hex("#0a5559"))
	paleHover = style.S().Background(style.Hex("#edf3f5"))
)

var styles = Styles{
	Page: style.S().
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Padding(style.EdgesAll(28)).
		Background(style.Hex("#edf3f5")),

	Card: style.S().
		Height(style.Percent(100)).
		Padding(style.EdgesAll(20)).
		Background(style.Hex("#ffffff")).
		Border(style.BorderRounded(1, line, 14)).
		BoxShadow(style.BoxShadow{OffsetY: 5, Blur: 14, Color: style.RGBA(23, 52, 64, 36)}),

	Eyebrow: style.S().FontSize(12).FontWeight(style.FontWeightBold),
	Title:   style.S().FontSize(28).FontWeight(style.FontWeightBold),

	NewRow: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		Gap(style.Gap{Column: 8}).
		Margin(style.EdgesTRBL(12, 0, 8, 0)),

	NewInput: style.S().Flex(style.FlexItem{Grow: 1, Shrink: 1, Basis: style.Px(0)}),

	Primary: style.S().
		Background(teal).
		Color(style.Hex("#ffffff")).
		Border(style.BorderRounded(1, teal, 7)).
		Padding(style.EdgesXY(14, 8)).
		FocusVisible(&focusRing).
		Hover(&tealHover),

	Toolbar: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		Gap(style.Gap{Column: 6}).
		Margin(style.EdgesTRBL(0, 0, 8, 0)),

	Filter: style.S().
		Padding(style.EdgesXY(10, 4)).
		FontSize(13).
		Border(style.BorderRounded(1, style.Hex("#c9d9df"), 14)).
		FocusVisible(&focusRing).
		Hover(&paleHover),

	FilterOn: style.S().
		Padding(style.EdgesXY(10, 4)).
		FontSize(13).
		Background(teal).
		Color(style.Hex("#ffffff")).
		Border(style.BorderRounded(1, teal, 14)).
		FocusVisible(&focusRing),

	Left:   style.S().FontSize(13).Color(style.Hex("#486670")),
	Spacer: style.S().Flex(style.FlexItem{Grow: 1, Shrink: 1, Basis: style.Px(0)}),

	List: style.S().Height(style.Px(210)).OverflowY(style.OverflowAuto).OverflowX(style.OverflowHidden).ScrollbarY(true),

	Row: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		Gap(style.Gap{Column: 10}).
		Padding(style.EdgesXY(4, 6)),

	Check: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Width(style.Px(20)).
		Height(style.Px(20)).
		Padding(style.EdgesAll(0)).
		Background(style.Hex("#ffffff")).
		Border(style.BorderRounded(1.5, style.Hex("#8aa3ac"), 6)).
		FocusVisible(&focusRing),

	CheckOn: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Width(style.Px(20)).
		Height(style.Px(20)).
		Padding(style.EdgesAll(0)).
		Background(teal).
		Border(style.BorderRounded(1.5, teal, 6)).
		FocusVisible(&focusRing),

	CheckMark: style.S().
		Width(style.Px(8)).
		Height(style.Px(8)).
		Background(style.Hex("#ffffff")).
		Border(style.BorderRounded(0, style.Transparent, 2)),

	Label:     style.S().Flex(style.FlexItem{Grow: 1, Shrink: 1, Basis: style.Px(0)}),
	LabelDone: style.S().Flex(style.FlexItem{Grow: 1, Shrink: 1, Basis: style.Px(0)}).Color(muted),
	RowInput:  style.S().Flex(style.FlexItem{Grow: 1, Shrink: 1, Basis: style.Px(0)}),

	Quiet: style.S().
		Padding(style.EdgesXY(8, 3)).
		FontSize(12).
		Color(style.Hex("#486670")).
		Border(style.BorderRounded(1, style.Transparent, 6)).
		FocusVisible(&focusRing).
		Hover(&paleHover),

	Footer: style.S().
		Display(style.DisplayFlex).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignCenter).
		Margin(style.EdgesTRBL(8, 0, 0, 0)),

	Empty: style.S().Padding(style.EdgesXY(4, 14)).Color(muted),
}

type task struct {
	ID   int
	Text string
	Done bool
}

type model struct {
	Tasks   []task
	Next    int
	Filter  string
	Editing int
}

type action struct {
	Kind string
	ID   int
	Text string
}

func reduce(m model, a action) model {
	tasks := append([]task{}, m.Tasks...)
	switch a.Kind {
	case "add":
		if text := strings.TrimSpace(a.Text); text != "" {
			m.Tasks = append(tasks, task{ID: m.Next, Text: text})
			m.Next++
		}
	case "toggle":
		for i := range tasks {
			if tasks[i].ID == a.ID {
				tasks[i].Done = !tasks[i].Done
			}
		}
		m.Tasks = tasks
	case "remove":
		m.Tasks = slicesDelete(tasks, a.ID)
		if m.Editing == a.ID {
			m.Editing = 0
		}
	case "edit":
		m.Editing = a.ID
	case "cancel":
		m.Editing = 0
	case "save":
		text := strings.TrimSpace(a.Text)
		if text == "" {
			m.Tasks = slicesDelete(tasks, a.ID)
		} else {
			for i := range tasks {
				if tasks[i].ID == a.ID {
					tasks[i].Text = text
				}
			}
			m.Tasks = tasks
		}
		m.Editing = 0
	case "filter":
		m.Filter = a.Text
	case "clear-done":
		kept := tasks[:0]
		for _, t := range tasks {
			if !t.Done {
				kept = append(kept, t)
			}
		}
		m.Tasks = kept
	}
	return m
}

func slicesDelete(tasks []task, id int) []task {
	kept := tasks[:0]
	for _, t := range tasks {
		if t.ID != id {
			kept = append(kept, t)
		}
	}
	return kept
}

func initial() model {
	return model{
		Tasks: []task{
			{ID: 1, Text: "Water the plants"},
			{ID: 2, Text: "Review the pull request"},
			{ID: 3, Text: "Book train tickets", Done: true},
		},
		Next:   4,
		Filter: "all",
	}
}

type RowProps struct {
	Key      string
	Task     task
	Editing  bool
	OnToggle func(id int)
	OnRemove func(id int)
	OnEdit   func(id int)
	OnSave   func(id int, text string)
	OnCancel func()
}

var Row = kitex.FC("TaskRow", func(p RowProps) kitex.Node {
	t := p.Task
	draft, setDraft := kitex.UseState(t.Text)
	input := kitex.UseRef[*element.TextInputElement](nil)
	finished := kitex.UseRef(false)

	kitex.UseLayoutEffect(func() {
		finished.Current = false
		setDraft(t.Text)
		if el := input.Current; p.Editing && el != nil {
			el.Focus()
			el.SetSelectionRange(0, len(t.Text))
		}
	}, p.Editing)

	id := func(suffix string) string { return fmt.Sprintf("task-%d-%s", t.ID, suffix) }

	if p.Editing {
		finish := func(save bool) {
			if finished.Current {
				return
			}
			finished.Current = true
			if save {
				p.OnSave(t.ID, draft())
			} else {
				p.OnCancel()
			}
		}
		return gfx.View(gfx.ViewProps{ID: id("row"), Style: styles.Row},
			gfx.TextInput(gfx.TextInputProps{
				ID:              id("input"),
				Ref:             input,
				AccessibleLabel: "Edit task",
				Value:           t.Text,
				Style:           styles.RowInput,
				OnChange:        setDraft,
				OnBlur:          func(*event.FocusEvent) { finish(true) },
				OnKeyDown: func(e *event.KeyEvent) {
					switch {
					case e.MatchString("enter"):
						e.PreventDefault()
						finish(true)
					case e.MatchString("escape"):
						e.PreventDefault()
						finish(false)
					}
				},
			}),
		)
	}

	check, label := styles.Check, styles.Label
	var mark kitex.Node
	if t.Done {
		check, label = styles.CheckOn, styles.LabelDone
		mark = gfx.View(gfx.ViewProps{Style: styles.CheckMark})
	}
	return gfx.View(gfx.ViewProps{ID: id("row"), Style: styles.Row},
		gfx.Button(gfx.ButtonProps{
			ID:              id("toggle"),
			Role:            "checkbox",
			AccessibleLabel: "Mark " + t.Text + " done",
			Style:           check,
			OnPress:         func() { p.OnToggle(t.ID) },
		}, mark),
		gfx.View(gfx.ViewProps{ID: id("label"), Style: label}, kitex.Text(t.Text)),
		gfx.Button(gfx.ButtonProps{
			ID: id("edit"), AccessibleLabel: "Edit " + t.Text, Style: styles.Quiet,
			OnPress: func() { p.OnEdit(t.ID) },
		}, kitex.Text("Edit")),
		gfx.Button(gfx.ButtonProps{
			ID: id("delete"), AccessibleLabel: "Delete " + t.Text, Style: styles.Quiet,
			OnPress: func() { p.OnRemove(t.ID) },
		}, kitex.Text("Delete")),
	)
})

var filters = []struct{ ID, Label string }{
	{"all", "All"}, {"active", "Active"}, {"done", "Done"},
}

var App = kitex.FC("TodoApp", func(kitex.NoProps) kitex.Node {
	current, dispatch := kitex.UseReducer(reduce, initial())
	draft, setDraft := kitex.UseState("")
	m := current()

	add := func() {
		dispatch(action{Kind: "add", Text: draft()})
		setDraft("")
	}

	remaining, anyDone := 0, false
	rows := []kitex.Node{}
	for _, t := range m.Tasks {
		if t.Done {
			anyDone = true
		} else {
			remaining++
		}
		if m.Filter == "active" && t.Done || m.Filter == "done" && !t.Done {
			continue
		}
		rows = append(rows, Row.Props(RowProps{
			Key:      strconv.Itoa(t.ID),
			Task:     t,
			Editing:  m.Editing == t.ID,
			OnToggle: func(id int) { dispatch(action{Kind: "toggle", ID: id}) },
			OnRemove: func(id int) { dispatch(action{Kind: "remove", ID: id}) },
			OnEdit:   func(id int) { dispatch(action{Kind: "edit", ID: id}) },
			OnSave:   func(id int, text string) { dispatch(action{Kind: "save", ID: id, Text: text}) },
			OnCancel: func() { dispatch(action{Kind: "cancel"}) },
		}))
	}
	if len(rows) == 0 {
		rows = append(rows, gfx.View(gfx.ViewProps{ID: "empty", Style: styles.Empty}, kitex.Text("Nothing here.")))
	}

	filterButtons := make([]kitex.Node, len(filters))
	for i, f := range filters {
		s := styles.Filter
		if m.Filter == f.ID {
			s = styles.FilterOn
		}
		filterButtons[i] = gfx.Button(gfx.ButtonProps{
			ID: "filter-" + f.ID, Style: s,
			OnPress: func() { dispatch(action{Kind: "filter", Text: f.ID}) },
		}, kitex.Text(f.Label))
	}

	noun := "items"
	if remaining == 1 {
		noun = "item"
	}
	toolbar := append(filterButtons,
		gfx.View(gfx.ViewProps{Style: styles.Spacer}),
		gfx.View(gfx.ViewProps{ID: "left", Style: styles.Left}, kitex.Textf("%d %s left", remaining, noun)),
	)

	var clear kitex.Node
	if anyDone {
		clear = gfx.Button(gfx.ButtonProps{
			ID: "clear-done", Style: styles.Quiet,
			OnPress: func() { dispatch(action{Kind: "clear-done"}) },
		}, kitex.Text("Clear completed"))
	}

	return gfx.View(gfx.ViewProps{Style: styles.Page},
		gfx.View(gfx.ViewProps{Style: styles.Card},
			gfx.View(gfx.ViewProps{Style: styles.Eyebrow}, kitex.Text("TASKS   /   TODAY")),
			gfx.View(gfx.ViewProps{Style: styles.Title}, kitex.Text("Todo list")),
			gfx.View(gfx.ViewProps{Style: styles.NewRow},
				gfx.TextInput(gfx.TextInputProps{
					ID:              "new-task",
					AccessibleLabel: "New task",
					Placeholder:     "What needs doing?",
					Value:           draft(),
					Style:           styles.NewInput,
					OnChange:        setDraft,
					OnKeyDown: func(e *event.KeyEvent) {
						if e.MatchString("enter") {
							e.PreventDefault()
							add()
						}
					},
				}),
				gfx.Button(gfx.ButtonProps{ID: "add", Style: styles.Primary, OnPress: add}, kitex.Text("Add")),
			),
			gfx.View(gfx.ViewProps{Style: styles.Toolbar}, toolbar...),
			gfx.View(gfx.ViewProps{ID: "tasks", Style: styles.List}, rows...),
			gfx.View(gfx.ViewProps{Style: styles.Footer}, clear),
		),
	)
})

func main() {
	preview.Run("Todo list", 460, 540, App())
}
