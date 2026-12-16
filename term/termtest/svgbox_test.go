package termtest

import (
	"image/color"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/internal/svg"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

func TestBoxTableCoversEveryBoxCharacter(t *testing.T) {
	if got, want := len(boxArms), blockFirst-boxFirst; got != want {
		t.Fatalf("boxArms has %d entries, want %d", got, want)
	}
}

func TestVectorGlyphShapes(t *testing.T) {
	tests := []struct {
		name       string
		r          rune
		wantFill   string
		wantStroke string
	}{
		{"light horizontal", '─', "M0 9 H9 V10 H0 Z", ""},
		{"light vertical", '│', "M4 0 H5 V18 H4 Z", ""},
		{"light corner", '┌', "M4 9 H9 V10 H4 Z M4 9 H5 V18 H4 Z", ""},
		{"heavy horizontal", '━', "M0 8 H9 V11 H0 Z", ""},
		{"double vertical", '║', "M3 0 H4 V18 H3 Z M5 0 H6 V18 H5 Z", ""},
		{
			"double corner",
			'╔',
			"M3 8 H9 V9 H3 Z M5 10 H9 V11 H5 Z M3 8 H4 V18 H3 Z M5 10 H6 V18 H5 Z",
			"",
		},
		{"rounded corner", '╭', "", "M4.5 18 V13.5 Q4.5 9.5 8.5 9.5 H9"},
		{"diagonal", '╱', "", "M0 18 L9 0"},
		{"upper half block", '▀', "M0 0 H9 V9 H0 Z", ""},
		{"full block", '█', "M0 0 H9 V18 H0 Z", ""},
		{"left half block", '▌', "M0 0 H5 V18 H0 Z", ""},
		{"quadrant", '▚', "M0 0 H5 V9 H0 Z M4 9 H9 V18 H4 Z", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !isVectorGlyph(tt.r) {
				t.Fatalf("isVectorGlyph(%q) = false", tt.r)
			}
			layer := &glyphLayer{}
			w := svg.NewWriter(svg.Options{Width: 9, Height: 18})
			drawVectorGlyph(w, layer, tt.r, 0, 0)
			if got := string(layer.fill); got != tt.wantFill {
				t.Errorf("fill = %q, want %q", got, tt.wantFill)
			}
			if got := string(layer.stroke); got != tt.wantStroke {
				t.Errorf("stroke = %q, want %q", got, tt.wantStroke)
			}
		})
	}
}

func TestAdjacentRectsMerge(t *testing.T) {
	layer := &glyphLayer{}
	w := svg.NewWriter(svg.Options{Width: 27, Height: 18})
	drawVectorGlyph(w, layer, '─', 0, 0)
	drawVectorGlyph(w, layer, '─', cellWidthPx, 0)
	drawVectorGlyph(w, layer, '─', 2*cellWidthPx, 0)
	drawVectorGlyph(w, layer, '─', 4*cellWidthPx, 0)

	want := "M0 9 H27 V10 H0 Z M36 9 H45 V10 H36 Z"
	if got := string(layer.fill); got != want {
		t.Errorf("fill = %q, want %q", got, want)
	}
}

func TestShadeBlocksUseOpacity(t *testing.T) {
	layer := &glyphLayer{fg: svgDefaultFg}
	w := svg.NewWriter(svg.Options{Width: 9, Height: 18})
	drawVectorGlyph(w, layer, '▒', 0, 0)
	if got := w.String(); !strings.Contains(got, `fill-opacity="0.5"`) {
		t.Errorf("shade block did not write a translucent rect: %s", got)
	}
}

func TestDumpSVGMergesBackgrounds(t *testing.T) {
	blue := color.RGBA{B: 255, A: 255}
	env := New(t, Config{Width: 10, Height: 4})
	env.Mount(element.Box().
		Style(style.S().
			Width(style.Cells(10)).
			Height(style.Cells(4)).
			Background(blue),
		))
	env.Flush()

	got := env.DumpSVG()
	if n := strings.Count(got, "<rect"); n != 2 {
		t.Errorf("rect count = %d, want 2 (canvas and one merged block):\n%s", n, got)
	}
	if !strings.Contains(got, `x="0" y="0" width="90" height="72" fill="#0000ff"`) {
		t.Errorf("background is not one block:\n%s", got)
	}
	if !strings.Contains(got, `shape-rendering="crispEdges"`) {
		t.Errorf("backgrounds are not crisp:\n%s", got)
	}
}

func TestDumpSVGDrawsBoxCharactersAsVectors(t *testing.T) {
	env := New(t, Config{Width: 3, Height: 1})
	env.Mount(element.Box().AddChild(element.Text("┌─┐")))
	env.Flush()

	got := env.DumpSVG()
	if strings.Contains(got, "<text") || strings.Contains(got, "┌") {
		t.Errorf("box characters were written as text:\n%s", got)
	}
	if !strings.Contains(got, "<path") {
		t.Errorf("box characters were not drawn as paths:\n%s", got)
	}
}
