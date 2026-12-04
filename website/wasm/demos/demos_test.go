package demos_test

import (
	"testing"

	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/mock"
	"github.com/masterkeysrd/kite/website/wasm/demo"
	_ "github.com/masterkeysrd/kite/website/wasm/demos/core"
	_ "github.com/masterkeysrd/kite/website/wasm/demos/ecosystem"
	_ "github.com/masterkeysrd/kite/website/wasm/demos/examples"
	_ "github.com/masterkeysrd/kite/website/wasm/demos/kitex"
	_ "github.com/masterkeysrd/kite/website/wasm/demos/showcase"
	_ "github.com/masterkeysrd/kite/website/wasm/demos/tutorial"
)

const expectedDemoCount = 69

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

			b := mock.New(spec.Cols, spec.Rows)
			eng := tui.New(b, tui.WithMouseMode(tui.MouseModeTrack))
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
