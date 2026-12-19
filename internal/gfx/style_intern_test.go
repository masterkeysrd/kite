package gfx

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
)

// internState lets a test hover one node and move the viewport.
type internState struct {
	interaction
	hovered dom.Node
	media   style.MediaContext
}

var _ InteractionState = (*internState)(nil)
var _ MediaContextProvider = (*internState)(nil)

func (s *internState) IsHovered(n dom.Node) bool        { return s.hovered != nil && n == s.hovered }
func (s *internState) MediaContext() style.MediaContext { return s.media }

type gfxPair struct {
	r        *styler.Resolver[style.Style, style.Computed]
	state    *internState
	root     *render.Box
	a, b     *styledBox
	roA, roB *render.Box
}

func newStyledBox(author style.Style) *styledBox {
	box := &styledBox{author: author}
	box.Element = internaldom.NewElement(nil, "box", box)
	return box
}

func newGfxPair(a, b style.Style) gfxPair {
	state := &internState{media: style.MediaContext{Viewport: geom.Size{Width: 400, Height: 300}}}
	p := gfxPair{
		r:     styler.NewResolver(NewStyleSpec(state)),
		state: state,
		a:     newStyledBox(a),
		b:     newStyledBox(b),
	}
	rootBox := newStyledBox(style.S())
	p.root = render.NewBox(rootBox, rootBox)
	p.roA = render.NewBox(p.a, p.a)
	p.roB = render.NewBox(p.b, p.b)
	p.root.InsertChild(p.roA, nil)
	p.root.InsertChild(p.roB, nil)
	p.r.ResolveTree(p.root, nil, false)
	return p
}

func (p gfxPair) restyle(ro *render.Box) {
	ro.MarkDirty(render.DirtyStyle)
	p.r.ResolveTree(p.root, nil, false)
}

func gfxComputed(t *testing.T, ro render.Object) *style.Computed {
	t.Helper()
	c, ok := ro.Computed().(*style.Computed)
	if !ok || c == nil {
		t.Fatalf("missing computed style: %v", ro.Computed())
	}
	return c
}

func requireGfxSiblingUntouched(t *testing.T, p gfxPair, shared *style.Computed) {
	t.Helper()
	if gfxComputed(t, p.roB) != shared {
		t.Fatal("changing one sibling replaced the other sibling's computed pointer")
	}
}

func TestInternTextSharesParentComputed(t *testing.T) {
	p := newGfxPair(style.S(), style.S())
	text := render.NewText(internaldom.NewTextNode(nil, "hello", nil), nil)
	p.roA.InsertChild(text, nil)

	for _, author := range []style.Style{style.S(), style.S().Color(style.RGB(200, 10, 10))} {
		p.a.author = author
		p.restyle(p.roA)
		if gfxComputed(t, text) != gfxComputed(t, p.roA) {
			t.Fatal("text node allocated its own computed style")
		}
	}
}

func TestInternSiblingsShareComputed(t *testing.T) {
	s := style.S().Padding(4).FontSize(16).Color(style.Hex("#112233"))
	p := newGfxPair(s, s)
	if gfxComputed(t, p.roA) != gfxComputed(t, p.roB) {
		t.Fatal("siblings with identical styles must share one computed pointer")
	}
}

func TestInternAuthorStyleChange(t *testing.T) {
	s := style.S().FontSize(16)
	p := newGfxPair(s, s)
	shared := gfxComputed(t, p.roB)

	p.a.author = style.S().FontSize(20)
	p.restyle(p.roA)

	if got := gfxComputed(t, p.roA); got == shared || got.FontSize != 20 {
		t.Fatalf("changed sibling FontSize = %v, want a new 20 value", got.FontSize)
	}
	requireGfxSiblingUntouched(t, p, shared)
	if shared.FontSize != 16 {
		t.Fatalf("shared value mutated: FontSize = %v", shared.FontSize)
	}

	p.a.author = s
	p.restyle(p.roA)
	if gfxComputed(t, p.roA) != shared {
		t.Fatal("restoring the style must share the sibling's pointer again")
	}
}

func TestInternHover(t *testing.T) {
	hover := style.S().FontSize(22)
	s := style.S().FontSize(16).Hover(&hover)
	p := newGfxPair(s, s)
	shared := gfxComputed(t, p.roB)

	p.state.hovered = p.a
	p.restyle(p.roA)

	if got := gfxComputed(t, p.roA); got == shared || got.FontSize != 22 {
		t.Fatalf("hovered sibling FontSize = %v, want a new 22 value", got.FontSize)
	}
	requireGfxSiblingUntouched(t, p, shared)

	p.state.hovered = nil
	p.restyle(p.roA)
	if gfxComputed(t, p.roA) != shared {
		t.Fatal("leaving :hover must share the sibling's pointer again")
	}
}

func TestInternMedia(t *testing.T) {
	wide := style.S().FontSize(16).Media(style.Q().MinWidth(640), style.S().FontSize(24))
	p := newGfxPair(wide, style.S().FontSize(16))
	shared := gfxComputed(t, p.roB)
	if gfxComputed(t, p.roA) != shared {
		t.Fatal("narrow viewport: siblings must share one computed pointer")
	}

	p.state.media.Viewport = geom.Size{Width: 800, Height: 300}
	p.restyle(p.roA)

	if got := gfxComputed(t, p.roA); got == shared || got.FontSize != 24 {
		t.Fatalf("@media sibling FontSize = %v, want a new 24 value", got.FontSize)
	}
	requireGfxSiblingUntouched(t, p, shared)
}

func TestInternAnimation(t *testing.T) {
	s := style.S().FontSize(16)
	p := newGfxPair(s, s)
	shared := gfxComputed(t, p.roB)
	anim := &style.Animation{
		From:     style.S().Opacity(0),
		To:       style.S().Opacity(1),
		Duration: time.Second,
	}

	p.a.author = s.Animation(anim)
	p.restyle(p.roA)

	if got := gfxComputed(t, p.roA); got == shared || got.Animation != anim {
		t.Fatal("animated sibling must resolve to a new value carrying the animation")
	}
	requireGfxSiblingUntouched(t, p, shared)

	p.a.author = s
	p.restyle(p.roA)
	if gfxComputed(t, p.roA) != shared {
		t.Fatal("removing the animation must share the sibling's pointer again")
	}
}

func TestInternTableStaysBoundedWhileAnimating(t *testing.T) {
	s := style.S().FontSize(16)
	p := newGfxPair(s, s)
	shared := gfxComputed(t, p.roB)

	for frame := 1; frame <= 1000; frame++ {
		p.a.author = s.Width(style.Px(float32(frame)))
		p.restyle(p.roA)
		if got := p.r.InternedCount(); got > 200 {
			t.Fatalf("frame %d: intern table holds %d values, want a small bound", frame, got)
		}
	}
	if got := gfxComputed(t, p.roA).Width; got != style.Px(1000) {
		t.Fatalf("animated width = %v, want 1000px", got)
	}
	requireGfxSiblingUntouched(t, p, shared)
}
