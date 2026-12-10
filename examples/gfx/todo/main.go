package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

var quietButtonStyle = style.S().
	Padding(3, 8).
	FontSize(12).
	Color(demoutil.Muted).
	Border(style.BorderRounded(1, style.Transparent, 6)).
	FocusVisible(&demoutil.FocusRing).
	Hover(&demoutil.QuietHoverStyle).
	Media(demoutil.DarkQuery, style.S().Color(demoutil.DarkMuted))

// TodoAppStyle holds the styles of App.
type TodoAppStyle struct {
	Page, Card style.Style
}

var todoAppStyle = TodoAppStyle{
	Page: demoutil.PageStyle,
	Card: demoutil.PanelCardStyle.Height(style.Pct(100)),
}

// App is a todo list with filters, inline editing and bulk clearing.
var App = kitex.FC("TodoApp", func(kitex.NoProps) kitex.Node {
	s := todoAppStyle
	current, dispatch := kitex.UseReducer(reduce, initial())

	m := current()
	remaining, anyDone := m.counts()

	add := func(text string) {
		dispatch(action{Kind: "add", Text: text})
	}

	toggle := func(id int) {
		dispatch(action{Kind: "toggle", ID: id})
	}

	remove := func(id int) {
		dispatch(action{Kind: "remove", ID: id})
	}

	edit := func(id int) {
		dispatch(action{Kind: "edit", ID: id})
	}

	save := func(id int, text string) {
		dispatch(action{Kind: "save", ID: id, Text: text})
	}

	cancel := func() {
		dispatch(action{Kind: "cancel"})
	}

	clearDone := func() {
		dispatch(action{Kind: "clear-done"})
	}

	setFilter := func(id string) {
		dispatch(action{Kind: "filter", Text: id})
	}

	return gfx.View.Style(s.Page,
		gfx.View.Style(s.Card,
			Header.Props(HeaderProps{Eyebrow: "TASKS   /   TODAY", Title: "Todo list"}),
			NewTask.Props(NewTaskProps{OnAdd: add}),
			FilterBar.Props(FilterBarProps{
				Active:    m.Filter,
				Remaining: remaining,
				OnSelect:  setFilter,
			}),
			TaskList.Props(TaskListProps{
				Tasks:    m.visible(),
				Editing:  m.Editing,
				OnToggle: toggle,
				OnRemove: remove,
				OnEdit:   edit,
				OnSave:   save,
				OnCancel: cancel,
			}),
			Footer.Props(FooterProps{AnyDone: anyDone, OnClear: clearDone}),
		),
	)
})

// HeaderStyle holds the styles of Header.
type HeaderStyle struct {
	Eyebrow, Title style.Style
}

var headerStyle = HeaderStyle{
	Eyebrow: demoutil.EyebrowStyle,
	Title:   demoutil.TitleStyle,
}

// HeaderProps configures a Header.
type HeaderProps struct {
	Eyebrow string
	Title   string
}

// Header shows the small eyebrow line and the title of the list.
var Header = kitex.FC("Header", func(p HeaderProps) kitex.Node {
	s := headerStyle

	return kitex.Fragment(
		gfx.View.Style(s.Eyebrow,
			kitex.Text(p.Eyebrow),
		),
		gfx.View.Style(s.Title,
			kitex.Text(p.Title),
		),
	)
})

// NewTaskStyle holds the styles of NewTask.
type NewTaskStyle struct {
	Row, Input, Add style.Style
}

var newTaskStyle = NewTaskStyle{
	Row: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		ColumnGap(8).
		Margin(12, 0, 8, 0),
	Input: style.S().Flex(1, 1, style.Px(0)),
	Add:   demoutil.PrimaryButtonStyle,
}

// NewTaskProps configures a NewTask.
type NewTaskProps struct {
	OnAdd func(text string)
}

// NewTask is the input row that reports a finished draft through OnAdd.
var NewTask = kitex.FC("NewTask", func(p NewTaskProps) kitex.Node {
	s := newTaskStyle
	draft, setDraft := kitex.UseState("")

	add := func() {
		p.OnAdd(draft())
		setDraft("")
	}

	submitOnEnter := func(e *event.KeyEvent) {
		if e.MatchString("enter") {
			e.PreventDefault()
			add()
		}
	}

	return gfx.View.Style(s.Row,
		gfx.TextInput(gfx.TextInputProps{
			ID:              "new-task",
			AccessibleLabel: "New task",
			Placeholder:     "What needs doing?",
			Value:           draft(),
			Style:           s.Input,
			OnChange:        setDraft,
			OnKeyDown:       submitOnEnter,
		}),
		gfx.Button(gfx.ButtonProps{ID: "add", Style: s.Add, OnPress: add},
			kitex.Text("Add"),
		),
	)
})

