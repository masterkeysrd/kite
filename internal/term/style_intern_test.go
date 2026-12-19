package term_test

import (
	"image/color"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
	"github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/term/style"
)

var (
	internRed  = color.RGBA{R: 255, A: 255}
	internBlue = color.RGBA{B: 255, A: 255}
)

type internPair struct {
	r        *styler.Resolver[style.Style, style.Computed]
	root     *render.Box
	a, b     *fakeNode
	roA, roB *render.Box
}

func newInternPair(a, b *fakeNode) internPair {
	p := internPair{
		r:    styler.NewResolver(term.StyleSpec()),
		root: render.NewBox(&fakeNode{kind: dom.KindElement}, nil),
		a:    a,
		b:    b,
		roA:  render.NewBox(a, nil),
		roB:  render.NewBox(b, nil),
	}
	p.root.InsertChild(p.roA, nil)
	p.root.InsertChild(p.roB, nil)
	p.r.ResolveTree(p.root, nil, false)
	return p
}

func (p internPair) restyle(ro *render.Box) {
	ro.MarkDirty(render.DirtyStyle)
	p.r.ResolveTree(p.root, nil, false)
}

func computedOf(t *testing.T, ro render.Object) *style.Computed {
	t.Helper()
	c, ok := ro.Computed().(*style.Computed)
	if !ok || c == nil {
		t.Fatalf("missing computed style: %v", ro.Computed())
	}
	return c
}

func requireSiblingUntouched(t *testing.T, p internPair, shared *style.Computed) {
	t.Helper()
	if computedOf(t, p.roB) != shared {
		t.Fatal("changing one sibling replaced the other sibling's computed pointer")
	}
}

func TestInternTextSharesParentComputed(t *testing.T) {
	p := newInternPair(&fakeNode{kind: dom.KindElement}, &fakeNode{kind: dom.KindElement})
	text := render.NewText(&fakeNode{kind: dom.KindText}, nil)
	p.roA.InsertChild(text, nil)

	for _, author := range []style.Style{style.S(), style.S().Bold(true)} {
		p.a.rawStyle = author
		p.restyle(p.roA)
		if computedOf(t, text) != computedOf(t, p.roA) {
			t.Fatal("text node allocated its own computed style")
		}
	}
}

func TestInternSiblingsShareComputed(t *testing.T) {
	s := style.S().Foreground(internRed).Padding(0, 1)
	p := newInternPair(
		&fakeNode{kind: dom.KindElement, rawStyle: s},
		&fakeNode{kind: dom.KindElement, rawStyle: s},
	)
	if computedOf(t, p.roA) != computedOf(t, p.roB) {
		t.Fatal("siblings with identical styles must share one computed pointer")
	}
}

func TestInternAuthorStyleChange(t *testing.T) {
	s := style.S().Foreground(internRed)
	p := newInternPair(
		&fakeNode{kind: dom.KindElement, rawStyle: s},
		&fakeNode{kind: dom.KindElement, rawStyle: s},
	)
	shared := computedOf(t, p.roB)

	p.a.rawStyle = style.S().Foreground(internBlue)
	p.restyle(p.roA)

	got := computedOf(t, p.roA)
	if got == shared || got.Foreground != internBlue {
		t.Fatalf("changed sibling = %v, want a new blue value", got.Foreground)
	}
	requireSiblingUntouched(t, p, shared)
	if shared.Foreground != internRed {
		t.Fatalf("shared value mutated: %v", shared.Foreground)
	}

	p.a.rawStyle = s
	p.restyle(p.roA)
	if computedOf(t, p.roA) != shared {
		t.Fatal("restoring the style must share the sibling's pointer again")
	}
}

func TestInternHover(t *testing.T) {
	s := style.S().Foreground(internRed).Hover(style.S().Foreground(internBlue))
	p := newInternPair(
		&fakeNode{kind: dom.KindElement, rawStyle: s},
		&fakeNode{kind: dom.KindElement, rawStyle: s},
	)
	shared := computedOf(t, p.roB)

	p.a.hovered = true
	p.restyle(p.roA)

	if got := computedOf(t, p.roA); got == shared || got.Foreground != internBlue {
		t.Fatalf("hovered sibling foreground = %v, want a new blue value", got.Foreground)
	}
	requireSiblingUntouched(t, p, shared)

	p.a.hovered = false
	p.restyle(p.roA)
	if computedOf(t, p.roA) != shared {
		t.Fatal("leaving :hover must share the sibling's pointer again")
	}
}

func TestInternMedia(t *testing.T) {
	layout := &fakeLayout{size: geom.Size{Width: 40, Height: 20}}
	doc := newFakeDocument(layout)
	wide := style.S().Foreground(internRed).Media(style.Q().MinWidth(80), style.S().Foreground(internBlue))
	p := newInternPair(
		&fakeNode{kind: dom.KindElement, rawStyle: wide, doc: doc},
		&fakeNode{kind: dom.KindElement, rawStyle: style.S().Foreground(internRed), doc: doc},
	)
	shared := computedOf(t, p.roB)
	if computedOf(t, p.roA) != shared {
		t.Fatal("narrow viewport: siblings must share one computed pointer")
	}

	layout.size = geom.Size{Width: 100, Height: 20}
	p.restyle(p.roA)

	if got := computedOf(t, p.roA); got == shared || got.Foreground != internBlue {
		t.Fatalf("@media sibling foreground = %v, want a new blue value", got.Foreground)
	}
	requireSiblingUntouched(t, p, shared)
}

func TestInternAnimation(t *testing.T) {
	s := style.S().Foreground(internRed)
	p := newInternPair(
		&fakeNode{kind: dom.KindElement, rawStyle: s},
		&fakeNode{kind: dom.KindElement, rawStyle: s},
	)
	shared := computedOf(t, p.roB)
	anim := &style.Animation{
		From:     style.S().Opacity(0),
		To:       style.S().Opacity(1),
		Duration: time.Second,
	}

	p.a.rawStyle = s.Animation(anim)
	p.restyle(p.roA)

	if got := computedOf(t, p.roA); got == shared || got.Animation != anim {
		t.Fatal("animated sibling must resolve to a new value carrying the animation")
	}
	requireSiblingUntouched(t, p, shared)

	p.a.rawStyle = s
	p.restyle(p.roA)
	if computedOf(t, p.roA) != shared {
		t.Fatal("removing the animation must share the sibling's pointer again")
	}
}

func TestInternTableStaysBoundedWhileAnimating(t *testing.T) {
	s := style.S().Foreground(internRed)
	p := newInternPair(
		&fakeNode{kind: dom.KindElement, rawStyle: s},
		&fakeNode{kind: dom.KindElement, rawStyle: s},
	)
	shared := computedOf(t, p.roB)

	for frame := 1; frame <= 1000; frame++ {
		p.a.rawStyle = s.Width(style.Cells(frame))
		p.restyle(p.roA)
		if got := p.r.InternedCount(); got > 200 {
			t.Fatalf("frame %d: intern table holds %d values, want a small bound", frame, got)
		}
	}
	if got := computedOf(t, p.roA).Width; got != style.Cells(1000) {
		t.Fatalf("animated width = %v, want 1000 cells", got)
	}
	requireSiblingUntouched(t, p, shared)
}
