package backend

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
)

func TestColorAndRadii(t *testing.T) {
	red := Color{R: 1, A: 1}
	for _, tc := range []struct {
		name      string
		got, want Color
	}{
		{"opaque", RGBA8(255, 0, 0, 255), red},
		{"unpremultiply standard color", ColorFromStd(color.RGBA{R: 128, A: 128}), RGBA8(255, 0, 0, 128)},
		{"premultiply", red.WithAlpha(0.25).Premultiplied(), Color{R: 0.25, A: 0.25}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Fatalf("color = %v, want %v", tc.got, tc.want)
			}
		})
	}
	if !(Color{}).IsTransparent() || red.IsTransparent() {
		t.Fatal("incorrect transparency")
	}
	if got := (CornerRadii{-2, 0, 4, 8}).Clamp(5); got != (CornerRadii{0, 0, 4, 5}) {
		t.Fatalf("clamped radii = %v", got)
	}
	zeroGeometry := UniformRadii(0).IsZero() && !UniformRadii(1).IsZero() &&
		UniformBorder(0).IsZero() && !UniformBorder(1).IsZero()
	if !zeroGeometry {
		t.Fatal("incorrect zero-value geometry")
	}
}

func TestNewClipClampsRadii(t *testing.T) {
	bounds := geom.Rect{Size: geom.Size{Width: 10, Height: 4}}
	if got := NewClip(bounds, UniformRadii(9)); got.Radii != UniformRadii(2) {
		t.Fatalf("radii = %+v, want every corner at 2", got.Radii)
	}
}
