package main

import (
	"context"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
)

func main() {
	app := gfx.New(gfx.Window())
	app.Mount(element.View("Hello, Kite!"))
	if err := app.Run(context.Background()); err != nil {
		panic(err)
	}
}
