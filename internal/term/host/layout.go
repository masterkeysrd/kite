package host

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

func (p *domLayoutProxy) GetComputedStyle(n dom.Node) *style.Computed {
	p.e.EnsureFreshLayout()
	ro := p.e.RenderObject(n)
	if ro == nil {
		return nil
	}
	return term.ComputedStyle(ro)
}

func (p *domLayoutProxy) ColorScheme() style.ColorScheme { return p.e.ColorScheme() }
