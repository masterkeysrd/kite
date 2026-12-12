//go:build !(js && wasm)

package web

import (
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// Backend is the browser backend. Outside js/wasm it cannot be created.
type Backend struct{}

var _ backend.Backend = (*Backend)(nil)

// New reports [ErrUnsupportedPlatform] outside js/wasm.
func New(Config) (*Backend, error) { return nil, ErrUnsupportedPlatform }

// Traits returns the browser conventions.
func (*Backend) Traits() backend.Traits { return backend.Traits{ShortcutOS: "js"} }

// Start reports [ErrUnsupportedPlatform].
func (*Backend) Start(backend.StartOptions) error { return ErrUnsupportedPlatform }

// UploadTextures reports [ErrUnsupportedPlatform].
func (*Backend) UploadTextures([]backend.TextureUpload) error { return ErrUnsupportedPlatform }

// CreateWindow reports [ErrUnsupportedPlatform].
func (*Backend) CreateWindow(backend.WindowOptions, backend.Inbox) (backend.Window, error) {
	return nil, ErrUnsupportedPlatform
}

// PollEvents returns buf: there are no events.
func (*Backend) PollEvents(_ time.Time, buf []backend.RawEvent) []backend.RawEvent { return buf }

// Wake does nothing.
func (*Backend) Wake() {}

// Close does nothing.
func (*Backend) Close() error { return nil }
