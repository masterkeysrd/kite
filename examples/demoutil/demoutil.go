package demoutil

import (
	"context"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/extras/kitex"
	kitelog "github.com/masterkeysrd/kite/log"
	"github.com/masterkeysrd/kite/style"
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

var barStyle = style.S().Display(style.DisplayFlex).FlexDirection(style.FlexRow).FlexWrap(style.FlexWrapOn).Gap(0, 1)
var keyStyle = style.S().Bold(true)

func ExitBar(hints ...Hint) *element.BoxElement {
	var items []any
	for _, h := range barHints(hints) {
		items = append(items, element.Box(element.Span("["+h.Key+"]").Style(keyStyle), " "+h.Label))
	}
	return element.Box(items...).Style(barStyle)
}

func KitexExitBar(hints ...Hint) kitex.Node {
	var items []kitex.Node
	for _, h := range barHints(hints) {
		items = append(items, kitex.Box(kitex.BoxProps{}, kitex.Span.Style(keyStyle, kitex.Text("["+h.Key+"]")), kitex.Text(" "+h.Label)))
	}
	return kitex.Box.Style(barStyle, items...)
}
