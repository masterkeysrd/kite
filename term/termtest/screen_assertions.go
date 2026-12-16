package termtest

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/term/backend"
)

// ScreenAssertion provides fluent assertions over a rendered framebuffer.
type ScreenAssertion struct {
	t  testing.TB
	fb *backend.Buffer
}

// ExpectScreen starts an assertion chain for the rendered framebuffer.
func ExpectScreen(t testing.TB, env *Environment) *ScreenAssertion {
	t.Helper()
	if env == nil || env.Backend == nil {
		t.Fatalf("missing terminal backend")
	}
	fb := env.Backend.LastFrame().Surface
	if fb == nil {
		t.Fatal("No frame was produced by termtest")
	}
	return &ScreenAssertion{t: t, fb: fb}
}

// Lines returns the lines of the rendered framebuffer with trailing spaces
// trimmed on each line.
func (s *ScreenAssertion) Lines() []string {
	bounds := s.fb.Bounds()
	lines := make([]string, bounds.Size.Height)
	for y := range bounds.Size.Height {
		var sb strings.Builder
		for x := range bounds.Size.Width {
			cell := s.fb.CellAt(x+bounds.Origin.X, y+bounds.Origin.Y)
			content := cell.Content
			if content == "" {
				content = " "
			}
			sb.WriteString(content)
		}
		lines[y] = strings.TrimRight(sb.String(), " ")
	}
	return lines
}

// Text returns the rendered framebuffer as newline-separated lines with trailing
// spaces trimmed on each line.
func (s *ScreenAssertion) Text() string {
	return strings.Join(s.Lines(), "\n")
}

// ToContainText asserts that the rendered screen text contains expected.
func (s *ScreenAssertion) ToContainText(expected string, msgs ...any) *ScreenAssertion {
	s.t.Helper()
	text := s.Text()
	if !strings.Contains(text, expected) {
		suffix := ""
		if len(msgs) > 0 {
			suffix = ": " + fmt.Sprint(msgs...)
		}
		s.t.Errorf("expected screen to contain %q%s\nScreen:\n%s", expected, suffix, text)
	}
	return s
}

// ToNotContainText asserts that the rendered screen text does not contain unexpected.
func (s *ScreenAssertion) ToNotContainText(unexpected string, msgs ...any) *ScreenAssertion {
	s.t.Helper()
	text := s.Text()
	if strings.Contains(text, unexpected) {
		suffix := ""
		if len(msgs) > 0 {
			suffix = ": " + fmt.Sprint(msgs...)
		}
		s.t.Errorf("expected screen NOT to contain %q%s\nScreen:\n%s", unexpected, suffix, text)
	}
	return s
}

// ToHaveLine asserts that row exists in the rendered framebuffer and equals
// expected (ignoring trailing spaces).
func (s *ScreenAssertion) ToHaveLine(row int, expected string, msgs ...any) *ScreenAssertion {
	s.t.Helper()
	lines := s.Lines()
	suffix := ""
	if len(msgs) > 0 {
		suffix = ": " + fmt.Sprint(msgs...)
	}
	if row < 0 || row >= len(lines) {
		s.t.Errorf("expected row %d to be in range [0, %d)%s", row, len(lines), suffix)
		return s
	}
	want := strings.TrimRight(expected, " ")
	if lines[row] != want {
		s.t.Errorf("expected line %d to be %q, got %q%s\nScreen:\n%s", row, want, lines[row], suffix, strings.Join(lines, "\n"))
	}
	return s
}

// CellAssertion scopes assertions to a specific cell coordinate.
type CellAssertion struct {
	screen *ScreenAssertion
	x, y   int
	cell   backend.Cell
}

// CellAt scopes the next assertions to a specific X,Y coordinate.
func (s *ScreenAssertion) CellAt(x, y int) *CellAssertion {
	s.t.Helper()
	cell := s.fb.CellAt(x, y)
	return &CellAssertion{screen: s, x: x, y: y, cell: cell}
}

// ToHaveContent checks the text/rune inside the cell and returns to the ScreenAssertion for chaining.
func (c *CellAssertion) ToHaveContent(expected string) *ScreenAssertion {
	c.screen.t.Helper()

	if c.cell.Content != expected {
		c.screen.t.Errorf("Expected cell at (%d,%d) to be %q, got %q", c.x, c.y, expected, c.cell.Content)
	}
	return c.screen
}

