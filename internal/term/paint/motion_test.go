package paint

import (
	"image/color"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/term/style"
)

func TestPaint_TransformCellsAndPercent(t *testing.T) {
	red := color.RGBA{R: 220, G: 40, B: 40, A: 255}
	blue := color.RGBA{R: 40, G: 80, B: 220, A: 255}

	rootStyle := style.DefaultStyle()
	// Box A: 4x2 at layout (0, 0), translated by (+3, +1) cells -> visual (3, 1).
	boxAStyle := style.S().Background(red).Transform(style.Translate(style.Cells(3), style.Cells(1))).Apply(style.DefaultStyle())
	// Box B: 4x2 at layout (0, 4), translated by (+50%, -50%) -> (+2, -1) -> visual (2, 3).
	boxBStyle := style.S().Background(blue).Transform(style.Translate(style.Pct(50), style.Pct(-50))).Apply(style.DefaultStyle())

	root := &layout.Fragment{
		Node: &mockNode{s: &rootStyle},
		Size: layout.Sz(12, 8),
		Children: []layout.FragmentLink{
			{
				Offset: layout.Pt(0, 0),
				Fragment: &layout.Fragment{
					Node: &mockNode{s: &boxAStyle},
					Size: layout.Sz(4, 2),
				},
			},
			{
				Offset: layout.Pt(0, 4),
				Fragment: &layout.Fragment{
					Node: &mockNode{s: &boxBStyle},
					Size: layout.Sz(4, 2),
				},
			},
		},
	}

	fb := NewFrameBuffer(0, 0, 12, 8)
	pe := NewPaintEngine()
	pe.Paint(nil, root, fb)

	// Layout origin (0, 0) must remain unpainted.
	if fb.CellAt(0, 0).Bg != nil {
		t.Fatalf("layout origin (0, 0) should be unpainted, got Bg=%v", fb.CellAt(0, 0).Bg)
	}
	// Box A painted at (3, 1)..(6, 2).
	if fb.CellAt(3, 1).Bg != red || fb.CellAt(6, 2).Bg != red {
		t.Fatalf("Box A expected red at (3,1) and (6,2), got %v and %v", fb.CellAt(3, 1).Bg, fb.CellAt(6, 2).Bg)
	}
	// Box B painted at (2, 3)..(5, 4).
	if fb.CellAt(2, 3).Bg != blue || fb.CellAt(5, 4).Bg != blue {
		t.Fatalf("Box B expected blue at (2,3) and (5,4), got %v and %v", fb.CellAt(2, 3).Bg, fb.CellAt(5, 4).Bg)
	}
}

func TestPaint_TransformNestedAccumulates(t *testing.T) {
	green := color.RGBA{R: 40, G: 200, B: 80, A: 255}
	rootStyle := style.DefaultStyle()
	outerStyle := style.S().Transform(style.Translate(style.Cells(3), style.Cells(1))).Apply(style.DefaultStyle())
	innerStyle := style.S().Background(green).Transform(style.Translate(style.Cells(2), style.Cells(2))).Apply(style.DefaultStyle())

	root := &layout.Fragment{
		Node: &mockNode{s: &rootStyle},
		Size: layout.Sz(12, 8),
		Children: []layout.FragmentLink{
			{
				Offset: layout.Pt(0, 0),
				Fragment: &layout.Fragment{
					Node: &mockNode{s: &outerStyle},
					Size: layout.Sz(6, 4),
					Children: []layout.FragmentLink{
						{
							Offset: layout.Pt(1, 0),
							Fragment: &layout.Fragment{
								Node: &mockNode{s: &innerStyle},
								Size: layout.Sz(2, 1),
							},
						},
					},
				},
			},
		},
	}

	fb := NewFrameBuffer(0, 0, 12, 8)
	pe := NewPaintEngine()
	pe.Paint(nil, root, fb)

	// Accumulated origin: (0+3) + (1+2) = 6, (0+1) + (0+2) = 3.
	if fb.CellAt(6, 3).Bg != green || fb.CellAt(7, 3).Bg != green {
		t.Fatalf("nested transformed box expected green at (6,3)-(7,3), got %v, %v", fb.CellAt(6, 3).Bg, fb.CellAt(7, 3).Bg)
	}
	if fb.CellAt(1, 0).Bg != nil || fb.CellAt(4, 1).Bg != nil {
		t.Fatalf("untranslated positions must remain unpainted")
	}
}

