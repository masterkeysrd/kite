// Package main is a text example with double-click word selection.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"strings"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend/skyglow"
	"github.com/masterkeysrd/kite/gfx/element"
)

const sample = "watermelon pear orange"

func main() {
	addr := flag.String("devtools", "", "loopback inspector address")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	backend, err := skyglow.New(skyglow.Config{})
	if err != nil {
		log.Fatal(err)
	}
	app, err := gfx.New(backend, gfx.AppConfig{})
	if err != nil {
		log.Fatal(err)
	}

	const width, height = 480, 160 // Enough room for a single unwrapped field.
	win := app.CreateWindow(gfx.WindowConfig{Title: "Word selection", Width: width, Height: height})
	field := element.TextInput(sample).WithID("words")
	win.Body().AppendChild(field)
	field.AddEventListener(event.EventDblClick, func(event.Event) {
		text, ok := field.Value().(string)
		if !ok {
			return
		}
		caret := field.CaretOffset()
		start := strings.LastIndexByte(text[:caret], ' ') + 1
		word, _, _ := strings.Cut(text[start:], " ")
		field.SetSelectionRange(start, start+len(word))
	})

	opts := devtools.Options{ServerAddr: *addr, ExactAddress: true}
	if _, err := devtools.InstallWindow(win, opts); err != nil {
		log.Fatal(err)
	}
	app.OnStart(func(ctx context.Context) error {
		_, err := win.Open().Await(ctx)

		return err
	})
	if err := app.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
