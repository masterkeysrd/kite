package host

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/internal/term/paint"
	"github.com/masterkeysrd/kite/term/style"
)

type domViewProxy struct {
	*engine.DocumentView[style.Style, style.Computed, *paint.Canvas]
	e *Terminal
}

func (p *domViewProxy) GetComputedStyle(n dom.Node) *style.Computed {
	p.e.EnsureFreshLayout()
	ro := p.e.RenderObject(n)
	if ro == nil {
		return nil
	}
	return term.ComputedStyle(ro)
}

func (p *domViewProxy) ColorScheme() style.ColorScheme { return p.e.ColorScheme() }
