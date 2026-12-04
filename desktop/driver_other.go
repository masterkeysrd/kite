//go:build !darwin && !(js && wasm)

package desktop

func newWindowDriver(uintptr) (Driver, error) {
	return nil, ErrUnsupportedPlatform
}
