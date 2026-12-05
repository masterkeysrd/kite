package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/kitex"
)

const guideWidth, guideHeight = 520, 300

func run(name, output string) error {
	var fontOptions []gfx.Option
	var component kitex.Node
	var root dom.Element
	switch name {
	case "components":
		newRegistry := gfx.NewFontRegistry
		if output == "" {
			newRegistry = gfx.NewSystemFontRegistry
		}
		registry := newRegistry()
		if err := registerPackageSymbols(registry); err != nil {
			return err
		}
		fontOptions = append(fontOptions, gfx.WithFontRegistry(registry))
		component = packageCard()
	case "layout":
		root = gridLayout()
	case "forms":
		component = signupForm()
	case "rendering":
		root = serviceTable()
	default:
		return fmt.Errorf("unknown GFX lesson %q", name)
	}

	var host gfx.Host
	var recorder *gfxtest.Recorder
	if output == "" {
		host = gfx.Window(
			gfx.WithTitle("Kite GFX field guide"),
			gfx.WithSize(guideWidth, guideHeight),
		)
	} else {
		recorder = new(gfxtest.Recorder)
		host = gfx.Custom(recorder, guideWidth, guideHeight)
	}
	engine := gfx.New(host, fontOptions...)
	defer engine.Close()
	if root != nil {
		engine.Mount(root)
	} else {
		gfx.CreateRoot(engine).Render(component)
	}
	if recorder == nil {
		return engine.Run(context.Background())
	}
	engine.Flush()
	if err := engine.Err(); err != nil {
		return err
	}
	return os.WriteFile(output, []byte(recorder.DumpSVG()), 0o644)
}

func main() {
	lesson := flag.String("lesson", "components", "components, layout, forms, or rendering")
	out := flag.String("out", "", "export a headless SVG instead of opening a window")
	flag.Parse()
	if err := run(*lesson, *out); err != nil {
		log.Fatal(err)
	}
}
