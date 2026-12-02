//go:build js && wasm

package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/masterkeysrd/kite"
	"github.com/masterkeysrd/kite/extras/flight"
	"github.com/masterkeysrd/kite/extras/form"
	"github.com/masterkeysrd/kite/extras/kites"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/wind"
	"github.com/masterkeysrd/kite/promise"
	"github.com/masterkeysrd/kite/style"
)

type taskItem struct {
	Title  string `form:"title"`
	Urgent bool   `form:"urgent"`
	Done   bool   `form:"-"`
}

type taskBoard []taskItem

func defaultTasks() taskBoard {
	return taskBoard{
		{Title: "Learn Kite"},
		{Title: "Ship the guide", Urgent: true},
		{Title: "Review notes", Done: true},
	}
}

func (b *taskBoard) Toggle(id int) {
	next := slices.Clone(*b)
	next[id].Done = !next[id].Done
	*b = next
}

func (b taskBoard) Toggled(id int) taskBoard {
	next := slices.Clone(b)
	next[id].Done = !next[id].Done
	return next
}

func (b taskBoard) Counts() (openCount, doneCount int) {
	for _, item := range b {
		if item.Done {
			doneCount++
		} else {
			openCount++
		}
	}
	return openCount, doneCount
}

var (
	learnShellStyle = style.S().
			Width(style.Percent(100)).
			Border(style.SingleBorder().Color(colorBorder)).
			Background(colorCardBg).
			Padding(1, 2)

	learnHeaderRowStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				JustifyContent(style.JustifyBetween).
				Margin(0, 0, 1, 0)

	learnListStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Gap(0, 0)

	learnRowStaticStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				JustifyContent(style.JustifyBetween).
				Width(style.Percent(100)).
				Padding(0, 1).
				Background(colorSurfaceBg).
				Foreground(colorText)

	learnRowButtonStyle = style.S().
				Border(style.EmptyBorder()).
				Width(style.Percent(100)).
				Padding(0, 1).
				Background(colorSurfaceBg).
				Foreground(colorText).
				Reverse(false).
				TextAlign(style.TextAlignLeft).
				Hover(style.S().
					Background(colorAccentSoft).
					Foreground(style.Hex("#ffffff"))).
				Focus(style.S().
					Background(colorAccentSoft).
					Foreground(style.Hex("#ffffff"))).
				Active(style.S().
					Background(style.Hex("#1e4361")).
					Reverse(false))

	learnCompactBtnStyle = style.S().
				Border(style.SingleBorder().Color(colorBorder)).
				Padding(0, 1).
				Background(colorSurfaceBg).
				Foreground(colorText).
				Reverse(false).
				Hover(buttonHoverStyle).
				Focus(buttonHoverStyle).
				Active(style.S().
					Border(style.SingleBorder().Color(colorAccent)).
					Background(style.Hex("#1e4361")).
					Reverse(false))

	learnCompactActiveBtnStyle = style.S().
					Border(style.SingleBorder().Color(colorAccent)).
					Padding(0, 1).
					Background(colorAccentSoft).
					Foreground(style.Hex("#ffffff")).
					Bold(true).
					Reverse(false).
					Hover(buttonHoverStyle).
					Focus(buttonHoverStyle).
					Active(style.S().
						Border(style.SingleBorder().Color(colorAccent)).
						Background(style.Hex("#1e4361")).
						Reverse(false))

	learnInputStyle = style.S().
			Width(style.Cells(24)).
			Border(style.SingleBorder().Color(colorBorder)).
			Background(colorCanvasBg).
			Foreground(colorText).
			Focus(style.S().
				Border(style.SingleBorder().Color(colorAccent)))
)

func taskRowText(item taskItem) string {
	mark := "[ ]"
	if item.Done {
		mark = "[x]"
	}
	line := mark + " " + item.Title
	if item.Urgent {
		line += "  ! Urgent"
	}
	return line
}

