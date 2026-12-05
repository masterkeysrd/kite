package gfx

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
)

type styledBox struct {
	*internaldom.Element
	defaults, author, intrinsic style.Style
	disabled, hidden            bool
}

var _ style.StyledElement = (*styledBox)(nil)
var _ dom.Disableable = (*styledBox)(nil)

func (b *styledBox) DefaultStyle() style.Style   { return b.defaults }
func (b *styledBox) RawStyle() style.Style       { return b.author }
func (b *styledBox) IntrinsicStyle() style.Style { return b.intrinsic }
func (b *styledBox) IsDisabled() bool            { return b.disabled }
func (b *styledBox) SetDisabled(v bool)          { b.disabled = v }
func (b *styledBox) IsHidden() bool              { return b.hidden }

type interaction struct{ hover, focus, focusVisible, active bool }

var _ InteractionState = interaction{}

func (i interaction) IsFocused(dom.Node) bool      { return i.focus || i.focusVisible }
func (i interaction) IsFocusVisible(dom.Node) bool { return i.focusVisible }
func (i interaction) IsHovered(dom.Node) bool      { return i.hover }
func (i interaction) IsActive(dom.Node) bool       { return i.active }
func TestCascade(t *testing.T) {
	hover := style.S().FontSize(16)
	focus := style.S().FontSize(17)
	active := style.S().FontSize(18)
	disabled := style.S().FontSize(19)
	focusVisible := style.S().FontSize(20)
	for _, tc := range []struct {
		name             string
		state            interaction
		disabled, hidden bool
		size             float32
	}{
		{"author", interaction{}, false, false, 15},
		{"hover", interaction{hover: true}, false, false, 16},
		{"focus overrides hover", interaction{hover: true, focus: true}, false, false, 17},
		{"focus-visible overrides focus", interaction{focusVisible: true}, false, false, 20},
		{"active overrides focus", interaction{focus: true, active: true}, false, false, 18},
		{"active overrides focus-visible", interaction{focusVisible: true, active: true}, false, false, 18},
		{"disabled overrides active", interaction{active: true}, true, true, 19},
	} {
		t.Run(tc.name, func(t *testing.T) {
			box := &styledBox{
				defaults:  style.S().FontSize(13).FontFamily("Go"),
				author:    style.S().FontSize(15).Opacity(0).Hover(&hover).Focus(&focus).FocusVisible(&focusVisible).Active(&active).Disabled(&disabled),
				intrinsic: style.S().Opacity(1),
				hidden:    tc.hidden,
				disabled:  tc.disabled,
			}
			box.Element = internaldom.NewElement(nil, "box", box)
			parent := style.DefaultStyle()
			parent.Color = style.White
			parent.FontFamily = "monospace"
			parent.Width = style.Px(10)
			resolver := styler.NewResolver(NewStyleSpec(tc.state))
			got := resolver.Resolve(render.NewBox(box, box), &parent)
			if got.FontSize != tc.size || got.FontFamily != "Go" || got.Color != style.White ||
				got.Width != style.Auto() || got.Opacity != 1 || (got.Display == style.DisplayNone) != tc.hidden {
				t.Fatalf("unexpected cascade: %+v", got)
			}
		})
	}
}

func TestPixelProjection(t *testing.T) {
	for _, tc := range []struct {
		pixels float32
		units  layout.Unit
	}{
		{15, 960},
		{7.5, 480},
		{-1.25, -80},
	} {
		if got := PxToUnit(tc.pixels); got != tc.units || UnitToPx(got) != tc.pixels {
			t.Errorf("%gpx = %d; want %d", tc.pixels, got, tc.units)
		}
	}
	c := style.S().Border(style.BorderAll(1.5, style.Black)).
		GridGap(style.Gap{Row: 2.5}).
		OverflowX(style.OverflowAuto).
		OverflowY(style.OverflowScroll).Apply(style.DefaultStyle())
	l := LayoutStyle(&c)
	if l.BorderWidth.Left != 96 || l.GridRowGap != 160 || !l.AutoScrollbarX || !l.ReserveScrollbarY {
		t.Errorf("unexpected projection: %+v", l)
	}
}

func TestInvalidation(t *testing.T) {
	old := style.DefaultStyle()
	for _, tc := range []struct {
		name          string
		change        style.Style
		layout, paint bool
	}{
		{"unchanged", style.S(), false, false},
		{"font size", style.S().FontSize(20), true, false},
		{"font weight", style.S().FontWeight(style.FontWeightBold), true, false},
		{"background", style.S().Background(style.Black), false, true},
		{"border color", style.S().Border(style.BorderAll(0, style.White)), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := tc.change.Apply(old)
			if AffectsLayout(&old, &next) != tc.layout || AffectsPaint(&old, &next) != tc.paint {
				t.Fatalf("wrong invalidation for %s", tc.name)
			}
		})
	}
}
