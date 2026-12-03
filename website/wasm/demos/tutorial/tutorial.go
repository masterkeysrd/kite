package tutorial

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/masterkeysrd/kite/extras/flight"
	"github.com/masterkeysrd/kite/extras/form"
	"github.com/masterkeysrd/kite/extras/kites"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/wind"
	"github.com/masterkeysrd/kite/promise"
	"github.com/masterkeysrd/kite/style"
	"github.com/masterkeysrd/kite/website/wasm/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name: "learn-ui",
		Rows: 11,
		Node: LearnUIDemo,
	})
	demo.Register(demo.Spec{
		Name: "learn-interactive",
		Rows: 13,
		Node: LearnInteractiveDemo,
	})
	demo.Register(demo.Spec{
		Name:        "learn-form",
		Rows:        15,
		CursorBlink: true,
		Node:        LearnFormDemo,
	})
	demo.Register(demo.Spec{
		Name: "learn-state",
		Rows: 11,
		Node: LearnStateDemo,
	})
	demo.Register(demo.Spec{
		Name: "learn-async",
		Rows: 13,
		Node: LearnAsyncDemo,
	})
	demo.Register(demo.Spec{
		Name: "learn-navigation",
		Rows: 13,
		Node: LearnNavigationDemo,
	})
}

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

var learnStyles = func() struct {
	shell       style.Style
	headerRow   style.Style
	list        style.Style
	rowStatic   style.Style
	rowButton   style.Style
	input       style.Style
	checkboxRow style.Style
} {
	c := demo.Default.Colors
	rowHover := style.S().
		Background(c.AccentSoft).
		Foreground(style.Hex("#ffffff"))

	return struct {
		shell       style.Style
		headerRow   style.Style
		list        style.Style
		rowStatic   style.Style
		rowButton   style.Style
		input       style.Style
		checkboxRow style.Style
	}{
		shell: demo.Default.Card.Width(style.Percent(100)),
		headerRow: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			JustifyContent(style.JustifyBetween).
			Margin(0, 0, 1, 0),
		list: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Gap(0, 0),
		rowStatic: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			JustifyContent(style.JustifyBetween).
			Width(style.Percent(100)).
			Padding(0, 1).
			Background(c.Surface).
			Foreground(c.Text),
		rowButton: style.S().
			Border(style.EmptyBorder()).
			Width(style.Percent(100)).
			Padding(0, 1).
			Background(c.Surface).
			Foreground(c.Text).
			Reverse(false).
			TextAlign(style.TextAlignLeft).
			Hover(rowHover).
			Focus(rowHover).
			Active(style.S().Background(style.Hex("#1e4361")).Reverse(false)),
		input: demo.Default.Input.Width(style.Cells(22)),
		checkboxRow: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			Gap(0, 1).
			Foreground(c.Text),
	}
}()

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

func LearnShell(
	rightBadge string,
	badgeStyle style.Style,
	children ...kitex.Node,
) kitex.Node {
	header := kitex.Box.Style(
		learnStyles.headerRow,
		kitex.Span.Style(
			demo.Default.SectionLabel.Margin(0),
			kitex.Text("● TASK MANAGER"),
		),
		kitex.Span.Style(badgeStyle, kitex.Text(rightBadge)),
	)

	content := append([]kitex.Node{header}, children...)
	return kitex.Box.Style(
		demo.Default.Container,
		kitex.Box.Style(learnStyles.shell, content...),
	)
}

