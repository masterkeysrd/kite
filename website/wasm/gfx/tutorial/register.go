package tutorial

import "github.com/masterkeysrd/kite/website/wasm/gfx/demo"

func init() {
	demo.Register(demo.Spec{
		Name:   "learn-ui",
		Width:  440,
		Height: 250,
		Node:   LearnUIDemo,
	})
	demo.Register(demo.Spec{
		Name:   "learn-interactive",
		Width:  440,
		Height: 290,
		Node:   LearnInteractiveDemo,
	})
	demo.Register(demo.Spec{
		Name:   "learn-form",
		Width:  460,
		Height: 340,
		Node:   LearnFormDemo,
	})
	demo.Register(demo.Spec{
		Name:   "learn-state",
		Width:  440,
		Height: 250,
		Node:   LearnStateDemo,
	})
	demo.Register(demo.Spec{
		Name:   "learn-async",
		Width:  440,
		Height: 290,
		Node:   LearnAsyncDemo,
	})
	demo.Register(demo.Spec{
		Name:   "learn-navigation",
		Width:  440,
		Height: 290,
		Node:   LearnNavigationDemo,
	})
}
