//go:build !linux

package sni

import "github.com/masterkeysrd/kite/internal/xdg"

// New returns ErrUnsupportedPlatform on non-Linux operating systems.
func New(xdg.Env) (*Item, error) {
	return nil, ErrUnsupportedPlatform
}
