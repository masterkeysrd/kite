//go:build js && wasm

package web

import (
	"sync"
	"syscall/js"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// bindDrops listens for files dragged onto the canvas from outside the page.
func (w *Window) bindDrops() {
	for _, binding := range dropBindings {
		w.listen(w.canvas, binding.name, func(e js.Value) {
			if !hasFiles(e.Get("dataTransfer")) {
				return
			}

			e.Call("preventDefault")

			at := geom.Point{
				X: float32(e.Get("offsetX").Float()),
				Y: float32(e.Get("offsetY").Float()),
			}
			if binding.phase != backend.DropPerform {
				w.emit(&backend.RawDropEvent{Phase: binding.phase, Position: at})

				return
			}

			w.readDroppedFiles(e.Get("dataTransfer").Get("files"), at)
		})
	}
}

// hasFiles reports whether a DataTransfer carries files.
func hasFiles(transfer js.Value) bool {
	if !transfer.Truthy() {
		return false
	}

	types := transfer.Get("types")
	for index := range types.Length() {
		if types.Index(index).String() == "Files" {
			return true
		}
	}

	return false
}

// readDroppedFiles reads every dropped File and posts one perform event once
// all payloads arrived. The browser exposes file contents only as promises.
func (w *Window) readDroppedFiles(list js.Value, at geom.Point) {
	count := list.Length()
	files := make([]backend.DroppedFile, count)

	var (
		pending = count
		mu      sync.Mutex
	)

	finish := func() {
		mu.Lock()
		pending--
		done := pending == 0
		mu.Unlock()

		if done && !w.closed {
			w.emit(&backend.RawDropEvent{
				Phase:    backend.DropPerform,
				Position: at,
				Files:    files,
			})
		}
	}

	if count == 0 {
		w.emit(&backend.RawDropEvent{Phase: backend.DropLeave})

		return
	}

	for index := range count {
		file := list.Index(index)
		files[index] = backend.DroppedFile{
			Name: file.Get("name").String(),
			Type: file.Get("type").String(),
		}

		readFile(file, func(data []byte) {
			files[index].Data = data

			finish()
		})
	}
}

// readFile reads file with File.arrayBuffer and calls done with its bytes.
// A failed read reports an empty payload so the drop still completes.
func readFile(file js.Value, done func([]byte)) {
	var onData, onFail js.Func

	release := func() {
		onData.Release()
		onFail.Release()
	}

	onData = js.FuncOf(func(_ js.Value, args []js.Value) any {
		defer release()

		view := js.Global().Get("Uint8Array").New(args[0])
		data := make([]byte, view.Get("length").Int())
		js.CopyBytesToGo(data, view)

		done(data)

		return nil
	})
	onFail = js.FuncOf(func(js.Value, []js.Value) any {
		defer release()

		done(nil)

		return nil
	})

	file.Call("arrayBuffer").Call("then", onData, onFail)
}
