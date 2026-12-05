package lessons

import (
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

func init() {
	demo.Register(demo.Spec{Name: "components", Node: packageCard, Fonts: registerPackageSymbols})
	demo.Register(demo.Spec{Name: "layout", Element: gridLayout})
	demo.Register(demo.Spec{Name: "forms", Node: signupForm})
	demo.Register(demo.Spec{Name: "rendering", Element: serviceTable})
}
