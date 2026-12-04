package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"time"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	st "github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/x/wind"
	"github.com/masterkeysrd/kite/x/wind/winddt"
)

type Styles struct {
	PodCard      st.Style
	KeyInfo      st.Style
	StatusRow    st.Style
	BgFetchText  st.Style
	ButtonsRow   st.Style
	RestartBtn   st.Style
	RefetchBtn   st.Style
	AppContainer st.Style
	AppHeader    st.Style
}

var styles = Styles{
	PodCard: st.S().
		Width(st.Percent(90)).
		Margin(1, 0).
		Padding(1, 2).
		Border(st.SingleBorder()).
		Background(st.RGB(25, 35, 55)),

	KeyInfo: st.S().
		Margin(0, 0, 1, 0),

	StatusRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Margin(0, 0, 1, 0),

	BgFetchText: st.S().
		Foreground(st.RGB(150, 150, 150)),

	ButtonsRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Gap(2),

	RestartBtn: st.S().
		Background(st.RGB(200, 60, 60)).
		Foreground(color.White),

	RefetchBtn: st.S().
		Background(st.RGB(50, 120, 220)).
		Foreground(color.White),

	AppContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(1, 2).
		Background(st.RGB(18, 18, 24)),

	AppHeader: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(240, 190, 90)).
		Bold(true).
		TextAlign(st.TextAlignCenter),
}

func statusStyle(textColor color.Color) st.Style {
	return st.S().
		Foreground(textColor).
		Bold(true)
}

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
	textColor := st.RGB(150, 150, 150)

	if query.IsLoading {
		statusText = "Loading initial status..."
		textColor = st.RGB(240, 190, 90)
	} else if query.IsError {
		statusText = fmt.Sprintf("Error: %v", query.Error)
		textColor = st.RGB(220, 60, 60)
	} else if query.Data != "" {
		statusText = query.Data
		textColor = st.RGB(120, 220, 140)
	}

	bgStateText := ""
	if query.IsFetching && !query.IsLoading {
		bgStateText = " (Refetching in background...)"
	}

	mutationText := "Restart Pod"
	if mutation.IsPending {
		mutationText = "Restarting Pod..."
	}

	return tui.Box.Style(styles.PodCard,
		tui.Box.Style(styles.KeyInfo,
			kx.Textf(
				"🔑 Query Key: PodKey{Namespace: %q, ID: %q}",
				key.Namespace, key.ID,
			),
		),

		tui.Box.Style(styles.StatusRow,
			kx.Text("Current Status: "),
			tui.Box.Style(statusStyle(textColor),
				kx.Text(statusText),
			),
			tui.Box.Style(styles.BgFetchText, kx.Text(bgStateText)),
		),

		tui.Box.Style(styles.ButtonsRow,
			tui.Button(tui.ButtonProps{
				Style: styles.RestartBtn,
				OnPress: func() {
					if !mutation.IsPending {
						mutation.Mutate(key)
					}
				},
			}, kx.Textf(" 🔄 %s ", mutationText)),

			tui.Button(tui.ButtonProps{
				Style: styles.RefetchBtn,
				OnPress: func() {
					query.Refetch()
				},
			}, kx.Text(" 🔍 Manual Refetch ")),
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

	return tui.Box.Style(styles.AppContainer,
		tui.Box.Style(styles.AppHeader,
			kx.Text("💨 Kite Async Data Fetching Demo (extras/wind)"),
		),

		wind.Provider(wind.ProviderProps{Client: client}, PodStatusView()),
	)
})

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := tui.New(b)
	track := func(client *wind.Client) func() {
		winddt.TrackClient(client)
		return func() { winddt.UntrackClient(client) }
	}

	kx.EnableDevMode = true
	root := tui.CreateRoot(eng)
	defer root.Unmount()
	root.Render(demoutil.KitexWithExitBar(observe.Provider(track, App()),
		demoutil.H("Tab", "focus"),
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
