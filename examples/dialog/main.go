package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/style"
)

var (
	dialogHeaderStyle = style.S().
				Padding(1).
				TextAlign(style.TextAlignCenter)

	rootStyle = style.S().
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Background(style.RGB(20, 20, 20))

	dialogBoxStyle = style.S().
			Width(style.Cells(30)).
			Height(style.Cells(5)).
			Padding(1).
			Border(style.SingleBorder()).
			Background(style.RGB(60, 60, 100))
)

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
		element.Box("Dialog Example").Style(dialogHeaderStyle),
		demoutil.ExitBar(
			demoutil.H("d", "open dialog"),
			demoutil.H("Enter / Esc", "close dialog"),
			demoutil.H("q / Ctrl+C", "quit"),
		),
	).Style(rootStyle)

	eng.Mount(root)

	var activeDialog *element.DialogElement

	eng.Document().AddEventListener(event.EventKeyDown, func(e event.Event) {
		ke := e.(*event.KeyEvent)
		slog.Info("Key pressed", "match_enter", ke.MatchString("enter"), "match_esc", ke.MatchString("escape"), "code", ke.Code)

		if activeDialog != nil {
			if ke.MatchString("enter") || ke.MatchString("escape") {
				slog.Info("Closing dialog")
				eng.Document().RemoveChild(activeDialog)
				activeDialog = nil
				e.StopPropagation()
				return
			}
		}

		if ke.MatchString("d") && activeDialog == nil {
			slog.Info("Opening dialog")
			content := element.Box("Hello! I am a Dialog.").Style(dialogBoxStyle)
			activeDialog = element.Dialog(content).ZIndex(100)
			eng.Document().AppendChild(activeDialog)
		}
	})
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
