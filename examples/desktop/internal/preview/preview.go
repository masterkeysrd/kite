package preview

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/masterkeysrd/kite/desktop"
	"github.com/masterkeysrd/kite/desktop/desktoptest"
	"github.com/masterkeysrd/kite/kitex"
)

func Run(name string, width, height float32, component kitex.Node) {
	out := flag.String("out", "", "write the frame as a standalone SVG")
	headless := flag.Bool("headless", false, "print a single frame without opening a window")
	flag.Parse()
	if !*headless && *out == "" {
		err := desktop.Run(component, desktop.WithTitle(name), desktop.WithSize(width, height))
		switch {
		case err == nil:
			return
		case errors.Is(err, desktop.ErrUnsupportedPlatform):
			log.Print("Native windows are not supported on this platform; rendering a headless frame.")
		default:
			log.Fatal(err)
		}
	}
	if err := render(name, width, height, component, *out); err != nil {
		log.Fatal(err)
	}
}

func render(name string, width, height float32, component kitex.Node, path string) error {
	recorder := new(desktoptest.Recorder)
	engine := desktop.New(recorder, desktop.WithViewport(width, height), desktop.WithScaleFactor(2))
	defer engine.Close()
	desktop.CreateRoot(engine).Render(component)
	engine.Flush()
	if err := engine.Err(); err != nil {
		return err
	}
	frame := recorder.LastScene()
	fmt.Printf("%s: %.0f × %.0f px, %d glyphs, %d drawing commands\n", name, width, height, len(frame.Glyphs), frame.CommandCount)
	if path == "" {
		return nil
	}
	return os.WriteFile(path, []byte(recorder.DumpSVG()), 0644)
}
