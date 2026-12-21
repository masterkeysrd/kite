package shell

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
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
	holder *PopupOverlay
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
	s.holder = NewPopupOverlay(doc, face, s.o.zBase+s.depth)
	s.holder.Show(geom.Rect{Origin: at})
	return true
}

func (s *overlaySurface) Hide() {
	if s.holder != nil {
		s.holder.Hide()
		s.holder = nil
	}
}

// PopupOverlay holds a popup subtree on its owning document loop.
type PopupOverlay struct {
	holder *element.BoxElement
	zIndex int
	bounds geom.Rect
}

// NewPopupOverlay adopts face on the document loop without displaying it.
func NewPopupOverlay(doc dom.Document, face dom.Element, z int) *PopupOverlay {
	h := element.NewBox(doc)
	h.AppendChild(face)

	return &PopupOverlay{holder: h, zIndex: z}
}

// Show attaches or moves the overlay on the document loop. Zero size keeps
// the intrinsic dimensions of a menu face.
func (o *PopupOverlay) Show(r geom.Rect) {
	h := o.holder
	if h.Parent() != nil && o.bounds == r {
		return
	}
	o.bounds = r
	s := style.S().Display(style.DisplayInlineBlock).
		MarginLeft(max(0, r.Origin.X)).MarginTop(max(0, r.Origin.Y))
	if r.Size.Width > 0 {
		s = s.Width(style.Px(r.Size.Width)).Height(style.Px(r.Size.Height)).
			OverflowX(style.OverflowHidden).OverflowY(style.OverflowHidden)
	}
	h.SetStyle(s)
	doc := h.OwnerDocument()
	if h.Parent() == nil {
		doc.AppendChild(h)
	}
	internaldom.AddTopLayer(doc, h, o.zIndex)
}

// Root returns the overlay's local paint root on the owning document loop.
func (o *PopupOverlay) Root() dom.Element { return o.holder }

// Hide detaches the overlay on the document loop, retaining its content.
func (o *PopupOverlay) Hide() {
	h := o.holder
	if doc := h.OwnerDocument(); doc != nil {
		internaldom.RemoveTopLayer(doc, h)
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
