package paint

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/internal/term"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/blend"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/style"
)

type mockNode struct {
	layout.Node
	s *style.Computed
}

func (m *mockNode) Computed() any { return m.s }
func (m *mockNode) LayoutStyle() *layout.Style {
	projected := term.LayoutStyle(m.s)
	return &projected
}
func (m *mockNode) LogicalNode() dom.Node { return nil }

func TestPaint_InheritedStyle(t *testing.T) {
	pe := &PaintEngine{}

	red := color.RGBA{255, 0, 0, 255}
	blue := color.RGBA{0, 0, 255, 255}

	tests := []struct {
		name        string
		nodeStyle   *style.Computed
		parentStyle *style.Computed
		wantFg      color.Color
		wantBg      color.Color
		wantAttrs   backend.CellStyle
	}{
		{
			name: "Default style",
			nodeStyle: &style.Computed{
				Foreground: style.TerminalDefault,
				Background: color.Transparent,
			},
			wantFg: color.RGBA{255, 255, 255, 255}, // Default fallback
			wantBg: color.Transparent,
		},
		{
			name: "Explicit foreground on node",
			nodeStyle: &style.Computed{
				Foreground: red,
				Background: color.Transparent,
			},
			wantFg: red,
			wantBg: color.Transparent,
		},
		{
			name: "Inherit foreground from parent",
			nodeStyle: &style.Computed{
				Foreground: style.TerminalDefault,
				Background: color.Transparent,
			},
			parentStyle: &style.Computed{
				Foreground: blue,
			},
			wantFg: blue,
			wantBg: color.Transparent,
		},
		{
			name: "Explicit background on parent",
			nodeStyle: &style.Computed{
				Foreground: style.TerminalDefault,
				Background: color.Transparent,
			},
			parentStyle: &style.Computed{
				Background: blue,
			},
			wantFg: color.RGBA{255, 255, 255, 255},
			wantBg: blue,
		},
		{
			name: "Node background overrides parent",
			nodeStyle: &style.Computed{
				Background: red,
			},
			parentStyle: &style.Computed{
				Background: blue,
			},
			wantFg: color.RGBA{255, 255, 255, 255},
			wantBg: red,
		},
		{
			name: "Explicit bold on node",
			nodeStyle: &style.Computed{
				Bold: true,
			},
			wantFg:    color.RGBA{255, 255, 255, 255},
			wantBg:    color.Transparent,
			wantAttrs: backend.CellBold,
		},
		{
			name:      "Inherit bold and italic from parent",
			nodeStyle: &style.Computed{},
			parentStyle: &style.Computed{
				Bold:   true,
				Italic: true,
			},
			wantFg:    color.RGBA{255, 255, 255, 255},
			wantBg:    color.Transparent,
			wantAttrs: backend.CellBold | backend.CellItalic,
		},
		{
			name: "Underline, strikethrough, and reverse attributes",
			nodeStyle: &style.Computed{
				Underline:     true,
				Strikethrough: true,
				Reverse:       true,
			},
			wantFg:    color.RGBA{255, 255, 255, 255},
			wantBg:    color.Transparent,
			wantAttrs: backend.CellUnderline | backend.CellStrikethrough | backend.CellReverse,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frag := &layout.Fragment{
				Node: &mockNode{s: tt.nodeStyle},
			}
			if tt.parentStyle != nil {
				frag.ParentNode = &mockNode{s: tt.parentStyle}
			}

			gotFG, gotBG, gotAttrs := pe.getInheritedStyle(frag)
			if gotFG != tt.wantFg {
				t.Errorf("gotFG = %v, want %v", gotFG, tt.wantFg)
			}
			if gotBG != tt.wantBg {
				t.Errorf("gotBG = %v, want %v", gotBG, tt.wantBg)
			}
			if gotAttrs != tt.wantAttrs {
				t.Errorf("gotAttrs = %v, want %v", gotAttrs, tt.wantAttrs)
			}
		})
	}
}

// -----------------------------------------------------------------------------
// Overflow clipping tests
// -----------------------------------------------------------------------------

// makeTextFrag creates a simple fragment with a text cluster at the given
// size/offset. The text cluster has Advance == len(content) to keep things
// simple for testing. The node carries the given computed style.
func makeBoxFrag(size layout.Size, s *style.Computed, children ...layout.FragmentLink) *layout.Fragment {
	return &layout.Fragment{
		Size:     size,
		Node:     &mockNode{s: s},
		Children: children,
	}
}

func makeTextFrag(content string, s *style.Computed) *layout.Fragment {
	var clusters []layout.ShapedCluster
	for i, r := range content {
		_ = i
		clusters = append(clusters, layout.ShapedCluster{Bytes: []byte(string(r)), Advance: 1})
	}
	return &layout.Fragment{
		Size: layout.Sz(layout.Unit(len(content)), 1),
		Node: &mockNode{s: s},
		Text: clusters,
	}
}

// TestOverflowClips_OverflowClips tests the helper function directly.
func TestOverflowClips(t *testing.T) {
	if overflowClips(layout.OverflowVisible) {
		t.Error("OverflowVisible should NOT clip")
	}
	for _, o := range []layout.Overflow{layout.OverflowHidden, layout.OverflowClip, layout.OverflowScroll} {
		if !overflowClips(o) {
			t.Errorf("overflow %v should clip", o)
		}
	}
}

// TestPaint_OverflowVisible_NoClip verifies that OverflowVisible does not clip
// children that exceed the parent's bounds (regression guard).
func TestPaint_OverflowVisible_NoClip(t *testing.T) {
	// Parent: 5×1, no overflow → child text of 10 chars should fully paint.
	parentStyle := &style.Computed{OverflowX: style.OverflowVisible, OverflowY: style.OverflowVisible, Opacity: 1}
	childStyle := &style.Computed{Opacity: 1}

	childFrag := makeTextFrag("0123456789", childStyle) // 10 cells wide
	parentFrag := makeBoxFrag(
		layout.Size{Width: 5, Height: 1},
		parentStyle,
		layout.FragmentLink{Offset: layout.Pt(0, 0), Fragment: childFrag},
	)

	fb := NewFrameBuffer(0, 0, 15, 1)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, parentFrag, layout.Point{}, fb)

	// All 10 cells should be painted.
	for x := range 10 {
		c := fb.CellAt(x, 0)
		if c.Content == "" {
			t.Errorf("OverflowVisible: cell (%d,0) should be painted, got empty", x)
		}
	}
}

// TestPaint_OverflowHidden_ClipsToContentBox verifies that OverflowHidden clips
// children to the content box of the parent.
func TestPaint_OverflowHidden_ClipsToContentBox(t *testing.T) {
	// Parent: 5×1, overflow-x: hidden → child text of 10 chars should only
	// paint 5 cells.
	parentStyle := &style.Computed{OverflowX: style.OverflowHidden, OverflowY: style.OverflowVisible, Opacity: 1}
	childStyle := &style.Computed{Opacity: 1}

	childFrag := makeTextFrag("0123456789", childStyle) // 10 cells wide
	parentFrag := makeBoxFrag(
		layout.Size{Width: 5, Height: 1},
		parentStyle,
		layout.FragmentLink{Offset: layout.Pt(0, 0), Fragment: childFrag},
	)

	fb := NewFrameBuffer(0, 0, 15, 1)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, parentFrag, layout.Point{}, fb)

	// Only cells 0..4 should be painted; 5..9 must remain empty.
	for x := range 5 {
		if fb.CellAt(x, 0).Content == "" {
			t.Errorf("OverflowHidden: cell (%d,0) should be painted", x)
		}
	}
	for x := 5; x < 10; x++ {
		if fb.CellAt(x, 0).Content != "" {
			t.Errorf("OverflowHidden: cell (%d,0) should be clipped but got %q", x, fb.CellAt(x, 0).Content)
		}
	}
}

// TestPaint_OverflowClip_BehavesLikeHidden verifies that OverflowClip produces
// the same visual result as OverflowHidden for the paint phase.
func TestPaint_OverflowClip_BehavesLikeHidden(t *testing.T) {
	parentStyle := &style.Computed{OverflowX: style.OverflowClip, OverflowY: style.OverflowVisible, Opacity: 1}
	childStyle := &style.Computed{Opacity: 1}

	childFrag := makeTextFrag("ABCDEFGHIJ", childStyle) // 10 cells wide
	parentFrag := makeBoxFrag(
		layout.Size{Width: 5, Height: 1},
		parentStyle,
		layout.FragmentLink{Offset: layout.Pt(0, 0), Fragment: childFrag},
	)

	fb := NewFrameBuffer(0, 0, 15, 1)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, parentFrag, layout.Point{}, fb)

	for x := range 5 {
		if fb.CellAt(x, 0).Content == "" {
			t.Errorf("OverflowClip: cell (%d,0) should be painted", x)
		}
	}
	for x := 5; x < 10; x++ {
		if fb.CellAt(x, 0).Content != "" {
			t.Errorf("OverflowClip: cell (%d,0) should be clipped but got %q", x, fb.CellAt(x, 0).Content)
		}
	}
}

// TestPaint_AsymmetricOverflow_HiddenXVisibleY clips only horizontal overflow.
func TestPaint_AsymmetricOverflow_HiddenXVisibleY(t *testing.T) {
	// Parent: 5×3, overflow-x: hidden, overflow-y: visible.
	// Child text is 10 wide × 5 tall (overflows both axes).
	// Only horizontal spill is clipped.
	parentStyle := &style.Computed{OverflowX: style.OverflowHidden, OverflowY: style.OverflowVisible, Opacity: 1}
	childStyle := &style.Computed{Opacity: 1}

	// Build a 5-row child that is 10 cells wide.
	var childChildren []layout.FragmentLink
	for row := range 5 {
		childChildren = append(childChildren, layout.FragmentLink{
			Offset:   layout.Pt(0, layout.Unit(row)),
			Fragment: makeTextFrag("0123456789", childStyle),
		})
	}
	childFrag := makeBoxFrag(layout.Size{Width: 10, Height: 5}, childStyle, childChildren...)
	parentFrag := makeBoxFrag(
		layout.Size{Width: 5, Height: 3},
		parentStyle,
		layout.FragmentLink{Offset: layout.Point{}, Fragment: childFrag},
	)

	fb := NewFrameBuffer(0, 0, 15, 6)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, parentFrag, layout.Point{}, fb)

	// X >= 5 must be empty (horizontal clip).
	for row := range 5 {
		for x := 5; x < 10; x++ {
			if fb.CellAt(x, row).Content != "" {
				t.Errorf("AsymmetricX: cell (%d,%d) must be clipped, got %q", x, row, fb.CellAt(x, row).Content)
			}
		}
	}
	// Y >= 3 may still be painted (vertical visible).
	paintedBelow := false
	for x := range 5 {
		if fb.CellAt(x, 4).Content != "" {
			paintedBelow = true
			break
		}
	}
	if !paintedBelow {
		t.Error("AsymmetricX: vertical overflow should NOT be clipped (OverflowY: Visible)")
	}
}

// TestPaint_BorderIntegrity_OverflowHidden verifies that a fragment's own border
// is not clipped by its own overflow property.
func TestPaint_BorderIntegrity_OverflowHidden(t *testing.T) {
	// Parent: 5×3, single border, overflow: hidden.
	// The border occupies the outer perimeter. An oversized child should be
	// clipped, but the parent's own border should remain intact.
	parentStyle := &style.Computed{
		OverflowX: style.OverflowHidden,
		OverflowY: style.OverflowHidden,
		Border:    style.SingleBorder(),
		Opacity:   1,
	}
	childStyle := &style.Computed{Opacity: 1}

	childFrag := makeTextFrag("0123456789", childStyle) // 10 cells wide
	parentFrag := makeBoxFrag(
		layout.Size{Width: 5, Height: 3},
		parentStyle,
		layout.FragmentLink{Offset: layout.Pt(1, 1), Fragment: childFrag},
	)

	fb := NewFrameBuffer(0, 0, 15, 5)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, parentFrag, layout.Point{}, fb)

	// Border top-left corner must be present.
	if fb.CellAt(0, 0).BorderStyle == BorderNone {
		t.Error("BorderIntegrity: top-left border cell should be set")
	}
	// Border top-right corner must be present.
	if fb.CellAt(4, 0).BorderStyle == BorderNone {
		t.Error("BorderIntegrity: top-right border cell should be set")
	}
	// Border bottom-left corner must be present.
	if fb.CellAt(0, 2).BorderStyle == BorderNone {
		t.Error("BorderIntegrity: bottom-left border cell should be set")
	}
	// Border bottom-right corner must be present.
	if fb.CellAt(4, 2).BorderStyle == BorderNone {
		t.Error("BorderIntegrity: bottom-right border cell should be set")
	}
	// Content area (inside border) — child text starts at x=1 (border width),
	// so clip region is x=[1,3]. Cells 4..9 (after the border-right) must be empty.
	// The content-box is x=[1..3] (border=1 each side → width=3).
	for x := 4; x < 10; x++ {
		if fb.CellAt(x, 1).Content != "" && fb.CellAt(x, 1).BorderStyle == BorderNone {
			t.Errorf("BorderIntegrity: cell (%d,1) should be clipped, got %q", x, fb.CellAt(x, 1).Content)
		}
	}
}

