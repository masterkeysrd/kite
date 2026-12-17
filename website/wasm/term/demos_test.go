package main_test

import (
	"testing"

	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/headless"
	_ "github.com/masterkeysrd/kite/website/wasm/term/core"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
	_ "github.com/masterkeysrd/kite/website/wasm/term/ecosystem"
	_ "github.com/masterkeysrd/kite/website/wasm/term/examples"
	_ "github.com/masterkeysrd/kite/website/wasm/term/kitex"
	_ "github.com/masterkeysrd/kite/website/wasm/term/showcase"
	_ "github.com/masterkeysrd/kite/website/wasm/term/tutorial"
)

const expectedDemoCount = 64

func TestAllDemosMountAndRender(t *testing.T) {
	names := demo.List()
	if len(names) != expectedDemoCount {
		t.Fatalf("registered demo count = %d, want %d: %v", len(names), expectedDemoCount, names)
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			spec, ok := demo.Lookup(name)
			if !ok {
				t.Fatalf("demo %q listed by demo.List() but not found via demo.Lookup()", name)
			}
			if spec.Cols <= 0 || spec.Rows <= 0 {
				t.Fatalf("demo %q has invalid size (%d, %d)", name, spec.Cols, spec.Rows)
			}

			b := headless.New(spec.Cols, spec.Rows)
			eng := term.New(b, term.WithMouseMode(term.MouseModeTrack))
			t.Cleanup(eng.Stop)

			demo.Mount(spec, eng)
			eng.Frame()
			if eng.HasPendingTasks() {
				eng.Frame()
			}

			if len(b.Frames) == 0 {
				t.Fatalf("demo %q produced zero rendered frames", name)
			}
		})
	}
}