// ToHaveAttribute asserts that the cell has the given attribute.
func (c *CellAssertion) ToHaveAttribute(attr backend.CellStyle) *ScreenAssertion {
	c.screen.t.Helper()
	if c.cell.Style&attr == 0 {
		c.screen.t.Errorf("cell at (%d,%d) expected to have attribute %v, got %v", c.x, c.y, attr, c.cell.Style)
	}
	return c.screen
}

// ToNotHaveAttribute asserts that the cell does NOT have the given attribute.
func (c *CellAssertion) ToNotHaveAttribute(attr backend.CellStyle) *ScreenAssertion {
	c.screen.t.Helper()
	if c.cell.Style&attr != 0 {
		c.screen.t.Errorf("cell at (%d,%d) expected NOT to have attribute %v, but it did", c.x, c.y, attr)
	}
	return c.screen
}

// RegionAssertion scopes assertions to a rectangular region on the framebuffer.
type RegionAssertion struct {
	screen *ScreenAssertion
	rect   geom.CellRect
}

// RegionRect scopes assertions to a geom.CellRect region.
func (s *ScreenAssertion) RegionRect(r geom.CellRect) *RegionAssertion {
	s.t.Helper()
	return &RegionAssertion{screen: s, rect: r}
}

// Region is a convenience that accepts raw coordinates and size.
func (s *ScreenAssertion) Region(x, y, w, h int) *RegionAssertion {
	s.t.Helper()
	return s.RegionRect(geom.CellRect{
		Origin: geom.CellPoint{X: x, Y: y},
		Size:   geom.CellSize{Width: w, Height: h},
	})
}

// ToHaveBackground asserts that EVERY cell in the region has the specified background.
func (r *RegionAssertion) ToHaveBackground(expected color.Color) *ScreenAssertion {
	r.screen.t.Helper()
	fb := r.screen.fb
	for cy := r.rect.Origin.Y; cy < r.rect.Origin.Y+r.rect.Size.Height; cy++ {
		for cx := r.rect.Origin.X; cx < r.rect.Origin.X+r.rect.Size.Width; cx++ {
			actual := fb.CellAt(cx, cy).Bg
			if !colorEqual(actual, expected) {
				r.screen.t.Errorf("cell (%d,%d) expected bg %v, got %v", cx, cy, expected, actual)
			}
		}
	}
	return r.screen
}

// ToNotHaveBackground asserts that NO cell in the region has the specified background.
func (r *RegionAssertion) ToNotHaveBackground(unexpected color.Color) *ScreenAssertion {
	r.screen.t.Helper()
	fb := r.screen.fb
	for cy := r.rect.Origin.Y; cy < r.rect.Origin.Y+r.rect.Size.Height; cy++ {
		for cx := r.rect.Origin.X; cx < r.rect.Origin.X+r.rect.Size.Width; cx++ {
			actual := fb.CellAt(cx, cy).Bg
			if colorEqual(actual, unexpected) {
				r.screen.t.Errorf("cell (%d,%d) was clipped but had unexpected bg %v", cx, cy, actual)
			}
		}
	}
	return r.screen
}

// ToHaveBackgroundCountGreaterThan asserts that the number of cells in the region
// carrying the specified background color is strictly greater than `min`.
func (r *RegionAssertion) ToHaveBackgroundCountGreaterThan(expected color.Color, min int) *ScreenAssertion {
	r.screen.t.Helper()
	fb := r.screen.fb
	count := 0
	for cy := r.rect.Origin.Y; cy < r.rect.Origin.Y+r.rect.Size.Height; cy++ {
		for cx := r.rect.Origin.X; cx < r.rect.Origin.X+r.rect.Size.Width; cx++ {
			if colorEqual(fb.CellAt(cx, cy).Bg, expected) {
				count++
			}
		}
	}
	if count <= min {
		r.screen.t.Errorf("expected more than %d cells with bg %v, got %d", min, expected, count)
	}
	return r.screen
}

func colorEqual(c1, c2 color.Color) bool {
	if c1 == nil && c2 == nil {
		return true
	}
	if c1 == nil || c2 == nil {
		return false
	}
	r1, g1, b1, a1 := c1.RGBA()
	r2, g2, b2, a2 := c2.RGBA()
	return r1 == r2 && g1 == g2 && b1 == b2 && a1 == a2
}
