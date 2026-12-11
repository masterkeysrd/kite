//go:build !linux

package dbusmenu

import (
	"github.com/masterkeysrd/kite/internal/linux/dbus"
	"github.com/masterkeysrd/kite/internal/xdg"
)

// HasAppMenuRegistrar always returns false on non-Linux operating systems.
func HasAppMenuRegistrar() bool {
	return false
}

// NewAppMenu returns dbus.ErrUnsupportedPlatform on non-Linux operating systems.
func NewAppMenu(xdg.Env) (*AppMenu, error) {
	return nil, dbus.ErrUnsupportedPlatform
}

// WatchAppMenuRegistrar returns dbus.ErrUnsupportedPlatform on non-Linux
// operating systems.
func WatchAppMenuRegistrar(func(present bool)) (*RegistrarWatcher, error) {
	return nil, dbus.ErrUnsupportedPlatform
}