func TestPaintPaddingClip(t *testing.T) {
	for _, y := range []style.Overflow{style.OverflowVisible, style.OverflowAuto} {
		s := style.S().Padding(1).OverflowX(style.OverflowHidden).OverflowY(y).
			Apply(style.DefaultStyle())
		text := makeTextFrag("abcdefgh", &style.Computed{Opacity: 1})
		box := makeBoxFrag(layout.Sz(7, 4), &s, layout.FragmentLink{Fragment: text})
		box.HasScrollbarY = true
		box.Metrics = term.LayoutMetrics()
		fb := NewFrameBuffer(0, 0, 10, 5)
		NewPaintEngine().PaintFragment(nil, box, layout.Point{}, fb)
		for x := range 8 {
			got := fb.CellAt(x, 0).Content
			if (got != "") != (x < 6) {
				t.Errorf("overflow-y %v: cell %d = %q, want text only at 0..5", y, x, got)
			}
		}
	}
}

func TestPaint_PaddingContributesToClipRect(t *testing.T) {
	// Parent: 8 wide × 1 tall, padding-left = 2, overflow-x: hidden.
	// Content box starts at x=2, width = 8-2 = 6.
	// A child offset to (2,0) with 10 chars wide should clip at x=8.
	parentStyle := &style.Computed{
		OverflowX: style.OverflowHidden,
		OverflowY: style.OverflowVisible,
		Padding:   style.EdgeValues[int]{Left: 2},
		Opacity:   1,
	}
	childStyle := &style.Computed{Opacity: 1}

	childFrag := makeTextFrag("0123456789", childStyle) // 10 cells wide
	parentFrag := makeBoxFrag(
		layout.Size{Width: 8, Height: 1},
		parentStyle,
		layout.FragmentLink{Offset: layout.Pt(2, 0), Fragment: childFrag},
	)

	fb := NewFrameBuffer(0, 0, 15, 1)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, parentFrag, layout.Point{}, fb)

	// Cells 2..7 (content box) must be painted.
	for x := 2; x < 8; x++ {
		if fb.CellAt(x, 0).Content == "" {
			t.Errorf("Padding: cell (%d,0) should be painted", x)
		}
	}
	// Cells 8..11 must be clipped.
	for x := 8; x < 12; x++ {
		if fb.CellAt(x, 0).Content != "" {
			t.Errorf("Padding: cell (%d,0) should be clipped, got %q", x, fb.CellAt(x, 0).Content)
		}
	}
}

// TestPaint_NestedOverflow_IntersectsClipRects verifies that nested overflow
// boxes compose clip rects via intersection (grandchild is clipped by both).
func TestPaint_NestedOverflow_IntersectsClipRects(t *testing.T) {
	// Layout:
	//   outer (10 wide, overflow-x: hidden) → clips to x=[0,9]
	//   inner (6 wide at offset 2, overflow-x: hidden) → clips to x=[2,7]
	//   grandchild text (20 chars at offset 2 inside inner = abs x=4)
	// Grandchild can only paint x=[4,7] (intersection).
	outerStyle := &style.Computed{OverflowX: style.OverflowHidden, OverflowY: style.OverflowVisible, Opacity: 1}
	innerStyle := &style.Computed{OverflowX: style.OverflowHidden, OverflowY: style.OverflowVisible, Opacity: 1}
	grandStyle := &style.Computed{Opacity: 1}

	grandFrag := makeTextFrag("01234567890123456789", grandStyle) // 20 cells
	innerFrag := makeBoxFrag(
		layout.Size{Width: 6, Height: 1},
		innerStyle,
		layout.FragmentLink{Offset: layout.Pt(2, 0), Fragment: grandFrag},
	)
	outerFrag := makeBoxFrag(
		layout.Size{Width: 10, Height: 1},
		outerStyle,
		layout.FragmentLink{Offset: layout.Pt(2, 0), Fragment: innerFrag},
	)

	fb := NewFrameBuffer(0, 0, 25, 1)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, outerFrag, layout.Point{}, fb)

	// inner clip rect: x=[2,7] (outer origin 0 + inner offset 2; width 6 → 2+6=8, but outer
	// clip starts at 0 and ends at 10, so inner clips to [2,8)).
	// grandchild text starts at abs x = 0+2(outer→inner) + 2(inner→grand) = 4.
	// inner content-box: x=[2,8) but outer clip intersects → [2,10) → still [2,8).
	// grandchild paints 20 chars from x=4 → clipped at x=8.
	for x := 4; x < 8; x++ {
		if fb.CellAt(x, 0).Content == "" {
			t.Errorf("NestedClip: cell (%d,0) should be painted", x)
		}
	}
	for x := 8; x < 24; x++ {
		if fb.CellAt(x, 0).Content != "" {
			t.Errorf("NestedClip: cell (%d,0) should be clipped, got %q", x, fb.CellAt(x, 0).Content)
		}
	}
}

// TestPaint_ZeroSizedContentBox drops all descendant paint when border+padding
// consume the entire fragment size.
func TestPaint_ZeroSizedContentBox(t *testing.T) {
	// Parent: 2×1, border on both sides (1+1=2 ≥ width), overflow-x: hidden.
	// Content-box width = max(0, 2-1-1) = 0 → clip surface is empty.
	parentStyle := &style.Computed{
		OverflowX: style.OverflowHidden,
		OverflowY: style.OverflowHidden,
		Border:    style.SingleBorder(),
		Opacity:   1,
	}
	childStyle := &style.Computed{Opacity: 1}

	childFrag := makeTextFrag("Hello", childStyle)
	parentFrag := makeBoxFrag(
		layout.Size{Width: 2, Height: 1},
		parentStyle,
		layout.FragmentLink{Offset: layout.Pt(1, 0), Fragment: childFrag},
	)

	fb := NewFrameBuffer(0, 0, 10, 2)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, parentFrag, layout.Point{}, fb)

	// No text content from the child should appear (zero-width content box).
	for x := range 10 {
		c := fb.CellAt(x, 0)
		if c.Content != "" && c.BorderStyle == BorderNone {
			t.Errorf("ZeroSizedContentBox: non-border cell (%d,0) should be empty, got %q", x, c.Content)
		}
	}
}

// TestPaint_Integration_HiddenOverflow10Wide tests that a 10-wide box with
// overflow-x: hidden containing a 30-char text line paints only 10 cells.
func TestPaint_Integration_HiddenOverflow10Wide(t *testing.T) {
	parentStyle := &style.Computed{OverflowX: style.OverflowHidden, OverflowY: style.OverflowVisible, Opacity: 1}
	childStyle := &style.Computed{Opacity: 1}

	text30 := "012345678901234567890123456789" // 30 chars
	childFrag := makeTextFrag(text30, childStyle)
	parentFrag := makeBoxFrag(
		layout.Size{Width: 10, Height: 3},
		parentStyle,
		layout.FragmentLink{Offset: layout.Point{}, Fragment: childFrag},
	)

	fb := NewFrameBuffer(0, 0, 40, 3)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, parentFrag, layout.Point{}, fb)

	// Cells 0..9 should be painted.
	for x := range 10 {
		if fb.CellAt(x, 0).Content == "" {
			t.Errorf("Integration: cell (%d,0) should be painted", x)
		}
	}
	// Cells 10..29 must remain empty.
	for x := 10; x < 30; x++ {
		if fb.CellAt(x, 0).Content != "" {
			t.Errorf("Integration: cell (%d,0) must be clipped, got %q", x, fb.CellAt(x, 0).Content)
		}
	}
}

// TestPaint_Integration_VisibleOverflow10Wide verifies that OverflowVisible
// allows a 30-char text to spill past a 10-wide container.
func TestPaint_Integration_VisibleOverflow10Wide(t *testing.T) {
	parentStyle := &style.Computed{OverflowX: style.OverflowVisible, OverflowY: style.OverflowVisible, Opacity: 1}
	childStyle := &style.Computed{Opacity: 1}

	text30 := "012345678901234567890123456789" // 30 chars
	childFrag := makeTextFrag(text30, childStyle)
	parentFrag := makeBoxFrag(
		layout.Size{Width: 10, Height: 3},
		parentStyle,
		layout.FragmentLink{Offset: layout.Point{}, Fragment: childFrag},
	)

	fb := NewFrameBuffer(0, 0, 40, 3)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, parentFrag, layout.Point{}, fb)

	// All 30 cells should be painted (spill allowed).
	for x := range 30 {
		if fb.CellAt(x, 0).Content == "" {
			t.Errorf("VisibleOverflow: cell (%d,0) should be painted", x)
		}
	}
}

