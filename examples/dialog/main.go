package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/style"
)

var (
	dialogHeaderStyle = style.S().
				Padding(1).
				Bold(true).
				TextAlign(style.TextAlignCenter)

	dialogHintStyle = style.S().
			Foreground(style.RGB(148, 163, 184)).
			Margin(0, 0, 1, 0).
			TextAlign(style.TextAlignCenter)

	dialogBtnStyle = style.S().
			Border(style.EmptyBorder()).
			Padding(0, 1).
			Background(style.RGB(30, 58, 95)).
			Foreground(style.RGB(248, 250, 252)).
			Bold(true)

	rootStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignCenter).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Background(style.RGB(20, 20, 20))

	dialogBoxStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignCenter).
			Gap(1, 0).
			Width(style.Cells(34)).
			Padding(1, 2).
			Border(style.SingleBorder()).
			Background(style.RGB(60, 60, 100))
)

// App constructs the portable modal dialog demo UI tree.
func App() dom.Element {
	var activeDialog *element.DialogElement
	var keySub event.Subscription
	var root *element.BoxElement

	closeDialog := func(doc dom.Document) {
		if activeDialog == nil || doc == nil {
			return
		}
		doc.RemoveChild(activeDialog)
		activeDialog = nil
	}

	openDialog := func(doc dom.Document) {
		if activeDialog != nil || doc == nil {
			return
		}
		closeBtn := element.Button("Close").Style(dialogBtnStyle)
		closeBtn.OnPress(func() {
			closeDialog(doc)
		})
		content := element.Box(
			element.Box("Hello! I am a Dialog."),
			element.Box("[Enter / Esc] close").Style(dialogHintStyle),
			closeBtn,
		).Style(dialogBoxStyle)
		activeDialog = element.Dialog(content).ZIndex(100)
		doc.AppendChild(activeDialog)
	}

	openBtn := element.Button("Open Dialog").Style(dialogBtnStyle)
	openBtn.OnPress(func() {
		openDialog(root.OwnerDocument())
	})

	root = element.Box(
		element.Box("Dialog Example").Style(dialogHeaderStyle),
		element.Box("Press [d] or click below to open · [Enter / Esc] to close").Style(dialogHintStyle),
		openBtn,
	).Style(rootStyle)

	root.OnConnect(func() {
		doc := root.OwnerDocument()
		if doc == nil {
			return
		}

		keySub = doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
			ke, ok := e.(*event.KeyEvent)
			if !ok {
				return
			}

			if activeDialog != nil {
				if ke.MatchString("enter") || ke.MatchString("escape") {
					closeDialog(doc)
					e.StopPropagation()
				}
				return
			}

			if ke.MatchString("d") {
				openDialog(doc)
			}
		})
	})

	root.OnDisconnect(func() {
		closeDialog(root.OwnerDocument())
		if keySub != nil {
			keySub.Cancel()
			keySub = nil
		}
	})

	return root
}

func main() {
	defer demoutil.SetupLogging()()

	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "unexpected error: %v\n", r)
			buf := make([]byte, 1<<16)
			n := runtime.Stack(buf, false)
			fmt.Fprintf(os.Stderr, "stack trace:\n%s\n", string(buf[:n]))
			os.Exit(1)
		}
	}()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := engine.New(b, engine.Options{})

	root := element.Box(
		element.Box(App()).Style(style.S().Flex(1).Width(style.Percent(100))),
		demoutil.ExitBar(
			demoutil.H("d", "open dialog"),
			demoutil.H("Enter / Esc", "close dialog"),
			demoutil.H("q / Ctrl+C", "quit"),
		),
	).Style(
		style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignCenter).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Background(style.RGB(20, 20, 20)),
	)

	eng.Mount(root)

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
