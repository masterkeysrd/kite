// Package dbus is a minimal synchronous D-Bus client for the AT-SPI2
// accessibility bus and xdg-desktop-portal.
//
// It speaks the wire format over Unix sockets with SASL EXTERNAL
// authentication, and passes Unix file descriptors with SCM_RIGHTS on Linux.
// It imports no Kite package and carries no Linux-only imports outside the
// descriptor transport, so every platform exercises the wire format in
// tests.
package dbus
