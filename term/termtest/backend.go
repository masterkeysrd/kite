package termtest

import (
	"math"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/term/backend"
)

// BackendConfig selects the mode for a backend conformance test.
// The zero value requests a full-screen backend.
type BackendConfig struct {
	// Inline requests an inline backend.
	Inline bool
}

// TestBackend checks frame acquisition and the surface contract without
// committing frames. The factory must return a fresh backend ready to draw
// with a stable terminal size of at least 5 columns by 3 rows. Register any
// cleanup with t.Cleanup.
func TestBackend(
	t *testing.T,
	newBackend func(t *testing.T, cfg BackendConfig) backend.Backend,
) {
	t.Helper()
	for _, mode := range []struct {
		name string
		cfg  BackendConfig
	}{
		{"full-screen", BackendConfig{}},
		{"inline", BackendConfig{Inline: true}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			b := newBackend(t, mode.cfg)
			if b == nil {
				t.Fatal("factory returned a nil backend")
			}
			terminal := b.Size()
			if terminal.Width < 5 || terminal.Height < 3 {
				t.Fatalf("terminal size %v is smaller than 5x3", terminal)
			}
			t.Run("frames", func(t *testing.T) { testFrameModes(t, b, mode.cfg, terminal) })
			t.Run("surface", func(t *testing.T) {
				var s backend.Surface
				size := terminal
				if mode.cfg.Inline {
					size = geom.CellSize{Width: 8, Height: 4}
					s = b.BeginInlineFrame(size)
				} else {
					s = b.BeginFrame()
				}
				checkBlank(t, s, size)
				testSurface(t, s)
			})
		})
	}
}

func testFrameModes(t *testing.T, b backend.Backend, cfg BackendConfig, terminal geom.CellSize) {
	checkBlank(t, b.BeginFrame(), terminal)
	for _, tc := range []struct {
		name string
		size geom.CellSize
		want geom.CellSize
	}{
		{"initial", geom.CellSize{Width: 10, Height: 3}, geom.CellSize{Width: 10, Height: 3}},
		{"resize", geom.CellSize{Width: 8, Height: 2}, geom.CellSize{Width: 8, Height: 2}},
		{"no-rows", geom.CellSize{Width: 8}, geom.CellSize{Width: 8}},
		{"empty", geom.CellSize{}, geom.CellSize{}},
		{"negative", geom.CellSize{Width: -1, Height: 1}, geom.CellSize{Height: 1}},
		{"oversized", geom.CellSize{Width: math.MaxInt32, Height: 1}, geom.CellSize{}},
		{"overflow", geom.CellSize{Width: math.MaxInt, Height: 2}, geom.CellSize{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := terminal
			if cfg.Inline {
				want = tc.want
			}
			checkBlank(t, b.BeginInlineFrame(tc.size), want)
			checkBlank(t, b.BeginFrame(), want)
			if got := b.Size(); got != terminal {
				t.Errorf("terminal size = %v, want %v", got, terminal)
			}
		})
	}
}

func checkBlank(t *testing.T, s backend.Surface, size geom.CellSize) {
	t.Helper()
	if s == nil {
		t.Fatal("nil surface")
	}
	if got := s.Bounds(); got != (geom.CellRect{Size: size}) {
		t.Fatalf("bounds = %v, want size %v", got, size)
	}
	for y := range size.Height {
		for x := range size.Width {
			if got := s.CellAt(x, y); got != (backend.Cell{}) {
				t.Errorf("cell (%d,%d) = %+v, want blank", x, y, got)
			}
		}
	}
	s.Fill(s.Bounds(), backend.Cell{Content: "x", Width: 1})
}

