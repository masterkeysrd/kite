package shell

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
)

// Overlay presents menu levels as overlays of one document. Every level is
// its own overlay so submenus stack above their parents.
type Overlay struct {
	env     func() Env
	measure func(string, float32) float32
	zBase   int
	post    func(fn func())
	levels  []*overlaySurface
}

var _ Presenter = (*Overlay)(nil)

// NewOverlay returns a presenter that shows levels as overlays starting at
// z-index zBase. env reports the current document, traits and theme; measure,
// when not nil, measures text in the document's fonts (see [TextMeasurer]);
// post schedules work on the document's thread.
func NewOverlay(
	env func() Env,
	measure func(string, float32) float32,
	zBase int,
	post func(fn func()),
) *Overlay {
	return &Overlay{env: env, measure: measure, zBase: zBase, post: post}
}

// Surface returns the surface of level depth.
func (o *Overlay) Surface(depth int) (Surface, bool) {
	for len(o.levels) <= depth {
		o.levels = append(o.levels, &overlaySurface{o: o, depth: len(o.levels)})
	}
	return o.levels[depth], true
}

// Activate runs fn at once: overlay callbacks run on the document thread.
func (o *Overlay) Activate(fn func()) { fn() }

// Reveal does nothing: overlays share the document's focus.
func (o *Overlay) Reveal(int) {}

// Post schedules fn on the document thread.
func (o *Overlay) Post(fn func()) {
	if o.post != nil {
		o.post(fn)
		return
	}
	fn()
}

type overlaySurface struct {
	o      *Overlay
	depth  int
	holder *element.OverlayElement
}

var (
	_ Surface      = (*overlaySurface)(nil)
	_ TextMeasurer = (*overlaySurface)(nil)
)

func (s *overlaySurface) Env() Env { return s.o.env() }

func (s *overlaySurface) ClientShadow() bool { return true }

// Async runs fn at once: an overlay lives in the document of the stack's loop,
// so its messages already run in order on the loop that sent them.
func (s *overlaySurface) Async(fn func()) { fn() }

// MeasureText implements [TextMeasurer]; it returns 0 when the overlay has
// no measure function, which leaves the built-in estimate in charge.
func (s *overlaySurface) MeasureText(text string, fontSize float32) float32 {
	if s.o.measure == nil {
		return 0
	}
	return s.o.measure(text, fontSize)
}

func (s *overlaySurface) Show(face dom.Element, anchor geom.Rect, p Placement) bool {
	env := s.Env()
	doc := env.Document
	if doc == nil {
		return false
	}
	s.Hide()
	pal := PaletteFor(env.Traits, env.Theme, env.MaterialActive)
	size := estimateFace(face, pal)
	bounds := geom.Rect{Size: env.Viewport}
	if bounds.Size.Width <= 0 || bounds.Size.Height <= 0 {
		bounds.Size = geom.Size{Width: size.Width, Height: size.Height}
	}
	at := Place(anchor, size, bounds, p, OffsetsFor(pal))
	holder := element.NewOverlay(doc)
	holder.SetConfig(element.OverlayConfig{ZIndex: s.o.zBase + s.depth})
	holder.SetStyle(style.S().
		Display(style.DisplayInlineBlock).
		MarginLeft(max(0, at.X)).
		MarginTop(max(0, at.Y)))
	holder.AppendChild(face)
	doc.AppendChild(holder)
	s.holder = holder
	return true
}

func (s *overlaySurface) Hide() {
	h := s.holder
	if h == nil {
		return
	}
	s.holder = nil
	if doc := h.OwnerDocument(); doc != nil {
		doc.HideOverlay(h)
	}
	if parent := h.Parent(); parent != nil {
		parent.RemoveChild(h)
	}
}

func estimateFace(face dom.Element, pal Palette) geom.Size {
	rows := 0
	for range face.ChildNodes() {
		rows++
	}
	rowHeight := pal.FontSize + 2*pal.RowPadV + pal.ItemGap
	return geom.Size{
		Width:  pal.MinWidth,
		Height: float32(rows)*rowHeight + 2*pal.PopupPad,
	}
}