func TestPaint_IsTransparent(t *testing.T) {
	tests := []struct {
		name string
		c    color.Color
		want bool
	}{
		{"Nil", nil, true},
		{"Transparent", color.Transparent, true},
		{"RGBA 0", color.RGBA{0, 0, 0, 0}, true},
		{"RGBA 1", color.RGBA{0, 0, 0, 1}, false},
		{"Opaque Red", color.RGBA{255, 0, 0, 255}, false},
		{"TerminalDefault", style.TerminalDefault, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isTransparent(tt.c); got != tt.want {
				t.Errorf("isTransparent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPaint_DebugXRay(t *testing.T) {
	// Content: 1x1
	// Padding: 1 -> Padding Box: 3x3
	// Border: 1 -> Border Box: 5x5
	// Margin: 1 -> Margin Box: 7x7
	// Origin (border-box): (1,1)

	s := &style.Computed{
		Margin:  style.EdgeAll(1),
		Padding: style.EdgeAll(1),
		Border:  style.SingleBorder(),
		Opacity: 1,
	}

	frag := makeBoxFrag(layout.Size{Width: 5, Height: 5}, s)

	fb := NewFrameBuffer(0, 0, 7, 7)
	pe := NewPaintEngine()
	pe.DebugXRay = true

	pe.PaintFragment(nil, frag, layout.Point{X: 1, Y: 1}, fb)

	// Check colors
	// Margin area & Border area: Red (100, 0, 0)
	// Padding area: Green (0, 100, 0)
	// Content area: Blue (0, 0, 100)

	marginColor := color.RGBA{100, 0, 0, 255}
	paddingColor := color.RGBA{0, 100, 0, 255}
	contentColor := color.RGBA{0, 0, 100, 255}

	// Cell (0,0) should be margin color
	if c := fb.CellAt(0, 0).Bg; c != marginColor {
		t.Errorf("expected margin color at (0,0), got %v", c)
	}

	// Cell (1,1) is border, should be margin color (since it's outside padding box)
	if c := fb.CellAt(1, 1).Bg; c != marginColor {
		t.Errorf("expected margin color at (1,1) [border], got %v", c)
	}

	// Cell (2,2) should be padding color
	if c := fb.CellAt(2, 2).Bg; c != paddingColor {
		t.Errorf("expected padding color at (2,2), got %v", c)
	}

	// Cell (3,3) should be content color
	if c := fb.CellAt(3, 3).Bg; c != contentColor {
		t.Errorf("expected content color at (3,3), got %v", c)
	}
}

func TestPaint_DebugXRay_Clipping(t *testing.T) {
	// Parent: 5x5, overflow: hidden
	// Child: at (4,4) with margin 2.
	// Child's Margin Box starts at (2,2) relative to parent origin.
	// Parent size 5x5.
	// Child margin box should be clipped by parent content box at x=5, y=5.

	parentStyle := &style.Computed{OverflowX: style.OverflowHidden, OverflowY: style.OverflowHidden, Opacity: 1}
	childStyle := &style.Computed{Margin: style.EdgeAll(2), Opacity: 1}

	childFrag := makeBoxFrag(layout.Size{Width: 1, Height: 1}, childStyle)
	parentFrag := makeBoxFrag(layout.Size{Width: 5, Height: 5}, parentStyle,
		layout.FragmentLink{Offset: layout.Pt(4, 4), Fragment: childFrag})

	fb := NewFrameBuffer(0, 0, 10, 10)
	pe := NewPaintEngine()
	pe.DebugXRay = true

	pe.PaintFragment(nil, parentFrag, layout.Point{X: 0, Y: 0}, fb)

	marginColor := color.RGBA{100, 0, 0, 255}

	// (2,2) should be margin color (it's inside parent 5x5)
	if c := fb.CellAt(2, 2).Bg; c != marginColor {
		t.Errorf("expected margin color at (2,2), got %v", c)
	}

	// (5,2) should be nil (clipped by parent)
	if c := fb.CellAt(5, 2).Bg; c != nil {
		t.Errorf("expected clipped at (5,2), got %v", c)
	}
}

// =============================================================================
// drawBorder clip-stack tests
//
// These tests exercise the fix applied in paint/engine.go that clips the four
// border-drawing loops to the current clipStack rectangle.  Before the fix,
// every loop iterated over the full fragment width/height regardless of the
// visible clip region.  When a fragment had a pathologically large height
// (e.g. Percent(100) resolving to ≈ InfiniteBlockSize ≈ 1 073 741 823) the
// loops would iterate billions of times, hanging the paint engine.
//
// Each test drives PaintFragment so the clipStack is initialised exactly as
// the engine does in production (initialised to the framebuffer bounds).
// =============================================================================

// makeBorderedFrag builds a fragment with a single-line border and the given
// logical size.
func makeBorderedFrag(size layout.Size) *layout.Fragment {
	s := &style.Computed{
		Border:  style.SingleBorder(),
		Opacity: 1,
	}
	return &layout.Fragment{
		Size: size,
		Node: &mockNode{s: s},
	}
}

// TestDrawBorder_FullyVisible verifies that when a bordered fragment fits
// entirely within the clip rect all four edges are drawn.
func TestDrawBorder_FullyVisible(t *testing.T) {
	frag := makeBorderedFrag(layout.Size{Width: 5, Height: 3})
	fb := NewFrameBuffer(0, 0, 10, 5)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, frag, layout.Point{}, fb)

	// Top edge: y=0, x in [0,4]
	for x := range 5 {
		if fb.CellAt(x, 0).BorderStyle == BorderNone {
			t.Errorf("FullyVisible: expected border at (%d,0)", x)
		}
	}
	// Bottom edge: y=2
	for x := range 5 {
		if fb.CellAt(x, 2).BorderStyle == BorderNone {
			t.Errorf("FullyVisible: expected border at (%d,2)", x)
		}
	}
	// Left edge: x=0
	for y := range 3 {
		if fb.CellAt(0, y).BorderStyle == BorderNone {
			t.Errorf("FullyVisible: expected border at (0,%d)", y)
		}
	}
	// Right edge: x=4
	for y := range 3 {
		if fb.CellAt(4, y).BorderStyle == BorderNone {
			t.Errorf("FullyVisible: expected border at (4,%d)", y)
		}
	}
}

// TestDrawBorder_TopEdgeClipped verifies that the top border row is not drawn
// when it falls above the clip rect (framebuffer starts at y=1).
func TestDrawBorder_TopEdgeClipped(t *testing.T) {
	frag := makeBorderedFrag(layout.Size{Width: 5, Height: 3})
	// Framebuffer starts at absolute y=1; the fragment is painted at y=0.
	fb := NewFrameBuffer(0, 1, 5, 3)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, frag, layout.Point{X: 0, Y: 0}, fb)

	// y=0 is outside the framebuffer → CellAt returns an empty Cell.
	for x := range 5 {
		if fb.CellAt(x, 0).BorderStyle != BorderNone {
			t.Errorf("TopEdgeClipped: unexpected border at (%d,0)", x)
		}
	}
	// Bottom edge (y=2) is inside the framebuffer.
	for x := range 5 {
		if fb.CellAt(x, 2).BorderStyle == BorderNone {
			t.Errorf("TopEdgeClipped: expected bottom border at (%d,2)", x)
		}
	}
}

// TestDrawBorder_BottomEdgeClipped verifies that the bottom border row is not
// drawn when it falls below the clip rect (framebuffer only 3 rows, fragment 4 tall).
func TestDrawBorder_BottomEdgeClipped(t *testing.T) {
	frag := makeBorderedFrag(layout.Size{Width: 5, Height: 4})
	fb := NewFrameBuffer(0, 0, 5, 3) // rows 0-2 visible; row 3 clipped
	pe := NewPaintEngine()
	pe.PaintFragment(nil, frag, layout.Point{}, fb)

	// Bottom edge (y=3) must not appear.
	for x := range 5 {
		if fb.CellAt(x, 3).BorderStyle != BorderNone {
			t.Errorf("BottomEdgeClipped: unexpected border at (%d,3)", x)
		}
	}
	// Top edge (y=0) must still be present.
	for x := range 5 {
		if fb.CellAt(x, 0).BorderStyle == BorderNone {
			t.Errorf("BottomEdgeClipped: expected top border at (%d,0)", x)
		}
	}
}

// TestDrawBorder_LeftEdgeClipped verifies that the left border column is not
// drawn when the fragment is painted at x=-1 (left column outside framebuffer).
func TestDrawBorder_LeftEdgeClipped(t *testing.T) {
	frag := makeBorderedFrag(layout.Size{Width: 5, Height: 3})
	fb := NewFrameBuffer(0, 0, 10, 5)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, frag, layout.Point{X: -1, Y: 0}, fb)

	// x=-1 is outside framebuffer → empty.
	for y := range 3 {
		if fb.CellAt(-1, y).BorderStyle != BorderNone {
			t.Errorf("LeftEdgeClipped: unexpected border at (-1,%d)", y)
		}
	}
	// Right edge is at abs x = -1+5-1 = 3, which is inside the framebuffer.
	for y := range 3 {
		if fb.CellAt(3, y).BorderStyle == BorderNone {
			t.Errorf("LeftEdgeClipped: expected right border at (3,%d)", y)
		}
	}
}

// TestDrawBorder_RightEdgeClipped verifies that the right border column is not
// drawn when it falls beyond the framebuffer (fragment 8 wide, framebuffer 5 wide).
func TestDrawBorder_RightEdgeClipped(t *testing.T) {
	frag := makeBorderedFrag(layout.Size{Width: 8, Height: 3})
	fb := NewFrameBuffer(0, 0, 5, 3) // columns 5-7 clipped
	pe := NewPaintEngine()
	pe.PaintFragment(nil, frag, layout.Point{}, fb)

	// Right edge at x=7 must not appear.
	for y := range 3 {
		if fb.CellAt(7, y).BorderStyle != BorderNone {
			t.Errorf("RightEdgeClipped: unexpected border at (7,%d)", y)
		}
	}
	// Left edge (x=0) must still be present.
	for y := range 3 {
		if fb.CellAt(0, y).BorderStyle == BorderNone {
			t.Errorf("RightEdgeClipped: expected left border at (0,%d)", y)
		}
	}
}

// TestDrawBorder_HorizontalEdgesPartiallyClipped verifies that horizontal
// edges (top/bottom) are drawn only for the x-range that overlaps the clip.
//
// Fragment: 10 wide × 3 tall, painted at x=0.
// Framebuffer: 6 wide, starting at absolute x=2 → clip x=[2,7].
// Expected: top/bottom border only at x=2..7.
func TestDrawBorder_HorizontalEdgesPartiallyClipped(t *testing.T) {
	frag := makeBorderedFrag(layout.Size{Width: 10, Height: 3})
	fb := NewFrameBuffer(2, 0, 6, 3) // absolute x: 2..7
	pe := NewPaintEngine()
	pe.PaintFragment(nil, frag, layout.Point{X: 0, Y: 0}, fb)

	// x=2..7 (inside framebuffer) on top row should have borders.
	for x := 2; x < 8; x++ {
		if fb.CellAt(x, 0).BorderStyle == BorderNone {
			t.Errorf("HorizPartialClip: expected top border at (%d,0)", x)
		}
	}
	// x=0..1 are outside framebuffer → empty.
	for x := range 2 {
		if fb.CellAt(x, 0).BorderStyle != BorderNone {
			t.Errorf("HorizPartialClip: unexpected border at (%d,0)", x)
		}
	}
	// x=8..9 are outside framebuffer → empty.
	for x := 8; x < 10; x++ {
		if fb.CellAt(x, 0).BorderStyle != BorderNone {
			t.Errorf("HorizPartialClip: unexpected border at (%d,0)", x)
		}
	}
}

// TestDrawBorder_VerticalEdgesPartiallyClipped verifies that vertical edges
// (left/right) are drawn only for the y-range that overlaps the clip.
//
// Fragment: 3 wide × 10 tall, painted at y=0.
// Framebuffer: 3 wide × 6 tall, starting at absolute y=2 → clip y=[2,7].
// Expected: left/right border only at y=2..7.
func TestDrawBorder_VerticalEdgesPartiallyClipped(t *testing.T) {
	frag := makeBorderedFrag(layout.Size{Width: 3, Height: 10})
	fb := NewFrameBuffer(0, 2, 3, 6) // absolute y: 2..7
	pe := NewPaintEngine()
	pe.PaintFragment(nil, frag, layout.Point{X: 0, Y: 0}, fb)

	// Rows 2..7 should have left border.
	for y := 2; y < 8; y++ {
		if fb.CellAt(0, y).BorderStyle == BorderNone {
			t.Errorf("VertPartialClip: expected left border at (0,%d)", y)
		}
	}
	// Rows 0..1 outside framebuffer → empty.
	for y := range 2 {
		if fb.CellAt(0, y).BorderStyle != BorderNone {
			t.Errorf("VertPartialClip: unexpected border at (0,%d)", y)
		}
	}
	// Rows 8..9 outside framebuffer → empty.
	for y := 8; y < 10; y++ {
		if fb.CellAt(0, y).BorderStyle != BorderNone {
			t.Errorf("VertPartialClip: unexpected border at (0,%d)", y)
		}
	}
}

// TestDrawBorder_HugeHeightClippedToViewport is the direct regression test for
// the infinite-loop hang: before the fix, a fragment with height ≈ 1 billion
// caused the vertical border loops to iterate billions of times.
//
// This test uses height=1_000_000 inside a 5-row viewport. It MUST complete in
// milliseconds; a re-introduced regression would cause a multi-second hang that
// the Go test timeout would catch.
func TestDrawBorder_HugeHeightClippedToViewport(t *testing.T) {
	const hugeHeight = 1_000_000
	const viewportH = 5
	const viewportW = 20

	frag := makeBorderedFrag(layout.Size{Width: viewportW, Height: hugeHeight})
	fb := NewFrameBuffer(0, 0, viewportW, viewportH)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, frag, layout.Point{}, fb)

	// Top border row (y=0) is within the viewport.
	for x := range viewportW {
		if fb.CellAt(x, 0).BorderStyle == BorderNone {
			t.Errorf("HugeHeight: expected top border at (%d,0)", x)
		}
	}
	// Rows 1..viewportH-2 are interior: only left (x=0) and right (x=w-1) borders.
	for y := 1; y < viewportH-1; y++ {
		if fb.CellAt(0, y).BorderStyle == BorderNone {
			t.Errorf("HugeHeight: expected left border at (0,%d)", y)
		}
		if fb.CellAt(viewportW-1, y).BorderStyle == BorderNone {
			t.Errorf("HugeHeight: expected right border at (%d,%d)", viewportW-1, y)
		}
		for x := 1; x < viewportW-1; x++ {
			if fb.CellAt(x, y).BorderStyle != BorderNone {
				t.Errorf("HugeHeight: unexpected interior border at (%d,%d)", x, y)
			}
		}
	}
	// Bottom border (y=hugeHeight-1) is far outside the viewport → not written.
	for x := range viewportW {
		if fb.CellAt(x, hugeHeight-1).BorderStyle != BorderNone {
			t.Errorf("HugeHeight: unexpected bottom border at (%d,%d)", x, hugeHeight-1)
		}
	}
}

// TestDrawBorder_HugeWidthClippedToViewport mirrors the height regression test
// for the horizontal axis.
func TestDrawBorder_HugeWidthClippedToViewport(t *testing.T) {
	const hugeWidth = 1_000_000
	const viewportW = 5
	const viewportH = 20

	frag := makeBorderedFrag(layout.Size{Width: hugeWidth, Height: viewportH})
	fb := NewFrameBuffer(0, 0, viewportW, viewportH)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, frag, layout.Point{}, fb)

	// Left edge (x=0) is in viewport for all rows.
	for y := range viewportH {
		if fb.CellAt(0, y).BorderStyle == BorderNone {
			t.Errorf("HugeWidth: expected left border at (0,%d)", y)
		}
	}
	// Top edge: columns 1..viewportW-1 in row 0 should be border.
	for x := 1; x < viewportW; x++ {
		if fb.CellAt(x, 0).BorderStyle == BorderNone {
			t.Errorf("HugeWidth: expected top border at (%d,0)", x)
		}
	}
	// Right border (x=hugeWidth-1) is far outside → not written.
	for y := range viewportH {
		if fb.CellAt(hugeWidth-1, y).BorderStyle != BorderNone {
			t.Errorf("HugeWidth: unexpected right border at (%d,%d)", hugeWidth-1, y)
		}
	}
}

// TestDrawBorder_AllEdgesClipped verifies that no cells are written when the
// entire fragment is painted off-screen (origin far below the framebuffer).
func TestDrawBorder_AllEdgesClipped(t *testing.T) {
	frag := makeBorderedFrag(layout.Size{Width: 5, Height: 3})
	fb := NewFrameBuffer(0, 0, 10, 5)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, frag, layout.Point{X: 0, Y: 10}, fb) // entirely below viewport

	for y := range 5 {
		for x := range 10 {
			if fb.CellAt(x, y).BorderStyle != BorderNone {
				t.Errorf("AllEdgesClipped: unexpected border at (%d,%d)", x, y)
			}
		}
	}
}

