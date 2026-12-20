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
// The desktop drivers support macOS, Windows, Linux X11 and Linux Wayland.
// Window.Read works on macOS (Accessibility), Windows (UI Automation control
// view), X11 and Wayland (AT-SPI2 over D-Bus, through a built-in client).
// Without a running AT-SPI2 bus it returns ErrUnsupported on Linux. Windows
// requires an unlocked interactive desktop and cannot inject into
// higher-integrity apps. X11 input requires XTEST. On X11, InputSources lists
// the XKB layout groups (IDs "xkb:0" to "xkb:3"), SelectInputSource locks one,
// and Close restores the group active at Open; IME selection is unsupported.
// Isolated covered-window capture on X11 needs a redirected Composite pixmap.
// Systems without a driver report ErrUnsupported.
//
// On Wayland (WAYLAND_DISPLAY set, and DISPLAY empty or a Wayland session)
// the driver uses xdg-desktop-portal: one process-wide RemoteDesktop and
// ScreenCast session supplies monitor streams, keyboard and pointer input. The
// first call that needs it may block on the compositor's permission dialog;
// the single-use restore_token the portal returns is saved (mode 0600) in
// $XDG_CONFIG_HOME/osdrive/wayland_restore_token so later runs skip the
// dialog. Capture reads one PipeWire frame per monitor by running
// gst-launch-1.0 with pipewiresrc, and reports ErrUnsupported when GStreamer
// or its PipeWire plugin is missing. Windows, Frontmost and guards are best
// effort through AT-SPI2, whose extents are usually window-relative on
// Wayland, so window bounds are approximate and Window.Capture crops the
// display composite. Window.Focus, InputSources and SelectInputSource report
// ErrUnsupported.
package osdrive
