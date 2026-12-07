package tutorial

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
)

//snippet:start learn-interactive

// TaskRowProps configures an interactive task row button.
type TaskRowProps struct {
	Key     string
	Task    Task
	OnPress func()
}

// TaskRow renders a focusable, clickable task item row.
var TaskRow = kitex.FC("TaskRow", func(p TaskRowProps) kitex.Node {
	return gfx.Button(gfx.ButtonProps{
		Key:             p.Key,
		ID:              fmt.Sprintf("task-row-%d", p.Task.ID),
		AccessibleLabel: taskRowAccessibleLabel(p.Task),
		Style:           learnStyles.rowButton,
		OnPress:         p.OnPress,
	}, taskRowContent(p.Task)...)
})

// FilterBarProps configures the All / Open / Done filter bar.
type FilterBarProps struct {
	Active   string
	OnSelect func(string)
}

// FilterBar renders the filter pill buttons.
var FilterBar = kitex.FC("FilterBar", func(p FilterBarProps) kitex.Node {
	return gfx.View.Style(learnStyles.filterRow,
		kitex.Map([]string{"All", "Open", "Done"}, func(name string, _ int) kitex.Node {
			btnStyle := learnStyles.filterBtn
			if p.Active == name {
				btnStyle = learnStyles.filterBtnActive
			}
			return gfx.Button(gfx.ButtonProps{
				Key:     name,
				ID:      "filter-" + strings.ToLower(name),
				Style:   btnStyle,
				OnPress: func() { p.OnSelect(name) },
			}, kitex.Text(name))
		}),
	)
})

// LearnInteractiveDemo renders Step 2: interactive task toggling and All/Open/Done filters.
var LearnInteractiveDemo = kitex.FC("LearnInteractiveDemo", func(_ kitex.NoProps) kitex.Node {
	tasks, setTasks := kitex.UseState(defaultTasks())
	filter, setFilter := kitex.UseState("All")

	openCount, doneCount := tasks().Counts()
	visible := filterTasks(tasks(), filter())

	return learnShell(
		"interactive-summary",
		fmt.Sprintf("%d open · %d done", openCount, doneCount),
		learnStyles.badgeMuted,
		FilterBar.Props(FilterBarProps{Active: filter(), OnSelect: setFilter}),
		taskListView(visible, func(id int) {
			setTasks.Update(func(b TaskBoard) TaskBoard {
				return toggleTask(b, id)
			})
		}),
	)
})

//snippet:end

func taskListView(tasks []Task, onToggle func(int)) kitex.Node {
	if len(tasks) == 0 {
		return gfx.View(gfx.ViewProps{ID: "task-empty", Style: learnStyles.emptyText},
			kitex.Text("No matching tasks."),
		)
	}
	return gfx.View.Style(learnStyles.list,
		kitex.Map(tasks, func(item Task, _ int) kitex.Node {
			return TaskRow.Props(TaskRowProps{
				Key:     strconv.Itoa(item.ID),
				Task:    item,
				OnPress: func() { onToggle(item.ID) },
			})
		}),
	)
}