// TestDrawBorder_NestedClipRestrictsBorder verifies that a child border is
// clipped by the ancestor's overflow:hidden content-box, not just the global
// framebuffer bounds.
func TestDrawBorder_NestedClipRestrictsBorder(t *testing.T) {
	childStyle := &style.Computed{
		Border:  style.SingleBorder(),
		Opacity: 1,
	}
	childFrag := &layout.Fragment{
		Size: layout.Sz(8, 4),
		Node: &mockNode{s: childStyle},
	}

	outerStyle := &style.Computed{
		Border:    style.SingleBorder(),
		OverflowX: style.OverflowHidden,
		OverflowY: style.OverflowHidden,
		Opacity:   1,
	}
	outerFrag := &layout.Fragment{
		Size: layout.Sz(10, 5),
		Node: &mockNode{s: outerStyle},
		Children: []layout.FragmentLink{
			{Offset: layout.Pt(1, 1), Fragment: childFrag},
		},
	}

	fb := NewFrameBuffer(0, 0, 15, 8)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, outerFrag, layout.Point{}, fb)

	// Child's top border is at abs y=1 (outer origin 0 + child offset 1).
	// Outer content-box clip starts at y=1 (1-cell border), so y=1 is visible.
	for x := 1; x < 9; x++ {
		if fb.CellAt(x, 1).BorderStyle == BorderNone {
			t.Errorf("NestedClip: expected child top border at (%d,1)", x)
		}
	}
	// Nothing should be painted beyond the outer fragment's bounds (y >= 5).
	for x := range 15 {
		if fb.CellAt(x, 5).BorderStyle != BorderNone {
			t.Errorf("NestedClip: unexpected border outside outer at (%d,5)", x)
		}
	}
}

func TestFrameBuffer_ColorBlending(t *testing.T) {
	red := color.RGBA{255, 0, 0, 255}
	blue := color.RGBA{0, 0, 255, 255}
	transparent := color.Transparent
	semiRed := color.RGBA{255, 0, 0, 128}

	tests := []struct {
		name   string
		parent color.Color
		child  color.Color
		want   color.Color
	}{
		{
			name:   "Solid parent, Solid child",
			parent: blue,
			child:  red,
			want:   red,
		},
		{
			name:   "Solid parent, Semi-transparent child",
			parent: blue,
			child:  semiRed,
			want:   color.RGBA{128, 0, 127, 255}, // Blended blue and red
		},
		{
			name:   "Solid parent, Straight NRGBA child",
			parent: blue,
			child:  color.NRGBA{R: 255, G: 0, B: 0, A: 128},
			want:   color.RGBA{128, 0, 127, 255}, // No double premultiplication
		},
		{
			name:   "Solid parent, style.RGBA child",
			parent: blue,
			child:  style.RGBA(255, 0, 0, 128),
			want:   color.RGBA{128, 0, 127, 255},
		},
		{
			name:   "Solid parent, 8-digit Hex child",
			parent: blue,
			child:  style.Hex("#ff000080"),
			want:   color.RGBA{128, 0, 127, 255},
		},
		{
			name:   "Solid parent, Premultiplied RGBA child",
			parent: blue,
			child:  color.RGBA{R: 128, G: 0, B: 0, A: 128},
			want:   color.RGBA{128, 0, 127, 255}, // Un-premultiplied to 255,0,0 @ 128
		},
		{
			name:   "Transparent parent, Semi-transparent child",
			parent: transparent,
			child:  semiRed,
			want:   color.RGBA{128, 0, 0, 255}, // Blended with black fallback
		},
		{
			name:   "TerminalDefault child",
			parent: blue,
			child:  style.TerminalDefault,
			want:   blue,
		},
		{
			name:   "TerminalDefault parent, Semi-transparent child",
			parent: style.TerminalDefault,
			child:  semiRed,
			want:   color.RGBA{128, 0, 0, 255}, // Blended with black fallback
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fb := NewFrameBuffer(0, 0, 1, 1)
			// Write the parent color first
			fb.Set(0, 0, Cell{
				Cell: backend.Cell{
					Bg: tt.parent,
				},
			})
			// Write the child color on top
			fb.Set(0, 0, Cell{
				Cell: backend.Cell{
					Bg: tt.child,
				},
			})
			got := fb.CellAt(0, 0).Bg
			if got != tt.want {
				t.Errorf("blend result = %v; want %v", got, tt.want)
			}
		})
	}
}

func TestPaintTextTrailingZeroAdvance(t *testing.T) {
	for _, tc := range []struct {
		name   string
		prefix []layout.ShapedCluster
		x      int
	}{
		{"alone", nil, 0},
		{"after text", []layout.ShapedCluster{{Bytes: []byte("x"), Advance: 1}}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fb := NewFrameBuffer(0, 0, 2, 1)
			pe := NewPaintEngine()
			pe.rootSurface = fb
			space := layout.ShapedCluster{Bytes: []byte(" ")}
			frag := &layout.Fragment{Text: append(tc.prefix, space)}
			base := backend.Cell{Style: backend.CellBold}
			pe.paintText(frag, geom.CellPoint{}, base, blend.Normal)
			got := fb.CellAt(tc.x, 0)
			if got.Content != " " || got.Style != base.Style || got.Width != 0 {
				t.Errorf("trailing cell = %+v, want bold zero-advance space", got)
			}
		})
	}
}

func benchmarkCell() (*Canvas, *backend.Cell) {
	buf := backend.NewBuffer(1, 1)
	fb := new(Canvas)
	fb.Bind(buf)
	return fb, &buf.Cells[0]
}

func BenchmarkFrameBuffer_ColorBlending(b *testing.B) {
	fb, dst := benchmarkCell()
	parent := color.RGBA{0, 0, 255, 255}
	child := color.RGBA{255, 0, 0, 128}

	// Warm cache
	fb.Set(0, 0, Cell{Cell: backend.Cell{Bg: parent}})
	fb.Set(0, 0, Cell{Cell: backend.Cell{Bg: child}})

	cell := Cell{Cell: backend.Cell{Bg: child}}

	b.ReportAllocs()
	for b.Loop() {
		// Set parent first, then overlay child
		dst.Bg = parent
		fb.Set(0, 0, cell)
	}
}

func TestPaint_ZeroWidthBorder(t *testing.T) {
	pe := NewPaintEngine()
	fb := NewFrameBuffer(0, 0, 10, 10)

	styleObj := &style.Computed{
		Border:  style.SingleBorder(),
		Opacity: 1,
	}

	frag := makeBoxFrag(layout.Size{Width: 0, Height: 10}, styleObj)

	pe.PaintFragment(nil, frag, layout.Point{X: 5, Y: 0}, fb)

	// Since width is 0, no cells in the framebuffer should be painted with any border or content.
	// Specifically, it should not paint at x = 4 (which is x + width - 1 = 5 - 1 = 4).
	for y := range 10 {
		for x := range 10 {
			c := fb.CellAt(x, y)
			if c.BorderStyle != BorderNone || c.Content != "" {
				t.Errorf("Expected cell at (%d,%d) to be empty, got Content=%q, BorderStyle=%v", x, y, c.Content, c.BorderStyle)
			}
		}
	}
}

// buildBenchTree constructs a flat fragment tree with nChildren text fragments,
// each 1 cell wide and 1 cell tall, laid out in a single row. The root fragment
// carries the given computed style (used to control overflow).
func buildBenchTree(n int, rootStyle *style.Computed) *layout.Fragment {
	childStyle := &style.Computed{Opacity: 1}
	children := make([]layout.FragmentLink, n)
	for i := range children {
		children[i] = layout.FragmentLink{
			Offset: layout.Pt(layout.Unit(i), 0),
			Fragment: &layout.Fragment{
				Size: layout.Sz(1, 1),
				Node: &mockNode{s: childStyle},
				Text: []layout.ShapedCluster{{Bytes: []byte("x"), Advance: 1}},
			},
		}
	}
	return &layout.Fragment{
		Size:     layout.Sz(layout.Unit(n), 1),
		Node:     &mockNode{s: rootStyle},
		Children: children,
	}
}

// buildDeepBenchTree builds a linear chain of depth wrapper fragments, each
// carrying nLeaves text-cell children at the deepest level. Every intermediate
// node uses wrapStyle (typically OverflowHidden) and contains a single child.
// Total nodes = depth + nLeaves, so the tree is O(depth + nLeaves).
func buildDeepBenchTree(depth, nLeaves int, wrapStyle, leafStyle *style.Computed) *layout.Fragment {
	// Build the leaf level: nLeaves side-by-side text cells.
	leaves := make([]layout.FragmentLink, nLeaves)
	for i := range leaves {
		leaves[i] = layout.FragmentLink{
			Offset: layout.Pt(layout.Unit(i), 0),
			Fragment: &layout.Fragment{
				Size: layout.Sz(1, 1),
				Node: &mockNode{s: leafStyle},
				Text: []layout.ShapedCluster{{Bytes: []byte("x"), Advance: 1}},
			},
		}
	}
	current := &layout.Fragment{
		Size:     layout.Sz(layout.Unit(nLeaves), 1),
		Node:     &mockNode{s: leafStyle},
		Children: leaves,
	}

	// Wrap current in depth wrapper fragments, each with OverflowHidden.
	for range depth {
		current = &layout.Fragment{
			Size: layout.Sz(layout.Unit(nLeaves), 1),
			Node: &mockNode{s: wrapStyle},
			Children: []layout.FragmentLink{
				{Offset: layout.Point{}, Fragment: current},
			},
		}
	}
	return current
}

func BenchmarkPaint_Scrollbars(b *testing.B) {
	s := style.S().OverflowY(style.OverflowScroll).ScrollbarY(true).Apply(style.DefaultStyle())
	for _, tc := range []struct {
		name   string
		height layout.Unit
	}{
		{"fitting", 12},
		{"overflow", 48},
	} {
		b.Run(tc.name, func(b *testing.B) {
			child := &layout.Fragment{Size: layout.Sz(60, tc.height), Node: &mockNode{s: &s}}
			frag := &layout.Fragment{
				Size:          layout.Sz(80, 24),
				Node:          &mockNode{s: &s},
				Metrics:       term.LayoutMetrics(),
				HasScrollbarY: true,
				Children:      []layout.FragmentLink{{Fragment: child}},
			}
			fb := NewFrameBuffer(0, 0, 80, 24)
			pe := &PaintEngine{}
			b.ReportAllocs()
			for b.Loop() {
				fb.resetMetadata()
				pe.PaintFragment(nil, frag, layout.Point{}, fb)
			}
		})
	}
}

// BenchmarkPaint_NoOverflow measures the paint overhead when every node has
// OverflowVisible (the default fast path). The new overflowClips branch must
// cost < 3 % relative to a baseline.
func BenchmarkPaint_NoOverflow(b *testing.B) {
	const nChildren = 100
	visibleStyle := &style.Computed{
		OverflowX: style.OverflowVisible,
		OverflowY: style.OverflowVisible,
		Opacity:   1,
	}
	frag := buildBenchTree(nChildren, visibleStyle)
	fb := NewFrameBuffer(0, 0, nChildren, 1)
	pe := &PaintEngine{}

	for b.Loop() {
		fb.resetMetadata()
		pe.PaintFragment(nil, frag, layout.Point{}, fb)
	}
}

// BenchmarkPaint_DeepNestedClips measures the paint overhead for a 5-deep
// linear chain of Hidden-overflow wrapper nodes, each enclosing 50 leaf text
// cells. This exercises the clippedSurface allocation path under realistic
// nesting depth without exponential node growth.
func BenchmarkPaint_DeepNestedClips(b *testing.B) {
	const depth = 5
	const nLeaves = 50
	hiddenStyle := &style.Computed{
		OverflowX: style.OverflowHidden,
		OverflowY: style.OverflowHidden,
		Opacity:   1,
	}
	leafStyle := &style.Computed{Opacity: 1}

	frag := buildDeepBenchTree(depth, nLeaves, hiddenStyle, leafStyle)
	fb := NewFrameBuffer(0, 0, nLeaves+10, depth+10)
	pe := &PaintEngine{}

	for b.Loop() {
		fb.resetMetadata()
		pe.PaintFragment(nil, frag, layout.Point{}, fb)
	}
}

func BenchmarkPaint_All(b *testing.B) {
	// A more complex tree to exercise all optimizations
	// 1000 nodes total, some offscreen, some with borders, some nested.
	const totalNodes = 1000
	const viewportWidth = 100
	const viewportHeight = 50

	root := &layout.Fragment{
		Size: layout.Sz(viewportWidth, 2000), // Very tall
		Node: &mockNode{s: &style.Computed{Opacity: 1}},
	}

	for i := range totalNodes {
		s := &style.Computed{Opacity: 1}
		if i%5 == 0 {
			s.Border = style.SingleBorder()
		}
		if i%10 == 0 {
			s.Background = color.RGBA{100, 100, 100, 255}
		}

		child := &layout.Fragment{
			Size: layout.Sz(20, 1),
			Node: &mockNode{s: s},
			Text: []layout.ShapedCluster{{Bytes: []byte("hello world"), Advance: 11}},
		}

		root.Children = append(root.Children, layout.FragmentLink{
			Offset:   layout.Pt(0, layout.Unit(i*2)),
			Fragment: child,
		})
	}

	pe := &PaintEngine{}
	fb := NewFrameBuffer(0, 0, viewportWidth, viewportHeight)

	b.Run("FullPaint", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			fb.resetMetadata()
			pe.Paint(nil, root, fb)
		}
	})
}

