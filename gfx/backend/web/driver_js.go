//go:build js && wasm

package web

import (
	"fmt"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gfx/present"
	"github.com/masterkeysrd/kite/internal/gpu/webgl"
)

func openCanvas(win backend.Window) (present.DeviceSurface, error) {
	ns, err := present.NativeSurface(win)
	if err != nil {
		return nil, err
	}
	canvas, ok := ns.(handle.Canvas)
	if !ok {
		return nil, fmt.Errorf("gfx: window surface %T is not a canvas", ns)
	}
	return webgl.NewCanvasDriverOptions(
		canvas.Element,
		webgl.CanvasDriverOptions{Transparent: present.WindowHasAlpha(win)},
	)
}
