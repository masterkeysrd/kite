package main

import (
	"context"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
)

func main() {
	err := gfx.Run(context.Background(), gfx.WindowConfig{}, func(w *gfx.WindowHandle) {
		w.Engine().Mount(element.View("Hello, Kite!"))
	})
	if err != nil {
		panic(err)
	}
}
