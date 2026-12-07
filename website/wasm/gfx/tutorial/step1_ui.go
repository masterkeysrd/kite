package tutorial

import (
	"fmt"
	"strconv"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
)

//snippet:start learn-ui

// LearnUIDemo renders Step 1: a static Task Manager card using gfx.View and
// kitex.Map with stable keys, an urgent badge, and a done indicator.
var LearnUIDemo = kitex.FC("LearnUIDemo", func(_ kitex.NoProps) kitex.Node {
	tasks := defaultTasks()
	openCount, doneCount := tasks.Counts()

	return learnShell(
		"ui-summary",
		fmt.Sprintf("%d open · %d done", openCount, doneCount),
		learnStyles.badgeMuted,
		gfx.View.Style(learnStyles.list,
			kitex.Map([]Task(tasks), func(item Task, _ int) kitex.Node {
				return gfx.View(gfx.ViewProps{
					Key:   strconv.Itoa(item.ID),
					ID:    fmt.Sprintf("ui-task-%d", item.ID),
					Style: learnStyles.rowStatic,
				}, taskRowContent(item)...)
			}),
		),
	)
})

//snippet:end
