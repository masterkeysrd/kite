//go:build !darwin && !(js && wasm)

package gfx

func newWindowDriver(uintptr) (Driver, error) {
	return nil, ErrUnsupportedPlatform
}
