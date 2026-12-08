//go:build !linux

package dbusmenu

import "github.com/masterkeysrd/kite/internal/linux/dbus"

// HasAppMenuRegistrar always returns false on non-Linux operating systems.
func HasAppMenuRegistrar() bool {
	return false
}

// NewAppMenu returns dbus.ErrUnsupportedPlatform on non-Linux operating systems.
func NewAppMenu() (*AppMenu, error) {
	return nil, dbus.ErrUnsupportedPlatform
}
