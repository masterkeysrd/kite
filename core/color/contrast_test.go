package color

import (
	stdcolor "image/color"
	"math"
	"testing"
)

func TestRatio(t *testing.T) {
	const tolerance = 0.005
	grey := stdcolor.Gray{Y: 0x77}
	half := stdcolor.NRGBA{A: 128}
	white := stdcolor.White
	black := stdcolor.Black

	for _, tc := range []struct {
		name   string
		fg, bg stdcolor.Color
		want   float64
	}{
		{name: "black on white", fg: black, bg: white, want: 21},
		{name: "white on black", fg: white, bg: black, want: 21},
		{name: "equal", fg: grey, bg: grey, want: 1},
		{name: "777777", fg: grey, bg: white, want: 4.48},
		{name: "half black", fg: half, bg: white, want: 4},
		{name: "transparent", fg: stdcolor.Transparent, bg: grey, want: 1},
		{name: "ignore alpha", fg: white, bg: half, want: 21},
	} {
		got := Ratio(tc.fg, tc.bg)
		if math.Abs(got-tc.want) > tolerance || !(got >= 1 && got <= 21) {
			t.Errorf("%s: Ratio = %g, want %g", tc.name, got, tc.want)
		}
	}
}

func TestOver(t *testing.T) {
	blue := stdcolor.NRGBA{B: 255, A: 64}
	purple := stdcolor.RGBA{R: 128, B: 127, A: 255}

	for _, tc := range []struct {
		top  stdcolor.Color
		want stdcolor.RGBA
	}{
		{top: stdcolor.NRGBA{R: 255, A: 128}, want: purple},
		{top: stdcolor.RGBA{R: 128, A: 128}, want: purple},
		{top: stdcolor.Transparent, want: stdcolor.RGBA{B: 255, A: 255}},
		{top: stdcolor.Black, want: stdcolor.RGBA{A: 255}},
	} {
		if got := Over(tc.top, blue); got != tc.want {
			t.Errorf("Over(%v, %v) = %v, want %v", tc.top, blue, got, tc.want)
		}
	}
}

func TestLevelMin(t *testing.T) {
	for _, tc := range []struct {
		level Level
		size  TextSize
		want  float64
	}{
		{level: LevelAA, size: TextNormal, want: 4.5},
		{level: LevelAA, size: TextLarge, want: 3},
		{level: LevelAAA, size: TextNormal, want: 7},
		{level: LevelAAA, size: TextLarge, want: 4.5},
	} {
		if got := tc.level.Min(tc.size); got != tc.want {
			t.Errorf("level %d size %d: got %g, want %g", tc.level, tc.size, got, tc.want)
		}
	}
}

func BenchmarkRatio(b *testing.B) {
	var fg stdcolor.Color = stdcolor.NRGBA{R: 119, G: 119, B: 119, A: 128}
	var bg stdcolor.Color = stdcolor.White

	b.ReportAllocs()
	for b.Loop() {
		Ratio(fg, bg)
	}
}
