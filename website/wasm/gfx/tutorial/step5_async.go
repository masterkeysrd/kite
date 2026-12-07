package tutorial

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/wind"
)

const asyncFetchDelay = 250 * time.Millisecond

//snippet:start learn-async

// AsyncBoard loads tasks through Wind's query cache and supports manual refresh.
var AsyncBoard = kitex.FC("AsyncBoard", func(_ kitex.NoProps) kitex.Node {
	syncCount, setSyncCount := kitex.UseState(0)

	fetchTasks := func(ctx context.Context, _ string) (TaskBoard, error) {
		timer := time.NewTimer(asyncFetchDelay)
		defer timer.Stop()

		select {
		case <-timer.C:
			setSyncCount.Update(func(n int) int { return n + 1 })
			return defaultTasks(), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	query := wind.Use("tasks", fetchTasks)

	badge, badgeStyle := fmt.Sprintf("Sync #%d", syncCount()), learnStyles.badgeSuccess
	if query.IsFetching || query.IsLoading {
		badge, badgeStyle = "Syncing...", learnStyles.badgeWarn
	} else if query.IsError {
		badge, badgeStyle = "Sync failed", learnStyles.badgeWarn
	}

	var body kitex.Node
	switch {
	case query.IsLoading:
		body = gfx.View(gfx.ViewProps{ID: "async-loading", Style: learnStyles.emptyText},
			kitex.Text("Loading tasks..."),
		)
	case query.IsError:
		body = gfx.View(gfx.ViewProps{ID: "async-error", Style: learnStyles.errorText},
			kitex.Text(query.Error.Error()),
		)
	default:
		body = gfx.View.Style(learnStyles.list,
			kitex.Map([]Task(query.Data), func(item Task, _ int) kitex.Node {
				return TaskRow.Props(TaskRowProps{
					Key:  strconv.Itoa(item.ID),
					Task: item,
				})
			}),
		)
	}

	return learnShell(
		"async-status",
		badge,
		badgeStyle,
		gfx.View.Style(learnStyles.filterRow,
			gfx.Button(gfx.ButtonProps{
				ID:      "async-refresh-btn",
				Style:   learnStyles.primaryBtn,
				OnPress: query.Refetch,
			}, kitex.Text("Refresh")),
		),
		body,
	)
})

//snippet:end

// LearnAsyncDemo renders Step 5: async query loading and refresh via wind.
var LearnAsyncDemo = kitex.FC("LearnAsyncDemo", func(_ kitex.NoProps) kitex.Node {
	client := kitex.UseMemo(func() *wind.Client {
		return wind.NewClient()
	})
	kitex.UseEffectCleanup(func() func() {
		return client.Close
	})

	return wind.Provider(
		wind.ProviderProps{Client: client},
		AsyncBoard(),
	)
})
