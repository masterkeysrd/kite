package lessons

import (
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

func init() {
	demo.Register(demo.Spec{Name: "components", Node: packageCard, Fonts: registerPackageSymbols})
	demo.Register(demo.Spec{Name: "layout", Element: gridLayout})
	demo.Register(demo.Spec{Name: "forms", Node: signupForm})
	demo.Register(demo.Spec{Name: "rendering", Element: serviceTable})
	demo.Register(demo.Spec{
		Name:   "windows",
		Width:  260,
		Height: 240,
		Node: func() kitex.Node {
			return counterWindow.Props(counterProps{Team: "Home", Style: counterStyle.Home})
		},
		Second: func() kitex.Node {
			return counterWindow.Props(counterProps{Team: "Away", Style: counterStyle.Away})
		},
	})
}