func learnShell(rightBadge string, badgeStyle style.Style, children ...kitex.Node) kitex.Node {
	header := kitex.Box.Style(
		learnHeaderRowStyle,
		kitex.Span.Style(sectionLabelStyle.Margin(0), kitex.Text("● TASK MANAGER")),
		kitex.Span.Style(badgeStyle, kitex.Text(rightBadge)),
	)

	content := append([]kitex.Node{header}, children...)
	return kitex.Box.Style(
		demoContainerStyle,
		kitex.Box.Style(learnShellStyle, content...),
	)
}

func learnTaskRows(tasks taskBoard, filter string, onSelect func(int)) kitex.Node {
	var rows []kitex.Node
	for id, item := range tasks {
		if filter == "Open" && item.Done {
			continue
		}
		if filter == "Done" && !item.Done {
			continue
		}

		index := id
		rowStyle := learnRowButtonStyle
		if item.Done {
			rowStyle = rowStyle.Foreground(colorSuccess)
		} else if item.Urgent {
			rowStyle = rowStyle.Foreground(colorWarn)
		}

		rows = append(rows, kitex.Button(kitex.ButtonProps{
			Key:   strconv.Itoa(index),
			Style: rowStyle,
			OnPress: func() {
				onSelect(index)
			},
		}, kitex.Text(taskRowText(item))))
	}

	if len(rows) == 0 {
		rows = append(rows, kitex.Box.Style(mutedTextStyle, kitex.Text("No matching tasks.")))
	}

	return kitex.Box.Style(learnListStyle, rows...)
}

// Step 1: Static Task Manager UI
var learnUIDemo = kitex.FC("LearnUIDemo", func(_ kitex.NoProps) kitex.Node {
	tasks := defaultTasks()
	openCount, doneCount := tasks.Counts()
	badge := fmt.Sprintf("%d open · %d done", openCount, doneCount)

	var rows []kitex.Node
	for i, item := range tasks {
		rowStyle := learnRowStaticStyle
		if item.Done {
			rowStyle = rowStyle.Foreground(colorSuccess)
		} else if item.Urgent {
			rowStyle = rowStyle.Foreground(colorWarn)
		}

		rows = append(rows, kitex.Box(kitex.BoxProps{
			Key:   strconv.Itoa(i),
			Style: rowStyle,
		}, kitex.Text(taskRowText(item))))
	}

	return learnShell(
		badge,
		mutedTextStyle,
		kitex.Box.Style(learnListStyle, rows...),
	)
})

// Step 2: Interactive toggling & filters
var learnInteractiveDemo = kitex.FC("LearnInteractiveDemo", func(_ kitex.NoProps) kitex.Node {
	tasks, setTasks := kitex.UseState(defaultTasks())
	filter, setFilter := kitex.UseState("All")

	openCount, doneCount := tasks().Counts()
	badge := fmt.Sprintf("%d open · %d done", openCount, doneCount)

	filterBtn := func(name string) kitex.Node {
		s := learnCompactBtnStyle
		if filter() == name {
			s = learnCompactActiveBtnStyle
		}
		return kitex.Button(kitex.ButtonProps{
			Style: s,
			OnPress: func() {
				setFilter(name)
			},
		}, kitex.Text(name))
	}

	return learnShell(
		badge,
		mutedTextStyle,
		kitex.Box.Style(
			buttonRowStyle.Margin(0, 0, 1, 0),
			filterBtn("All"),
			filterBtn("Open"),
			filterBtn("Done"),
		),
		learnTaskRows(tasks(), filter(), func(id int) {
			setTasks.Update(func(b taskBoard) taskBoard {
				return b.Toggled(id)
			})
		}),
	)
})

