package termtest

import (
	"image/color"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

func TestDumpSVG(t *testing.T) {
	blue := color.RGBA{R: 0, G: 0, B: 255, A: 255}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}

	env := New(t, Config{Width: 10, Height: 2})
	env.Mount(element.Box().
		Style(style.S().
			Width(style.Cells(10)).
			Height(style.Cells(2)).
			Background(blue).
			Foreground(white),
		).
		AddChild(element.Text("a<b")))
	env.Flush()

	got := env.DumpSVG()

	tests := []struct {
		name string
		want string
	}{
		{"root", "<svg "},
		{"size", `width="90" height="36"`},
		{"background", `fill="#0000ff"`},
		{"foreground", `fill="#ffffff"`},
		{"escaped text", "a&lt;b"},
		{"close", "</svg>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(got, tt.want) {
				t.Errorf("DumpSVG() does not contain %q:\n%s", tt.want, got)
			}
		})
	}

	if again := env.DumpSVG(); again != got {
		t.Errorf("DumpSVG() is not deterministic:\nfirst:  %s\nsecond: %s", got, again)
	}
}
