// Package atspi reads accessibility trees and top-level windows from the
// AT-SPI2 bus over the sibling dbus package.
//
// It maps roles, states and extents to plain values in screen pixels; the
// osdrive package converts them to its public types. It imports no Kite
// package outside osdrive's own internal packages.
package atspi