// Step 3: Validated Add Task form (extras/form + kitex.Form)
var learnFormDemo = kitex.FC("LearnFormDemo", func(_ kitex.NoProps) kitex.Node {
	tasks, setTasks := kitex.UseState(defaultTasks())
	draftKey, setDraftKey := kitex.UseState(0)

	f := form.Use(form.Options[taskItem]{
		Validate: func(v taskItem) map[string]string {
			if strings.TrimSpace(v.Title) == "" {
				return map[string]string{"title": "Enter a task title first."}
			}
			return nil
		},
	})

	saveTask := func(v taskItem) error {
		v.Title = strings.TrimSpace(v.Title)
		setTasks.Update(func(b taskBoard) taskBoard {
			return append(slices.Clone(b), v)
		})
		setDraftKey.Update(func(n int) int { return n + 1 })
		return nil
	}

	openCount, doneCount := tasks().Counts()
	badge := fmt.Sprintf("%d open · %d done", openCount, doneCount)

	statusNode := kitex.Span.Style(mutedTextStyle, kitex.Text("Add a task or click any row."))
	if errMsg := f.State().Errors["title"]; errMsg != "" {
		statusNode = kitex.Span.Style(style.S().Foreground(colorWarn).Bold(true), kitex.Text(errMsg))
	}

	return learnShell(
		badge,
		mutedTextStyle,
		kitex.Form(
			kitex.FormProps{
				Key:      strconv.Itoa(draftKey()),
				OnSubmit: f.HandleSubmit(saveTask),
				Style: style.S().
					Display(style.DisplayFlex).
					FlexDirection(style.FlexRow).
					AlignItems(style.AlignCenter).
					Gap(0, 1).
					Margin(0, 0, 1, 0),
			},
			kitex.Input(kitex.InputProps{
				Name:        "title",
				Placeholder: "New task title",
				Style:       learnInputStyle,
			}),
			kitex.Checkbox(kitex.CheckboxProps{Name: "urgent"}),
			kitex.Button(kitex.ButtonProps{
				Style: primaryButtonStyle,
			}, kitex.Text("Add")),
		),
		kitex.Box.Style(style.S().Margin(0, 0, 1, 0), statusNode),
		learnTaskRows(tasks(), "All", func(id int) {
			setTasks.Update(func(b taskBoard) taskBoard {
				return b.Toggled(id)
			})
		}),
	)
})

// Step 4: Shared state via extras/kites
var learnBoardCtx = kites.NewContext(defaultTasks())

var learnSharedHeader = kitex.FC("LearnSharedHeader", func(_ kitex.NoProps) kitex.Node {
	summary := kites.UseContext(learnBoardCtx, func(b taskBoard) string {
		openCount, doneCount := b.Counts()
		return fmt.Sprintf("%d open · %d done", openCount, doneCount)
	})

	return kitex.Box.Style(
		learnHeaderRowStyle,
		kitex.Span.Style(sectionLabelStyle.Margin(0), kitex.Text("● TASK MANAGER")),
		kitex.Span.Style(style.S().Foreground(colorSuccess).Bold(true), kitex.Text(summary)),
	)
})

var learnSharedBody = kitex.FC("LearnSharedBody", func(_ kitex.NoProps) kitex.Node {
	tasks := kites.UseContext(learnBoardCtx, func(b taskBoard) taskBoard {
		return b
	})
	toggle := kites.Action(learnBoardCtx.Store(), (*taskBoard).Toggle)

	return learnTaskRows(tasks, "All", toggle)
})

// Step 5: Async data & refresh via extras/wind
var learnAsyncBoard = kitex.FC("LearnAsyncBoard", func(_ kitex.NoProps) kitex.Node {
	syncCount, setSyncCount := kitex.UseState(0)

	query := wind.Use("tasks", func(ctx context.Context, _ string) *promise.Promise[taskBoard] {
		return promise.New(func(pctx context.Context) (taskBoard, error) {
			timer := time.NewTimer(160 * time.Millisecond)
			defer timer.Stop()

			select {
			case <-timer.C:
				setSyncCount.Update(func(n int) int { return n + 1 })
				return defaultTasks(), nil
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-pctx.Done():
				return nil, pctx.Err()
			}
		})
	})

	badge := fmt.Sprintf("Sync #%d", syncCount())
	badgeStyle := style.S().Foreground(colorSuccess).Bold(true)
	if query.IsFetching || query.IsLoading {
		badge = "Syncing..."
		badgeStyle = style.S().Foreground(colorWarn).Bold(true)
	}

	var listNode kitex.Node = kitex.Box.Style(mutedTextStyle, kitex.Text("Loading tasks..."))
	if len(query.Data) > 0 {
		listNode = learnTaskRows(query.Data, "All", func(int) {})
	}

	return learnShell(
		badge,
		badgeStyle,
		kitex.Box.Style(
			buttonRowStyle.Margin(0, 0, 1, 0),
			kitex.Button(kitex.ButtonProps{
				Style: primaryButtonStyle,
				OnPress: func() {
					query.Refetch()
				},
			}, kitex.Text("Refresh")),
		),
		listNode,
	)
})

