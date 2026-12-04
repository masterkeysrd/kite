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

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
)

type Styles struct {
	TimerBox        st.Style
	SectionHeader   st.Style
	ContentRow      st.Style
	SubscriptionBox st.Style
	AppContainer    st.Style
	AppTitle        st.Style
	AppDescription  st.Style
	ActionsPanel    st.Style
	BroadcastBtn    st.Style
	ToggleBtn       st.Style
}

var styles = Styles{
	TimerBox: st.S().
		Margin(0, 0, 1, 0).
		Padding(1, 1).
		Border(st.SingleBorder()).
		Background(st.RGB(30, 30, 40)),

	SectionHeader: st.S().
		Margin(0, 0, 1, 0).
		Bold(true),

	ContentRow: st.S().
		Margin(0, 0, 1, 0),

	SubscriptionBox: st.S().
		Margin(0, 0, 1, 0).
		Padding(1, 1).
		Border(st.SingleBorder()).
		Background(st.RGB(30, 40, 30)),

	AppContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(1, 2).
		Background(st.RGB(20, 20, 26)),

	AppTitle: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(90, 140, 255)).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	AppDescription: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(160, 160, 180)),

	ActionsPanel: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Margin(0, 0, 1, 0),

	BroadcastBtn: st.S().
		Margin(0, 1).
		Background(st.RGB(60, 120, 220)).
		Foreground(color.White),

	ToggleBtn: st.S().
		Margin(0, 1).
		Background(st.RGB(160, 80, 220)).
		Foreground(color.White),
}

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

var brokerContext = kx.CreateContext[*PubSub](nil)

var TimerComponent = kx.FC("TimerComponent", func(_ kx.NoProps) kx.Node {
	getSeconds, setSeconds := kx.UseState(0)
	getIsActive, setIsActive := kx.UseState(true)

	kx.UseEffectCleanup(func() func() {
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
	btnBg := st.RGB(220, 80, 80)
	if !getIsActive() {
		statusText = "PAUSED"
		btnText = " Resume Timer "
		btnBg = st.RGB(80, 180, 100)
	}

	return term.Box.Style(styles.TimerBox,
		term.Box.Style(styles.SectionHeader,
			kx.Text("⏳ 1. UseEffect Timer Demonstration"),
		),

		term.Box.Style(styles.ContentRow,
			kx.Textf(
				"Elapsed Time: %d seconds (%s)",
				getSeconds(), statusText,
			),
		),

		term.Button(term.ButtonProps{
			OnClick: func(e *event.MouseEvent) {
				setIsActive(!getIsActive())
			},
			Style: st.S().
				Background(btnBg).
				Foreground(color.White),
		}, kx.Text(btnText)),
	)
})

var Subscription = kx.FC("Subscription", func(_ kx.NoProps) kx.Node {
	broker := kx.UseContext(brokerContext)
	getMessage, setMessage := kx.UseState("No broadcasts received yet.")
	getMsgCount, setMsgCount := kx.UseState(0)

	kx.UseEffectCleanup(func() func() {
		unsub := broker.Subscribe(func(msg string) {
			setMessage(msg)
			setMsgCount(getMsgCount() + 1)
		})
		return unsub
	})

	return term.Box.Style(styles.SubscriptionBox,
		term.Box.Style(styles.SectionHeader,
			kx.Text("📢 2. UseEffect Subscription Demonstration"),
		),

		term.Box.Style(styles.ContentRow,
			kx.Textf("Last Broadcast: %s", getMessage()),
		),

		term.Box.Style(styles.ContentRow,
			kx.Textf("Total Messages Received: %d", getMsgCount()),
		),
	)
})

var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	broker := kx.UseMemo(func() *PubSub { return &PubSub{} })
	getShowSub, setShowSub := kx.UseState(true)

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

	return term.Box.Style(styles.AppContainer,
		term.Box.Style(styles.AppTitle,
			kx.Text("⚡ Kitex Effect Hooks & Lifecycle Demo ⚡"),
		),

		term.Box.Style(styles.AppDescription,
			kx.Text(
				"Click buttons (or Tab + Space) to broadcast, pause, or unmount effects.",
			),
		),

		term.Box.Style(styles.ActionsPanel,
			term.Button(term.ButtonProps{
				OnClick: handlePublish,
				Style:   styles.BroadcastBtn,
			}, kx.Text(" Broadcast Phrase ")),

			term.Button(term.ButtonProps{
				OnClick: func(e *event.MouseEvent) {
					setShowSub(!getShowSub())
				},
				Style: styles.ToggleBtn,
			}, kx.Text(func() string {
				if getShowSub() {
					return " Unmount Subscription Component "
				}
				return " Mount Subscription Component "
			}())),
		),

		TimerComponent(),

		brokerContext.Provider(broker, kx.If(getShowSub(), Subscription)),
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

	kx.EnableDevMode = true
	root := term.CreateRoot(eng)
	defer root.Unmount()
	root.Render(demoutil.KitexWithExitBar(App(),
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

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
