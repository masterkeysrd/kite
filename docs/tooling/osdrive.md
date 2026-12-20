---
title: Desktop automation and screenshots
description: Observe and control macOS, Windows and X11 desktops.
platforms: [GFX]
---

`x/osdrive` lists displays and windows, identifies the frontmost app, reads
accessibility trees, focuses windows and takes screenshots. Observation needs
no input session. For keyboard and pointer input, open a session with
`ProcessGuard(window.Owner.PID)` and close it when done.

On macOS, Accessibility permits window inspection, focus and input. Screen
Recording permits screenshots and reveals other apps' window titles. Use
`osdrive.Check()` without prompting or `osdrive.Request()` to ask for grants.
Permissions belong to the launching app, such as a terminal or TaskSmith.
Restart that app after granting access, then start its children again.

On **Windows**, `Check` reports both permissions granted and tests whether the
interactive input desktop is available. `Request` reports a locked or secure
input desktop. UIPI can still block `SendInput` to elevated apps. Use a target
at the same integrity level. Select an installed keyboard layout by the hex HKL
ID from `InputSources` or by language family. Selection targets the foreground
window thread. Keep the target open through `Close` for restoration. A language
choice does not configure the IME's conversion mode.

Windows uses effective monitor DPI divided by 96, falling back to 1. Global
pixel coordinates are divided by the window's dominant monitor scale. When
logical monitors overlap, pointer input prefers the foreground monitor.
`WindowOnly` crops `PrintWindow` to DWM's visible frame. `WithFrame` keeps
the full window rectangle including resize margins, not a compositor shadow.
Some GPU or protected surfaces can return blank pixels. `OnScreen` and display
capture use the desktop composite instead. Foreground policy may refuse focus.

