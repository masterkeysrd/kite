//go:build !darwin && !(js && wasm)

package platform

func openWindow(WindowOptions) (Window, error) {
	return nil, ErrUnsupportedPlatform
}
