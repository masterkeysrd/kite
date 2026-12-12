package style_test

import (
	"image/color"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/term/style"
)

func TestInterpolateBackgroundClip(t *testing.T) {
	for _, clip := range []style.BackgroundClip{
		style.BackgroundClipBorderBox,
		style.BackgroundClipPaddingBox,
		style.BackgroundClipContentBox,
	} {
		from := style.S().BackgroundClip((clip + 1) % 3)
		to := style.S().BackgroundClip(clip)
		if !style.Interpolate(from, to, 0.49).Equal(from) ||
			!style.Interpolate(from, to, 0.5).Equal(to) {
			t.Errorf("clip must switch to %s at the midpoint", clip)
		}
	}
}

func TestInterpolateGridTracks(t *testing.T) {
	type tracks = []style.GridTrackSize
	tests := []struct {
		name       string
		start, end tracks
		progress   float64
		want       tracks
	}{
		{"matching fractions blend", tracks{style.Fr(1)}, tracks{style.Fr(3)}, 0.5, tracks{style.Fr(2)}},
		{"different units before midpoint", tracks{style.Auto}, tracks{style.Fr(1)}, 0.4, tracks{style.Auto}},
		{"different units at midpoint", tracks{style.Auto}, tracks{style.Fr(1)}, 0.5, tracks{style.Fr(1)}},
		{"new track hidden before midpoint", tracks{style.Fr(1)}, tracks{style.Fr(3), style.Cells(10)}, 0.4, tracks{style.Fr(1.8)}},
		{"new track present at midpoint", tracks{style.Fr(1)}, tracks{style.Fr(3), style.Cells(10)}, 0.5, tracks{style.Fr(2), style.Cells(10)}},
		{"empty grid before midpoint", nil, tracks{style.Fr(1)}, 0.4, nil},
		{"empty grid at midpoint", nil, tracks{style.Fr(1)}, 0.5, tracks{style.Fr(1)}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := style.InterpolateGridTracks(tc.start, tc.end, tc.progress); !slices.Equal(got, tc.want) {
				t.Errorf("tracks = %v; want %v", got, tc.want)
			}
		})
	}
}

func TestInterpolate(t *testing.T) {
	s := style.S()
	gray := color.RGBA64{R: math.MaxUint16 / 2, G: math.MaxUint16 / 2, B: math.MaxUint16 / 2, A: math.MaxUint16}

	tests := []struct {
		name       string
		a, b, want style.Style
		p          float64
	}{
		{
			name: "dimensions",
			a:    s.Width(style.Cells(2)).Height(style.Pct(20)),
			b:    s.Width(style.Cells(8)).Height(style.Pct(60)),
			want: s.Width(style.Cells(5)).Height(style.Pct(40)),
			p:    0.5,
		},
		{
			name: "different units",
			a:    s.Width(style.Auto),
			b:    s.Width(style.Fr(2)),
			want: s.Width(style.Fr(2)),
			p:    0.5,
		},
		{
			name: "color and border",
			a:    s.Background(color.Black).Border(style.SingleBorder().Color(color.Black)),
			b:    s.Background(color.White).Border(style.DoubleBorder().Color(color.White)),
			want: s.Background(gray).Border(style.DoubleBorder().Color(gray)),
			p:    0.5,
		},
		{
			name: "spacing",
			a:    s.Padding(0).Margin(4),
			b:    s.Padding(2, 4, 6, 8).Margin(0),
			want: s.Padding(1, 2, 3, 4).Margin(2),
			p:    0.5,
		},
		{
			name: "flex and gaps",
			a:    s.Flex(0, 2, style.Cells(4)).Gap(0).GridRowGap(4),
			b:    s.Flex(4, 0, style.Cells(0)).Gap(2, 4).GridRowGap(0),
			want: s.Flex(2, 1, style.Cells(2)).Gap(1, 2).GridRowGap(2),
			p:    0.5,
		},
		{
			name: "grid",
			a:    s.GridTemplateColumns(style.Fr(2)),
			b:    s.GridTemplateColumns(style.Fr(4)),
			want: s.GridTemplateColumns(style.Fr(3)),
			p:    0.5,
		},
		{
			name: "sparse before",
			a:    s.Bold(true),
			b:    s.Italic(true),
			want: s.Bold(true),
			p:    0.49,
		},
		{
			name: "sparse after",
			a:    s.Bold(true),
			b:    s.Italic(true),
			want: s.Italic(true),
			p:    0.5,
		},
		{
			name: "discrete",
			a:    s.Display(style.DisplayFlex),
			b:    s.Display(style.DisplayGrid),
			want: s.Display(style.DisplayGrid),
			p:    0.5,
		},
		{
			name: "opacity",
			a:    s.Opacity(0),
			b:    s.Opacity(1),
			want: s.Opacity(0.5),
			p:    0.5,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := style.Interpolate(tc.a, tc.b, tc.p); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("frame = %v; want %v", got, tc.want)
			}
		})
	}
}
