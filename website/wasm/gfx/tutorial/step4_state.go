package tutorial

import (
	"fmt"
	"strconv"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kites"
	"github.com/masterkeysrd/kite/kitex"
)

//snippet:start learn-state

var boardCtx = kites.NewContext(defaultTasks())

// StateHeader subscribes only to the open/done summary from boardCtx.
var StateHeader = kitex.FC("StateHeader", func(_ kitex.NoProps) kitex.Node {
	summary := kites.UseContext(boardCtx, func(b TaskBoard) string {
		open, done := b.Counts()
		return fmt.Sprintf("%d open · %d done", open, done)
	})

	return gfx.View.Style(learnStyles.header,
		gfx.View.Style(learnStyles.brand,
			gfx.View.Style(learnStyles.brandDot),
			gfx.Text.Style(learnStyles.eyebrow, kitex.Text("TASK MANAGER")),
		),
		gfx.Text(gfx.TextProps{ID: "state-summary", Style: learnStyles.badgeSuccess}, kitex.Text(summary)),
	)
})

// StateTaskList reads tasks from boardCtx and dispatches (*TaskBoard).Toggle.
var StateTaskList = kitex.FC("StateTaskList", func(_ kitex.NoProps) kitex.Node {
	tasks := kites.UseContext(boardCtx, func(b TaskBoard) TaskBoard { return b })
	toggle := kites.Action(boardCtx.Store(), (*TaskBoard).Toggle)

	return gfx.View.Style(learnStyles.list,
		kitex.Map([]Task(tasks), func(item Task, _ int) kitex.Node {
			return TaskRow.Props(TaskRowProps{
				Key:     strconv.Itoa(item.ID),
				Task:    item,
				OnPress: func() { toggle(item.ID) },
			})
		}),
	)
})

// LearnStateDemo renders Step 4: sibling components sharing state via kites.
var LearnStateDemo = kitex.FC("LearnStateDemo", func(_ kitex.NoProps) kitex.Node {
	store := kitex.UseMemo(func() *kites.Store[TaskBoard] {
		return kites.Create(defaultTasks())
	})

	return boardCtx.Provider(store,
		gfx.View.Style(learnStyles.page,
			gfx.View(gfx.ViewProps{ID: "task-card", Style: learnStyles.card},
				StateHeader(),
				StateTaskList(),
			),
		),
	)
})

//snippet:end
