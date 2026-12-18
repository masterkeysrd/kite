//go:generate go run ../../internal/tools/gencabi -build darwin -out cabi_gen_darwin.go

// Package osdrive sends guarded keyboard and mouse input, switches input
// methods and captures screen regions on a real desktop.
//
// Check reports desktop readiness without prompting. On macOS, input needs
// Accessibility and screenshots need Screen Recording. Request asks for
// missing permissions and opens Settings. macOS grants access to the launching
// app (often a terminal), shows each dialog at most once per app and requires
// that app to restart after a grant. InputSources requires no session.
//
// Open requires a Guard, usually ProcessGuard with the target PID. Each
// event checks that the target is frontmost, including key and button
// releases. Use a session from one goroutine and always call Close to
// restore the original input source.
//
// Only macOS is supported. Windows and X11 are planned, followed by Wayland.
// This package is experimental: the API may change until Windows and X11 land.
package osdrive
