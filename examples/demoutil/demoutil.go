package demoutil

import (
	"context"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	kitelog "github.com/masterkeysrd/kite/core/log"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
	el "github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/engine"
	st "github.com/masterkeysrd/kite/ports/tui/style"
)

func SetupLogging() func() {
	cleanup, err := kitelog.InitFromEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return func() {
		if err := cleanup(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}
}

func ExitContext(parent context.Context, eng *engine.Engine, keys ...string) (context.Context, context.CancelFunc) {
	if len(keys) == 0 {
		keys = []string{"ctrl+c"}
	}
	ctx, cancel := context.WithCancel(parent)
	sub := eng.Document().AddEventListener(event.EventKeyDown, func(e event.Event) {
		if ke, ok := e.(*event.KeyEvent); ok && ke.MatchString(keys...) {
			cancel()
		}
	})
	return ctx, func() { sub.Cancel(); cancel() }
}

type Hint struct {
	Key   string
	Label string
}

func H(key, label string) Hint { return Hint{Key: key, Label: label} }

func barHints(hints []Hint) []Hint {
	if len(hints) == 0 {
		return []Hint{H("Ctrl+C", "quit")}
	}
	return hints
}

var (
	barStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			FlexWrap(st.FlexWrapOn).
			Gap(0, 1)

	barWrapStyle = st.S().
			Flex(0, 0).
			Padding(0, 2)

	keyStyle = st.S().
			Bold(true)

	shellStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			Width(st.Percent(100)).
			Height(st.Percent(100))

	contentStyle = st.S().
			Flex(1).
			MinHeight(st.Cells(0)).
			OverflowY(st.OverflowAuto).
			Width(st.Percent(100))
)

func ExitBar(hints ...Hint) *el.BoxElement {
	var items []any
	for _, h := range barHints(hints) {
		items = append(items, el.Box(el.Span(keyStyle, "["+h.Key+"]"), " "+h.Label))
	}
	return el.Box(barStyle, items)
}

func WithExitBar(app dom.Element, hints ...Hint) *el.BoxElement {
	return el.Box(shellStyle,
		el.Box(contentStyle, app),
		el.Box(barWrapStyle, ExitBar(hints...)),
	)
}

func KitexExitBar(hints ...Hint) kx.Node {
	var items []kx.Node
	for _, h := range barHints(hints) {
		items = append(items, tui.Box(tui.BoxProps{}, tui.Span.Style(keyStyle, kx.Text("["+h.Key+"]")), kx.Text(" "+h.Label)))
	}
	return tui.Box.Style(barStyle, items...)
}

func KitexWithExitBar(app kx.Node, hints ...Hint) kx.Node {
	return tui.Box.Style(shellStyle,
		tui.Box.Style(contentStyle, app),
		tui.Box.Style(barWrapStyle, KitexExitBar(hints...)),
	)
}