func LearnTaskRows(tasks taskBoard, filter string, onSelect func(int)) kitex.Node {
	var rows []kitex.Node
	for id, item := range tasks {
		if filter == "Open" && item.Done {
			continue
		}
		if filter == "Done" && !item.Done {
			continue
		}

		index := id
		rowStyle := learnStyles.rowButton
		if item.Done {
			rowStyle = rowStyle.Foreground(demo.Default.Colors.Success)
		} else if item.Urgent {
			rowStyle = rowStyle.Foreground(demo.Default.Colors.Warn)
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
		rows = append(rows, kitex.Box.Style(
			demo.Default.MutedText,
			kitex.Text("No matching tasks."),
		))
	}

	return kitex.Box.Style(learnStyles.list, rows...)
}

// Step 1: Static Task Manager UI
var LearnUIDemo = kitex.FC("LearnUIDemo", func(_ kitex.NoProps) kitex.Node {
	tasks := defaultTasks()
	openCount, doneCount := tasks.Counts()
	badge := fmt.Sprintf("%d open · %d done", openCount, doneCount)

	var rows []kitex.Node
	for i, item := range tasks {
		rowStyle := learnStyles.rowStatic
		if item.Done {
			rowStyle = rowStyle.Foreground(demo.Default.Colors.Success)
		} else if item.Urgent {
			rowStyle = rowStyle.Foreground(demo.Default.Colors.Warn)
		}

		rows = append(rows, kitex.Box(kitex.BoxProps{
			Key:   strconv.Itoa(i),
			Style: rowStyle,
		}, kitex.Text(taskRowText(item))))
	}

	return LearnShell(
		badge,
		demo.Default.MutedText,
		kitex.Box.Style(learnStyles.list, rows...),
	)
})

// Step 2: Interactive toggling & filters
var LearnInteractiveDemo = kitex.FC(
	"LearnInteractiveDemo",
	func(_ kitex.NoProps) kitex.Node {
		tasks, setTasks := kitex.UseState(defaultTasks())
		filter, setFilter := kitex.UseState("All")

		openCount, doneCount := tasks().Counts()
		badge := fmt.Sprintf("%d open · %d done", openCount, doneCount)

		filterBtn := func(name string) kitex.Node {
			s := demo.Default.Button
			if filter() == name {
				s = demo.Default.ActiveButton
			}
			return kitex.Button(kitex.ButtonProps{
				Style: s,
				OnPress: func() {
					setFilter(name)
				},
			}, kitex.Text(name))
		}

		return LearnShell(
			badge,
			demo.Default.MutedText,
			kitex.Box.Style(
				demo.Default.ButtonRow.Margin(0, 0, 1, 0),
				filterBtn("All"),
				filterBtn("Open"),
				filterBtn("Done"),
			),
			LearnTaskRows(tasks(), filter(), func(id int) {
				setTasks.Update(func(b taskBoard) taskBoard {
					return b.Toggled(id)
				})
			}),
		)
	},
)

// Step 3: Validated Add Task form (extras/form + kitex.Form)
var LearnFormDemo = kitex.FC("LearnFormDemo", func(_ kitex.NoProps) kitex.Node {
	tasks, setTasks := kitex.UseState(defaultTasks())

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
		f.Reset()
		return nil
	}

	openCount, doneCount := tasks().Counts()
	badge := fmt.Sprintf("%d open · %d done", openCount, doneCount)
	errMsg := f.State().Errors["title"]

	return LearnShell(
		badge,
		demo.Default.MutedText,
		kitex.Form(
			kitex.FormProps{
				Ref:      f.Ref,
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
				Style:       learnStyles.input,
			}),
			kitex.Label(
				kitex.LabelProps{Style: learnStyles.checkboxRow},
				kitex.Checkbox(kitex.CheckboxProps{Name: "urgent"}),
				kitex.Text("Urgent"),
			),
			kitex.Button(kitex.ButtonProps{
				Style: demo.Default.PrimaryButton,
			}, kitex.Text("Add")),
		),
		kitex.If(errMsg != "", func() kitex.Node {
			return kitex.Box.Style(
				demo.Default.StatusWarn.Margin(0, 0, 1, 0),
				kitex.Text(errMsg),
			)
		}),
		LearnTaskRows(tasks(), "All", func(id int) {
			setTasks.Update(func(b taskBoard) taskBoard {
				return b.Toggled(id)
			})
		}),
	)
})

// Step 4: Shared state via extras/kites
var learnBoardCtx = kites.NewContext(defaultTasks())

var LearnStateDemo = kitex.FC("LearnStateDemo", func(_ kitex.NoProps) kitex.Node {
	store := kitex.UseMemo(func() *kites.Store[taskBoard] {
		return kites.Create(defaultTasks())
	})

	return learnBoardCtx.Provider(
		store,
		kitex.Box.Style(
			demo.Default.Container,
			kitex.Box.Style(
				learnStyles.shell,
				LearnSharedHeader(),
				LearnSharedBody(),
			),
		),
	)
})

var LearnSharedHeader = kitex.FC("LearnSharedHeader", func(_ kitex.NoProps) kitex.Node {
	summary := kites.UseContext(learnBoardCtx, func(b taskBoard) string {
		openCount, doneCount := b.Counts()
		return fmt.Sprintf("%d open · %d done", openCount, doneCount)
	})

	return kitex.Box.Style(
		learnStyles.headerRow,
		kitex.Span.Style(
			demo.Default.SectionLabel.Margin(0),
			kitex.Text("● TASK MANAGER"),
		),
		kitex.Span.Style(demo.Default.StatusSuccess, kitex.Text(summary)),
	)
})

var LearnSharedBody = kitex.FC("LearnSharedBody", func(_ kitex.NoProps) kitex.Node {
	tasks := kites.UseContext(learnBoardCtx, func(b taskBoard) taskBoard {
		return b
	})
	toggle := kites.Action(learnBoardCtx.Store(), (*taskBoard).Toggle)

	return LearnTaskRows(tasks, "All", toggle)
})

