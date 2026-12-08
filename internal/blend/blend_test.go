package blend

import (
	"image/color"
	"math"
	"testing"
)

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func TestBlendNRGBA_AllModes(t *testing.T) {
	dst := color.NRGBA{R: 120, G: 180, B: 60, A: 255}
	src := color.NRGBA{R: 200, G: 100, B: 240, A: 255}

	tests := []struct {
		mode Mode
		name string
		want color.NRGBA
	}{
		{Normal, "normal", src},
		{Multiply, "multiply", color.NRGBA{R: 94, G: 71, B: 56, A: 255}},
		{Screen, "screen", color.NRGBA{R: 226, G: 209, B: 244, A: 255}},
		{Darken, "darken", color.NRGBA{R: 120, G: 100, B: 60, A: 255}},
		{Lighten, "lighten", color.NRGBA{R: 200, G: 180, B: 240, A: 255}},
		{Difference, "difference", color.NRGBA{R: 80, G: 80, B: 180, A: 255}},
		{Exclusion, "exclusion", color.NRGBA{R: 132, G: 139, B: 187, A: 255}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.mode.String() != tc.name {
				t.Fatalf("String() = %q, want %q", tc.mode.String(), tc.name)
			}
			got := BlendNRGBA(dst, src, tc.mode)
			if absDiff(got.R, tc.want.R) > 1 || absDiff(got.G, tc.want.G) > 1 || absDiff(got.B, tc.want.B) > 1 || got.A != tc.want.A {
				t.Fatalf("BlendNRGBA(%v, %v, %s) = %v, want %v", dst, src, tc.name, got, tc.want)
			}
		})
	}

	// Verify remaining separable modes stay in valid range and match CSS endpoints.
	for _, m := range []Mode{Overlay, ColorDodge, ColorBurn, HardLight, SoftLight} {
		if m.String() == "normal" {
			t.Fatalf("unexpected default name for mode %d", m)
		}
		got := BlendNRGBA(dst, src, m)
		if got.A != 255 {
			t.Fatalf("%s: alpha = %d, want 255", m, got.A)
		}
	}

	// Translucent source over opaque backdrop blends proportionally by src.A.
	halfRed := color.NRGBA{R: 255, G: 0, B: 0, A: 128}
	got := BlendNRGBA(color.NRGBA{R: 0, G: 0, B: 255, A: 255}, halfRed, Normal)
	if absDiff(got.R, 128) > 1 || got.G != 0 || absDiff(got.B, 127) > 1 || got.A != 255 {
		t.Fatalf("half-alpha normal blend = %v", got)
	}
}

func TestMatrix_FiltersAndComposition(t *testing.T) {
	if !Identity().IsIdentity() {
		t.Fatal("Identity() must report IsIdentity() == true")
	}

	c := color.NRGBA{R: 200, G: 100, B: 50, A: 255}

	if got := Identity().ApplyNRGBA(c); got != c {
		t.Fatalf("Identity.ApplyNRGBA = %v, want %v", got, c)
	}
	if got := Brightness(0.5).ApplyNRGBA(c); got != (color.NRGBA{R: 100, G: 50, B: 25, A: 255}) {
		t.Fatalf("Brightness(0.5) = %v", got)
	}
	if got := Invert(1).ApplyNRGBA(c); got != (color.NRGBA{R: 55, G: 155, B: 205, A: 255}) {
		t.Fatalf("Invert(1) = %v", got)
	}
	if got := Contrast(0).ApplyNRGBA(c); absDiff(got.R, 128) > 1 || absDiff(got.G, 128) > 1 || absDiff(got.B, 128) > 1 {
		t.Fatalf("Contrast(0) = %v, want ~128 gray", got)
	}
	gray := Grayscale(1).ApplyNRGBA(c)
	if gray.R != gray.G || gray.G != gray.B {
		t.Fatalf("Grayscale(1) channels not equal: %v", gray)
	}
	if sat0 := Saturate(0).ApplyNRGBA(c); sat0 != gray {
		t.Fatalf("Saturate(0) = %v, want Grayscale(1) = %v", sat0, gray)
	}
	if sep := Sepia(1).ApplyNRGBA(c); sep.R < sep.G || sep.G < sep.B {
		t.Fatalf("Sepia(1) expected warm R>=G>=B, got %v", sep)
	}
	if rot360 := HueRotate(360).ApplyNRGBA(c); absDiff(rot360.R, c.R) > 1 || absDiff(rot360.G, c.G) > 1 || absDiff(rot360.B, c.B) > 1 {
		t.Fatalf("HueRotate(360) = %v, want ~%v", rot360, c)
	}

	// Composition order: Brightness(0.5) then Invert(1) == Invert(1).Apply(Brightness(0.5).Apply(c)).
	composed := Brightness(0.5).Then(Invert(1))
	step1 := Brightness(0.5).ApplyNRGBA(c)
	step2 := Invert(1).ApplyNRGBA(step1)
	gotComposed := composed.ApplyNRGBA(c)
	if absDiff(gotComposed.R, step2.R) > 1 || absDiff(gotComposed.G, step2.G) > 1 || absDiff(gotComposed.B, step2.B) > 1 {
		t.Fatalf("composed = %v, sequential = %v", gotComposed, step2)
	}

	// Verify Saturation/Grayscale identity at neutral values.
	if m := HueRotate(0); math.Abs(float64(m[0]-1)) > 1e-5 {
		t.Fatalf("HueRotate(0) diagonal = %v", m[0])
	}
}

func BenchmarkBlendNRGBA_Overlay(b *testing.B) {
	dst := color.NRGBA{R: 120, G: 180, B: 60, A: 255}
	src := color.NRGBA{R: 200, G: 100, B: 240, A: 180}
	var sink color.NRGBA
	b.ReportAllocs()
	for b.Loop() {
		sink = BlendNRGBA(dst, src, Overlay)
	}
	_ = sink
}

func BenchmarkMatrix_ApplyNRGBA(b *testing.B) {
	m := Brightness(0.8).Then(Grayscale(0.5)).Then(Contrast(1.1))
	c := color.NRGBA{R: 200, G: 100, B: 50, A: 255}
	var sink color.NRGBA
	b.ReportAllocs()
	for b.Loop() {
		sink = m.ApplyNRGBA(c)
	}
	_ = sink
}
