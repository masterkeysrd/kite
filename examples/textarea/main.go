package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	el "github.com/masterkeysrd/kite/ports/tui/element"
	st "github.com/masterkeysrd/kite/ports/tui/style"
)

type Styles struct {
	Root        st.Style
	Title       st.Style
	TextArea    st.Style
	StatusRow   st.Style
	Hint        st.Style
	StatusValue st.Style
}

var styles = Styles{
	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignStart).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(1, 2).
		Background(st.RGB(18, 18, 23)),

	Title: st.S().
		Padding(0, 2).
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(200, 210, 255)).
		Bold(true),

	TextArea: st.S().
		Width(st.Cells(50)).
		Height(st.Cells(10)).
		Padding(0, 1).
		Border(st.SingleBorder().
			Color(st.RGB(60, 65, 90))).
		Background(st.RGB(28, 30, 40)).
		Foreground(st.RGB(220, 225, 255)),

	StatusRow: st.S().
		Margin(1, 0, 0, 0),

	Hint: st.S().
		Foreground(st.RGB(80, 85, 110)),

	StatusValue: st.S().
		Foreground(st.RGB(100, 200, 130)).
		Bold(true),
}

func App() dom.Element {
	var (
		editor *el.TextAreaElement
		status *el.SpanElement
	)

	root := el.Box(styles.Root,
		el.Box(styles.Title, "Kite Text Editor"),
		el.TextArea("").
			WithPlaceholder("Type your message here...").
			Style(styles.TextArea).
			Ref(&editor),
		el.Box(styles.StatusRow,
			el.Span(styles.Hint, "Status: "),
			el.Span(styles.StatusValue, "Pos: (0, 0)").Ref(&status),
		),
	)

	editor.OnKeyDown(func(*event.KeyEvent) {
		pos := editor.CaretPosition()
		status.SetTextf("Pos: (%v, %v)", pos.X, pos.Y)
	})

	return root
}

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := tui.New(b)
	eng.Mount(demoutil.WithExitBar(App(),
		demoutil.H("Arrows", "navigate"),
		demoutil.H("Enter", "newline"),
		demoutil.H("Ctrl+C", "quit"),
	))

	ctx, cancel := demoutil.ExitContext(context.Background(), eng)
	defer cancel()

	if _, err := devtools.Install(eng, devtools.Options{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