func testSurface(t *testing.T, root backend.Surface) {
	rect := func(x, y, w, h int) geom.CellRect {
		return geom.CellRect{
			Origin: geom.CellPoint{X: x, Y: y},
			Size:   geom.CellSize{Width: w, Height: h},
		}
	}
	size := root.Bounds().Size
	outer := rect(1, 1, size.Width, size.Height)
	for _, tc := range []struct {
		name  string
		clips []geom.CellRect
		want  geom.CellRect
	}{
		{"root", nil, root.Bounds()},
		{"partial", []geom.CellRect{outer}, rect(1, 1, size.Width-1, size.Height-1)},
		{"nested", []geom.CellRect{outer, rect(-1, 0, 5, 2)}, rect(1, 1, 3, 1)},
		{"disjoint", []geom.CellRect{outer, rect(0, 0, 1, 1)}, geom.CellRect{}},
		{"empty", []geom.CellRect{{}}, geom.CellRect{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := root
			for _, clip := range tc.clips {
				s = s.Clip(clip)
				if s == nil {
					t.Fatal("nil clip")
				}
			}
			if got := s.Bounds(); got != tc.want {
				t.Fatalf("bounds = %v, want %v", got, tc.want)
			}
			mark := backend.Cell{Content: "#", Width: 1}
			root.Fill(root.Bounds(), mark)
			s.Fill(rect(-1, -1, size.Width+2, size.Height+2), backend.Cell{})
			patch := rect(0, 1, 3, 1)
			ink := backend.Cell{Content: "o", Width: 1}
			s.Fill(patch, ink)
			s.Fill(geom.CellRect{}, mark)
			s.Fill(rect(size.Width, size.Height, 1, 1), mark)
			for y := -1; y <= size.Height; y++ {
				for x := -1; x <= size.Width; x++ {
					pt := geom.CellPoint{X: x, Y: y}
					inside := tc.want.Contains(pt)
					visible := backend.Cell{}
					if inside && patch.Contains(pt) {
						visible = ink
					}
					want := visible
					if !inside && root.Bounds().Contains(pt) {
						want = mark
					}
					if root.CellAt(x, y) != want || s.CellAt(x, y) != visible {
						t.Errorf("incorrect fill or clipped read at %v", pt)
					}
					glyph := backend.Cell{Content: "x", Width: 1, Style: backend.CellBold}
					s.Set(x, y, glyph)
					if inside {
						want = glyph
					} else {
						glyph = backend.Cell{}
					}
					if root.CellAt(x, y) != want || s.CellAt(x, y) != glyph {
						t.Errorf("incorrect set or read at %v", pt)
					}
				}
			}
			testRows(t, root, s)
		})
	}
}

func testRows(t *testing.T, root, s backend.Surface) {
	size := root.Bounds().Size
	for _, tc := range []struct {
		name string
		x, y int
		text string
	}{
		{"left", -1, 1, "abcdefg"},
		{"inside", 2, 1, "ab"},
		{"right", size.Width - 1, 1, "abc"},
		{"before", -5, 1, "abc"},
		{"after", size.Width, 1, "abc"},
		{"above", 1, -1, "a"},
		{"below", 1, size.Height, "a"},
		{"empty", 2, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root.Fill(root.Bounds(), backend.Cell{})
			p := geom.CellPoint{X: tc.x, Y: tc.y}
			var src, want []backend.Cell
			for i, ch := range tc.text {
				c := backend.Cell{Content: string(ch), Width: 1}
				src = append(src, c)
				if s.Bounds().Contains(geom.CellPoint{X: tc.x + i, Y: tc.y}) {
					want = append(want, c)
				}
			}
			s.WriteRow(p, src)
			for y := range size.Height {
				for x := range size.Width {
					cell := backend.Cell{}
					i := x - tc.x
					if y == tc.y && i >= 0 && i < len(src) &&
						s.Bounds().Contains(geom.CellPoint{X: x, Y: y}) {
						cell = src[i]
					}
					if got := root.CellAt(x, y); got != cell {
						t.Errorf("write (%d,%d) = %v, want %v", x, y, got, cell)
					}
				}
			}
			dst := make([]backend.Cell, len(src))
			got := s.ReadRow(p, dst)
			if !slices.Equal(got, want) || !slices.Equal(dst[:len(want)], want) {
				t.Errorf("read = %v, dst = %v, want %v", got, dst, want)
			}
		})
	}
}
