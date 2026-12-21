package term_test

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/internal/blend"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestCompositing_TranslucentOverlayAndOpacity(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 6})

	blue := style.RGB(0, 0, 200)
	white := style.RGB(255, 255, 255)
	scrim := style.RGBA(0, 0, 0, 128)

	// Base UI with bordered box + text, plus an Opacity(0) sibling and an inline Span with Opacity(0.5).
	base := element.Box(
		style.S().
			Width(style.Cells(12)).
			Height(style.Cells(4)).
			Background(blue).
			Border(style.SingleBorder().Color(white)),
		element.Box(
			style.S().Display(style.DisplayFlex).FlexDirection(style.FlexRow),
			element.Box(
				style.S().Width(style.Cells(3)).Height(style.Cells(1)).Opacity(0).Background(style.RGB(255, 0, 0)),
				element.Text("HID"),
			),
			element.Box(
				style.S().Opacity(0.5),
				element.Span(style.S().Opacity(0.5).Foreground(white), "OK"),
			),
		),
	)

	env.Mount(base)
	env.Flush()

	// Opacity(0) box keeps layout space (width 3) at x=1..3, so "OK" sits at x=4, y=1 without painting "HID".
	surface := env.Backend.LastFrame().Surface
	for x := 1; x <= 3; x++ {
		c := surface.CellAt(x, 1)
		if c.Content != " " || c.Bg != blue {
			t.Fatalf("Opacity(0) cell (%d,1) = %+v, want untouched parent blue space", x, c)
		}
	}
	okCell := surface.CellAt(4, 1)
	if okCell.Content != "O" {
		t.Fatalf("nested Opacity Span cell (4,1) Content = %q, want 'O'", okCell.Content)
	}
	// white @ 0.25 (alpha=64) over blue (0,0,200): R=(255*64)/255=64, G=64, B=(255*64+200*191)/255=213
	if okCell.Fg != (color.RGBA{R: 64, G: 64, B: 213, A: 255}) {
		t.Fatalf("nested Opacity Span Fg = %v, want {64,64,213,255}", okCell.Fg)
	}

	// Add a translucent scrim overlay covering the base box.
	overlay := element.Box(
		style.S().Width(style.Cells(12)).Height(style.Cells(4)).Background(scrim),
	)
	internaldom.AddTopLayer(env.Document(), overlay, 10)
	env.Flush()

	surface = env.Backend.LastFrame().Surface
	// Scrim preserves border glyph at (0,0) and text 'O' at (4,1), tinting both toward scrim.
	scrimmedCorner := surface.CellAt(0, 0)
	if scrimmedCorner.Content != "┌" {
		t.Fatalf("scrimmed border corner (0,0) Content = %q, want '┌'", scrimmedCorner.Content)
	}
	if scrimmedCorner.Bg != (color.RGBA{R: 0, G: 0, B: 99, A: 255}) {
		t.Errorf("scrimmed border corner Bg = %v, want {0,0,99,255}", scrimmedCorner.Bg)
	}
	scrimmedOK := surface.CellAt(4, 1)
	if scrimmedOK.Content != "O" {
		t.Fatalf("scrimmed text (4,1) Content = %q, want 'O'", scrimmedOK.Content)
	}
	if scrimmedOK.Bg != (color.RGBA{R: 0, G: 0, B: 99, A: 255}) {
		t.Errorf("scrimmed text Bg = %v, want {0,0,99,255}", scrimmedOK.Bg)
	}
	// Fg {64,64,213} scrimmed by rgba(0,0,0,128): R=(64*127)/255=31, G=31, B=(213*127)/255=106
	if scrimmedOK.Fg != (color.RGBA{R: 31, G: 31, B: 106, A: 255}) {
		t.Errorf("scrimmed text Fg = %v, want {31,31,106,255}", scrimmedOK.Fg)
	}
}

func TestCompositing_LightVsDarkTerminalDefaultFallback(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 10, Height: 3})

	env.Mount(element.Box(
		style.S().Width(style.Cells(4)).Height(style.Cells(2)).Background(style.RGBA(0, 0, 0, 128)),
	))

	env.SetColorScheme(style.ColorSchemeDark)
	env.Flush()
	if got := env.Backend.LastFrame().Surface.CellAt(0, 0).Bg; got != (color.RGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("dark scheme TerminalDefault scrim Bg = %v, want {0,0,0,255}", got)
	}

	env.SetColorScheme(style.ColorSchemeLight)
	env.Flush()
	if got := env.Backend.LastFrame().Surface.CellAt(0, 0).Bg; got != (color.RGBA{R: 127, G: 127, B: 127, A: 255}) {
		t.Fatalf("light scheme TerminalDefault scrim Bg = %v, want {127,127,127,255}", got)
	}
}

