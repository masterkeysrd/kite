//go:build !darwin

package desktop

func newWindowDriver(uintptr) (Driver, error) {
	return nil, ErrUnsupportedPlatform
}
