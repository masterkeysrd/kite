package main

import (
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
)

func main() {
	if err := gfx.RunElement(element.View("Hello, Kite!")); err != nil {
		panic(err)
	}
}
