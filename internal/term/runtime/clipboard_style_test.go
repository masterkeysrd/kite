package runtime

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/term/style"
)

func TestCopyStyleOf(t *testing.T) {
	for _, tc := range []struct {
		name  string
		style style.Computed
		want  engine.CopyStyle
	}{
		{
			name: "terminal defaults carry no colors",
			style: style.Computed{
				Foreground: style.TerminalDefault,
				Background: style.TerminalDefault,
			},
			want: engine.CopyStyle{Block: true},
		},
		{
			name: "attributes",
			style: style.Computed{
				Display:       style.DisplayInline,
				Bold:          true,
				Italic:        true,
				Underline:     true,
				Strikethrough: true,
			},
			want: engine.CopyStyle{
				Bold:          true,
				Italic:        true,
				Underline:     true,
				Strikethrough: true,
			},
		},
		{
			name: "explicit colors are omitted",
			style: style.Computed{
				Display:    style.DisplayInline,
				Foreground: style.RGB(255, 255, 255),
				Background: style.RGBA(10, 20, 30, 51),
			},
			want: engine.CopyStyle{},
		},
		{
			name: "colors are omitted beside attributes",
			style: style.Computed{
				Display:    style.DisplayInline,
				Bold:       true,
				Foreground: style.RGB(1, 2, 3),
				Background: style.RGB(10, 20, 30),
			},
			want: engine.CopyStyle{Bold: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := copyStyleOf(&tc.style); got != tc.want {
				t.Errorf("copyStyleOf() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
