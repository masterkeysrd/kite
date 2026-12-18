package osdrive

import "testing"

func TestContainingDisplay(t *testing.T) {
	size := Size{Width: 100, Height: 100}
	displays := []Display{
		{ID: 1, Main: true, Bounds: Rect{Size: size}},
		{ID: 2, Bounds: Rect{Origin: Point{X: -100}, Size: size}},
	}

	for _, tc := range []struct {
		x    float64
		want DisplayID
	}{
		{x: -80, want: 2},
		{x: -50, want: 1},
		{x: -20, want: 1},
		{x: 100, want: 0},
	} {
		r := Rect{Origin: Point{X: tc.x}, Size: size}
		if got := r.display(displays); got != tc.want {
			t.Errorf("%+v: display %d, want %d", r, got, tc.want)
		}
	}
}
