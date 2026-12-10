// Command genreadme renders the hero images of the root README.
//
// The hero is the component gallery, drawn by both ports. The gallery lives in
// two package-main examples whose App must stay where it is, so genreadme runs
// each example with its -out flag and lets it write its own headless frame as
// an SVG under docs/assets/readme:
//
//   - hero-term.svg from examples/term/widgets (a 120 by 38 cell frame);
//   - hero-gfx.svg from examples/gfx/widgets (a 960 by 600 point frame).
//
// Both galleries start on the Text category (-category text), whose cards fit
// the frame without scrolling, so no card is clipped.
//
// Both renders are deterministic, so running the tool twice leaves the files
// unchanged. Run it from the repository root whenever the look changes:
//
//	go run ./internal/tools/genreadme
//
// Use -out to write somewhere else.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
)

const heroCategory = "text"

type hero struct {
	file    string
	example string
}

var heroes = []hero{
	{"hero-term.svg", "./examples/term/widgets"},
	{"hero-gfx.svg", "./examples/gfx/widgets"},
}

func main() {
	out := flag.String("out", filepath.Join("docs", "assets", "readme"), "output directory")
	flag.Parse()

	if err := run(*out); err != nil {
		log.Fatal(err)
	}
}

func run(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, h := range heroes {
		path := filepath.Join(dir, h.file)
		if err := render(h.example, path); err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		fmt.Printf("wrote %s (%d bytes)\n", path, info.Size())
	}
	return nil
}

func render(example, path string) error {
	cmd := exec.Command("go", "run", example, "-category", heroCategory, "-out", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w\n%s", example, err, out)
	}
	return nil
}