func BenchmarkResolveBorders(b *testing.B) {
	const w, h = 200, 60
	fb := NewFrameBuffer(0, 0, w, h)
	pe := NewPaintEngine()

	// Fill with some borders using the same mechanism as the engine
	pe.rootSurface = fb
	for y := 0; y < h; y += 2 {
		for x := 0; x < w; x += 2 {
			pe.setCell(x, y, Cell{Cell: backend.Cell{
				Content: "│",
				Fg:      color.RGBA{R: 255, G: 0, B: 0, A: 255},
				Bg:      color.RGBA{R: 0, G: 0, B: 255, A: 255},
			}, BorderStyle: BorderSingle})
		}
	}

	b.ReportAllocs()
	for b.Loop() {
		pe.resolveBorders(fb)
	}
}

func BenchmarkResolveCollapsedBorders(b *testing.B) {
	fb := NewFrameBuffer(0, 0, 99, 90)
	fb.borders.collapsed = true
	pe := NewPaintEngine()
	vertical := Cell{Cell: backend.Cell{Content: "│"}, BorderStyle: BorderSingle}
	horizontal := Cell{Cell: backend.Cell{Content: "─"}, BorderStyle: BorderSingle}
	for y := 0; y < 90; y += 3 {
		for x := 0; x < 99; x += 3 {
			fb.Set(x+1, y, vertical)
			fb.Set(x+1, y+2, vertical)
			for dx := range 3 {
				fb.Set(x+dx, y+1, horizontal)
			}
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		pe.resolveBorders(fb)
	}
}

func BenchmarkColorsEqual_IdenticalRGBA(b *testing.B) {
	c1 := color.Color(color.RGBA{R: 255, G: 100, B: 50, A: 255})
	c2 := color.Color(color.RGBA{R: 255, G: 100, B: 50, A: 255})

	for b.Loop() {
		_ = colorsEqual(c1, c2)
	}
}

func BenchmarkColorsEqual_DifferentRGBA(b *testing.B) {
	c1 := color.Color(color.RGBA{R: 255, G: 100, B: 50, A: 255})
	c2 := color.Color(color.RGBA{R: 250, G: 100, B: 50, A: 255})

	for b.Loop() {
		_ = colorsEqual(c1, c2)
	}
}

func TestPaint_HighlightTarget(t *testing.T) {
	// Target box at (2,2), size 7x5, margin=1, single border, padding=1, content="HI" at (4,4).
	// Sibling box at (12,2), size 5x3, background=#112233 — must remain untouched.
	targetStyle := &style.Computed{
		Margin:     style.EdgeValues[int]{Top: 1, Right: 1, Bottom: 1, Left: 1},
		Border:     style.SingleBorder(),
		Padding:    style.EdgeValues[int]{Top: 1, Right: 1, Bottom: 1, Left: 1},
		Foreground: color.RGBA{R: 255, G: 255, B: 255, A: 255},
		Background: color.RGBA{R: 10, G: 20, B: 30, A: 255},
		Opacity:    1,
	}
	siblingBg := color.RGBA{R: 17, G: 34, B: 51, A: 255}
	siblingStyle := &style.Computed{
		Background: siblingBg,
		Opacity:    1,
	}

	targetNode := &mockNode{s: targetStyle}
	textFrag := makeTextFrag("HI", &style.Computed{
		Foreground: color.RGBA{R: 255, G: 255, B: 255, A: 255},
		Background: color.Transparent,
		Opacity:    1,
	})
	targetFrag := &layout.Fragment{
		Size: layout.Sz(7, 5),
		Node: targetNode,
		Children: []layout.FragmentLink{
			{Offset: layout.Pt(2, 2), Fragment: textFrag},
		},
	}
	siblingFrag := makeBoxFrag(layout.Sz(5, 3), siblingStyle)
	rootFrag := makeBoxFrag(
		layout.Sz(20, 10),
		&style.Computed{Opacity: 1},
		layout.FragmentLink{Offset: layout.Pt(2, 2), Fragment: targetFrag},
		layout.FragmentLink{Offset: layout.Pt(12, 2), Fragment: siblingFrag},
	)

	fb := NewFrameBuffer(0, 0, 20, 10)
	pe := NewPaintEngine()
	pe.HighlightTarget = targetNode
	pe.Paint(nil, rootFrag, fb)

	// Margin cell at (1,1) -> orange highlightMarginBg
	if got := fb.CellAt(1, 1).Bg; !colorsEqual(got, highlightMarginBg) {
		t.Errorf("margin cell (1,1) Bg = %v, want %v", got, highlightMarginBg)
	}
	// Border top-left corner at (2,2) -> preserves resolved corner rune '┌' and orange Bg
	corner := fb.CellAt(2, 2)
	if corner.Content != "┌" {
		t.Errorf("border corner (2,2) Content = %q, want %q", corner.Content, "┌")
	}
	if !colorsEqual(corner.Bg, highlightMarginBg) {
		t.Errorf("border corner (2,2) Bg = %v, want %v", corner.Bg, highlightMarginBg)
	}
	// Padding cell at (3,3) -> green highlightPaddingBg
	if got := fb.CellAt(3, 3).Bg; !colorsEqual(got, highlightPaddingBg) {
		t.Errorf("padding cell (3,3) Bg = %v, want %v", got, highlightPaddingBg)
	}
	// Content cell at (4,4) -> preserves 'H', Fg, and gets blue highlightContentBg
	contentCell := fb.CellAt(4, 4)
	if contentCell.Content != "H" {
		t.Errorf("content cell (4,4) Content = %q, want %q", contentCell.Content, "H")
	}
	if !colorsEqual(contentCell.Bg, highlightContentBg) {
		t.Errorf("content cell (4,4) Bg = %v, want %v", contentCell.Bg, highlightContentBg)
	}
	// Sibling cell at (13,3) -> untouched sibling background
	if got := fb.CellAt(13, 3).Bg; !colorsEqual(got, siblingBg) {
		t.Errorf("sibling cell (13,3) Bg = %v, want %v", got, siblingBg)
	}
	// Unrelated empty cell at (0,0) -> untouched
	if got := fb.CellAt(0, 0).Bg; got != nil {
		t.Errorf("unrelated cell (0,0) Bg = %v, want nil", got)
	}

	// Clearing HighlightTarget removes highlight on next Paint.
	fb.Reset()
	pe.HighlightTarget = nil
	pe.Paint(nil, rootFrag, fb)
	if got := fb.CellAt(4, 4).Bg; colorsEqual(got, highlightContentBg) {
		t.Errorf("cleared highlight still tinted content cell (4,4) Bg = %v", got)
	}
}

func BenchmarkPaint_Highlight(b *testing.B) {
	targetStyle := &style.Computed{
		Margin:  style.EdgeValues[int]{Top: 1, Right: 1, Bottom: 1, Left: 1},
		Border:  style.SingleBorder(),
		Padding: style.EdgeValues[int]{Top: 1, Right: 1, Bottom: 1, Left: 1},
		Opacity: 1,
	}
	targetNode := &mockNode{s: targetStyle}
	targetFrag := &layout.Fragment{
		Size: layout.Sz(12, 6),
		Node: targetNode,
	}
	rootFrag := makeBoxFrag(
		layout.Sz(80, 24),
		&style.Computed{Opacity: 1},
		layout.FragmentLink{Offset: layout.Pt(4, 4), Fragment: targetFrag},
	)

	fb := NewFrameBuffer(0, 0, 80, 24)
	pe := NewPaintEngine()
	pe.HighlightTarget = targetNode

	b.ReportAllocs()
	for b.Loop() {
		fb.resetMetadata()
		pe.Paint(nil, rootFrag, fb)
	}
}

func TestPaintBackgroundClip(t *testing.T) {
	behind := style.RGB(20, 30, 40)
	fill := style.RGB(120, 130, 140)
	for _, box := range []struct {
		name   string
		style  style.Style
		mask   layout.EdgeMask
		border int
	}{
		{"plain", style.S(), 0, 0},
		{"border", style.S().Border(style.SingleBorder()), 0, 1},
		{"collapsed", style.S().Border(style.SingleBorder()).Display(style.DisplayTableCell).
			BorderCollapse(style.BorderCollapse), layout.EdgeLeft, 1},
	} {
		for _, tc := range []struct {
			clip  style.BackgroundClip
			inset int
		}{
			{style.BackgroundClipBorderBox, 0},
			{style.BackgroundClipPaddingBox, box.border},
			{style.BackgroundClipContentBox, box.border + 1},
		} {
			t.Run(box.name+"/"+tc.clip.String(), func(t *testing.T) {
				c := box.style.Padding(1).Background(fill).BackgroundClip(tc.clip).
					Apply(style.DefaultStyle())
				child := makeBoxFrag(layout.Sz(7, 5), &c)
				child.SuppressedBorders = box.mask
				root := makeBoxFrag(child.Size, &style.Computed{Background: behind, Opacity: 1},
					layout.FragmentLink{Fragment: child})
				fb := NewFrameBuffer(0, 0, 7, 5)
				NewPaintEngine().Paint(nil, root, fb)
				for y := range 5 {
					for x := range 7 {
						want := fill
						if min(x, y, 6-x, 4-y) < tc.inset || x == 0 && box.mask != 0 {
							want = behind
						}
						if got := fb.CellAt(x, y).Bg; got != want {
							t.Errorf("(%d,%d) background = %v, want %v", x, y, got, want)
						}
					}
				}
			})
		}
	}
}

func TestPaint_TableSuppressedBordersAndBgIsolation(t *testing.T) {
	// Left cell keeps right border (Double, Yellow); right cell suppresses left border
	// and has a Red background. Right cell's background must not overwrite the winning
	// double border at x=4, and junctions must still resolve cleanly.
	yellow := color.RGBA{R: 255, G: 220, B: 0, A: 255}
	red := color.RGBA{R: 180, G: 30, B: 30, A: 255}
	blue := color.RGBA{R: 30, G: 60, B: 180, A: 255}

	leftStyle := &style.Computed{
		Display:    style.DisplayTableCell,
		Border:     style.DoubleBorder().Color(yellow),
		Background: blue,
		Opacity:    1,
	}
	rightStyle := &style.Computed{
		Display:    style.DisplayTableCell,
		Border:     style.SingleBorder().Color(red),
		Background: red,
		Opacity:    1,
	}

	leftFrag := &layout.Fragment{
		Size: layout.Sz(5, 3),
		Node: &mockNode{s: leftStyle},
	}
	rightFrag := &layout.Fragment{
		Size:              layout.Sz(5, 3),
		Node:              &mockNode{s: rightStyle},
		SuppressedBorders: layout.EdgeLeft,
	}
	root := makeBoxFrag(
		layout.Sz(10, 4),
		&style.Computed{Opacity: 1},
		layout.FragmentLink{Offset: layout.Pt(0, 0), Fragment: leftFrag},
		layout.FragmentLink{Offset: layout.Pt(4, 0), Fragment: rightFrag},
	)

	fb := NewFrameBuffer(0, 0, 10, 4)
	pe := NewPaintEngine()
	pe.Paint(nil, root, fb)

	// Seam column x=4 belongs to left cell (DoubleBorder, Yellow, Bg=blue).
	if got := fb.CellAt(4, 1); got.Content != "║" || got.Fg != yellow || got.Bg != blue {
		t.Errorf("seam (4,1) = %+v, want Content='║' Fg=yellow Bg=blue", got)
	}
	if got := fb.CellAt(4, 0); got.Content != "╗" || got.Fg != yellow {
		t.Errorf("seam top corner (4,0) = %+v, want Content='╗' Fg=yellow", got)
	}
	// Right cell interior (5,1) keeps its Red background.
	if got := fb.CellAt(5, 1); got.Bg != red {
		t.Errorf("right cell interior (5,1) Bg = %+v, want red", got.Bg)
	}
}

func TestCollapsedJunctionBackgrounds(t *testing.T) {
	head, body := style.RGB(1, 2, 3), style.RGB(4, 5, 6)
	cell := func(bg color.Color) *layout.Fragment {
		return makeBoxFrag(layout.Sz(5, 3), &style.Computed{
			Display: style.DisplayTableCell, BorderCollapse: style.BorderCollapse,
			Background: bg, Border: style.SingleBorder(), Opacity: 1,
		})
	}
	top, bottom := cell(head), cell(body)
	bottom.SuppressedBorders = layout.EdgeTop
	root := makeBoxFrag(layout.Sz(5, 5), &style.Computed{Opacity: 1},
		layout.FragmentLink{Fragment: top},
		layout.FragmentLink{Offset: layout.Pt(0, 2), Fragment: bottom})
	fb := NewFrameBuffer(0, 0, 5, 5)
	NewPaintEngine().Paint(nil, root, fb)
	for _, tc := range []struct {
		x, y  int
		glyph string
		bg    color.Color
	}{
		{0, 2, "├", head}, {4, 2, "┤", head},
		{0, 3, "│", body}, {4, 3, "│", body},
	} {
		got := fb.CellAt(tc.x, tc.y)
		if got.Content != tc.glyph || got.Bg != tc.bg {
			t.Errorf("(%d,%d): got %q on %v, want %q on %v",
				tc.x, tc.y, got.Content, got.Bg, tc.glyph, tc.bg)
		}
	}
}

func BenchmarkPaint_CollapsedTable(b *testing.B) {
	cellStyle := &style.Computed{
		Display:        style.DisplayTableCell,
		BorderCollapse: style.BorderCollapse,
		Border:         style.SingleBorder(),
		Opacity:        1,
	}
	const cols, rows = 6, 12
	var children []layout.FragmentLink
	for r := range rows {
		for c := range cols {
			var mask layout.EdgeMask
			if r > 0 {
				mask |= layout.EdgeTop
			}
			if c > 0 {
				mask |= layout.EdgeLeft
			}
			frag := &layout.Fragment{
				Size:              layout.Sz(10, 3),
				Node:              &mockNode{s: cellStyle},
				SuppressedBorders: mask,
			}
			children = append(children, layout.FragmentLink{
				Offset:   layout.Pt(layout.Unit(c*9), layout.Unit(r*2)),
				Fragment: frag,
			})
		}
	}
	rootFrag := makeBoxFrag(layout.Sz(60, 26), &style.Computed{Opacity: 1}, children...)
	fb := NewFrameBuffer(0, 0, 60, 26)
	pe := NewPaintEngine()

	b.ReportAllocs()
	for b.Loop() {
		fb.resetMetadata()
		pe.Paint(nil, rootFrag, fb)
	}
}

func TestFrameBuffer_LightDarkSchemeFallback(t *testing.T) {
	semiBlack := style.RGBA(0, 0, 0, 128)

	fb := NewFrameBuffer(0, 0, 1, 1)
	// Dark/unspecified default: TerminalDefault blends over black (0,0,0).
	fb.Set(0, 0, Cell{Cell: backend.Cell{Bg: semiBlack}})
	if got := fb.CellAt(0, 0).Bg; got != (color.RGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("dark scheme blend = %v, want black", got)
	}

	// Switching to light scheme clears blendCache and blends over white (255,255,255).
	fb.Reset()
	fb.SetColorScheme(style.ColorSchemeLight)
	fb.Set(0, 0, Cell{Cell: backend.Cell{Bg: semiBlack}})
	if got := fb.CellAt(0, 0).Bg; got != (color.RGBA{R: 127, G: 127, B: 127, A: 255}) {
		t.Fatalf("light scheme blend = %v, want {127,127,127,255}", got)
	}
	if fb.DefaultFg() != (color.RGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("light DefaultFg = %v, want black", fb.DefaultFg())
	}

	// Switching back to dark clears cached light blend.
	fb.Reset()
	fb.SetColorScheme(style.ColorSchemeDark)
	fb.Set(0, 0, Cell{Cell: backend.Cell{Bg: semiBlack}})
	if got := fb.CellAt(0, 0).Bg; got != (color.RGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("dark scheme blend after switch = %v, want black", got)
	}
}

func TestFrameBuffer_ForegroundAlphaBlending(t *testing.T) {
	fb := NewFrameBuffer(0, 0, 4, 1)
	blue := color.RGBA{R: 0, G: 0, B: 255, A: 255}
	semiWhite := style.RGBA(255, 255, 255, 128)
	semiBlack := style.RGBA(0, 0, 0, 128)

	// 1. Translucent Fg against explicit cell Bg.
	fb.Set(0, 0, Cell{Cell: backend.Cell{Content: "A", Width: 1, Fg: semiWhite, Bg: blue}})
	if got := fb.CellAt(0, 0).Fg; got != (color.RGBA{R: 128, G: 128, B: 255, A: 255}) {
		t.Errorf("(0,0) Fg = %v, want {128,128,255,255}", got)
	}

	// 2. Translucent Fg with Transparent Bg resolves against underlying cell Bg.
	fb.Set(1, 0, Cell{Cell: backend.Cell{Content: " ", Width: 1, Bg: blue}})
	fb.Set(1, 0, Cell{Cell: backend.Cell{Content: "B", Width: 1, Fg: semiWhite, Bg: color.Transparent}})
	if got := fb.CellAt(1, 0).Fg; got != (color.RGBA{R: 128, G: 128, B: 255, A: 255}) {
		t.Errorf("(1,0) Fg = %v, want {128,128,255,255}", got)
	}

	// 3. Translucent Fg over empty cell resolves against scheme default Bg (dark -> black).
	fb.Set(2, 0, Cell{Cell: backend.Cell{Content: "C", Width: 1, Fg: semiWhite}})
	if got := fb.CellAt(2, 0).Fg; got != (color.RGBA{R: 128, G: 128, B: 128, A: 255}) {
		t.Errorf("(2,0) Fg = %v, want {128,128,128,255}", got)
	}

	// 4. TerminalDefault Fg stays TerminalDefault.
	fb.Set(3, 0, Cell{Cell: backend.Cell{Content: "D", Width: 1, Fg: style.TerminalDefault, Bg: blue}})
	if got := fb.CellAt(3, 0).Fg; got != style.TerminalDefault {
		t.Errorf("(3,0) Fg = %v, want TerminalDefault", got)
	}

	// 5. Light scheme empty backdrop blends translucent Fg against white.
	fb.Reset()
	fb.SetColorScheme(style.ColorSchemeLight)
	fb.Set(2, 0, Cell{Cell: backend.Cell{Content: "C", Width: 1, Fg: semiBlack}})
	if got := fb.CellAt(2, 0).Fg; got != (color.RGBA{R: 127, G: 127, B: 127, A: 255}) {
		t.Errorf("light (2,0) Fg = %v, want {127,127,127,255}", got)
	}
}

func TestPaint_TranslucentBackdropScrim(t *testing.T) {
	blue := color.RGBA{R: 0, G: 0, B: 255, A: 255}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	scrim := style.RGBA(0, 0, 0, 128)

	boxStyle := &style.Computed{
		Background: blue,
		Border:     style.SingleBorder().Color(white),
		Opacity:    1,
	}
	textStyle := &style.Computed{
		Foreground: white,
		Background: color.Transparent,
		Bold:       true,
		Opacity:    1,
	}
	baseFrag := makeBoxFrag(
		layout.Sz(6, 3),
		boxStyle,
		layout.FragmentLink{Offset: layout.Pt(1, 1), Fragment: makeTextFrag("HI", textStyle)},
	)
	scrimFrag := makeBoxFrag(
		layout.Sz(6, 3),
		&style.Computed{Background: scrim, Opacity: 1},
	)

	fb := NewFrameBuffer(0, 0, 8, 4)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, baseFrag, layout.Point{}, fb)
	pe.PaintFragment(nil, scrimFrag, layout.Point{}, fb)
	pe.ResolveBorders(nil, fb)

	// Underlying text 'H' at (1,1) must be preserved with Bold style, tinted Fg & Bg.
	h := fb.CellAt(1, 1)
	if h.Content != "H" || h.Width != 1 || h.Style&AttrBold == 0 {
		t.Fatalf("scrimmed text cell (1,1) = %+v, want Content='H' Width=1 Bold", h)
	}
	if h.Bg != (color.RGBA{R: 0, G: 0, B: 127, A: 255}) {
		t.Errorf("scrimmed text Bg = %v, want {0,0,127,255}", h.Bg)
	}
	if h.Fg != (color.RGBA{R: 127, G: 127, B: 127, A: 255}) {
		t.Errorf("scrimmed text Fg = %v, want {127,127,127,255}", h.Fg)
	}

	// Underlying border corner at (0,0) must preserve BorderStyle and glyph '┌' and tint Fg/Bg.
	corner := fb.CellAt(0, 0)
	if corner.Content != "┌" || corner.BorderStyle != BorderSingle {
		t.Fatalf("scrimmed corner (0,0) = %+v, want '┌' BorderSingle", corner)
	}
	if corner.Bg != (color.RGBA{R: 0, G: 0, B: 127, A: 255}) || corner.Fg != (color.RGBA{R: 127, G: 127, B: 127, A: 255}) {
		t.Errorf("scrimmed corner colors Fg=%v Bg=%v, want Fg={127,127,127,255} Bg={0,0,127,255}", corner.Fg, corner.Bg)
	}

	// Empty space cell (3,1) inside box had Fg=Transparent, must keep Fg=Transparent and tinted Bg.
	space := fb.CellAt(3, 1)
	if space.Content != " " || space.Bg != (color.RGBA{R: 0, G: 0, B: 127, A: 255}) {
		t.Errorf("scrimmed space (3,1) = %+v", space)
	}

	// Opaque overlay overwrites glyphs and clears BorderStyle.
	opaqueFrag := makeBoxFrag(
		layout.Sz(2, 2),
		&style.Computed{Background: color.RGBA{R: 10, G: 20, B: 30, A: 255}, Opacity: 1},
	)
	pe.PaintFragment(nil, opaqueFrag, layout.Point{}, fb)
	overwritten := fb.CellAt(0, 0)
	if overwritten.Content != " " || overwritten.BorderStyle != BorderNone {
		t.Errorf("opaque overwrite (0,0) = %+v, want space with BorderNone", overwritten)
	}
}