func TestPaint_TransformIsolatesBorderJunctions(t *testing.T) {
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	bg := color.RGBA{R: 20, G: 20, B: 20, A: 255}
	rootStyle := style.DefaultStyle()

	// Background non-translated box at (0, 0) size 6x4 with single white border.
	bgBoxStyle := style.S().
		Border(style.SingleBorder().Color(white)).
		BorderCollapse(style.BorderCollapse).
		Background(bg).
		Apply(style.DefaultStyle())

	// Floating translated box with identical border style, fg, and bg, translated so
	// its top-left corner lands at (1, 0) — directly touching and overlapping bgBox's
	// top-left corner (0, 0) and top border!
	floatBoxStyle := style.S().
		Border(style.SingleBorder().Color(white)).
		BorderCollapse(style.BorderCollapse).
		Background(bg).
		Transform(style.Translate(style.Cells(1), style.Cells(0))).
		Apply(style.DefaultStyle())

	root := &layout.Fragment{
		Node: &mockNode{s: &rootStyle},
		Size: layout.Sz(12, 6),
		Children: []layout.FragmentLink{
			{
				Offset: layout.Pt(0, 0),
				Fragment: &layout.Fragment{
					Node: &mockNode{s: &bgBoxStyle},
					Size: layout.Sz(6, 4),
				},
			},
			{
				Offset: layout.Pt(0, 0),
				Fragment: &layout.Fragment{
					Node: &mockNode{s: &floatBoxStyle},
					Size: layout.Sz(5, 3),
				},
			},
		},
	}

	fb := NewFrameBuffer(0, 0, 12, 6)
	pe := NewPaintEngine()
	pe.Paint(nil, root, fb)

	// Background box top-left corner at (0, 0) must stay "┌" (not merged into "┬" or downgraded to "│").
	if got := fb.CellAt(0, 0).Content; got != "┌" {
		t.Errorf("background corner (0,0) = %q, want ┌", got)
	}
	// Floating box top-left corner at (1, 0) must stay "┌" (NOT merged with (0,0) into "┬").
	if got := fb.CellAt(1, 0).Content; got != "┌" {
		t.Errorf("floating corner (1,0) = %q, want ┌ (must not merge with background)", got)
	}
	// Floating box right edge at (5, 0).. (5, 2) must stay clean corners/edges, not "┤" or "┼".
	if got := fb.CellAt(5, 0).Content; got != "┐" {
		t.Errorf("floating top-right (5,0) = %q, want ┐", got)
	}
	if got := fb.CellAt(5, 2).Content; got != "┘" {
		t.Errorf("floating bottom-right (5,2) = %q, want ┘", got)
	}
	// Background box right edge below floating box at (5, 3) must stay "┘" (not "┤").
	if got := fb.CellAt(5, 3).Content; got != "┘" {
		t.Errorf("background bottom-right (5,3) = %q, want ┘", got)
	}
}

func TestPaint_TransformInnerSubtreeBordersStillResolve(t *testing.T) {
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	rootStyle := style.DefaultStyle()
	// Translated container shifts two adjacent inner boxes that share a seam.
	parentStyle := style.S().Transform(style.Translate(style.Cells(2), style.Cells(1))).Apply(style.DefaultStyle())
	cellStyle := style.S().Border(style.SingleBorder().Color(white)).Apply(style.DefaultStyle())

	root := &layout.Fragment{
		Node: &mockNode{s: &rootStyle},
		Size: layout.Sz(12, 6),
		Children: []layout.FragmentLink{
			{
				Offset: layout.Pt(0, 0),
				Fragment: &layout.Fragment{
					Node: &mockNode{s: &parentStyle},
					Size: layout.Sz(7, 3),
					Children: []layout.FragmentLink{
						{
							Offset: layout.Pt(0, 0),
							Fragment: &layout.Fragment{
								Node: &mockNode{s: &cellStyle},
								Size: layout.Sz(4, 3),
							},
						},
						{
							// Shares vertical border column at x=3 inside parent (visual x=5).
							Offset: layout.Pt(3, 0),
							Fragment: &layout.Fragment{
								Node: &mockNode{s: &cellStyle},
								Size: layout.Sz(4, 3),
							},
						},
					},
				},
			},
		},
	}

	for _, tc := range []struct {
		name        string
		mode        style.BorderCollapseMode
		top, bottom string
	}{
		{"collapsed", style.BorderCollapse, "┬", "┴"},
		{"separate", style.BorderSeparate, "┌", "└"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cellStyle.BorderCollapse = tc.mode
			fb := NewFrameBuffer(0, 0, 12, 6)
			NewPaintEngine().Paint(nil, root, fb)
			if got := fb.CellAt(5, 1).Content; got != tc.top {
				t.Errorf("inner shared top junction (5,1) = %q, want %q", got, tc.top)
			}
			if got := fb.CellAt(5, 3).Content; got != tc.bottom {
				t.Errorf("inner shared bottom junction (5,3) = %q, want %q", got, tc.bottom)
			}
		})
	}
}

