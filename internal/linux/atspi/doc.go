// Package atspi implements a pure-Go (CGO_ENABLED=0) AT-SPI2 accessibility
// provider for Linux. A [Bridge] publishes an a11y.Tree on the accessibility
// bus (org.a11y.Bus) through internal/linux/dbus, serving the Accessible,
// Component, Action and Value interfaces, and forwards DoAction and GrabFocus
// back as a11y.ActionRequest values.
//
// The role and state mapping in roles.go is portable and tested everywhere;
// the bridge itself only runs on Linux. Without an accessibility bus (a
// headless session) the bridge stays idle and reports no error.
package atspi
