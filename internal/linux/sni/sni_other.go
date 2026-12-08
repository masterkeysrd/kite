//go:build !linux

package sni

// New returns ErrUnsupportedPlatform on non-Linux operating systems.
func New() (*Item, error) {
	return nil, ErrUnsupportedPlatform
}
