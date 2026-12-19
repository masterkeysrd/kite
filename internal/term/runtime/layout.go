package runtime

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/internal/term/paint"
	"github.com/masterkeysrd/kite/term/style"
)

var _ dom.Layout = (*domLayoutProxy)(nil)

type domLayoutProxy struct {
	*engine.DocumentLayout[style.Style, style.Computed, *paint.Canvas]
	e *Terminal
}

// GetComputedStyle returns a copy of n's resolved style, or false if absent.
// Call on the document loop. It may refresh pending style and layout.
func (e *Terminal) GetComputedStyle(n dom.Node) (style.Computed, bool) {
	e.loop.AssertInTask()
	if n == nil || !n.IsConnected() {
		return style.Computed{}, false
	}

	e.pipeline.EnsureFreshLayout()
	if ro := e.pipeline.RenderObject(n); ro != nil {
		if c := term.ComputedStyle(ro); c != nil {
			return *c, true
		}
	}

	return style.Computed{}, false
}

func (p *domLayoutProxy) ColorScheme() style.ColorScheme { return p.e.ColorScheme() }
