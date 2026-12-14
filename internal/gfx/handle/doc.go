// Package handle describes the native drawing targets platform windows expose
// to GPU drivers.
//
// Platforms (Cocoa, Win32, X11, Wayland, web) do windowing only: each window
// reports the target it draws into as a [Surface] through a NativeSurface
// method, and never imports a GPU package. A backend pairs a platform with a
// GPU driver by switching on the [Surface] kinds; drivers create their
// surfaces from those kinds and know nothing about platforms. The package
// imports nothing from Kite, so both sides can depend on it.
package handle

// PresentWake notifies the presentation queue when a deferred frame can retry.
type PresentWake interface {
	// WakePresent schedules one coalesced main-thread retry after unlock
	// from any goroutine without waiting for presentation.
	WakePresent()
}
