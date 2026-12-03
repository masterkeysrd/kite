package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"math/rand"
	"os"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitexdt"
	"github.com/masterkeysrd/kite/style"
)

var (
	timerBoxStyle = style.S().
			Margin(0, 0, 1, 0).
			Padding(1, 1).
			Border(style.SingleBorder()).
			Background(style.RGB(30, 30, 40))

	sectionHeaderStyle = style.S().
				Margin(0, 0, 1, 0).
				Bold(true)

	contentRowStyle = style.S().Margin(0, 0, 1, 0)

	subscriptionBoxStyle = style.S().
				Margin(0, 0, 1, 0).
				Padding(1, 1).
				Border(style.SingleBorder()).
				Background(style.RGB(30, 40, 30))

	appContainerStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				Width(style.Percent(100)).
				Height(style.Percent(100)).
				Padding(1, 2).
				Background(style.RGB(20, 20, 26))

	appTitleStyle = style.S().
			Margin(0, 0, 1, 0).
			Foreground(style.RGB(90, 140, 255)).
			Bold(true).
			TextAlign(style.TextAlignCenter)

	appDescriptionStyle = style.S().
				Margin(0, 0, 1, 0).
				Foreground(style.RGB(160, 160, 180))

	actionsPanelStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				Margin(0, 0, 1, 0)

	broadcastBtnStyle = style.S().
				Margin(0, 1).
				Background(style.RGB(60, 120, 220)).
				Foreground(color.White)

	toggleBtnStyle = style.S().
			Margin(0, 1).
			Background(style.RGB(160, 80, 220)).
			Foreground(color.White)
)

// PubSub is a simple pub/sub subscription broker for demonstrating UseEffectCleanup.
type PubSub struct {
	mu   sync.Mutex
	subs map[int]func(string)
	next int
}

func (ps *PubSub) Subscribe(fn func(string)) func() {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.subs == nil {
		ps.subs = make(map[int]func(string))
	}
	idx := ps.next
	ps.next++
	ps.subs[idx] = fn
	return func() {
		ps.mu.Lock()
		defer ps.mu.Unlock()
		delete(ps.subs, idx)
	}
}

func (ps *PubSub) Publish(msg string) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for _, sub := range ps.subs {
		if sub != nil {
			sub(msg)
		}
	}
}

var brokerContext = kitex.CreateContext[*PubSub](nil)

// TimerComponent demonstrates UseEffectCleanup managing a background time ticker.
var TimerComponent = kitex.FC("TimerComponent", func(_ kitex.NoProps) kitex.Node {
	getSeconds, setSeconds := kitex.UseState(0)
	getIsActive, setIsActive := kitex.UseState(true)

	// Manage the ticker lifetime with UseEffectCleanup.
	// Only runs/stops when active state changes.
	kitex.UseEffectCleanup(func() func() {
		if !getIsActive() {
			return func() {}
		}
		ticker := time.NewTicker(time.Second)
		done := make(chan struct{})

		go func() {
			for {
				select {
				case <-ticker.C:
					setSeconds(getSeconds() + 1)
				case <-done:
					return
				}
			}
		}()

		return func() {
			ticker.Stop()
			close(done)
		}
	}, getIsActive())

	statusText := "RUNNING"
	btnText := " Pause Timer "
	btnBg := style.RGB(220, 80, 80)
	if !getIsActive() {
		statusText = "PAUSED"
		btnText = " Resume Timer "
		btnBg = style.RGB(80, 180, 100)
	}

	return kitex.Box.Style(
		timerBoxStyle,
		kitex.Box.Style(
			sectionHeaderStyle,
			kitex.Text("⏳ 1. UseEffect Timer Demonstration"),
		),

		kitex.Box.Style(
			contentRowStyle,
			kitex.Textf(
				"Elapsed Time: %d seconds (%s)",
				getSeconds(), statusText,
			),
		),

		kitex.Button(kitex.ButtonProps{
			OnClick: func(e *event.MouseEvent) {
				setIsActive(!getIsActive())
			},
			Style: style.S().
				Background(btnBg).
				Foreground(color.White),
		}, kitex.Text(btnText)),
	)
})

// Subscription demonstrates how to unsubscribe on unmount.
var Subscription = kitex.FC("Subscription", func(_ kitex.NoProps) kitex.Node {
	broker := kitex.UseContext(brokerContext)
	getMessage, setMessage := kitex.UseState("No broadcasts received yet.")
	getMsgCount, setMsgCount := kitex.UseState(0)

	// Set up subscription when component mounts, unsubscribe when it unmounts.
	kitex.UseEffectCleanup(func() func() {
		unsub := broker.Subscribe(func(msg string) {
			setMessage(msg)
			setMsgCount(getMsgCount() + 1)
		})
		return unsub
	})

	return kitex.Box.Style(
		subscriptionBoxStyle,
		kitex.Box.Style(
			sectionHeaderStyle,
			kitex.Text("📢 2. UseEffect Subscription Demonstration"),
		),

		kitex.Box.Style(
			contentRowStyle,
			kitex.Textf("Last Broadcast: %s", getMessage()),
		),

		kitex.Box.Style(
			contentRowStyle,
			kitex.Textf("Total Messages Received: %d", getMsgCount()),
		),
	)
})

// App is the root container and coordinates publishing.
var App = kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
	broker := kitex.UseMemo(func() *PubSub { return &PubSub{} })
	getShowSub, setShowSub := kitex.UseState(true)

	publishPhrases := []string{
		"Hello from the outer bounds of Kitex!",
		"Effects are working flawlessly in the event loop.",
		"Timers and subscriptions are running asynchronously.",
		"Zero engine changes were made for this effect system!",
		"Go-based Virtual DOM is responsive and reactive.",
	}

	handlePublish := func(e *event.MouseEvent) {
		phrase := publishPhrases[rand.Intn(len(publishPhrases))]
		broker.Publish(phrase)
	}

	return kitex.Box.Style(
		appContainerStyle,
		// Title
		kitex.Box.Style(
			appTitleStyle,
			kitex.Text("⚡ Kitex Effect Hooks & Lifecycle Demo ⚡"),
		),

		// Subtitle / Info
		kitex.Box.Style(
			appDescriptionStyle,
			kitex.Text(
				"Click buttons (or Tab + Space) to broadcast, pause, or unmount effects.",
			),
		),

		// Actions Panel
		kitex.Box.Style(
			actionsPanelStyle,
			kitex.Button(kitex.ButtonProps{
				OnClick: handlePublish,
				Style:   broadcastBtnStyle,
			}, kitex.Text(" Broadcast Phrase ")),

			kitex.Button(kitex.ButtonProps{
				OnClick: func(e *event.MouseEvent) {
					setShowSub(!getShowSub())
				},
				Style: toggleBtnStyle,
			}, kitex.Text(func() string {
				if getShowSub() {
					return " Unmount Subscription Component "
				}
				return " Mount Subscription Component "
			}())),
		),

		// Timer component always visible
		TimerComponent(),

		// Subscription component is toggleable
		brokerContext.Provider(broker, kitex.If(getShowSub(), Subscription)),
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

	kitex.EnableDevMode = true
	frame := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Percent(100)).
		Height(style.Percent(100))
	root := kitex.CreateRoot(eng)
	defer root.Unmount()
	root.Render(kitex.Box.Style(
		frame,
		kitex.Box.Style(style.S().Flex(1), App()),
		demoutil.KitexExitBar(
			demoutil.H("q / Ctrl+C", "quit"),
		),
	))

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q", "ctrl+c")
	defer cancel()

	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	kitexdt.Register(insp)

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
