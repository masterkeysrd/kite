package backend

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
)

func TestBufferSurface(t *testing.T) {
	rect := func(x, y, w, h int) geom.CellRect {
		return geom.CellRect{
			Origin: geom.CellPoint{X: x, Y: y},
			Size:   geom.CellSize{Width: w, Height: h},
		}
	}
	outer := rect(1, 1, 5, 3)
	for _, tc := range []struct {
		name  string
		clips []geom.CellRect
		want  geom.CellRect
	}{
		{"root", nil, rect(0, 0, 5, 3)},
		{"partial", []geom.CellRect{outer}, rect(1, 1, 4, 2)},
		{"nested", []geom.CellRect{outer, rect(-1, 0, 4, 2)}, rect(1, 1, 2, 1)},
		{"empty", []geom.CellRect{outer, rect(0, 0, 1, 1)}, geom.CellRect{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buf := NewBuffer(5, 3)
			var s Surface = buf
			for _, clip := range tc.clips {
				s = s.Clip(clip)
			}
			if got := s.Bounds(); got != tc.want {
				t.Fatalf("bounds = %v, want %v", got, tc.want)
			}
			mark := Cell{Content: "#"}
			s.Fill(rect(-1, -1, 9, 9), mark)
			s.Fill(geom.CellRect{}, Cell{})
			for y := -1; y <= 3; y++ {
				for x := -1; x <= 5; x++ {
					want := Cell{}
					if tc.want.Contains(geom.CellPoint{X: x, Y: y}) {
						want = mark
					}
					if got := buf.CellAt(x, y); got != want {
						t.Errorf("fill (%d,%d) = %v, want %v", x, y, got, want)
					}
					s.Set(x, y, Cell{Content: "x"})
					if want == mark {
						want.Content = "x"
					}
					if s.CellAt(x, y) != want || buf.CellAt(x, y) != want {
						t.Errorf("set/read (%d,%d), want %v", x, y, want)
					}
				}
			}
		})
	}
}

func TestBufferRows(t *testing.T) {
	for _, tc := range []struct {
		name string
		x, y int
		text string
	}{
		{"both sides", -1, 1, "abcdefg"},
		{"inside", 2, 1, "ab"},
		{"right", 3, 1, "abc"},
		{"before", -5, 1, "abc"},
		{"after", 5, 1, "abc"},
		{"above", 1, -1, "a"},
		{"below", 1, 2, "a"},
		{"empty", 2, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buf := NewBuffer(5, 2)
			clip := buf.Clip(geom.CellRect{
				Origin: geom.CellPoint{X: 1}, Size: geom.CellSize{Width: 4, Height: 2},
			}).Clip(geom.CellRect{Size: geom.CellSize{Width: 4, Height: 2}})
			for _, s := range []Surface{buf, clip} {
				buf.Reset()
				p := geom.CellPoint{X: tc.x, Y: tc.y}
				var src, want []Cell
				expected := NewBuffer(5, 2)
				for i, ch := range tc.text {
					c := Cell{Content: string(ch)}
					src = append(src, c)
					if s.Bounds().Contains(geom.CellPoint{X: tc.x + i, Y: tc.y}) {
						want = append(want, c)
						expected.Set(tc.x+i, tc.y, c)
					}
				}
				s.WriteRow(p, src)
				if !slices.Equal(buf.Cells, expected.Cells) {
					t.Errorf("write = %v, want %v", buf.Cells, expected.Cells)
				}
				dst := make([]Cell, len(src))
				got := s.ReadRow(p, dst)
				if !slices.Equal(got, want) || !slices.Equal(dst[:len(want)], want) {
					t.Errorf("read = %v, want %v", got, want)
				}
			}
		})
	}
}