// FilterBarStyle holds the styles of FilterBar.
type FilterBarStyle struct {
	Bar, Spacer, Left style.Style
}

var filterBarStyle = FilterBarStyle{
	Bar: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		ColumnGap(6).
		MarginBottom(8),
	Spacer: style.S().Flex(1, 1, style.Px(0)),
	Left:   demoutil.SubtitleStyle,
}

// FilterBarProps configures a FilterBar.
type FilterBarProps struct {
	Active    string
	Remaining int
	OnSelect  func(id string)
}

// FilterBar shows the filter buttons and how many tasks are left.
var FilterBar = kitex.FC("FilterBar", func(p FilterBarProps) kitex.Node {
	s := filterBarStyle

	noun := "items"
	if p.Remaining == 1 {
		noun = "item"
	}

	return gfx.View.Style(s.Bar,
		kitex.Map(filters, func(f filter, _ int) kitex.Node {
			return FilterButton.Props(FilterButtonProps{
				Key:      f.ID,
				Filter:   f,
				Active:   p.Active == f.ID,
				OnSelect: p.OnSelect,
			})
		}),
		gfx.View.Style(s.Spacer),
		gfx.View(gfx.ViewProps{ID: "left", Style: s.Left},
			kitex.Textf("%d %s left", p.Remaining, noun),
		),
	)
})

// FilterButtonStyle holds the styles of FilterButton.
type FilterButtonStyle struct {
	Button, Active style.Style
}

var filterButtonStyle = FilterButtonStyle{
	Button: style.S().
		Padding(4, 10).
		FontSize(13).
		Border(style.BorderRounded(1, demoutil.Line, 14)).
		FocusVisible(&demoutil.FocusRing).
		Hover(&demoutil.QuietHoverStyle).
		Media(demoutil.DarkQuery, style.S().
			Border(style.BorderRounded(1, demoutil.DarkLine, 14)).
			Color(demoutil.DarkText)),

	Active: style.S().
		Padding(4, 10).
		FontSize(13).
		Background(demoutil.Accent).
		Color(demoutil.White).
		Border(style.BorderRounded(1, demoutil.Accent, 14)).
		FocusVisible(&demoutil.FocusRing),
}

// FilterButtonProps configures a FilterButton.
type FilterButtonProps struct {
	Key      string
	Filter   filter
	Active   bool
	OnSelect func(id string)
}

// FilterButton is a pill button that selects one list filter.
var FilterButton = kitex.FC("FilterButton", func(p FilterButtonProps) kitex.Node {
	s := filterButtonStyle

	look := s.Button
	if p.Active {
		look = s.Active
	}

	selectFilter := func() {
		p.OnSelect(p.Filter.ID)
	}

	return gfx.Button(gfx.ButtonProps{
		ID:      "filter-" + p.Filter.ID,
		Style:   look,
		OnPress: selectFilter,
	},
		kitex.Text(p.Filter.Label),
	)
})

// TaskListStyle holds the styles of TaskList.
type TaskListStyle struct {
	List, Empty style.Style
}

var taskListStyle = TaskListStyle{
	List: style.S().
		Height(style.Px(210)).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden).
		ScrollbarY(true),
	Empty: style.S().Padding(14, 4).Color(demoutil.Muted),
}

// TaskListProps configures a TaskList.
type TaskListProps struct {
	Tasks    []task
	Editing  int
	OnToggle func(id int)
	OnRemove func(id int)
	OnEdit   func(id int)
	OnSave   func(id int, text string)
	OnCancel func()
}

