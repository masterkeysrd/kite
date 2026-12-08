//go:build !linux

package dbus

// DialSession returns ErrUnsupportedPlatform on non-Linux operating systems.
func DialSession() (*Conn, error) {
	return nil, ErrUnsupportedPlatform
}