// Step 6: Multi-screen navigation via extras/flight
type (
	taskListRoute   struct{}
	taskDetailRoute struct{ ID int }
)

var learnNavListScreen = kitex.FC("LearnNavListScreen", func(_ kitex.NoProps) kitex.Node {
	nav := flight.UseNavigation()
	tasks := kites.UseContext(learnBoardCtx, func(b taskBoard) taskBoard {
		return b
	})
	openCount, doneCount := tasks.Counts()

	return learnShell(
		fmt.Sprintf("List · %d open", openCount),
		mutedTextStyle,
		kitex.Box.Style(
			style.S().Margin(0, 0, 1, 0).Foreground(colorMuted),
			kitex.Text(fmt.Sprintf("Select a task to inspect (%d done):", doneCount)),
		),
		learnTaskRows(tasks, "All", func(id int) {
			nav.Push(taskDetailRoute{ID: id})
		}),
	)
})

var learnNavDetailScreen = kitex.FC("LearnNavDetailScreen", func(route taskDetailRoute) kitex.Node {
	nav := flight.UseNavigation()
	tasks := kites.UseContext(learnBoardCtx, func(b taskBoard) taskBoard {
		return b
	})
	toggle := kites.Action(learnBoardCtx.Store(), (*taskBoard).Toggle)

	item := tasks[route.ID]
	status := "Open"
	statusColor := colorAccent
	if item.Done {
		status = "Done"
		statusColor = colorSuccess
	}

	priority := "Normal"
	if item.Urgent {
		priority = "Urgent"
	}

	return learnShell(
		"Detail Screen",
		style.S().Foreground(colorAccent).Bold(true),
		kitex.Box.Style(style.S().Foreground(style.Hex("#ffffff")).Bold(true), kitex.Text(item.Title)),
		kitex.Box.Style(
			style.S().Foreground(statusColor).Margin(0, 0, 1, 0),
			kitex.Text(priority+" · "+status),
		),
		kitex.Box.Style(
			buttonRowStyle,
			kitex.Button(kitex.ButtonProps{
				Style: primaryButtonStyle,
				OnPress: func() {
					toggle(route.ID)
				},
			}, kitex.Text("Toggle status")),
			kitex.Button(kitex.ButtonProps{
				Style: learnCompactBtnStyle,
				OnPress: func() {
					nav.Pop()
				},
			}, kitex.Text("← Back")),
		),
	)
})

func learnDemo(app *kite.Engine, name string) kitex.Node {
	switch name {
	case "learn-ui":
		return learnUIDemo()
	case "learn-interactive":
		return learnInteractiveDemo()
	case "learn-form":
		return learnFormDemo()
	case "learn-state":
		store := kites.Create(defaultTasks())
		return learnBoardCtx.Provider(
			store,
			kitex.Box.Style(
				demoContainerStyle,
				kitex.Box.Style(
					learnShellStyle,
					learnSharedHeader(),
					learnSharedBody(),
				),
			),
		)
	case "learn-async":
		client := wind.NewClient()
		app.OnStop(client.Close)
		return wind.Provider(
			wind.ProviderProps{Client: client},
			learnAsyncBoard(),
		)
	case "learn-navigation":
		store := kites.Create(defaultTasks())
		return learnBoardCtx.Provider(
			store,
			flight.Stack(flight.StackProps{
				InitialRoute: taskListRoute{},
				RenderRoute: func(r flight.Route) kitex.Node {
					switch route := r.(type) {
					case taskDetailRoute:
						return learnNavDetailScreen.Props(route)
					default:
						return learnNavListScreen()
					}
				},
			}),
		)
	default:
		return nil
	}
}
