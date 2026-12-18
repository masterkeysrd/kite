//go:build darwin || linux

// Command osdcapture takes one screenshot and exits. macOS can stall a second
// process even while the first capturer is idle. Serialize through process exit,
// not just through the screenshot call. See docs/tooling/osdrive.md.
//
// Use -out file.png with -display ID or -window ID (default: main display).
// Windows accept -mode window (default), frame or screen. Optional -region
// x,y,w,h uses points relative to the target. Tests can override -lock path.
//
// Stdout is one JSON line. Success (exit 0) reports bounds in global points
// (x, y, width, height), scale and PNG width and height in pixels. Failures
// report error and kind. Exit codes: 1 other, 2 usage, 3 permission,
// 4 not_found, 5 timeout, 6 unsupported.
package main

import (
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/masterkeysrd/kite/x/osdrive"
)

func init() {
	acquire = lockFile
}

func lockFile(path string, wait time.Duration) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}

	const poll = 10 * time.Millisecond // Short compared with a single capture.
	ticks := time.NewTicker(poll)
	defer ticks.Stop()
	timer := time.NewTimer(wait)
	defer timer.Stop()

	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return file, nil
		}
		if err != syscall.EWOULDBLOCK && err != syscall.EINTR {
			file.Close()

			return nil, err
		}

		select {
		case <-ticks.C:
		case <-timer.C:
			file.Close()

			return nil, fmt.Errorf("waiting for capture lock: %w", osdrive.ErrTimeout)
		}
	}
}
