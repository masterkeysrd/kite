package demoutil

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	kitelog "github.com/masterkeysrd/kite/core/log"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	el "github.com/masterkeysrd/kite/term/element"

	st "github.com/masterkeysrd/kite/term/style"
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

func ExitContext(parent context.Context, eng *term.Engine, keys ...string) (context.Context, context.CancelFunc) {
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

func hasHintKey(hints []Hint, key string) bool {
	for _, h := range hints {
		if strings.EqualFold(h.Key, key) {
			return true
		}
	}
	return false
}

func barHints(hints []Hint) []Hint {
	if len(hints) == 0 {
		hints = []Hint{H("Ctrl+C", "quit")}
	}
	out := make([]Hint, 0, len(hints)+2)
	out = append(out, hints...)
	if !hasHintKey(out, "F12") {
		out = append(out, H("F12", "devtools"))
	}
	if !hasHintKey(out, "Ctrl+D") {
		out = append(out, H("Ctrl+D", "x-ray"))
	}
	return out
}

var (
	barStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			FlexWrap(st.FlexWrapOn).
			Foreground(Muted).
			Gap(0, 1)

	barWrapStyle = st.S().
			Flex(0, 0).
			Background(HeaderBg).
			Padding(0, 1)

	keyStyle = st.S().
			Foreground(Amber).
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
		items = append(items, term.Box(term.BoxProps{}, term.Span.Style(keyStyle, kx.Text("["+h.Key+"]")), kx.Text(" "+h.Label)))
	}
	return term.Box.Style(barStyle, items...)
}

func KitexWithExitBar(app kx.Node, hints ...Hint) kx.Node {
	return term.Box.Style(shellStyle,
		term.Box.Style(contentStyle, app),
		term.Box.Style(barWrapStyle, KitexExitBar(hints...)),
	)
}
