//go:build js && wasm

package wasm

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestBackend(t *testing.T) {
	termtest.TestBackend(t, func(t *testing.T, cfg termtest.BackendConfig) backend.Backend {
		terminal := geom.CellSize{Width: 12, Height: 6}
		b := &Backend{terminalSize: terminal, frame: NewSurface(terminal)}
		b.SetInline(cfg.Inline)
		return b
	})
}
