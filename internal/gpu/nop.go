package gpu

import "github.com/masterkeysrd/kite/gfx/backend"

// NopDriver is a [Driver] that accepts every upload and draws nothing. It
// backs fake platforms.
type NopDriver struct{}

var _ Driver = NopDriver{}

// UploadAtlas discards the uploads.
func (NopDriver) UploadAtlas(*DeviceAtlas, []Upload) error { return nil }

// Close does nothing.
func (NopDriver) Close() error { return nil }

// NopSurface is a [Surface] that presents nothing.
type NopSurface struct{}

var _ Surface = NopSurface{}

// SupportsTransparent reports no compositor.
func (NopSurface) SupportsTransparent() bool { return false }

// SetTransparent discards the request.
func (NopSurface) SetTransparent(bool) error { return nil }

// SetFrameCanvas discards the fill.
func (NopSurface) SetFrameCanvas(backend.Color) {}

// Resize does nothing.
func (NopSurface) Resize(int, int, float32) error { return nil }

// Draw discards the list.
func (s NopSurface) Draw(*backend.DisplayList) (DrawnFrame, error) { return s, nil }

var _ DrawnFrame = NopSurface{}

// Present completes a frame without a display.
func (NopSurface) Present() error { return nil }

// TakeFrameLatency reports no change to display pacing.
func (NopSurface) TakeFrameLatency() (uintptr, bool) { return 0, false }

// TryPresent completes immediately.
func (s NopSurface) TryPresent(PresentWake) (bool, error) { return true, s.Present() }

// Close does nothing.
func (NopSurface) Close() error { return nil }
