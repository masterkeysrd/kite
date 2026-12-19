//go:build !darwin && !windows

package osdrive

import (
	"errors"
	"testing"
)

func TestUnavailableDesktop(t *testing.T) {
	t.Setenv("DISPLAY", "")
	p, err := Request()
	if p != (Permissions{}) || Check() != p || !errors.Is(err, ErrUnsupported) {
		t.Fatalf("desktop status %+v: %v", p, err)
	}
	guard := ProcessGuard(1)
	if ok, err := guard.Frontmost(); ok || !errors.Is(err, ErrUnsupported) {
		t.Fatalf("guard %t: %v", ok, err)
	}
	_, openErr := Open(Config{Guard: guard})
	_, sourcesErr := InputSources()
	_, readErr := (Window{}).Read(ReadOptions{})
	_, displayErr := Displays()
	_, windowErr := Windows(WindowOptions{})
	_, captureErr := (Window{}).Capture(CaptureOptions{})
	for _, err := range []error{openErr, sourcesErr, readErr, displayErr, windowErr, captureErr} {
		if !errors.Is(err, ErrUnsupported) {
			t.Errorf("want unsupported, got %v", err)
		}
	}
}
