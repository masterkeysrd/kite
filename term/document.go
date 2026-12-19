package term

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/term/runtime"
)

// NewDocument returns a fresh terminal tree with a body and no host.
// Build and query it on one goroutine without starting a terminal.
func NewDocument() dom.Document {
	return runtime.NewDocument()
}
