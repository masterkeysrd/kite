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
	"github.com/masterkeysrd/kite/wind"
	"github.com/masterkeysrd/kite/wind/winddt"
)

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

var PodStatusView = kx.FC("PodStatusView", func(_ kx.NoProps) kx.Node {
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

	return demoutil.SectionCard("wind-pod-card",
		fmt.Sprintf("PodKey{Namespace: %q, ID: %q}", key.Namespace, key.ID),
		"wind.Use · UseMutation",
		term.Box.Style(demoutil.RowStyle,
			kx.Text("Current Status: "),
			term.Span.Style(st.S().Foreground(textColor).Bold(true), kx.Text(statusText)),
			term.Span.Style(st.S().Foreground(demoutil.Muted), kx.Text(bgStateText)),
		),
		term.Box.Style(demoutil.ToolbarStyle,
			term.Button(term.ButtonProps{
				Style: demoutil.BtnDangerStyle,
				OnPress: func() {
					if !mutation.IsPending {
						mutation.Mutate(key)
					}
				},
			}, kx.Textf(" %s ", mutationText)),
			term.Button(term.ButtonProps{
				Style: demoutil.BtnPrimaryStyle,
				OnPress: func() {
					query.Refetch()
				},
			}, kx.Text(" Manual Refetch ")),
		),
	)
})

var observe = kx.CreateContext[func(*wind.Client) func()](nil)

var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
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
		term.Box.Style(demoutil.PanelStyle,
			wind.Provider(wind.ProviderProps{Client: client}, PodStatusView()),
		),
	)
})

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
		return func() { winddt.UntrackClient(client) }
	}

	kx.EnableDevMode = true
	root := term.CreateRoot(eng)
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
