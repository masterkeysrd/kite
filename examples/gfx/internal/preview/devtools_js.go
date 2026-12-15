//go:build js

package preview

import (
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
)

func devToolsRibbonHeight() float32                    { return 0 }
func installDevTools(*gfx.WindowHandle) (string, bool) { return "", false }
func wrapWithRibbon(c kitex.Node, _ string) kitex.Node { return c }
