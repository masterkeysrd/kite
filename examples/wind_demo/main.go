package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"time"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitexdt"
	"github.com/masterkeysrd/kite/extras/wind"
	"github.com/masterkeysrd/kite/extras/wind/winddt"
	"github.com/masterkeysrd/kite/promise"
	"github.com/masterkeysrd/kite/style"
)

var (
	podCardStyle = style.S().
			Width(style.Percent(90)).
			Margin(1, 0).
			Padding(1, 2).
			Border(style.SingleBorder()).
			Background(style.RGB(25, 35, 55))

	keyInfoStyle = style.S().Margin(0, 0, 1, 0)

	statusRowStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			Margin(0, 0, 1, 0)

	bgFetchTextStyle = style.S().Foreground(style.RGB(150, 150, 150))

	buttonsRowStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			Gap(2)

	restartBtnStyle = style.S().
			Background(style.RGB(200, 60, 60)).
			Foreground(color.White)

	refetchBtnStyle = style.S().
			Background(style.RGB(50, 120, 220)).
			Foreground(color.White)

	appContainerStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				AlignItems(style.AlignCenter).
				Width(style.Percent(100)).
				Height(style.Percent(100)).
				Padding(1, 2).
				Background(style.RGB(18, 18, 24))

	appHeaderStyle = style.S().
			Margin(0, 0, 1, 0).
			Foreground(style.RGB(240, 190, 90)).
			Bold(true).
			TextAlign(style.TextAlignCenter)
)

type PodKey struct {
	Namespace string
	ID        string
}

func fetchPodStatus(ctx context.Context, key PodKey) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(1 * time.Second):
		return fmt.Sprintf("Running (updated at %s)", time.Now().Format("15:04:05")), nil
	}
}

func restartPod(ctx context.Context, key PodKey) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(800 * time.Millisecond):
		return "Restarted", nil
	}
}

var PodStatusView = kitex.FC("PodStatusView", func(_ kitex.NoProps) kitex.Node {
	key := PodKey{Namespace: "prod", ID: "nginx-web-app"}

	query := wind.Use(key, promise.WrapWithProps(fetchPodStatus))

	mutation := wind.UseMutation(promise.WrapWithProps(restartPod), wind.MutationOptions[PodKey, string]{
		OnSuccess: func(res string, vars PodKey, ctx wind.MutationContext) {
			ctx.Client.InvalidateQueries(vars)
		},
	})

	statusText := "Unknown"
	textColor := style.RGB(150, 150, 150)

	if query.IsLoading {
		statusText = "Loading initial status..."
		textColor = style.RGB(240, 190, 90)
	} else if query.IsError {
		statusText = fmt.Sprintf("Error: %v", query.Error)
		textColor = style.RGB(220, 60, 60)
	} else if query.Data != "" {
		statusText = query.Data
		textColor = style.RGB(120, 220, 140)
	}

	bgStateText := ""
	if query.IsFetching && !query.IsLoading {
		bgStateText = " (Refetching in background...)"
	}

	mutationText := "Restart Pod"
	if mutation.IsPending {
		mutationText = "Restarting Pod..."
	}

	return kitex.Box.Style(
		podCardStyle,
		kitex.Box.Style(keyInfoStyle, kitex.Textf("🔑 Query Key: PodKey{Namespace: %q, ID: %q}", key.Namespace, key.ID)),

		kitex.Box.Style(
			statusRowStyle,
			kitex.Text("Current Status: "),
			kitex.Box.Style(
				style.S().
					Foreground(textColor).
					Bold(true),
				kitex.Text(statusText),
			),
			kitex.Box.Style(bgFetchTextStyle, kitex.Text(bgStateText)),
		),

		kitex.Box.Style(
			buttonsRowStyle,
			kitex.Button(kitex.ButtonProps{
				OnPress: func() {
					if !mutation.IsPending {
						mutation.Mutate(key)
					}
				},
				Style: restartBtnStyle,
			}, kitex.Textf(" 🔄 %s ", mutationText)),

			kitex.Button(kitex.ButtonProps{
				OnPress: func() {
					query.Refetch()
				},
				Style: refetchBtnStyle,
			}, kitex.Text(" 🔍 Manual Refetch ")),
		),
	)
})

var App = kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
	return kitex.Box.Style(
		appContainerStyle,
		kitex.Box.Style(appHeaderStyle, kitex.Text("💨 Kite Async Data Fetching Demo (extras/wind)")),

		PodStatusView(),
		demoutil.KitexExitBar(
			demoutil.H("Tab", "focus"),
			demoutil.H("q / Ctrl+C", "quit"),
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

	eng := engine.New(b, engine.Options{})
	client := wind.NewClient()
	defer client.Close()

	kitex.EnableDevMode = true
	container := element.Box().Style(style.S().Width(style.Percent(100)).Height(style.Percent(100)))
	eng.Mount(container)
	kitex.Render(wind.Provider(wind.ProviderProps{Client: client}, App()), container)

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q", "ctrl+c")
	defer cancel()

	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	kitexdt.Register(insp)
	winddt.Register(insp, client)

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
