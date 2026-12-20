//go:build !linux

package dbus

import (
	"io"
	"net"
)

// FDTransport reports that descriptor passing is unavailable off Linux; the
// Wayland portal driver only runs there.
func FDTransport(net.Conn, *FDs) (io.Reader, bool) { return nil, false }
