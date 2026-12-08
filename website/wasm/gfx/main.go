package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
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
}

func run(name, output string) error {
	spec, ok := demo.Lookup(name)
	if !ok {
		return fmt.Errorf("unknown GFX demo %q (available: %s)", name, strings.Join(demo.List(), ", "))
	}

	var (
		host     gfx.Host
		recorder *gfxtest.Recorder
		opts     []gfx.Option
	)
	if output == "" {
		host = gfx.Window(gfx.WithTitle(spec.Name), gfx.WithSize(spec.Width, spec.Height))
	} else {
		recorder = new(gfxtest.Recorder)
		host = gfx.Custom(recorder, recorder, spec.Width, spec.Height)
		opts = append(opts, gfx.WithScaleFactor(svgScale))
	}
	if spec.Fonts != nil {
		registry := gfx.NewFontRegistry()
		if output == "" {
			registry = gfx.NewSystemFontRegistry()
		}
		if err := spec.Fonts(registry); err != nil {
			return err
		}
		opts = append(opts, gfx.WithFontRegistry(registry))
	}

	engine := gfx.New(host, opts...)
	defer engine.Close()
	demo.Mount(spec, engine)
	if recorder == nil {
		return engine.Run(context.Background())
	}
	engine.Flush()
	if err := engine.Err(); err != nil {
		return err
	}
	return os.WriteFile(output, []byte(recorder.DumpSVG()), 0o644)
}

func printList() error {
	names := demo.List()
	out := make([]listing, 0, len(names))
	for _, name := range names {
		spec, _ := demo.Lookup(name)
		out = append(out, listing{Name: name, Width: spec.Width, Height: spec.Height})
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