On **Linux**, use a local X11 session with `DISPLAY`, XKB, XTEST, RandR 1.5
and an EWMH window manager. `Check` tests the display and XTEST, not a screen
locker. `Request` names missing dependencies. Wayland sessions use the portal
driver described [below](#linux-wayland). The guard
uses `_NET_ACTIVE_WINDOW` and the client's `_NET_WM_PID`; a missing PID denies
input. These properties are not security credentials. Use a trusted desktop.
`Focus` requests activation asynchronously. `InputSources` lists the keyboard's
XKB layout groups. Each source has the ID `xkb:N` (group index N, 0 to 3) and a
`Kind` inferred from the group name: US English is `Default`, Japanese,
Korean and Chinese map to their kinds, and other layouts have no kind and are
selected by ID. `SelectInputSource` locks the group with `XkbLockGroup`, and
`Close` restores the group that was active at `Open`. Groups are layouts, not
IMEs, so a Japanese layout does not start an input method. Physical typing uses
the active keyboard. Unicode may borrow unused keycodes until `Close`; it needs
clients that process mapping changes and can fail if no slots remain. Wheel
pixels approximate discrete steps.

X11 uses RandR geometry relative to the main monitor. Scale comes from positive
`GDK_SCALE`, then `QT_SCALE_FACTOR`, then `Xft.dpi` divided by 96, otherwise 1.
`WindowOnly` selects the client, `WithFrame` its window-manager frame. Both
use the redirected Composite pixmap if available. Without it a covered region
returns `ErrUnsupported` instead of unrelated pixels. `OnScreen` reads the root.
The image reader expects little-endian 32-bit BGRX pixels.

`Window.Read` works on macOS (Accessibility), **Windows**, **Linux X11** and
**Linux Wayland** (through AT-SPI2, see below). On Windows it walks the UI Automation
control view through `IUIAutomation`. Roles are UIA control types such as
`button`, `edit` and `window`. `Actions` lists the supported patterns:
`Invoke`, `Toggle`, `SetValue`, `Select`, `ExpandCollapse` and `Scroll`.
Password fields get the `securetextfield` subrole and an empty `Value`. Bounds
are physical pixels converted to global points. A closed window reports
`ErrNotFound`; a locked desktop or denied COM access reports `ErrPermission`.

On Linux, `Read` talks AT-SPI2 over D-Bus with a small built-in client (no
libatspi, no cgo). It finds the accessibility bus from `AT_SPI_BUS_ADDRESS`, or
by asking the session bus (`DBUS_SESSION_BUS_ADDRESS`, else
`$XDG_RUNTIME_DIR/bus`) for `org.a11y.Bus.GetAddress`, and authenticates with
`EXTERNAL`. It matches the window by owner PID and bounds, then walks its
children. Roles are AT-SPI role names without spaces, such as `pushbutton` and
`frame`. `Actions` come from the Action interface. `Value` is the text of an
editable text object or the current value of a range control. Password text gets
the `securetextfield` subrole and an empty `Value`. A node reports disabled only
when it has neither the enabled nor the sensitive state; containers and labels
that never carry them stay enabled. Bounds are screen pixels converted to global
points. Each call is limited to two seconds and a whole read to twenty, and both
report `ErrTimeout`. An application must enable accessibility (toolkits do so
when the bus is running); if the bus is missing, `Read` returns
`ErrUnsupported`, and a window the bus does not list returns `ErrNotFound`.

`CaptureOptions.Timeout` bounds one capture. Zero or negative selects five
seconds. A timeout does not cancel a blocked OS call, so synchronous native
captures (Windows, X11 and Wayland) run one at a time. While a timed-out call is still
in the OS, later captures wait up to their own timeout for the slot and then
return `ErrTimeout` without starting another OS call. The slot frees when the
stuck call returns.

## Linux Wayland

Wayland has no protocol for reading the screen, listing other clients' windows
or injecting input, so `x/osdrive` uses the desktop portal. The driver runs
when `WAYLAND_DISPLAY` is set and either `DISPLAY` is empty or the session type
is Wayland (a `DISPLAY` that only names XWayland does not select X11). A plain
X11 session keeps the X11 driver. No cgo, no libraries to install beyond what
the desktop already has.

**One portal session.** The first call that needs the desktop (`Displays`,
`Windows`, `Open`, a capture or `Request`) starts a combined
`org.freedesktop.portal.RemoteDesktop` and `ScreenCast` session on the user
bus. That call can block while the compositor shows its sharing dialog, for at
most two minutes. The session offers every monitor with the cursor embedded and
keyboard and pointer control. It is shared by the whole process and stays open
until the process exits or the user revokes it, so the sharing indicator stays
visible. `Session.Close` ends input only; it does not end the portal session.

**Restore token.** The portal grant persists until revoked, so later runs skip
the dialog. The portal returns a new single-use `restore_token` on every start,
and `x/osdrive` saves it at once, mode `0600`, in
`$XDG_CONFIG_HOME/osdrive/wayland_restore_token` (`~/.config/osdrive/...` when
the variable is unset). A missing, expired or revoked token only causes another
dialog. Delete the file to force a fresh grant.

| Call | Wayland behaviour |
| --- | --- |
| `Check` | Never prompts. Reports whether AT-SPI2 answers, and screen access only when a saved token exists. |
| `Request` | Probes the portal and capture support, then starts the session (the dialog). Returns `ErrUnsupported` naming what is missing. |
| `Displays`, `DisplayByID` | The portal's monitor streams in compositor logical coordinates, main (the stream at 0,0) first, `Scale` 1. |
| `Display.Capture` | One PipeWire frame per monitor. `Capture.Scale` is measured from the frame, so fractional scaling is exact. |
| `Window.Capture` | A crop of the display composite, joined across monitors. Wayland cannot isolate a window, so covering windows show; `WindowOnly` behaves like `OnScreen`. |
| `Windows`, `Frontmost`, `ProcessGuard` | Best effort through AT-SPI2, see below. |
| `Window.Read` | The AT-SPI2 tree, as on X11. |
| `Window.Focus` | `ErrUnsupported`. The Wayland security model forbids taking focus. |
| `Open`, `Key`, `Type`, `Mouse`, `Scroll`, `Drag` | Portal `Notify*` calls. Guards are checked before every event. |
| `InputSources`, `SelectInputSource` | `ErrUnsupported`. There is no input-source API. |

**Capture needs GStreamer.** The portal hands out a PipeWire connection, and a
frame must then be read from the stream. Doing that through `libpipewire` means
building SPA pods and stream callback tables from C macros and inline functions
over raw structs. That cannot be checked without a Linux desktop and a wrong
layout crashes the process, so `x/osdrive` runs `gst-launch-1.0` once per
monitor frame instead:
`pipewiresrc fd=3 path=<node> num-buffers=1 ! videoconvert ! pngenc`. It passes
a fresh PipeWire connection from `OpenPipeWireRemote` as the child's fd 3,
writes the PNG to a private temporary directory and bounds the child by
`CaptureOptions.Timeout`. Install GStreamer with its PipeWire plugin
(`gstreamer1.0-pipewire`, `gst-plugin-pipewire` or similar). Without
`gst-launch-1.0` or `pipewiresrc`, `Request` and captures return
`ErrUnsupported` with the missing package. Input and `Window.Read` need no
GStreamer.

**Windows and the guard use AT-SPI2.** No Wayland API lists other clients'
windows, so `Windows`, `Frontmost` and `ProcessGuard` read the accessibility
bus: each application's top-level frames, with the process ID from the bus
daemon. The frame in the `ACTIVE` state is frontmost, and a guard fails closed
when none is active or its PID is unknown. Applications that do not enable
accessibility are missing. Window IDs are a hash of the frame's bus name and
object path. Most important: **Wayland toolkits cannot see global positions,**
so AT-SPI2 usually reports `GetExtents` relative to the window itself, with the
origin at 0,0, and `Window.Bounds` is then wrong. Treat window bounds, the
`Display` assignment and `Window.Capture` crops on Wayland as approximate; use
`Display.Capture` for reliable pixels and the tree's own geometry only relative
to its window. Ordering lists the active window first and the rest in bus
order, not by stacking.

**Input mapping.** `Key` sends evdev key codes, so the compositor's layout
applies like a physical keyboard. `Type` with `Unicode` sends keysyms. Pointer
positions go to the monitor stream under the point, relative to that stream,
and a point on no monitor reports `ErrNotFound`. A wheel notch is 40 smooth
axis units. Portal denial reports `ErrPermission`.

## Coordinate capture across processes on macOS

macOS serves screen capture to one process at a time. On macOS 27.0.1, if a
process has captured and is still alive, even idle, another process's first
capture stalls for about 30 seconds. If both keep capturing, their calls stall
in lockstep for about 30 seconds each. This affects both CoreGraphics and
ScreenCaptureKit. Processes that only inspect windows, check permissions or
send input do not cause the stall. Exiting the capturing process frees the
service for **new calls**; it does not shorten a stall already in progress.

Coordinate this in your application, not in `x/osdrive`. Either send all
capture requests to one process, or start a short-lived process for each
capture. In the latter design, serialize the children with a shared lock held
until process exit. Releasing it after the capture call leaves a gap while the
capturer is still alive. Keep the parent and other clients capture-free.

## Kite's one-shot tool

`internal/tools/osdcapture` is a reference implementation. Kite's desktop tests
build it once and run it once per screenshot. It waits up to 60 seconds for
an exclusive lock on `filepath.Join(os.TempDir(), "kite-osdcapture.lock")`.
The OS releases the lock at exit, including a crash. Use the same temporary
directory across processes and reserve `-lock path` overrides for isolated tests.

```sh
go build -o ./osdcapture ./internal/tools/osdcapture
./osdcapture -out main.png
./osdcapture -window 42 -mode screen -region 10,20,320,180 -out window.png
```

Choose `-display ID` or `-window ID`; omit both for the main display. For windows,
`-mode window` (default) excludes shadows and covering windows, `frame` includes
native frame margins, and `screen` includes overlaps. The optional region is `x,y,width,height`
in points relative to the target origin. Omit it for the whole target.

The tool writes one JSON line to stdout. Exit 0 means `-out` contains the PNG:

```json
{"bounds":{"x":110,"y":220,"width":320,"height":180},"scale":2,"width":640,"height":360}
```

Bounds are clipped global points. Divide PNG pixel coordinates by `scale` and
add the bounds origin to get screen points. On failure, read stdout even for a
nonzero exit, for example `{"error":"osdrive: not found","kind":"not_found"}`.
Codes are 1 `other`, 2 `usage`, 3 `permission`, 4 `not_found`, 5 `timeout` and
6 `unsupported`.

## Test on an idle, unlocked Mac

Follow the [desktop test setup](./e2e.md) and stop other capturers. The
`x/osdrive` engine tests capture in-process. Never run them alongside another
capturer, including `tests/e2e`. Run packages serially:

```sh
CGO_ENABLED=0 go test -tags e2e -p 1 -count=1 -timeout 5m ./x/osdrive ./tests/e2e/...
```
