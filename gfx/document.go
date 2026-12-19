package gfx

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

// NewDocument returns a fresh GFX tree with a body and no host.
// Build and query it on one goroutine without opening a window.
func NewDocument() dom.Document {
	return runtime.NewDocument(nil)
}