func TestPaint_Opacity(t *testing.T) {
	red := color.RGBA{R: 255, G: 0, B: 0, A: 255}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}

	t.Run("Opacity 0 hides element and entire subtree", func(t *testing.T) {
		parentStyle := &style.Computed{
			Background: red,
			Border:     style.SingleBorder().Color(white),
			Opacity:    0,
		}
		childStyle := &style.Computed{
			Background: white,
			Foreground: red,
			Opacity:    1,
		}
		frag := makeBoxFrag(
			layout.Sz(6, 4),
			parentStyle,
			layout.FragmentLink{Offset: layout.Pt(1, 1), Fragment: makeTextFrag("ABC", childStyle)},
		)

		fb := NewFrameBuffer(0, 0, 8, 6)
		pe := NewPaintEngine()
		pe.Paint(nil, frag, fb)

		for y := range 6 {
			for x := range 8 {
				c := fb.CellAt(x, y)
				if c.Content != "" || c.Bg != nil || c.Fg != nil || c.BorderStyle != BorderNone {
					t.Fatalf("Opacity(0) painted cell (%d,%d): %+v", x, y, c)
				}
			}
		}
	})

	t.Run("Nested Opacity multiplies across Bg, Fg, borders, and scrollbars", func(t *testing.T) {
		parentStyle := &style.Computed{
			Background: red,
			Border:     style.SingleBorder().Color(white),
			Opacity:    0.5,
		}
		childStyle := &style.Computed{
			Foreground: white,
			Background: color.Transparent,
			Opacity:    0.5,
		}
		sbStyle := &style.Computed{
			Foreground: white,
			OverflowY:  style.OverflowScroll,
			Scrollbar: style.Scrollbar{
				Y:          style.Some(true),
				TrackColor: style.Some[color.Color](white),
				ThumbColor: style.Some[color.Color](white),
			},
			Opacity: 0.5,
		}

		textFrag := makeTextFrag("X", childStyle)
		sbChild := makeBoxFrag(layout.Sz(1, 6), &style.Computed{Opacity: 1})
		sbFrag := &layout.Fragment{
			Size:          layout.Sz(2, 3),
			HasScrollbarY: true,
			Node:          &mockNode{s: sbStyle},
			Children: []layout.FragmentLink{
				{Offset: layout.Point{}, Fragment: sbChild},
			},
		}
		root := makeBoxFrag(
			layout.Sz(6, 4),
			parentStyle,
			layout.FragmentLink{Offset: layout.Pt(1, 1), Fragment: textFrag},
			layout.FragmentLink{Offset: layout.Pt(2, 1), Fragment: sbFrag},
		)

		fb := NewFrameBuffer(0, 0, 8, 6)
		pe := NewPaintEngine()
		pe.Paint(nil, root, fb)

		// Parent box Bg (red @ 0.5 over black) = {128, 0, 0, 255}
		if got := fb.CellAt(1, 2).Bg; got != (color.RGBA{R: 128, G: 0, B: 0, A: 255}) {
			t.Errorf("parent Bg = %v, want {128,0,0,255}", got)
		}
		// Parent border at (0,0): white @ 0.5 blended with parent Bg {128,0,0} = {191, 128, 128, 255}
		borderCell := fb.CellAt(0, 0)
		if borderCell.Content != "┌" {
			t.Errorf("border corner = %q, want '┌'", borderCell.Content)
		}
		if borderCell.Fg != (color.RGBA{R: 191, G: 128, B: 128, A: 255}) {
			t.Errorf("border Fg = %v, want {191,128,128,255}", borderCell.Fg)
		}
		// Child text 'X' at (1,1): alpha = 0.5 * 0.5 = 0.25 -> alpha=64 white over {128,0,0}
		textCell := fb.CellAt(1, 1)
		if textCell.Content != "X" {
			t.Errorf("text cell = %q, want 'X'", textCell.Content)
		}
		if textCell.Fg != (color.RGBA{R: 159, G: 64, B: 64, A: 255}) {
			t.Errorf("nested child Fg = %v, want {159,64,64,255}", textCell.Fg)
		}
		// Scrollbar track/thumb at x=3, y=1: alpha = 0.5 * 0.5 = 0.25 -> white@64 over {128,0,0}
		sbCell := fb.CellAt(3, 1)
		if sbCell.Fg != (color.RGBA{R: 159, G: 64, B: 64, A: 255}) {
			t.Errorf("scrollbar Fg = %v, want {159,64,64,255}", sbCell.Fg)
		}
	})
}

