//go:build !darwin && !linux && !windows && !(js && wasm)

package platform

func openWindow(WindowOptions) (Window, error) {
	return nil, ErrUnsupportedPlatform
}