func TestPaint_TransformClippingAndSlideIntoView(t *testing.T) {
	red := color.RGBA{R: 240, G: 60, B: 60, A: 255}
	rootStyle := style.DefaultStyle()
	clipStyle := style.S().OverflowX(style.OverflowHidden).OverflowY(style.OverflowHidden).Apply(style.DefaultStyle())
	// Child starts at layout x=-4 (outside clip [0..6)), translated +6 -> visual x=2 (inside clip!).
	slideInStyle := style.S().Background(red).Transform(style.TranslateX(style.Cells(6))).Apply(style.DefaultStyle())

	root := &layout.Fragment{
		Node: &mockNode{s: &rootStyle},
		Size: layout.Sz(10, 4),
		Children: []layout.FragmentLink{
			{
				Offset: layout.Pt(0, 0),
				Fragment: &layout.Fragment{
					Node: &mockNode{s: &clipStyle},
					Size: layout.Sz(6, 2),
					Children: []layout.FragmentLink{
						{
							Offset: layout.Pt(-4, 0),
							Fragment: &layout.Fragment{
								Node: &mockNode{s: &slideInStyle},
								Size: layout.Sz(6, 1),
							},
						},
					},
				},
			},
		},
	}

	fb := NewFrameBuffer(0, 0, 10, 4)
	pe := NewPaintEngine()
	pe.Paint(nil, root, fb)

	// Visual rect is x=[2..8), clipped to parent [0..6) -> x=2..5 red, x=6..7 clipped.
	if fb.CellAt(2, 0).Bg != red || fb.CellAt(5, 0).Bg != red {
		t.Fatalf("expected red inside clip at x=2..5, got %v and %v", fb.CellAt(2, 0).Bg, fb.CellAt(5, 0).Bg)
	}
	if fb.CellAt(6, 0).Bg != nil {
		t.Fatalf("expected cell outside clip at x=6 to stay unpainted, got %v", fb.CellAt(6, 0).Bg)
	}
}

type mockTextLogicalNode struct {
	dom.Node
}

func (mockTextLogicalNode) Kind() dom.Kind { return dom.KindText }

type mockTextNode struct {
	mockNode
}

func (m *mockTextNode) LogicalNode() dom.Node { return mockTextLogicalNode{} }

