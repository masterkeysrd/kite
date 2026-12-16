package main_test

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/core"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/ecosystem"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/examples"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/kitex"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/lessons"
	_ "github.com/masterkeysrd/kite/website/wasm/gfx/tutorial"
)

const expectedDemoCount = 56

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
			if spec.Width <= 0 || spec.Height <= 0 {
				t.Fatalf("demo %q has invalid size (%v, %v)", name, spec.Width, spec.Height)
			}

			var fonts *gfx.FontRegistry
			if spec.Fonts != nil {
				fonts = gfx.NewFontRegistry()
				if err := spec.Fonts(fonts); err != nil {
					t.Fatalf("register fonts for %q: %v", name, err)
				}
			}

			env := gfxtest.New(t, gfxtest.Config{
				Offscreen: offscreen.Config{
					Width:  spec.Width,
					Height: spec.Height,
					Fonts:  fonts,
				},
			})
			demo.Mount(spec, env.Window)
			env.Flush()

			if got := env.LastScene().CommandCount; got == 0 {
				t.Fatalf("demo %q drew nothing", name)
			}
		})
	}
}
