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

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/examples/bench/frames"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

func benchmarkScene(f frames.Flags, submitted func(time.Time)) kitex.Node {
	return kitex.NewHostElement[kitex.NoProps]("benchmark", func(host kitex.Host) kitex.HostNode {
		doc := host.(interface{ Document() dom.Document }).Document()
		win := gfx.WindowOf(doc)
		if win == nil {
			panic("benchmark requires a GFX window")
		}
		root, tick := newScene(f.Scenario)
		var start time.Time
		advance := func(now time.Time) { tick(now.Sub(start)) }
		win.OnFrameRendered(func() {
			now := time.Now()
			if start.IsZero() {
				start = now
			}
			submitted(now)
			if tick != nil && (f.Scenario != "scroll" || f.AutoScroll) {
				win.RequestAnimationFrame(advance)
			}
		})
		return root
	}, nil)(kitex.NoProps{})
}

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
	root := benchmarkScene(f, func(now time.Time) {
		if err := rec.Record(now); err != nil || f.Scenario == "startup" {
			finish(err)
		} else if timer == nil {
			timer = time.AfterFunc(f.Duration, func() { finish(nil) })
		}
	})
	cfg := gfx.WindowConfig{Title: "bench", Width: 800, Height: 700}
	b, err := newBackend()
	if err != nil {
		return errors.Join(err, rec.Close())
	}
	app, err := gfx.New(b, gfx.AppConfig{})
	if err != nil {
		_ = b.Close()
		return errors.Join(err, rec.Close())
	}
	win := app.CreateWindow(cfg)
	ui.CreateRoot(win.Body()).Render(root)

	app.OnStart(func(ctx context.Context) error {
		_, err := win.Open().Await(ctx)
		return err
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
