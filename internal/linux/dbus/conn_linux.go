//go:build linux

package dbus

// DialSession dials the Linux D-Bus session bus, completes SASL EXTERNAL auth,
// and returns a connected Conn.
func DialSession() (*Conn, error) {
	nc, br, err := DialSessionBus()
	if err != nil {
		return nil, err
	}
	return NewConn(nc, br)
}
