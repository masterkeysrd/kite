---
title: Desktop automation and screenshots
description: Observe and control the macOS desktop and coordinate screenshot processes.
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

## Coordinate capture across processes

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
shadows, and `screen` includes overlaps. The optional region is `x,y,width,height`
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