func TestCompositing_BackdropFilterOverlay(t *testing.T) {
	baseBg := style.RGB(200, 100, 50)
	baseFg := style.RGB(80, 160, 240)

	cases := []struct {
		name string
		bf   style.BackdropFilter
	}{
		{"brightness", style.BackdropBrightness(0.5)},
		{"contrast", style.BackdropContrast(0.5)},
		{"grayscale", style.BackdropGrayscale(1)},
		{"saturate", style.BackdropSaturate(2)},
		{"invert", style.BackdropInvert(1)},
		{"sepia", style.BackdropSepia(1)},
		{"hue-rotate", style.BackdropHueRotate(90)},
		{"chained", style.BF().Brightness(0.8).Grayscale(0.5).Contrast(1.25)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 12, Height: 5})

			base := element.Box(
				style.S().
					Width(style.Cells(10)).
					Height(style.Cells(4)).
					Background(baseBg).
					Border(style.SingleBorder().Color(baseFg)),
				element.Span(style.S().Foreground(baseFg).Bold(true), "HI"),
			)
			env.Mount(base)

			overlay := element.Box(
				style.S().
					Width(style.Cells(6)).
					Height(style.Cells(3)).
					BackdropFilter(tc.bf).
					Background(style.RGBA(0, 0, 0, 128)),
			)
			internaldom.AddTopLayer(env.Document(), overlay, 10)
			env.Flush()

			surface := env.Backend.LastFrame().Surface
			m := tc.bf.Matrix()

			// Cell (1,1) has 'H' (Bold) over baseBg, filtered by tc.bf and then scrimmed with black@128.
			cellH := surface.CellAt(1, 1)
			if cellH.Content != "H" {
				t.Fatalf("cell (1,1) Content = %q, want 'H'", cellH.Content)
			}
			filteredBg := m.ApplyNRGBA(color.NRGBA{R: 200, G: 100, B: 50, A: 255})
			filteredFg := m.ApplyNRGBA(color.NRGBA{R: 80, G: 160, B: 240, A: 255})
			// BlendNormal scrim with black (a=128) uses FrameBuffer.blendColors: (ch * 127) / 255.
			wantBg := color.RGBA{
				R: uint8((uint16(filteredBg.R) * 127) / 255),
				G: uint8((uint16(filteredBg.G) * 127) / 255),
				B: uint8((uint16(filteredBg.B) * 127) / 255),
				A: 255,
			}
			wantFg := color.RGBA{
				R: uint8((uint16(filteredFg.R) * 127) / 255),
				G: uint8((uint16(filteredFg.G) * 127) / 255),
				B: uint8((uint16(filteredFg.B) * 127) / 255),
				A: 255,
			}

			if cellH.Bg != wantBg {
				t.Errorf("cell (1,1) Bg = %v, want %v", cellH.Bg, wantBg)
			}
			if cellH.Fg != wantFg {
				t.Errorf("cell (1,1) Fg = %v, want %v", cellH.Fg, wantFg)
			}

			// Border corner (0,0) keeps its box-drawing glyph.
			corner := surface.CellAt(0, 0)
			if corner.Content != "┌" {
				t.Fatalf("corner (0,0) Content = %q, want '┌'", corner.Content)
			}

			// Cell (8,1) outside overlay stays unfiltered.
			outside := surface.CellAt(8, 1)
			if outside.Bg != baseBg {
				t.Errorf("outside (8,1) Bg = %v, want %v", outside.Bg, baseBg)
			}
		})
	}
}

func TestCompositing_MixBlendModeAllModes(t *testing.T) {
	dst := style.RGB(120, 180, 60)
	src := style.RGB(200, 100, 240)
	dstNRGBA := color.NRGBA{R: 120, G: 180, B: 60, A: 255}
	srcNRGBA := color.NRGBA{R: 200, G: 100, B: 240, A: 255}

	modes := []style.MixBlendMode{
		style.BlendNormal,
		style.BlendMultiply,
		style.BlendScreen,
		style.BlendOverlay,
		style.BlendDarken,
		style.BlendLighten,
		style.BlendColorDodge,
		style.BlendColorBurn,
		style.BlendHardLight,
		style.BlendSoftLight,
		style.BlendDifference,
		style.BlendExclusion,
	}

	for _, mode := range modes {
		t.Run(mode.String(), func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 12, Height: 4})
			base := element.Box(
				style.S().Width(style.Cells(10)).Height(style.Cells(4)).Background(dst),
			)
			env.Mount(base)

			boxOverlay := element.Box(
				style.S().
					Width(style.Cells(4)).
					Height(style.Cells(2)).
					Background(src).
					MixBlendMode(mode),
			)
			textOverlay := element.Box(
				style.S().
					MarginLeft(5).
					Width(style.Cells(4)).
					Height(style.Cells(2)).
					Foreground(src).
					MixBlendMode(mode),
				"X",
			)
			internaldom.AddTopLayer(env.Document(), boxOverlay, 10)
			internaldom.AddTopLayer(env.Document(), textOverlay, 20)
			env.Flush()

			want := blend.BlendNRGBA(dstNRGBA, srcNRGBA, blend.Mode(mode))
			wantRGBA := color.RGBA{R: want.R, G: want.G, B: want.B, A: 255}

			surface := env.Backend.LastFrame().Surface
			if got := surface.CellAt(1, 1).Bg; got != wantRGBA {
				t.Errorf("overlay box Bg = %v, want %v", got, wantRGBA)
			}
			cellX := surface.CellAt(5, 0)
			if cellX.Content != "X" || cellX.Fg != wantRGBA || cellX.Bg != dst {
				t.Errorf("overlay text (5,0) = %+v, want Content='X' Fg=%v Bg=%v", cellX, wantRGBA, dst)
			}
		})
	}
}
