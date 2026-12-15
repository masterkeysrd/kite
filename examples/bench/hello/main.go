package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/masterkeysrd/kite/examples/bench/frames"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
)

func run(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	f, err := frames.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	rec, err := frames.New(f)
	if err != nil {
		return err
	}
	var exit sync.Once
	finish := func(err error) {
		exit.Do(func() {
			if err := errors.Join(err, rec.Close()); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			os.Exit(0)
		})
	}
	var timer *time.Timer
	b, err := newBackend()
	if err != nil {
		return errors.Join(err, rec.Close())
	}
	app, err := gfx.New(b, gfx.AppConfig{})
	if err != nil {
		_ = b.Close()
		return errors.Join(err, rec.Close())
	}
	eng := app.CreateWindow(gfx.WindowConfig{})

	app.OnStart(func(ctx context.Context) error {
		_, err := eng.Open().Await(ctx)
		return err
	})

	eng.Post(func() {
		eng.Body().AppendChild(element.View("Hello, Kite!"))
	})
	eng.OnFrameRendered(func() {
		if err := rec.Record(time.Now()); err != nil || f.Scenario == "startup" {
			finish(err)
		} else if timer == nil {
			timer = time.AfterFunc(f.Duration, func() { finish(nil) })
		}
	})
	err = app.Run(ctx)
	if timer != nil {
		timer.Stop()
	}
	return errors.Join(err, rec.Close())
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
