//go:build js && wasm

package handle

import "syscall/js"

// Canvas is a browser canvas element, used by WebGL.
type Canvas struct {
	// Element is the canvas DOM element.
	Element js.Value
}

func (Canvas) isSurface() {}
