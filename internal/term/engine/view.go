package engine

import (
	"github.com/masterkeysrd/kite/core/dom"
	shared "github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/internal/term/paint"
	"github.com/masterkeysrd/kite/term/style"
)

type domViewProxy struct {
	*shared.DocumentView[style.Style, style.Computed, *paint.Canvas]
	e *Engine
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
