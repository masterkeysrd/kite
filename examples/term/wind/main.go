package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/ui"
	"github.com/masterkeysrd/kite/wind"
	"github.com/masterkeysrd/kite/wind/winddt"
)

// AppStyle holds the styles of App.
type AppStyle struct {
	Panel st.Style
}

var appStyle = AppStyle{
	Panel: demoutil.PanelStyle,
}

// App provides a wind client to the pod status card.
var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	s := appStyle
	client := kx.UseMemo(wind.NewClient)
	track := kx.UseContext(observe)
	kx.UseEffectCleanup(func() func() {
		if track == nil {
			return client.Close
		}
		untrack := track(client)
		return func() {
			untrack()
			client.Close()
		}
	})

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix: "wind",
		Title:    "Kite Async Data Fetching Demo",
		Subtitle: "Cached queries, background refetches, and cache-invalidating mutations",
		Badge:    "KITE / WIND",
	},
		ui.Box.Style(s.Panel,
			wind.Provider(wind.ProviderProps{Client: client},
				PodStatusView(),
			),
		),
	)
})

// PodStatusViewStyle holds the styles of PodStatusView.
type PodStatusViewStyle struct {
	Status     st.Style
	Background st.Style
	Actions    st.Style
	Restart    st.Style
	Refetch    st.Style
}

var podStatusViewStyle = PodStatusViewStyle{
	Status:     demoutil.RowStyle,
	Background: st.S().Foreground(demoutil.Muted),
	Actions:    demoutil.ToolbarStyle,
	Restart:    demoutil.BtnDangerStyle,
	Refetch:    demoutil.BtnPrimaryStyle,
}

// PodStatusView shows a cached pod status with refetch and restart actions.
var PodStatusView = kx.FC("PodStatusView", func(_ kx.NoProps) kx.Node {
	s := podStatusViewStyle
	key := PodKey{
		Namespace: "prod",
		ID:        "nginx-web-app",
	}

	query := wind.Use(key, fetchPodStatus)

	options := wind.MutationOptions[PodKey, string]{
		OnSuccess: func(res string, vars PodKey, ctx wind.MutationContext) {
			ctx.Client.InvalidateQueries(vars)
		},
	}
	mutation := wind.UseMutation(restartPod, options)

	statusText := "Unknown"
	textColor := demoutil.Muted

	if query.IsLoading {
		statusText = "Loading initial status..."
		textColor = demoutil.Amber
	} else if query.IsError {
		statusText = fmt.Sprintf("Error: %v", query.Error)
		textColor = demoutil.Rose
	} else if query.Data != "" {
		statusText = query.Data
		textColor = demoutil.Mint
	}

	bgStateText := ""
	if query.IsFetching && !query.IsLoading {
		bgStateText = " (Refetching in background...)"
	}

	mutationText := "Restart Pod"
	if mutation.IsPending {
		mutationText = "Restarting Pod..."
	}

	restart := func() {
		if !mutation.IsPending {
			mutation.Mutate(key)
		}
	}

	return demoutil.SectionCard("wind-pod-card",
		fmt.Sprintf("PodKey{Namespace: %q, ID: %q}", key.Namespace, key.ID),
		"wind.Use · UseMutation",
		ui.Box.Style(s.Status,
			kx.Text("Current Status: "),
			ui.Span.Style(st.S().Foreground(textColor).Bold(true),
				kx.Text(statusText),
			),
			ui.Span.Style(s.Background,
				kx.Text(bgStateText),
			),
		),
		ui.Box.Style(s.Actions,
			ui.Button(ui.ButtonProps{
				Style:   s.Restart,
				OnPress: restart,
			},
				kx.Textf(" %s ", mutationText),
			),
			ui.Button(ui.ButtonProps{
				Style: s.Refetch,
				OnPress: func() {
					query.Refetch()
				},
			},
				kx.Text(" Manual Refetch "),
			),
		),
	)
})

var observe = kx.CreateContext[func(*wind.Client) func()](nil)

// PodKey identifies one pod in the wind cache.
type PodKey struct {
	Namespace string
	ID        string
}

type cancellation interface {
	Done() <-chan struct{}
	Err() error
}

func fetchPodStatus[C cancellation](ctx C, key PodKey) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(1 * time.Second):
		return fmt.Sprintf("Running (updated at %s)", time.Now().Format("15:04:05")), nil
	}
}

func restartPod[C cancellation](ctx C, key PodKey) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(800 * time.Millisecond):
		return "Restarted", nil
	}
}

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b)
	track := func(client *wind.Client) func() {
		winddt.TrackClient(client)
		return func() {
			winddt.UntrackClient(client)
		}
	}

	kx.EnableDevMode = true
	root := ui.CreateRoot(eng)
	defer root.Unmount()
	root.Render(demoutil.KitexWithExitBar(observe.Provider(track, App()),
		demoutil.H("Tab", "focus"),
		demoutil.H("Ctrl+Shift+C", "pick"),
		demoutil.H("q / Ctrl+C", "quit"),
	))

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q", "ctrl+c")
	defer cancel()

	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	kitexdt.Register(insp)
	winddt.Register(insp)

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
