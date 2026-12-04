package main

import (
	"github.com/masterkeysrd/kite/desktop"
	"github.com/masterkeysrd/kite/desktop/element"
)

func main() {
	if err := desktop.RunElement(element.View("Hello, Kite!")); err != nil {
		panic(err)
	}
}
