---
title: Desktop end-to-end tests
description: Test real GFX windows on macOS, Windows and Linux X11.
platforms: [GFX]
---

These tests build and launch a native example, post real keyboard and mouse input,
and inspect its public document through loopback DevTools. Run them serially on a
private, unlocked desktop. Do not use the desktop during a run. Input stops if the
example loses foreground ownership. Cleanup quits the app and restores the original
input source, including after an assertion failure.

## Windows (PowerShell)

Use an interactive session with the US keyboard installed and selected. Keep
both terminal and examples at the same integrity level. From the repository root:

```powershell
$env:CGO_ENABLED = "0"
$env:GOFLAGS = "-modcacherw"
go test -v -tags e2e -p 1 -count=1 -timeout 5m ./x/osdrive ./tests/e2e/...
```

## Ubuntu (X11)

Log in to an Xorg session, not Wayland. Use the US layout, an EWMH window
manager with compositing enabled, XTEST, XKB, RandR 1.5 and the runtime
libraries libX11, libXtst, libXrandr and libXcomposite. Use a single primary
monitor for the desktop tests. From the repository root:

```sh
CGO_ENABLED=0 GOFLAGS=-modcacherw KITE_GFX_BACKEND=x11 \
  go test -v -tags e2e -p 1 -count=1 -timeout 5m ./x/osdrive ./tests/e2e/...
```

Plain typing, pointer selection, scrolling, captures, covering windows and
capture-tool serialization run on all three systems. Hiragana composition and
Calculator accessibility require macOS. See [desktop limitations](./osdrive.md).

## macOS

1. From the repository root, run the doctor:

   ```sh
   go run ./internal/tools/osdoctor
   ```

   It asks macOS for any missing **Accessibility** or **Screen & System Audio
   Recording** permission with the system dialog, opens the Settings page of the
   first one still missing, and lists the enabled input sources. macOS grants the
   permission to the app you ran the command from (your terminal or TaskSmith),
   shows each dialog only once per app, and applies it after that app restarts.
   Turn the permission on, restart the app, and run the doctor again until it
   prints `Desktop ready for e2e tests.` To report without asking, run
   `go run ./internal/tools/osdoctor -check`.
2. In **Keyboard → Text Input → Edit**, enable ABC or US and Japanese – Romaji.
   Select Hiragana for Japanese and disable Live Conversion for the unconverted test.
3. Stop any capture service. Run one package at a time with `-p 1` so the
   test processes do not compete for screen capture:

   ```sh
   CGO_ENABLED=0 go test -tags e2e -p 1 -count=1 -timeout 5m ./x/osdrive ./tests/e2e/...
   ```

Missing permissions, a locked session or an unsupported platform skip the suite.
Use `-v` to see the reason. A missing requested input source fails the test.
Normal builds and untagged tests do not run desktop automation.

Use `e2e.Launch` with an `e2e.App` naming a repository-relative GFX example.
Set `App.InputSource` to start the example on an input method: macOS applies a
switch to a running app asynchronously, so the first keys could miss it.
The driver keeps one [KDP](./kdp.md) connection to the example window. Startup
checks `Window.get` for focus and verifies the foreground process before enabling
notifications. `Click` and `Query` require exactly one `DOM.query` match. The
snapshot combines `DOM.describe` with `DOM.getBoxModel` for screen coordinates.
For live debugging, open the dashboard on the same listener. Its independent KDP
connection uses `Inspector.enable` and `Inspector.snapshot`. Snapshots coalesce;
use ordered `Events.dispatched` notifications to verify individual inputs.

`Type` uses physical keys, so the active input method sees them. The driver waits
up to five seconds for matching `Events.dispatched` notifications (`keydown` for
typing or `mouseup` for a click), then calls `Document.waitIdle` for a new frame
commit and an idle document. A frame commit alone cannot confirm input delivery.

## Observing the desktop

Use `osdrive.Displays()`, `osdrive.Frontmost()` and `osdrive.Windows` without
opening a session. Filter windows by PID. On macOS, Accessibility permits listing, focusing
and reading windows; Screen Recording reveals other apps' titles and permits
capture. `Window.Read` returns a detached tree. Use `Tree.Find` only with refs
from that snapshot. Kite GFX windows expose their frame through accessibility;
query content through DevTools.

`Display.Capture` and `Window.Capture` take a region in points relative to the
object's origin. The default window image excludes covers and shadows. Choose
`WithFrame` for native margins or `OnScreen` for visible overlaps. Divide image pixel
coordinates by `Capture.Scale` and add `Capture.Bounds.Origin` for screen points
(right and down from the main display's top left).

macOS capture uses the available system capture framework and requires Screen
Recording (`ErrPermission`). Asynchronous discovery and screenshot requests each
have a five-second deadline. Check `errors.Is(err, osdrive.ErrTimeout)`; capture
does not retry on timeout. `WithFrame` reserves 128 points on each side for
shadows and transparent padding. A negative region origin can select that margin.

`tests/e2e` runs [osdcapture](./osdrive.md) once per screenshot. On macOS the `x/osdrive`
engine tests call the capture APIs directly. Never run them concurrently with
`tests/e2e` or another capturing process; use `-p 1` as shown above.

`Window.Focus` raises a window without posting input. Use a session guarded by
`ProcessGuard(window.Owner.PID)` for clicks, drags, scrolling and typing. If a
drag release is denied, refocus the intended window and send `MouseUp` through
`Session.Mouse`.
