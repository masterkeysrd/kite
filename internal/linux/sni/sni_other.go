//go:build !linux

package sni

import "github.com/masterkeysrd/kite/internal/xdg"

// New returns ErrUnsupportedPlatform on non-Linux operating systems.
func New(xdg.Env) (*Item, error) {
	return nil, ErrUnsupportedPlatform
}

// Available reports false: there is no StatusNotifierItem tray off Linux.
func Available() bool { return false }

// WatchSupport returns ErrUnsupportedPlatform on non-Linux operating systems.
func WatchSupport(func(present bool)) (*SupportWatcher, error) {
	return nil, ErrUnsupportedPlatform
}