func BenchmarkFrameBuffer_ForegroundBlending(b *testing.B) {
	fb := NewFrameBuffer(0, 0, 1, 1)
	bg := color.RGBA{R: 10, G: 20, B: 40, A: 255}
	fg := style.RGBA(255, 255, 255, 128)
	cell := Cell{Cell: backend.Cell{Content: "A", Width: 1, Fg: fg, Bg: bg}}
	fb.Set(0, 0, cell)

	b.ReportAllocs()
	for b.Loop() {
		fb.Set(0, 0, cell)
	}
}

func BenchmarkFrameBuffer_BlendBackdrop(b *testing.B) {
	fb, dst := benchmarkCell()
	fb.Set(0, 0, Cell{Cell: backend.Cell{
		Content: "A",
		Width:   1,
		Fg:      color.RGBA{R: 255, G: 255, B: 255, A: 255},
		Bg:      color.RGBA{R: 0, G: 0, B: 255, A: 255},
	}})
	scrim := style.RGBA(0, 0, 0, 128)
	fb.BlendBackdrop(0, 0, scrim)

	b.ReportAllocs()
	for b.Loop() {
		dst.Fg = color.RGBA{R: 255, G: 255, B: 255, A: 255}
		dst.Bg = color.RGBA{R: 0, G: 0, B: 255, A: 255}
		fb.BlendBackdrop(0, 0, scrim)
	}
}

func BenchmarkPaint_Opacity(b *testing.B) {
	const nChildren = 100
	rootStyle := &style.Computed{
		Background: color.RGBA{R: 30, G: 40, B: 50, A: 255},
		Opacity:    0.5,
	}
	frag := buildBenchTree(nChildren, rootStyle)
	fb := NewFrameBuffer(0, 0, nChildren, 1)
	pe := &PaintEngine{}

	b.ReportAllocs()
	for b.Loop() {
		fb.resetMetadata()
		pe.PaintFragment(nil, frag, layout.Point{}, fb)
	}
}

func TestOpacityAllocations(t *testing.T) {
	for _, tc := range []struct {
		name string
		bg   color.Color
	}{
		{"opaque", color.RGBA{R: 30, A: 255}},
		{"translucent", color.NRGBA{R: 30, A: 128}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			allocs := func(children int) float64 {
				s := &style.Computed{Background: tc.bg, Opacity: 0.5}
				frag := buildBenchTree(children, s)
				fb := NewFrameBuffer(0, 0, children, 1)
				pe := NewPaintEngine()
				return testing.AllocsPerRun(20, func() {
					fb.resetMetadata()
					pe.PaintFragment(nil, frag, layout.Point{}, fb)
				})
			}
			if small, large := allocs(1), allocs(100); large > small {
				t.Errorf("opacity allocations grew from %.0f to %.0f", small, large)
			}
		})
	}
}

func TestPaint_BorderCustomVerbatim(t *testing.T) {
	b := style.Border{
		Edges:  style.EdgeAll(true),
		Styles: style.EdgeAll(style.BorderCustom),
		Glyphs: style.BorderGlyphs{
			H: "~", V: "!", TL: "+", TR: "+", BL: "+", BR: "+",
		},
	}
	boxStyle := &style.Computed{
		Display: style.DisplayBlock,
		Border:  b,
		Opacity: 1,
	}
	frag := &layout.Fragment{
		Size: layout.Sz(5, 3),
		Node: &mockNode{s: boxStyle},
	}
	fb := NewFrameBuffer(0, 0, 5, 3)
	pe := NewPaintEngine()
	pe.Paint(nil, frag, fb)

	if got := fb.CellAt(0, 0).Content; got != "+" {
		t.Errorf("TL = %q, want '+'", got)
	}
	if got := fb.CellAt(2, 0).Content; got != "~" {
		t.Errorf("Top = %q, want '~'", got)
	}
	if got := fb.CellAt(4, 0).Content; got != "+" {
		t.Errorf("TR = %q, want '+'", got)
	}
	if got := fb.CellAt(0, 1).Content; got != "!" {
		t.Errorf("Left = %q, want '!'", got)
	}
	if got := fb.CellAt(4, 1).Content; got != "!" {
		t.Errorf("Right = %q, want '!'", got)
	}
}

func TestFrameBuffer_ApplyBackdropFilter(t *testing.T) {
	fb := NewFrameBuffer(0, 0, 5, 2)
	bg := color.RGBA{R: 200, G: 100, B: 50, A: 255}
	fg := color.RGBA{R: 100, G: 200, B: 250, A: 255}

	// Cell with explicit Fg + Bg + Bold + BorderStyle.
	fb.Set(0, 0, Cell{
		Cell: backend.Cell{
			Content: "┌",
			Width:   1,
			Fg:      fg,
			Bg:      bg,
			Style:   AttrBold,
		},
		BorderStyle: BorderSingle,
	})
	// Cell with TerminalDefault Fg + visible glyph.
	fb.Set(1, 0, Cell{
		Cell: backend.Cell{
			Content: "A",
			Width:   1,
			Fg:      style.TerminalDefault,
			Bg:      bg,
		},
	})
	// Empty space cell with Transparent Fg and empty Bg (resolves via DefaultBg).
	fb.Set(2, 0, Cell{
		Cell: backend.Cell{
			Content: " ",
			Width:   1,
			Fg:      color.Transparent,
			Bg:      color.Transparent,
		},
	})
	// Cell outside clip rect stays untouched.
	fb.Set(4, 0, Cell{
		Cell: backend.Cell{
			Content: "Z",
			Width:   1,
			Fg:      fg,
			Bg:      bg,
		},
	})

	m := blend.Brightness(0.5)
	clipFilter := fb.Clip(geom.CellRect{Size: geom.CellSize{Width: 3, Height: 1}})
	for x := range 5 {
		clipFilter.ApplyBackdropFilter(x, 0, m)
	}

	c0 := fb.CellAt(0, 0)
	if c0.Content != "┌" || c0.Width != 1 || c0.Style != AttrBold || c0.BorderStyle != BorderSingle {
		t.Fatalf("cell (0,0) metadata altered: %+v", c0)
	}
	if c0.Bg != (color.RGBA{R: 100, G: 50, B: 25, A: 255}) {
		t.Errorf("cell (0,0) Bg = %v, want {100,50,25,255}", c0.Bg)
	}
	if c0.Fg != (color.RGBA{R: 50, G: 100, B: 125, A: 255}) {
		t.Errorf("cell (0,0) Fg = %v, want {50,100,125,255}", c0.Fg)
	}

	// Dark default Fg (255,255,255) * 0.5 = (128,128,128).
	c1 := fb.CellAt(1, 0)
	if c1.Content != "A" || c1.Fg != (color.RGBA{R: 128, G: 128, B: 128, A: 255}) {
		t.Errorf("cell (1,0) = %+v, want Fg={128,128,128,255}", c1)
	}

	// Space cell keeps Transparent Fg and filtered DefaultBg (0,0,0 -> 0,0,0).
	c2 := fb.CellAt(2, 0)
	if c2.Fg != color.Transparent || c2.Bg != (color.RGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Errorf("cell (2,0) = %+v, want Fg=Transparent Bg={0,0,0,255}", c2)
	}

	// Light scheme empty cell DefaultBg (255,255,255) -> invert(1) -> (0,0,0), DefaultFg (0,0,0) -> (255,255,255).
	fbLight := NewFrameBuffer(0, 0, 2, 1)
	fbLight.SetColorScheme(style.ColorSchemeLight)
	fbLight.Set(0, 0, Cell{Cell: backend.Cell{Content: "L", Width: 1, Fg: style.TerminalDefault}})
	fbLight.ApplyBackdropFilter(0, 0, blend.Invert(1))
	cl := fbLight.CellAt(0, 0)
	if cl.Fg != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) || cl.Bg != (color.RGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Errorf("light scheme inverted cell = %+v, want Fg=white Bg=black", cl)
	}

	// Cell outside clip rect (4,0) was untouched.
	c4 := fb.CellAt(4, 0)
	if c4.Bg != bg || c4.Fg != fg {
		t.Errorf("clipped cell (4,0) was modified: %+v", c4)
	}
}

func TestPaint_BackdropFilter_AllFiltersAndChained(t *testing.T) {
	baseBg := color.RGBA{R: 200, G: 100, B: 50, A: 255}
	baseFg := color.RGBA{R: 80, G: 160, B: 240, A: 255}

	filters := []struct {
		name string
		bf   style.BackdropFilter
	}{
		{"brightness", style.BackdropBrightness(0.5)},
		{"contrast", style.BackdropContrast(0.5)},
		{"grayscale", style.BackdropGrayscale(1)},
		{"saturate", style.BackdropSaturate(2)},
		{"invert", style.BackdropInvert(1)},
		{"sepia", style.BackdropSepia(1)},
		{"hue-rotate", style.BackdropHueRotate(90)},
		{"chained", style.BF().Brightness(0.8).Grayscale(0.5).Contrast(1.2)},
	}

	for _, tc := range filters {
		t.Run(tc.name, func(t *testing.T) {
			boxStyle := &style.Computed{
				Background: baseBg,
				Border:     style.SingleBorder().Color(baseFg),
				Opacity:    1,
			}
			textStyle := &style.Computed{
				Foreground: baseFg,
				Background: color.Transparent,
				Bold:       true,
				Opacity:    1,
			}
			baseFrag := makeBoxFrag(
				layout.Sz(6, 3),
				boxStyle,
				layout.FragmentLink{Offset: layout.Pt(1, 1), Fragment: makeTextFrag("HI", textStyle)},
			)

			bfCopy := tc.bf
			overlayFrag := makeBoxFrag(
				layout.Sz(4, 2),
				&style.Computed{
					Background:     color.Transparent,
					Opacity:        1,
					BackdropFilter: style.NewBackdropFilterRef(bfCopy),
				},
			)

			fb := NewFrameBuffer(0, 0, 8, 4)
			pe := NewPaintEngine()
			pe.PaintFragment(nil, baseFrag, layout.Point{}, fb)
			pe.PaintFragment(nil, overlayFrag, layout.Pt(0, 0), fb)
			pe.ResolveBorders(nil, fb)

			m := tc.bf.Matrix()
			wantBg := m.ApplyNRGBA(color.NRGBA{R: baseBg.R, G: baseBg.G, B: baseBg.B, A: 255})
			wantFg := m.ApplyNRGBA(color.NRGBA{R: baseFg.R, G: baseFg.G, B: baseFg.B, A: 255})

			h := fb.CellAt(1, 1)
			if h.Content != "H" || h.Style&AttrBold == 0 {
				t.Fatalf("filtered text (1,1) = %+v, want 'H' Bold", h)
			}
			if h.Bg != (color.RGBA{R: wantBg.R, G: wantBg.G, B: wantBg.B, A: 255}) {
				t.Errorf("filtered text Bg = %v, want %v", h.Bg, wantBg)
			}
			if h.Fg != (color.RGBA{R: wantFg.R, G: wantFg.G, B: wantFg.B, A: 255}) {
				t.Errorf("filtered text Fg = %v, want %v", h.Fg, wantFg)
			}

			corner := fb.CellAt(0, 0)
			if corner.Content != "┌" || corner.BorderStyle != BorderSingle {
				t.Fatalf("filtered corner (0,0) = %+v, want '┌' BorderSingle", corner)
			}

			// Outside overlay (x=4, y=1) stays unfiltered.
			outside := fb.CellAt(4, 1)
			if outside.Bg != baseBg {
				t.Errorf("unfiltered cell (4,1) Bg = %v, want %v", outside.Bg, baseBg)
			}
		})
	}
}

