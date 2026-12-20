//go:generate -command gencabi go run ../../internal/tools/gencabi
//go:generate gencabi -spec spec.go -build darwin -out cabi_gen_darwin.go
//go:generate gencabi -spec spec.go -build linux -out cabi_gen_linux.go
//go:generate go run ../../internal/tools/genobjc -spec spec.go

// Package osdrive observes the desktop and sends guarded input.
//
// Observation is safe from any goroutine without a session. Displays, Windows
// and Frontmost return snapshots. Refresh by ID; stale objects report
// ErrNotFound. Window.Read copies a bounded accessibility tree with local refs.
// Window.Focus activates and raises the target without a guard or input.
//
// Global points run right and down from the main display's top left. Both
// Display.Capture and Window.Capture accept a Region relative to the object's
// origin. Image dimensions are backing pixels; divide by Capture.Scale and add
// Bounds.Origin for global points. WindowOnly excludes shadows and occlusion,
// WithFrame includes available frame margins, and OnScreen includes covers.
//
// macOS serves one capturing process at a time. While it lives, a second
// capturer can stall about 30 seconds per call. Use one capturing process or
// serialize short-lived processes, one per capture. See docs/tooling/osdrive.md.
// CaptureOptions.Timeout bounds each capture (zero selects five seconds) and
// errors wrap ErrTimeout without retrying. Synchronous native captures run one
// at a time: a call that outlives its deadline keeps the slot until the OS
// returns, so later captures wait up to their own deadline and then report
// ErrTimeout instead of piling up blocked threads.
//
// Check reports desktop readiness without prompting. On macOS, windows,
// accessibility trees and input require Accessibility. Other apps' window
// titles and capture need Screen Recording. Request asks for
// missing permissions and opens Settings. macOS grants access to the launching
// app (often a terminal), shows each dialog at most once per app and requires
// that app to restart after a grant. InputSources requires no session.
//
// Open requires a Guard, usually ProcessGuard with the target PID. Each
// event checks that the target is frontmost, including key and button
// releases. Use a session from one goroutine and always call Close to
// restore the original input source.
//
// The desktop drivers support macOS, Windows and Linux X11. Window.Read works
// on macOS (Accessibility), Windows (UI Automation control view) and X11
// (AT-SPI2 over D-Bus, through a built-in client). Without a running AT-SPI2
// bus it returns ErrUnsupported on X11. Windows requires an unlocked
// interactive desktop and cannot inject into higher-integrity apps. X11 input
// requires XTEST. On X11, InputSources lists the XKB layout groups (IDs
// "xkb:0" to "xkb:3"), SelectInputSource locks one, and Close restores the
// group active at Open; IME selection is unsupported. Isolated covered-window
// capture on X11 needs a redirected Composite pixmap.
// Wayland and systems without a driver report ErrUnsupported.
package osdrive