func TestPaint_DeclarativeAnimationVisibleAndOffscreen(t *testing.T) {
	red := color.RGBA{R: 255, G: 0, B: 0, A: 255}
	blue := color.RGBA{R: 0, G: 0, B: 255, A: 255}
	anim := &style.Animation{
		From: style.S().
			Transform(style.TranslateX(style.Cells(0))).
			Opacity(0).
			Background(red).
			Foreground(red),
		To: style.S().
			Transform(style.TranslateX(style.Cells(4))).
			Opacity(1).
			Background(blue).
			Foreground(blue),
		Duration: 400 * time.Millisecond,
	}

	rootStyle := style.DefaultStyle()
	animBoxStyle := style.S().Animation(anim).Apply(style.DefaultStyle())
	animNode := &mockNode{s: &animBoxStyle}
	textStyle := style.DefaultStyle()
	textNode := &mockTextNode{mockNode: mockNode{s: &textStyle}}

	makeRoot := func(childOffset layout.Point) *layout.Fragment {
		return &layout.Fragment{
			Node: &mockNode{s: &rootStyle},
			Size: layout.Sz(12, 4),
			Children: []layout.FragmentLink{
				{
					Offset: childOffset,
					Fragment: &layout.Fragment{
						Node: animNode,
						Size: layout.Sz(4, 1),
						Children: []layout.FragmentLink{
							{
								Offset: layout.Pt(0, 0),
								Fragment: &layout.Fragment{
									Node:       textNode,
									ParentNode: animNode,
									Size:       layout.Sz(2, 1),
									Text: []layout.ShapedCluster{
										{Bytes: []byte("H"), Advance: 1},
										{Bytes: []byte("i"), Advance: 1},
									},
								},
							},
						},
					},
				},
			},
		}
	}

	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	pe := NewPaintEngine()

	// Frame 1 at t=0: Opacity is 0, MUST still report HasActiveAnimation == true so fade-in ticks!
	fb := NewFrameBuffer(0, 0, 12, 4)
	pe.Now = t0
	pe.Paint(nil, makeRoot(layout.Pt(0, 0)), fb)
	if !pe.HasActiveAnimation {
		t.Fatal("fade-in starting at Opacity(0) must still set HasActiveAnimation == true")
	}

	// Frame 2 at t=200ms (50%): translated +2 cells, Opacity 0.5, blended Bg & text Fg.
	fb.Reset()
	pe.Now = t0.Add(200 * time.Millisecond)
	pe.Paint(nil, makeRoot(layout.Pt(0, 0)), fb)
	if !pe.HasActiveAnimation {
		t.Fatal("expected HasActiveAnimation == true at 200ms")
	}
	if fb.CellAt(2, 0).Content != "H" || fb.CellAt(3, 0).Content != "i" {
		t.Fatalf("expected animated text 'Hi' at x=2..3, got %q %q", fb.CellAt(2, 0).Content, fb.CellAt(3, 0).Content)
	}

	// Frame 3 at t=500ms (finished): translated +4 cells, full blue, HasActiveAnimation == false.
	fb.Reset()
	pe.Now = t0.Add(500 * time.Millisecond)
	pe.Paint(nil, makeRoot(layout.Pt(0, 0)), fb)
	if pe.HasActiveAnimation {
		t.Fatal("expected HasActiveAnimation == false after finite animation finished")
	}
	if fb.CellAt(4, 0).Content != "H" || fb.CellAt(4, 0).Bg != blue || fb.CellAt(4, 0).Fg != blue {
		t.Fatalf("finished cell (4,0) = %+v, want 'H' with blue bg/fg", fb.CellAt(4, 0))
	}

	// Offscreen visibility gating: infinite animation placed outside viewport sets HasActiveAnimation == false.
	infAnim := &style.Animation{
		From:     style.S().Opacity(0.2),
		To:       style.S().Opacity(1.0),
		Duration: time.Second,
		Infinite: true,
	}
	offStyle := style.S().Animation(infAnim).Apply(style.DefaultStyle())
	offNode := &mockNode{s: &offStyle}
	offRoot := &layout.Fragment{
		Node: &mockNode{s: &rootStyle},
		Size: layout.Sz(12, 4),
		Children: []layout.FragmentLink{
			{
				Offset: layout.Pt(0, 20), // completely outside 12x4 surface
				Fragment: &layout.Fragment{
					Node: offNode,
					Size: layout.Sz(4, 1),
				},
			},
		},
	}
	fb.Reset()
	pe.Now = t0
	pe.Paint(nil, offRoot, fb)
	if pe.HasActiveAnimation {
		t.Fatal("offscreen infinite animation must NOT set HasActiveAnimation == true")
	}
}

func BenchmarkPaint_Transform(b *testing.B) {
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	bg := color.RGBA{R: 30, G: 40, B: 60, A: 255}
	rootStyle := style.DefaultStyle()
	boxStyle := style.S().
		Background(bg).
		Border(style.SingleBorder().Color(white)).
		Transform(style.Translate(style.Cells(4), style.Cells(2))).
		Apply(style.DefaultStyle())

	root := &layout.Fragment{
		Node: &mockNode{s: &rootStyle},
		Size: layout.Sz(80, 24),
		Children: []layout.FragmentLink{
			{
				Offset: layout.Pt(2, 2),
				Fragment: &layout.Fragment{
					Node: &mockNode{s: &boxStyle},
					Size: layout.Sz(20, 6),
				},
			},
		},
	}
	fb := NewFrameBuffer(0, 0, 80, 24)
	pe := NewPaintEngine()
	b.ReportAllocs()

	for b.Loop() {
		fb.Reset()
		pe.Paint(nil, root, fb)
	}
}

func BenchmarkPaint_DeclarativeAnimation(b *testing.B) {
	anim := &style.Animation{
		From:      style.S().Transform(style.TranslateX(style.Pct(0))).Opacity(0.3),
		To:        style.S().Transform(style.TranslateX(style.Pct(150))).Opacity(1.0),
		Duration:  900 * time.Millisecond,
		Direction: style.AnimationAlternate,
		Infinite:  true,
	}
	rootStyle := style.DefaultStyle()
	boxStyle := style.S().
		Background(color.RGBA{R: 60, G: 130, B: 220, A: 255}).
		Animation(anim).
		Apply(style.DefaultStyle())
	node := &mockNode{s: &boxStyle}
	root := &layout.Fragment{
		Node: &mockNode{s: &rootStyle},
		Size: layout.Sz(80, 24),
		Children: []layout.FragmentLink{
			{
				Offset: layout.Pt(2, 2),
				Fragment: &layout.Fragment{
					Node: node,
					Size: layout.Sz(16, 3),
				},
			},
		},
	}
	fb := NewFrameBuffer(0, 0, 80, 24)
	pe := NewPaintEngine()
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		fb.Reset()
		pe.Now = t0.Add(time.Duration(i%1800) * time.Millisecond)
		pe.Paint(nil, root, fb)
	}
}
