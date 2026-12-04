//go:build js && wasm

package webgl

import (
	"fmt"
	"sync"
	"sync/atomic"
	"syscall/js"
)

var canvases sync.Map
var nextHandle atomic.Uintptr

func RegisterCanvas(canvas js.Value) uintptr {
	id := nextHandle.Add(1)
	canvases.Store(id, canvas)
	return id
}

func UnregisterCanvas(id uintptr) {
	canvases.Delete(id)
}

func NewWindowDriver(surfaceHandle uintptr) (*Driver, error) {
	canvas, ok := canvases.Load(surfaceHandle)
	if !ok {
		return nil, fmt.Errorf("webgl: unknown canvas handle %d", surfaceHandle)
	}
	return NewCanvasDriver(canvas.(js.Value))
}
