package main_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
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

const expectedDemoCount = 57

func TestWindowMenus(t *testing.T) {
	spec, ok := demo.Lookup("windows")
	if !ok || spec.Node == nil || spec.Second == nil {
		t.Fatal("expected two counter windows")
	}
	for _, tc := range []struct {
		team string
		view demo.Spec
	}{
		{"Home", spec},
		{"Away", demo.Spec{Node: spec.Second}},
	} {
		t.Run(tc.team, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Headless: gfxtest.WindowConfig{Width: spec.Width, Height: spec.Height},
			})
			demo.Mount(tc.view, env.Window)
			env.Flush()
			screen, user := env.Screen(), env.User()
			for _, step := range []struct{ item, score string }{
				{"Add point", "1"},
				{"Reset", "0"},
			} {
				user.ContextClick(screen.GetByText(tc.team))
				user.Click(env.ContextMenu().GetByRole(dom.RoleMenuItem, step.item))
				screen.GetByText(step.score)
			}
		})
	}
}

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
				Headless: gfxtest.WindowConfig{
					Width:  spec.Width,
					Height: spec.Height,
					App:    gfx.AppConfig{Fonts: fonts},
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
