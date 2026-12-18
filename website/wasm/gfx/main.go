package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/core"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/ecosystem"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/examples"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/kitex"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/lessons"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/tutorial"
)

const svgScale = 2

type listing struct {
	Name   string  `json:"name"`
	Width  float32 `json:"width"`
	Height float32 `json:"height"`
	Second bool    `json:"second"`
}

func run(name, output string) error {
	spec, ok := demo.Lookup(name)
	if !ok {
		return fmt.Errorf("unknown GFX demo %q (available: %s)", name, strings.Join(demo.List(), ", "))
	}
	if output == "" {
		return runWindow(spec)
	}
	return exportSVG(spec, output)
}

func runWindow(spec demo.Spec) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := gfx.AppConfig{}
	if spec.Fonts != nil {
		registry := gfx.NewSystemFontRegistry()
		if err := spec.Fonts(registry); err != nil {
			return err
		}
		cfg.Fonts = registry
	}

	b, err := newBackend()
	if err != nil {
		return err
	}

	app, err := gfx.New(b, cfg)
	if err != nil {
		_ = b.Close()
		return err
	}

	window := gfx.WindowConfig{Title: spec.Name, Width: spec.Width, Height: spec.Height}
	first := app.CreateWindow(window)
	if spec.Element != nil {
		first.Post(func() {
			demo.Mount(spec, first)
		})
	} else {
		demo.Mount(spec, first)
	}
	var second *gfx.WindowHandle
	if spec.Second != nil {
		second = app.CreateWindow(window)
		demo.Mount(demo.Spec{Node: spec.Second}, second)
	}
	app.OnStart(func(ctx context.Context) error {
		if _, err := first.Open().Await(ctx); err != nil {
			return err
		}
		if second != nil {
			_, err := second.Open().Await(ctx)

			return err
		}

		return nil
	})
	return app.Run(ctx)
}

func exportSVG(spec demo.Spec, output string) error {
	cfg := gfx.AppConfig{Fonts: gfx.NewFontRegistry()}
	if spec.Fonts != nil {
		if err := spec.Fonts(cfg.Fonts); err != nil {
			return err
		}
	}
	app, err := gfx.New(headless.New(headless.Config{ScaleFactor: svgScale}), cfg)
	if err != nil {
		return err
	}
	win := app.CreateWindow(gfx.WindowConfig{Width: spec.Width, Height: spec.Height})
	demo.Mount(spec, win)
	app.OnStart(func(ctx context.Context) error {
		if _, err := win.Open().Await(ctx); err != nil {
			return err
		}
		frame, err := win.Capture().Await(ctx)
		if err != nil {
			return err
		}
		if err := os.WriteFile(output, []byte(frame.SVG()), 0o644); err != nil {
			return err
		}
		app.Quit()

		return nil
	})

	return app.Run(context.Background())
}

func printList() error {
	names := demo.List()
	out := make([]listing, 0, len(names))
	for _, name := range names {
		spec, _ := demo.Lookup(name)
		out = append(out, listing{
			Name: name, Width: spec.Width, Height: spec.Height, Second: spec.Second != nil,
		})
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}

func main() {
	name := flag.String("demo", "components", "registered demo name; see -list")
	out := flag.String("out", "", "export a headless SVG instead of opening a window")
	list := flag.Bool("list", false, "print the registered demos and their sizes as JSON")
	flag.Parse()
	if *list {
		if err := printList(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := run(*name, *out); err != nil {
		log.Fatal(err)
	}
}