// Step 5: Async data & refresh via extras/wind
var LearnAsyncDemo = kitex.FC("LearnAsyncDemo", func(_ kitex.NoProps) kitex.Node {
	client := kitex.UseMemo(func() *wind.Client {
		return wind.NewClient()
	})
	kitex.UseEffectCleanup(func() func() {
		return client.Close
	})

	return wind.Provider(
		wind.ProviderProps{Client: client},
		LearnAsyncBoard(),
	)
})

var LearnAsyncBoard = kitex.FC("LearnAsyncBoard", func(_ kitex.NoProps) kitex.Node {
	syncCount, setSyncCount := kitex.UseState(0)

	fetchTasks := func(ctx context.Context, _ string) (taskBoard, error) {
		timer := time.NewTimer(1000 * time.Millisecond)
		defer timer.Stop()

		select {
		case <-timer.C:
			setSyncCount.Update(func(n int) int { return n + 1 })
			return defaultTasks(), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	query := wind.Use("tasks", promise.WrapWithProps(fetchTasks))

	badge := fmt.Sprintf("Sync #%d", syncCount())
	badgeStyle := demo.Default.StatusSuccess
	if query.IsFetching || query.IsLoading {
		badge = "Syncing..."
		badgeStyle = demo.Default.StatusWarn
	}

	listNode := kitex.Box.Style(
		demo.Default.MutedText,
		kitex.Text("Loading tasks..."),
	)
	if len(query.Data) > 0 {
		listNode = LearnTaskRows(query.Data, "All", func(int) {})
	}

	return LearnShell(
		badge,
		badgeStyle,
		kitex.Box.Style(
			demo.Default.ButtonRow.Margin(0, 0, 1, 0),
			kitex.Button(kitex.ButtonProps{
				Style: demo.Default.PrimaryButton,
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

var LearnNavigationDemo = kitex.FC("LearnNavigationDemo", func(_ kitex.NoProps) kitex.Node {
	store := kitex.UseMemo(func() *kites.Store[taskBoard] {
		return kites.Create(defaultTasks())
	})

	return learnBoardCtx.Provider(
		store,
		flight.Stack(flight.StackProps{
			InitialRoute: taskListRoute{},
			RenderRoute: func(r flight.Route) kitex.Node {
				switch route := r.(type) {
				case taskDetailRoute:
					return LearnNavDetailScreen.Props(route)
				default:
					return LearnNavListScreen()
				}
			},
		}),
	)
})

var LearnNavListScreen = kitex.FC(
	"LearnNavListScreen",
	func(_ kitex.NoProps) kitex.Node {
		nav := flight.UseNavigation()
		tasks := kites.UseContext(learnBoardCtx, func(b taskBoard) taskBoard {
			return b
		})
		openCount, doneCount := tasks.Counts()

		return LearnShell(
			fmt.Sprintf("List · %d open", openCount),
			demo.Default.MutedText,
			kitex.Box.Style(
				demo.Default.MutedText.Margin(0, 0, 1, 0),
				kitex.Text(fmt.Sprintf("Select a task to inspect (%d done):", doneCount)),
			),
			LearnTaskRows(tasks, "All", func(id int) {
				nav.Push(taskDetailRoute{ID: id})
			}),
		)
	},
)

var LearnNavDetailScreen = kitex.FC(
	"LearnNavDetailScreen",
	func(route taskDetailRoute) kitex.Node {
		nav := flight.UseNavigation()
		tasks := kites.UseContext(learnBoardCtx, func(b taskBoard) taskBoard {
			return b
		})
		toggle := kites.Action(learnBoardCtx.Store(), (*taskBoard).Toggle)

		item := tasks[route.ID]
		status := "Open"
		statusColor := demo.Default.Colors.Accent
		if item.Done {
			status = "Done"
			statusColor = demo.Default.Colors.Success
		}

		priority := "Normal"
		if item.Urgent {
			priority = "Urgent"
		}

		return LearnShell(
			"Detail Screen",
			style.S().Foreground(demo.Default.Colors.Accent).Bold(true),
			kitex.Box.Style(
				style.S().Foreground(style.Hex("#ffffff")).Bold(true),
				kitex.Text(item.Title),
			),
			kitex.Box.Style(
				style.S().Foreground(statusColor).Margin(0, 0, 1, 0),
				kitex.Text(priority+" · "+status),
			),
			kitex.Box.Style(
				demo.Default.ButtonRow,
				kitex.Button(kitex.ButtonProps{
					Style: demo.Default.PrimaryButton,
					OnPress: func() {
						toggle(route.ID)
					},
				}, kitex.Text("Toggle status")),
				kitex.Button(kitex.ButtonProps{
					Style: demo.Default.Button,
					OnPress: func() {
						nav.Pop()
					},
				}, kitex.Text("← Back")),
			),
		)
	},
)
