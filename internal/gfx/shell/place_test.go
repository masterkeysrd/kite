package shell_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

func rect(x, y, w, h float32) geom.Rect {
	return geom.Rect{
		Origin: geom.Point{X: x, Y: y},
		Size:   geom.Size{Width: w, Height: h},
	}
}

func pt(x, y float32) geom.Point { return geom.Point{X: x, Y: y} }

func TestPlace(t *testing.T) {
	off := shell.Offsets{Gap: 4, SubmenuOverlap: 2, SubmenuLift: 4}
	bounds := rect(0, 0, 400, 300)
	size := geom.Size{Width: 100, Height: 80}
	const (
		auto  = shell.PlaceAuto
		below = shell.PlaceBelow
		start = shell.PlaceBelowStart
		end   = shell.PlaceBelowEnd
		right = shell.PlaceRight
	)
	tests := []struct {
		name   string
		anchor geom.Rect
		place  shell.Placement
		want   geom.Point
	}{
		{"pointer", rect(50, 60, 1, 1), auto, pt(50, 60)},
		{"pointer flips above", rect(50, 290, 1, 1), auto, pt(50, 210)},
		{"pointer clamps right", rect(390, 10, 1, 1), auto, pt(300, 10)},
		{"below start", rect(20, 20, 60, 20), start, pt(20, 44)},
		{"below end", rect(20, 20, 60, 20), end, pt(0, 44)},
		{"below centred", rect(100, 20, 60, 20), below, pt(80, 44)},
		{"below flips above", rect(20, 270, 60, 20), start, pt(20, 186)},
		{"right overlaps row", rect(10, 50, 100, 24), right, pt(108, 46)},
		{"right flips left", rect(300, 50, 100, 24), right, pt(202, 46)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := shell.Place(tc.anchor, size, bounds, tc.place, off)
			if got != tc.want {
				t.Fatalf("Place = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func BenchmarkPlace(b *testing.B) {
	off := shell.Offsets{Gap: 4, SubmenuOverlap: 2, SubmenuLift: 4}
	bounds := rect(0, 0, 1920, 1080)
	anchor := rect(1800, 1000, 60, 20)
	size := geom.Size{Width: 220, Height: 300}
	b.ReportAllocs()
	for b.Loop() {
		_ = shell.Place(anchor, size, bounds, shell.PlaceBelowStart, off)
	}
}
