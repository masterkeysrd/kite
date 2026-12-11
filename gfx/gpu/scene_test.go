package gpu

import (
	"image/color"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
)

func rect(x, y, w, h float32) geom.Rect {
	return geom.Rect{Origin: geom.Point{X: x, Y: y}, Size: geom.Size{Width: w, Height: h}}
}

func TestClipStack(t *testing.T) {
	outer := rect(2, 3, 10, 10)
	for _, tc := range []struct {
		name        string
		inner, want geom.Rect
		radius      float32
	}{
		{"contained", rect(4, 5, 4, 6), rect(4, 5, 4, 6), 2},
		{"partial", rect(10, 11, 8, 8), rect(10, 11, 2, 2), 1},
		{"disjoint", rect(15, 16, 1, 1), geom.Rect{}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewScene()
			s.PushClip(outer, UniformRadii(3))
			s.PushClip(tc.inner, UniformRadii(8))
			if got, ok := s.CurrentClip(); !ok || got != (Clip{tc.want, UniformRadii(tc.radius)}) {
				t.Fatalf("inner clip = %+v, present = %v", got, ok)
			}
			s.PopClip()
			if got, ok := s.CurrentClip(); !ok || got != (Clip{outer, UniformRadii(3)}) {
				t.Fatalf("restored clip = %+v, present = %v", got, ok)
			}
			s.PopClip()
			s.PopClip()
			if _, ok := s.CurrentClip(); ok || len(s.Commands()) != 4 {
				t.Fatal("popping empty stack changed scene")
			}
		})
	}
}

func TestSubmissionOrder(t *testing.T) {
	s := NewScene()
	s.PushClip(rect(0, 0, 30, 20), CornerRadii{})
	s.DrawShadow(Shadow{})
	s.DrawQuad(Quad{})
	s.DrawGlyphs(GlyphInstance{}, GlyphInstance{})
	s.DrawImage(ImageQuad{})
	s.DrawGlyphs()
	s.DrawGlyphs(GlyphInstance{})
	s.DrawQuad(Quad{})
	s.PopClip()
	want := []Command{{CmdPushClip, 0, 1}, {CmdShadow, 0, 1}, {CmdQuad, 0, 1}, {CmdGlyphs, 0, 2}, {CmdImage, 0, 1}, {CmdGlyphs, 2, 1}, {CmdQuad, 1, 1}, {CmdPopClip, 0, 0}}
	if !slices.Equal(s.Commands(), want) {
		t.Fatalf("commands = %v, want %v", s.Commands(), want)
	}
}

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
	if !UniformRadii(0).IsZero() || UniformRadii(1).IsZero() || !UniformBorder(0).IsZero() || UniformBorder(1).IsZero() {
		t.Fatal("incorrect zero-value geometry")
	}
}

func TestResetReusesFrameStorage(t *testing.T) {
	scene := NewScene()
	scene.SetViewport(geom.Size{Width: 800, Height: 600}, -1)
	drawFrame(scene)
	scene.Reset()
	if _, active := scene.CurrentClip(); active || len(scene.Commands())+len(scene.Clips())+len(scene.Shadows())+len(scene.Quads())+len(scene.Images())+len(scene.Glyphs()) != 0 {
		t.Fatal("reset retained frame data")
	}
	if scene.ScaleFactor() != 1 || scene.Viewport().Width != 800 {
		t.Fatal("reset changed viewport settings")
	}
	if allocs := testing.AllocsPerRun(10, func() { scene.Reset(); drawFrame(scene) }); allocs != 0 {
		t.Fatalf("warmed frame allocated %v times", allocs)
	}
}

func TestBackdropAndBlendCommands(t *testing.T) {
	s := NewScene()
	if s.HasEffects() {
		t.Fatal("empty scene should not report HasEffects")
	}
	mat := [20]float32{1.2, 0, 0, 0, 0, 0, 1.2, 0, 0, 0, 0, 0, 1.2, 0, 0, 0, 0, 0, 1, 0}
	s.DrawBackdropFilter(BackdropFilterCmd{
		Bounds:      rect(1, 2, 30, 40),
		CornerRadii: UniformRadii(4),
		BlurRadius:  6,
		Matrix:      mat,
		HasMatrix:   true,
	})
	s.PushBlend(BlendMultiply)
	s.DrawQuad(Quad{Bounds: rect(5, 6, 10, 10)})
	s.PopBlend()
	s.PopBlend() // extra pop must be ignored

	if !s.HasEffects() {
		t.Fatal("scene with effects must report HasEffects")
	}
	want := []Command{
		{CmdBackdropFilter, 0, 1},
		{CmdPushBlend, 0, 1},
		{CmdQuad, 0, 1},
		{CmdPopBlend, 0, 0},
	}
	if !slices.Equal(s.Commands(), want) {
		t.Fatalf("commands = %v, want %v", s.Commands(), want)
	}
	if len(s.BackdropFilters()) != 1 || s.BackdropFilters()[0].Matrix != mat {
		t.Fatalf("backdrop filters = %+v", s.BackdropFilters())
	}
	if !slices.Equal(s.Blends(), []BlendMode{BlendMultiply}) {
		t.Fatalf("blends = %v", s.Blends())
	}

	s.Reset()
	if s.HasEffects() || len(s.BackdropFilters()) != 0 || len(s.Blends()) != 0 {
		t.Fatal("Reset retained backdrop filters or blends")
	}
}
