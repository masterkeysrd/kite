package runtime

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/engine"
)

func TestCopyStyleOf(t *testing.T) {
	base := style.DefaultStyle()

	for _, tc := range []struct {
		name   string
		mutate func(*style.Computed)
		want   engine.CopyStyle
	}{
		{
			name: "defaults carry nothing",
			want: engine.CopyStyle{Block: true},
		},
		{
			name:   "bold",
			mutate: func(c *style.Computed) { c.FontWeight = style.FontWeightBold },
			want:   engine.CopyStyle{Bold: true, FontWeight: 700, Block: true},
		},
		{
			name:   "semi bold",
			mutate: func(c *style.Computed) { c.FontWeight = style.FontWeightSemiBold },
			want:   engine.CopyStyle{FontWeight: 600, Block: true},
		},
		{
			name: "italic inline",
			mutate: func(c *style.Computed) {
				c.FontStyle = style.FontStyleItalic
				c.Display = style.DisplayInline
			},
			want: engine.CopyStyle{Italic: true},
		},
		{
			name: "dark mode white text carries no inline style",
			mutate: func(c *style.Computed) {
				c.Display = style.DisplayInline
				c.Color = style.RGB(255, 255, 255)
				c.Background = style.RGB(18, 18, 18)
				c.FontFamily = "monospace"
				c.FontSize = 20
			},
			want: engine.CopyStyle{},
		},
		{
			name: "colors and fonts are omitted beside bold",
			mutate: func(c *style.Computed) {
				c.Display = style.DisplayInline
				c.FontWeight = style.FontWeightBold
				c.Color = style.RGB(255, 0, 0)
				c.Background = style.RGBA(0, 128, 0, 51)
				c.FontFamily = "monospace"
				c.FontSize = 20
			},
			want: engine.CopyStyle{Bold: true, FontWeight: 700},
		},
		{
			name:   "list item is a block",
			mutate: func(c *style.Computed) { c.Display = style.DisplayListItem },
			want:   engine.CopyStyle{Block: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			computed := base
			if tc.mutate != nil {
				tc.mutate(&computed)
			}

			if got := copyStyleOf(&computed); got != tc.want {
				t.Errorf("copyStyleOf() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
