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
	"github.com/masterkeysrd/kite/term/ui"

	st "github.com/masterkeysrd/kite/term/style"
)

// ExitBarStyle holds the styles of the exit bar and its shell.
type ExitBarStyle struct {
	Bar     st.Style
	Wrap    st.Style
	Key     st.Style
	Shell   st.Style
	Content st.Style
}

var exitBarStyle = ExitBarStyle{
	Bar: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(st.FlexWrapOn).
		Foreground(Muted).
		Gap(0, 1),

	Wrap: st.S().
		Flex(0, 0).
		Background(HeaderBg).
		Padding(0, 1),

	Key: st.S().
		Foreground(Amber).
		Bold(true),

	Shell: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Pct(100)).
		Height(st.Pct(100)),

	Content: st.S().
		Flex(1).
		MinHeight(st.Cells(0)).
		OverflowY(st.OverflowAuto).
		Width(st.Pct(100)),
}

// Hint is one key/label pair shown in the exit bar.
type Hint struct {
	Key   string
	Label string
}

// H builds a Hint.
func H(key, label string) Hint { return Hint{Key: key, Label: label} }

// ExitBar builds the imperative key-hint bar.
func ExitBar(hints ...Hint) *el.BoxElement {
	s := exitBarStyle
	var items []any
	for _, h := range barHints(hints) {
		items = append(items, el.Box(el.Span(s.Key, "["+h.Key+"]"), " "+h.Label))
	}
	return el.Box(s.Bar, items)
}

// WithExitBar wraps an imperative app with the exit bar.
func WithExitBar(app dom.Element, hints ...Hint) *el.BoxElement {
	s := exitBarStyle
	return el.Box(s.Shell,
		el.Box(s.Content, app),
		el.Box(s.Wrap, ExitBar(hints...)),
	)
}

// KitexExitBar builds the Kitex key-hint bar.
func KitexExitBar(hints ...Hint) kx.Node {
	s := exitBarStyle
	return ui.Box.Style(s.Bar,
		kx.Map(barHints(hints), func(h Hint, _ int) kx.Node {
			return ui.Box(ui.BoxProps{},
				ui.Span.Style(s.Key,
					kx.Text("["+h.Key+"]"),
				),
				kx.Text(" "+h.Label),
			)
		}),
	)
}

// KitexWithExitBar wraps a Kitex app with the exit bar.
func KitexWithExitBar(app kx.Node, hints ...Hint) kx.Node {
	s := exitBarStyle
	return ui.Box.Style(s.Shell,
		ui.Box.Style(s.Content, app),
		ui.Box.Style(s.Wrap,
			KitexExitBar(hints...),
		),
	)
}

// SetupLogging initializes logging from the environment and returns its cleanup.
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

// ExitContext returns a context canceled when one of keys (default ctrl+c)
// is pressed. Ctrl+C with selected text copies instead of exiting. The
// returned cancel function never touches the document, so it is safe to call
// after the app stopped; the key listener removes itself on the document loop.
func ExitContext(
	parent context.Context,
	app *term.App,
	keys ...string,
) (context.Context, context.CancelFunc) {
	if len(keys) == 0 {
		keys = []string{"ctrl+c"}
	}

	ctx, cancel := context.WithCancel(parent)
	doc := app.Document()

	var sub dom.Subscription

	sub = doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
		if ctx.Err() != nil {
			sub.Cancel()

			return
		}

		ke, ok := e.(*event.KeyEvent)
		if !ok || !ke.MatchString(keys...) {
			return
		}

		if ke.MatchString("ctrl+c") && hasSelection(doc) {
			return
		}

		sub.Cancel()
		cancel()
	})

	return ctx, cancel
}

// hasSelection reports whether text is selected in the document or in the
// active control, so Ctrl+C can copy it.
func hasSelection(doc dom.Document) bool {
	if !doc.Selection().IsCollapsed() {
		return true
	}

	provider, ok := doc.ActiveElement().(event.SelectionProvider)

	return ok && provider.SelectedText() != ""
}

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