func TestPaint_BackdropFilter_WithTranslucentScrimAndClip(t *testing.T) {
	baseBg := color.RGBA{R: 200, G: 100, B: 50, A: 255}
	scrim := style.RGBA(0, 0, 0, 128)
	bf := style.BackdropInvert(1)

	baseFrag := makeBoxFrag(layout.Sz(6, 3), &style.Computed{Background: baseBg, Opacity: 1})
	// Translucent overlay with BackdropFilter inside an OverflowHidden clip container.
	overlay := makeBoxFrag(layout.Sz(6, 3), &style.Computed{
		Background:     scrim,
		Opacity:        1,
		BackdropFilter: style.NewBackdropFilterRef(bf),
	})
	clipParent := makeBoxFrag(
		layout.Sz(3, 2),
		&style.Computed{OverflowX: style.OverflowHidden, OverflowY: style.OverflowHidden, Opacity: 1},
		layout.FragmentLink{Offset: layout.Pt(0, 0), Fragment: overlay},
	)

	fb := NewFrameBuffer(0, 0, 6, 3)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, baseFrag, layout.Point{}, fb)
	pe.PaintFragment(nil, clipParent, layout.Point{}, fb)

	// Inside clip (1,1): invert(200,100,50) = (55,155,205), then scrim black@128 -> (27, 77, 102).
	inside := fb.CellAt(1, 1)
	if inside.Bg != (color.RGBA{R: 27, G: 77, B: 102, A: 255}) {
		t.Errorf("clipped backdrop+scrim (1,1) Bg = %v, want {27,77,102,255}", inside.Bg)
	}
	// Outside clip (4,1): untouched baseBg.
	outside := fb.CellAt(4, 1)
	if outside.Bg != baseBg {
		t.Errorf("outside clip (4,1) Bg = %v, want %v", outside.Bg, baseBg)
	}
}

func TestPaint_BackdropFilter_WithOpacity(t *testing.T) {
	baseBg := color.RGBA{R: 200, G: 100, B: 50, A: 255}
	bf := style.BackdropInvert(1)

	baseFrag := makeBoxFrag(layout.Sz(4, 2), &style.Computed{Background: baseBg, Opacity: 1})
	overlay := makeBoxFrag(layout.Sz(4, 2), &style.Computed{
		Background:     color.Transparent,
		Opacity:        0.5,
		BackdropFilter: style.NewBackdropFilterRef(bf),
	})

	fb := NewFrameBuffer(0, 0, 4, 2)
	pe := NewPaintEngine()
	pe.PaintFragment(nil, baseFrag, layout.Point{}, fb)
	pe.PaintFragment(nil, overlay, layout.Point{}, fb)

	// At Opacity 0.5, Invert(1) on (200,100,50) blends 50/50 with identity -> (128,128,128).
	got := fb.CellAt(1, 1).Bg
	if got != (color.RGBA{R: 128, G: 128, B: 128, A: 255}) {
		t.Errorf("Opacity 0.5 Invert(1) Bg = %v, want {128,128,128,255}", got)
	}
}

func TestPaint_MixBlendMode_AllModes(t *testing.T) {
	dst := color.RGBA{R: 120, G: 180, B: 60, A: 255}
	src := color.RGBA{R: 200, G: 100, B: 240, A: 255}
	dstNRGBA := color.NRGBA{R: dst.R, G: dst.G, B: dst.B, A: 255}
	srcNRGBA := color.NRGBA{R: src.R, G: src.G, B: src.B, A: 255}

	modes := []style.MixBlendMode{
		style.BlendNormal,
		style.BlendMultiply,
		style.BlendScreen,
		style.BlendOverlay,
		style.BlendDarken,
		style.BlendLighten,
		style.BlendColorDodge,
		style.BlendColorBurn,
		style.BlendHardLight,
		style.BlendSoftLight,
		style.BlendDifference,
		style.BlendExclusion,
	}

	for _, mode := range modes {
		t.Run(mode.String(), func(t *testing.T) {
			fb := NewFrameBuffer(0, 0, 4, 2)
			pe := NewPaintEngine()

			backdrop := makeBoxFrag(layout.Sz(4, 2), &style.Computed{Background: dst, Opacity: 1})
			boxOverlay := makeBoxFrag(layout.Sz(2, 2), &style.Computed{
				Background:   src,
				Opacity:      1,
				MixBlendMode: mode,
			})
			textOverlay := makeTextFrag("T", &style.Computed{
				Foreground:   src,
				Background:   color.Transparent,
				Opacity:      1,
				MixBlendMode: mode,
			})

			pe.PaintFragment(nil, backdrop, layout.Point{}, fb)
			pe.PaintFragment(nil, boxOverlay, layout.Pt(0, 0), fb)
			pe.PaintFragment(nil, textOverlay, layout.Pt(3, 0), fb)

			want := blend.BlendNRGBA(dstNRGBA, srcNRGBA, blend.Mode(mode))
			wantRGBA := color.RGBA{R: want.R, G: want.G, B: want.B, A: 255}

			if got := fb.CellAt(0, 0).Bg; got != wantRGBA {
				t.Errorf("box Bg = %v, want %v", got, wantRGBA)
			}
			textCell := fb.CellAt(3, 0)
			if textCell.Content != "T" || textCell.Fg != wantRGBA || textCell.Bg != dst {
				t.Errorf("text cell = %+v, want Content='T' Fg=%v Bg=%v", textCell, wantRGBA, dst)
			}
		})
	}
}

func TestPaint_MixBlendMode_TranslucentScrimAndBorders(t *testing.T) {
	dst := color.RGBA{R: 120, G: 180, B: 60, A: 255}
	fgDst := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	scrim := style.RGBA(200, 100, 240, 128)
	borderColor := color.RGBA{R: 255, G: 255, B: 255, A: 255}

	fb := NewFrameBuffer(0, 0, 6, 3)
	pe := NewPaintEngine()

	base := makeBoxFrag(
		layout.Sz(6, 3),
		&style.Computed{Background: dst, Opacity: 1},
		layout.FragmentLink{
			Offset:   layout.Pt(1, 1),
			Fragment: makeTextFrag("AB", &style.Computed{Foreground: fgDst, Background: color.Transparent, Opacity: 1}),
		},
	)
	overlay := makeBoxFrag(
		layout.Sz(4, 3),
		&style.Computed{
			Background:   scrim,
			Border:       style.SingleBorder().Color(borderColor),
			Opacity:      1,
			MixBlendMode: style.BlendDifference,
		},
	)

	pe.PaintFragment(nil, base, layout.Point{}, fb)
	pe.PaintFragment(nil, overlay, layout.Pt(0, 0), fb)
	pe.ResolveBorders(nil, fb)

	wantBg := blend.BlendNRGBA(
		color.NRGBA{R: dst.R, G: dst.G, B: dst.B, A: 255},
		scrim.(color.NRGBA),
		blend.Difference,
	)
	wantFg := blend.BlendNRGBA(
		color.NRGBA{R: fgDst.R, G: fgDst.G, B: fgDst.B, A: 255},
		scrim.(color.NRGBA),
		blend.Difference,
	)

	// Text 'A' at (1,1) is preserved and blended with Difference.
	cellA := fb.CellAt(1, 1)
	if cellA.Content != "A" {
		t.Fatalf("cell (1,1) Content = %q, want 'A'", cellA.Content)
	}
	if cellA.Bg != (color.RGBA{R: wantBg.R, G: wantBg.G, B: wantBg.B, A: 255}) {
		t.Errorf("cell (1,1) Bg = %v, want %v", cellA.Bg, wantBg)
	}
	if cellA.Fg != (color.RGBA{R: wantFg.R, G: wantFg.G, B: wantFg.B, A: 255}) {
		t.Errorf("cell (1,1) Fg = %v, want %v", cellA.Fg, wantFg)
	}

	// Border at (0,0) blends white against wantBg using Difference.
	corner := fb.CellAt(0, 0)
	wantBorderFg := blend.BlendNRGBA(wantBg, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, blend.Difference)
	if corner.Content != "┌" || corner.Fg != (color.RGBA{R: wantBorderFg.R, G: wantBorderFg.G, B: wantBorderFg.B, A: 255}) {
		t.Errorf("corner (0,0) = %+v, want '┌' Fg=%v", corner, wantBorderFg)
	}
}

func BenchmarkFrameBuffer_ApplyBackdropFilter(b *testing.B) {
	fb, dst := benchmarkCell()
	m := blend.Brightness(0.8).Then(blend.Grayscale(0.5)).Then(blend.Contrast(1.1))
	fg := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	bg := color.RGBA{R: 40, G: 80, B: 160, A: 255}
	fb.Set(0, 0, Cell{Cell: backend.Cell{Content: "A", Width: 1, Fg: fg, Bg: bg}})

	b.ReportAllocs()
	for b.Loop() {
		dst.Fg = fg
		dst.Bg = bg
		fb.ApplyBackdropFilter(0, 0, m)
	}
}

func BenchmarkPaint_BackdropFilter(b *testing.B) {
	bf := style.BF().Brightness(0.8).Grayscale(0.5)
	backdrop := makeBoxFrag(layout.Sz(40, 12), &style.Computed{
		Background: color.RGBA{R: 40, G: 80, B: 160, A: 255},
		Opacity:    1,
	})
	overlay := makeBoxFrag(layout.Sz(40, 12), &style.Computed{
		Background:     style.RGBA(0, 0, 0, 128),
		Opacity:        1,
		BackdropFilter: style.NewBackdropFilterRef(bf),
	})
	root := makeBoxFrag(
		layout.Sz(40, 12),
		&style.Computed{Opacity: 1},
		layout.FragmentLink{Fragment: backdrop},
		layout.FragmentLink{Fragment: overlay},
	)
	fb := NewFrameBuffer(0, 0, 40, 12)
	pe := &PaintEngine{}

	b.ReportAllocs()
	for b.Loop() {
		fb.resetMetadata()
		pe.PaintFragment(nil, root, layout.Point{}, fb)
	}
}

func BenchmarkPaint_MixBlendMode(b *testing.B) {
	backdrop := makeBoxFrag(layout.Sz(40, 12), &style.Computed{
		Background: color.RGBA{R: 120, G: 180, B: 60, A: 255},
		Opacity:    1,
	})
	overlay := makeBoxFrag(layout.Sz(40, 12), &style.Computed{
		Background:   color.RGBA{R: 200, G: 100, B: 240, A: 255},
		Opacity:      1,
		MixBlendMode: style.BlendOverlay,
	})
	root := makeBoxFrag(
		layout.Sz(40, 12),
		&style.Computed{Opacity: 1},
		layout.FragmentLink{Fragment: backdrop},
		layout.FragmentLink{Fragment: overlay},
	)
	fb := NewFrameBuffer(0, 0, 40, 12)
	pe := &PaintEngine{}

	b.ReportAllocs()
	for b.Loop() {
		fb.resetMetadata()
		pe.PaintFragment(nil, root, layout.Point{}, fb)
	}
}

// ghostView returns a render view whose drag ghost is a 3x1 red box placed at
// origin, backed by a render object that is not part of the view's tree.
func ghostView(origin layout.Point) *render.RenderView {
	doc := internaldom.NewDocument()
	el := doc.CreateElement("card")
	ro := render.NewBox(el, el)

	red := color.RGBA{R: 255, A: 255}
	frag := makeBoxFrag(
		layout.Size{Width: 3, Height: 1},
		&style.Computed{Opacity: 1, Background: red},
	)
	ro.SetCachedLayout(layout.ConstraintSpace{}, frag)

	view := render.NewRenderView()
	view.SetDragGhost(ro, origin, 0.65)

	return view
}

func TestPaintDragGhostPaintsAtOriginOutsideTree(t *testing.T) {
	view := ghostView(layout.Pt(6, 1))
	fb := NewFrameBuffer(0, 0, 12, 3)
	pe := NewPaintEngine()

	pe.PaintDragGhost(nil, view, fb)

	for x := range 12 {
		for y := range 3 {
			painted := fb.CellAt(x, y).Bg != nil
			inGhost := x >= 6 && x < 9 && y == 1

			if painted != inGhost {
				t.Errorf("cell (%d,%d) painted = %v, want %v", x, y, painted, inGhost)
			}
		}
	}

	if len(view.TopLayer()) != 0 {
		t.Error("painting the ghost added an overlay")
	}
}

func TestPaintDragGhostWithoutGhostPaintsNothing(t *testing.T) {
	fb := NewFrameBuffer(0, 0, 4, 1)

	NewPaintEngine().PaintDragGhost(nil, render.NewRenderView(), fb)

	for x := range 4 {
		if fb.CellAt(x, 0).Bg != nil {
			t.Errorf("cell (%d,0) painted without a ghost", x)
		}
	}
}

func BenchmarkPaintDragGhost(b *testing.B) {
	view := ghostView(layout.Pt(6, 1))
	fb := NewFrameBuffer(0, 0, 12, 3)
	pe := NewPaintEngine()

	b.ReportAllocs()

	for b.Loop() {
		fb.resetMetadata()
		pe.PaintDragGhost(nil, view, fb)
	}
}
