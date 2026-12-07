package tutorial

import (
	"fmt"
	"strconv"

	"github.com/masterkeysrd/kite/flight"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kites"
	"github.com/masterkeysrd/kite/kitex"
)

//snippet:start learn-navigation

type (
	// TaskListRoute identifies the root task list screen.
	TaskListRoute struct{}
	// TaskDetailRoute identifies the detail screen for a specific task ID.
	TaskDetailRoute struct{ ID int }
)

// LearnNavigationDemo renders Step 6: list-to-detail stack navigation via flight.
var LearnNavigationDemo = kitex.FC("LearnNavigationDemo", func(_ kitex.NoProps) kitex.Node {
	store := kitex.UseMemo(func() *kites.Store[TaskBoard] {
		return kites.Create(defaultTasks())
	})

	return boardCtx.Provider(store,
		flight.Stack(flight.StackProps{
			InitialRoute: TaskListRoute{},
			RenderRoute: func(r flight.Route) kitex.Node {
				switch route := r.(type) {
				case TaskDetailRoute:
					return DetailScreen.Props(route)
				default:
					return ListScreen()
				}
			},
		}),
	)
})

// ListScreen displays all tasks and pushes TaskDetailRoute when a task is clicked.
var ListScreen = kitex.FC("ListScreen", func(_ kitex.NoProps) kitex.Node {
	nav := flight.UseNavigation()
	tasks := kites.UseContext(boardCtx, func(b TaskBoard) TaskBoard { return b })
	openCount, doneCount := tasks.Counts()

	return learnShell(
		"nav-list-summary",
		fmt.Sprintf("List · %d open", openCount),
		learnStyles.badgeMuted,
		gfx.View(gfx.ViewProps{ID: "nav-list-subtitle", Style: learnStyles.subtitle},
			kitex.Textf("Select a task to inspect (%d done):", doneCount),
		),
		gfx.View.Style(learnStyles.list,
			kitex.Map([]Task(tasks), func(item Task, _ int) kitex.Node {
				return TaskRow.Props(TaskRowProps{
					Key:     strconv.Itoa(item.ID),
					Task:    item,
					OnPress: func() { nav.Push(TaskDetailRoute{ID: item.ID}) },
				})
			}),
		),
	)
})

// DetailScreen shows a single task with Toggle status and Back controls.
var DetailScreen = kitex.FC("DetailScreen", func(route TaskDetailRoute) kitex.Node {
	nav := flight.UseNavigation()
	tasks := kites.UseContext(boardCtx, func(b TaskBoard) TaskBoard { return b })
	toggle := kites.Action(boardCtx.Store(), (*TaskBoard).Toggle)

	item, ok := tasks.ByID(route.ID)
	if !ok {
		return learnShell(
			"nav-detail-badge",
			"Detail Screen",
			learnStyles.badgeAccent,
			gfx.Button(gfx.ButtonProps{
				ID:      "detail-back-btn",
				Style:   learnStyles.secondaryBtn,
				OnPress: nav.Pop,
			}, kitex.Text("← Back")),
		)
	}

	status, statusColor := "Open", colorAccent
	if item.Done {
		status, statusColor = "Done", colorSuccessText
	}
	priority := "Normal"
	if item.Urgent {
		priority = "Urgent"
	}

	return learnShell(
		"nav-detail-badge",
		"Detail Screen",
		learnStyles.badgeAccent,
		gfx.View(gfx.ViewProps{ID: "detail-title", Style: learnStyles.detailTitle},
			kitex.Text(item.Title),
		),
		gfx.View(gfx.ViewProps{
			ID:    "detail-meta",
			Style: learnStyles.detailMeta.Color(statusColor),
		}, kitex.Text(priority+" · "+status)),
		gfx.View.Style(learnStyles.actionRow,
			gfx.Button(gfx.ButtonProps{
				ID:      "detail-toggle-btn",
				Style:   learnStyles.primaryBtn,
				OnPress: func() { toggle(route.ID) },
			}, kitex.Text("Toggle status")),
			gfx.Button(gfx.ButtonProps{
				ID:      "detail-back-btn",
				Style:   learnStyles.secondaryBtn,
				OnPress: nav.Pop,
			}, kitex.Text("← Back")),
		),
	)
})

//snippet:end
