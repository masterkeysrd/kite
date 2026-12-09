//go:build js && wasm

package webgl

import (
	"fmt"
	"sync"
	"sync/atomic"
	"syscall/js"
)

var canvases sync.Map
var transparentCanvases sync.Map
var nextHandle atomic.Uintptr

func RegisterCanvas(canvas js.Value) uintptr {
	id := nextHandle.Add(1)
	canvases.Store(id, canvas)
	return id
}

// SetCanvasTransparent marks a registered canvas so its WebGL2 context is
// created with a premultiplied-alpha buffer that lets the page show through.
func SetCanvasTransparent(id uintptr) {
	transparentCanvases.Store(id, true)
}

func UnregisterCanvas(id uintptr) {
	canvases.Delete(id)
	transparentCanvases.Delete(id)
}

func NewWindowDriver(surfaceHandle uintptr) (*Driver, error) {
	canvas, ok := canvases.Load(surfaceHandle)
	if !ok {
		return nil, fmt.Errorf("webgl: unknown canvas handle %d", surfaceHandle)
	}
	transparent := false
	if flag, ok := transparentCanvases.Load(surfaceHandle); ok {
		transparent, _ = flag.(bool)
	}
	return NewCanvasDriverOptions(canvas.(js.Value), CanvasDriverOptions{Transparent: transparent})
}
