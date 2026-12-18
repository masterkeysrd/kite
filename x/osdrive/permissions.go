package osdrive

import "errors"

// Config requires a foreground check even for single keystrokes.
type Config struct{ Guard Guard }

// ErrUnsupported indicates that this platform lacks a desktop driver.
var ErrUnsupported = errors.New("osdrive: unsupported platform")

// ErrPermission indicates missing Accessibility or Screen Recording access.
var ErrPermission = errors.New("osdrive: permission denied")

// Permissions reports the desktop's readiness for automation.
type Permissions struct{ Accessibility, ScreenRecording, Unlocked bool }

// Guard identifies the intended foreground application.
type Guard interface {
	// Frontmost runs on the caller's goroutine before each event and must fail closed.
	Frontmost() (bool, error)
}

// ProcessGuard permits input only to the specified foreground process.
type ProcessGuard int

var _ Guard = ProcessGuard(0)

const settingsPrivacy = "x-apple.systempreferences:com.apple.preference.security?"

// settingsPage returns the macOS Settings page for the first missing
// permission, or "" when both are granted.
func settingsPage(p Permissions) string {
	switch {
	case !p.Accessibility:
		return settingsPrivacy + "Privacy_Accessibility"
	case !p.ScreenRecording:
		return settingsPrivacy + "Privacy_ScreenCapture"
	default:
		return ""
	}
}
