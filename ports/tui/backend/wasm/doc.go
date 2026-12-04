// Package wasm embeds Kite and Kitex applications in an HTML canvas. Build
// the application with GOOS=js GOARCH=wasm and load it with the matching Go
// wasm_exec.js runtime after the canvas exists. Only New and Backend require
// the browser target; grid operations and input translation run natively.
//
// For a page containing <canvas id="terminal"></canvas>:
//
//	package main
//
//	import (
//		"context"
//		"log"
//		"syscall/js"
//
//		"github.com/masterkeysrd/kite/ports/tui"
//		"github.com/masterkeysrd/kite/ports/tui/backend/wasm"
//		"github.com/masterkeysrd/kite/ports/tui/element"
//	)
//
//	func main() {
//		canvas := js.Global().Get("document").Call("getElementById", "terminal")
//		b, err := wasm.New(canvas, wasm.WithSize(60, 18))
//		if err != nil {
//			log.Fatal(err)
//		}
//
//		app := tui.New(b, tui.WithMouseMode(tui.MouseModeTrack))
//		app.Mount(element.Box("Hello, canvas!"))
//		if err := app.Run(context.Background()); err != nil {
//			log.Print(err)
//		}
//	}
//
// Hosts can call Restore when unmounting to release listeners and close input.
package wasm