// TaskList shows the visible tasks, or a note when there are none.
var TaskList = kitex.FC("TaskList", func(p TaskListProps) kitex.Node {
	s := taskListStyle

	return gfx.View(gfx.ViewProps{ID: "tasks", Style: s.List},
		kitex.If(len(p.Tasks) == 0, func() kitex.Node {
			return gfx.View(gfx.ViewProps{ID: "empty", Style: s.Empty},
				kitex.Text("Nothing here."),
			)
		}),
		kitex.Map(p.Tasks, func(t task, _ int) kitex.Node {
			return TaskRow.Props(TaskRowProps{
				Key:      strconv.Itoa(t.ID),
				Task:     t,
				Editing:  p.Editing == t.ID,
				OnToggle: p.OnToggle,
				OnRemove: p.OnRemove,
				OnEdit:   p.OnEdit,
				OnSave:   p.OnSave,
				OnCancel: p.OnCancel,
			})
		}),
	)
})

// TaskRowProps configures a TaskRow.
type TaskRowProps struct {
	Key      string
	Task     task
	Editing  bool
	OnToggle func(id int)
	OnRemove func(id int)
	OnEdit   func(id int)
	OnSave   func(id int, text string)
	OnCancel func()
}

// TaskRow shows one task, or an inline editor while it is being edited.
var TaskRow = kitex.FC("TaskRow", func(p TaskRowProps) kitex.Node {
	return kitex.IfElseFn(p.Editing,
		func() kitex.Node {
			return TaskEditor.Props(TaskEditorProps{
				Task:     p.Task,
				OnSave:   p.OnSave,
				OnCancel: p.OnCancel,
			})
		},
		func() kitex.Node {
			return TaskItem.Props(TaskItemProps{
				Task:     p.Task,
				OnToggle: p.OnToggle,
				OnEdit:   p.OnEdit,
				OnRemove: p.OnRemove,
			})
		},
	)
})

// TaskItemStyle holds the styles of TaskItem.
type TaskItemStyle struct {
	Row, Check, CheckOn, CheckMark style.Style
	Label, Done, Action            style.Style
}

var taskItemStyle = TaskItemStyle{
	Row: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		ColumnGap(10).
		Padding(6, 4),

	Check: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Width(style.Px(20)).
		Height(style.Px(20)).
		Padding(0).
		Background(demoutil.White).
		Border(style.BorderRounded(1.5, demoutil.DarkMuted, 6)).
		FocusVisible(&demoutil.FocusRing).
		Media(demoutil.DarkQuery, style.S().
			Background(demoutil.DarkSubtleBg).
			Border(style.BorderRounded(1.5, style.Hex("#475569"), 6))),

	CheckOn: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Width(style.Px(20)).
		Height(style.Px(20)).
		Padding(0).
		Background(demoutil.Accent).
		Border(style.BorderRounded(1.5, demoutil.Accent, 6)).
		FocusVisible(&demoutil.FocusRing),

	CheckMark: style.S().
		Width(style.Px(8)).
		Height(style.Px(8)).
		Background(demoutil.White).
		Border(style.BorderRounded(0, style.Transparent, 2)),

	Label: style.S().Flex(1, 1, style.Px(0)),
	Done:  style.S().Flex(1, 1, style.Px(0)).Color(demoutil.Muted),

	Action: quietButtonStyle,
}

// TaskItemProps configures a TaskItem.
type TaskItemProps struct {
	Task     task
	OnToggle func(id int)
	OnEdit   func(id int)
	OnRemove func(id int)
}

// TaskItem shows one task with its check box, label and actions.
var TaskItem = kitex.FC("TaskItem", func(p TaskItemProps) kitex.Node {
	s := taskItemStyle
	t := p.Task

	check, label := s.Check, s.Label
	if t.Done {
		check, label = s.CheckOn, s.Done
	}

	toggle := func() {
		p.OnToggle(t.ID)
	}

	edit := func() {
		p.OnEdit(t.ID)
	}

	remove := func() {
		p.OnRemove(t.ID)
	}

	return gfx.View(gfx.ViewProps{ID: taskID(t.ID, "row"), Style: s.Row},
		gfx.Button(gfx.ButtonProps{
			ID:              taskID(t.ID, "toggle"),
			Role:            "checkbox",
			AccessibleLabel: "Mark " + t.Text + " done",
			Style:           check,
			OnPress:         toggle,
		},
			kitex.If(t.Done, func() kitex.Node {
				return gfx.View.Style(s.CheckMark)
			}),
		),
		gfx.View(gfx.ViewProps{ID: taskID(t.ID, "label"), Style: label},
			kitex.Text(t.Text),
		),
		gfx.Button(gfx.ButtonProps{
			ID:              taskID(t.ID, "edit"),
			AccessibleLabel: "Edit " + t.Text,
			Style:           s.Action,
			OnPress:         edit,
		},
			kitex.Text("Edit"),
		),
		gfx.Button(gfx.ButtonProps{
			ID:              taskID(t.ID, "delete"),
			AccessibleLabel: "Delete " + t.Text,
			Style:           s.Action,
			OnPress:         remove,
		},
			kitex.Text("Delete"),
		),
	)
})

