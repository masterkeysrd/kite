package gpu

import "github.com/masterkeysrd/kite/gfx/backend"

// NopDriver is a [Driver] that accepts every upload and draws nothing. It
// backs fake platforms.
type NopDriver struct{}

var _ Driver = NopDriver{}

// UploadAtlas discards the uploads.
func (NopDriver) UploadAtlas([]backend.TextureUpload) error { return nil }

// Close does nothing.
func (NopDriver) Close() error { return nil }

// NopSurface is a [Surface] that presents nothing.
type NopSurface struct{}

var _ Surface = NopSurface{}

// Resize does nothing.
func (NopSurface) Resize(int, int, float32) error { return nil }

// Draw discards the list.
func (s NopSurface) Draw(*backend.DisplayList) (DrawnFrame, error) { return s, nil }

var _ DrawnFrame = NopSurface{}

// Present completes a frame without a display.
func (NopSurface) Present() error { return nil }

// Close does nothing.
func (NopSurface) Close() error { return nil }
