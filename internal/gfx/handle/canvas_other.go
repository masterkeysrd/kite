//go:build !(js && wasm)

package handle

// Canvas is a browser canvas element. It carries nothing outside js/wasm,
// where no browser exists.
type Canvas struct{}

func (Canvas) isSurface() {}