// TaskEditorStyle holds the styles of TaskEditor.
type TaskEditorStyle struct {
	Row, Input style.Style
}

var taskEditorStyle = TaskEditorStyle{
	Row: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		ColumnGap(10).
		Padding(6, 4),
	Input: style.S().Flex(1, 1, style.Px(0)),
}

// TaskEditorProps configures a TaskEditor.
type TaskEditorProps struct {
	Task     task
	OnSave   func(id int, text string)
	OnCancel func()
}

// TaskEditor edits the text of one task and reports the result once.
var TaskEditor = kitex.FC("TaskEditor", func(p TaskEditorProps) kitex.Node {
	s := taskEditorStyle
	t := p.Task
	draft, setDraft := kitex.UseState(t.Text)
	input := kitex.UseRef[*element.TextInputElement](nil)
	finished := kitex.UseRef(false)

	kitex.UseLayoutEffect(func() {
		if el := input.Current; el != nil {
			el.Focus()
			el.SetSelectionRange(0, len(t.Text))
		}
	}, t.ID)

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

	saveOnBlur := func(*event.FocusEvent) {
		finish(true)
	}

	finishOnKey := func(e *event.KeyEvent) {
		switch {
		case e.MatchString("enter"):
			e.PreventDefault()
			finish(true)
		case e.MatchString("escape"):
			e.PreventDefault()
			finish(false)
		}
	}

	return gfx.View(gfx.ViewProps{ID: taskID(t.ID, "row"), Style: s.Row},
		gfx.TextInput(gfx.TextInputProps{
			ID:              taskID(t.ID, "input"),
			Ref:             input,
			AccessibleLabel: "Edit task",
			Value:           t.Text,
			Style:           s.Input,
			OnChange:        setDraft,
			OnBlur:          saveOnBlur,
			OnKeyDown:       finishOnKey,
		}),
	)
})

// FooterStyle holds the styles of Footer.
type FooterStyle struct {
	Footer, ClearAll style.Style
}

var footerStyle = FooterStyle{
	Footer: style.S().
		Display(style.DisplayFlex).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignCenter).
		MarginTop(8),
	ClearAll: quietButtonStyle,
}

// FooterProps configures a Footer.
type FooterProps struct {
	AnyDone bool
	OnClear func()
}

// Footer offers to clear completed tasks.
var Footer = kitex.FC("Footer", func(p FooterProps) kitex.Node {
	s := footerStyle

	return gfx.View.Style(s.Footer,
		kitex.If(p.AnyDone, func() kitex.Node {
			return gfx.Button(gfx.ButtonProps{
				ID:      "clear-done",
				Style:   s.ClearAll,
				OnPress: p.OnClear,
			},
				kitex.Text("Clear completed"),
			)
		}),
	)
})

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

type filter struct{ ID, Label string }

var filters = []filter{
	{"all", "All"},
	{"active", "Active"},
	{"done", "Done"},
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

func taskID(id int, suffix string) string {
	return fmt.Sprintf("task-%d-%s", id, suffix)
}

func (m model) counts() (remaining int, anyDone bool) {
	for _, t := range m.Tasks {
		if t.Done {
			anyDone = true
		} else {
			remaining++
		}
	}
	return remaining, anyDone
}

func (m model) visible() []task {
	return slices.DeleteFunc(slices.Clone(m.Tasks), func(t task) bool {
		return m.Filter == "active" && t.Done || m.Filter == "done" && !t.Done
	})
}

func reduce(m model, a action) model {
	tasks := slices.Clone(m.Tasks)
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
		m.Tasks = without(tasks, a.ID)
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
			m.Tasks = without(tasks, a.ID)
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
		m.Tasks = slices.DeleteFunc(tasks, func(t task) bool { return t.Done })
	}
	return m
}

func without(tasks []task, id int) []task {
	return slices.DeleteFunc(tasks, func(t task) bool { return t.ID == id })
}

func main() {
	preview.Run("Todo list", 460, 540, App())
}
