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
	Title  st.Style
	Hint   st.Style
	Button st.Style
	Root   st.Style
	Dialog st.Style
}

var styles = Styles{
	Title: st.S().
		Padding(1).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	Hint: st.S().
		Foreground(st.RGB(148, 163, 184)).
		Margin(0, 0, 1, 0).
		TextAlign(st.TextAlignCenter),

	Button: st.S().
		Border(st.EmptyBorder()).
		Padding(0, 1).
		Background(st.RGB(30, 58, 95)).
		Foreground(st.RGB(248, 250, 252)).
		Bold(true),

	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Background(st.RGB(20, 20, 20)),

	Dialog: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignCenter).
		Gap(1, 0).
		Width(st.Cells(34)).
		Padding(1, 2).
		Border(st.SingleBorder()).
		Background(st.RGB(60, 60, 100)),
}

func App() dom.Element {
	var (
		openBtn  *el.ButtonElement
		closeBtn *el.ButtonElement
	)

	dialog := el.Dialog(el.Box(styles.Dialog,
		el.Box("Hello! I am a Dialog."),
		el.Box(styles.Hint, "[Enter / Esc] close"),
		el.Button(styles.Button, "Close").Ref(&closeBtn),
	)).ZIndex(100)

	root := el.Box(styles.Root,
		el.Box(styles.Title, "Dialog Example"),
		el.Box(styles.Hint, "Press [d] or click below to open · [Enter / Esc] to close"),
		el.Button(styles.Button, "Open Dialog").Ref(&openBtn),
	)

	openDialog := func() {
		if !dialog.IsConnected() {
			root.AddChild(dialog)
		}
	}
	closeDialog := func() { root.RemoveChild(dialog) }
	openBtn.OnPress(openDialog)
	closeBtn.OnPress(closeDialog)

	var keySub event.Subscription
	root.OnConnect(func() {
		doc := root.OwnerDocument()
		keySub = doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
			key, ok := e.(*event.KeyEvent)
			if !ok {
				return
			}

			switch {
			case key.MatchString("d"):
				openDialog()
			case dialog.IsConnected() && (key.MatchString("enter") || key.MatchString("escape")):
				closeDialog()
				e.StopPropagation()
			}
		})
	})
	root.OnDisconnect(func() { keySub.Cancel() })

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
		demoutil.H("d", "open dialog"),
		demoutil.H("Enter / Esc", "close dialog"),
		demoutil.H("q / Ctrl+C", "quit"),
	))

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q", "ctrl+c")
	defer cancel()

	if _, err := devtools.Install(eng, devtools.Options{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
