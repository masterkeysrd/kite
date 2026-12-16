// Regression tests for backdrop-aware content and chrome — covers see-through
// windows turning their title bar and page transparent after
// BackdropTransparent.
package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

// TestBackdropQueryMatchesMaterialsOnly checks that Q().Backdrop() with no
// kinds means "a material shows through": content styled to go clear under a
// material stays opaque on a BackdropTransparent window, where the app alone
// decides how see-through it is. Listing BackdropTransparent still matches it.
func TestBackdropQueryMatchesMaterialsOnly(t *testing.T) {
	ink := style.RGB(200, 40, 60)
	want := backend.RGBA8(200, 40, 60, 255)
	box := style.S().Width(style.Px(40)).Height(style.Px(20)).Background(ink)

	tests := []struct {
		name     string
		query    style.MediaQuery
		backdrop gfx.Backdrop
		painted  bool
	}{
		{"any material, transparent window", style.Q().Backdrop(), gfx.BackdropTransparent, true},
		{"any material, window material", style.Q().Backdrop(), gfx.BackdropWindow, false},
		{"any material, opaque window", style.Q().Backdrop(), gfx.BackdropOpaque, true},
		{
			"explicit transparent, transparent window",
			style.Q().Backdrop(gfx.BackdropTransparent),
			gfx.BackdropTransparent,
			false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Offscreen: offscreen.Config{Width: 120, Height: 80},
			})
			env.SetBackdrop(tc.backdrop)
			env.SetBackdropActive(tc.backdrop != gfx.BackdropOpaque)
			clear := box.Media(tc.query, style.S().Background(style.Transparent))
			env.Window.Body().AppendChild(element.Box(element.Box().Style(clear)))
			env.Flush()

			painted := false
			for _, r := range env.LastScene().Rects {
				if r.Background == want {
					painted = true
				}
			}
			if painted != tc.painted {
				t.Errorf("box painted = %v, want %v", painted, tc.painted)
			}
		})
	}
}

// TestTitleBarKeepsItsBackgroundWithoutMaterial checks that the built-in title
// bar clears its background only when a material shows through. On a
// BackdropTransparent window nothing would fill it, so it stays opaque.
func TestTitleBarKeepsItsBackgroundWithoutMaterial(t *testing.T) {
	tests := []struct {
		backdrop gfx.Backdrop
		opaque   bool
	}{
		{gfx.BackdropOpaque, true},
		{gfx.BackdropTransparent, true},
		{gfx.BackdropWindow, false},
	}
	for _, tc := range tests {
		t.Run(tc.backdrop.String(), func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Offscreen: offscreen.Config{Width: 400, Height: 200},
			})
			env.SetBackdrop(tc.backdrop)
			env.SetBackdropActive(tc.backdrop != gfx.BackdropOpaque)
			env.SetTitleBar(gfx.TitleBarConfig{Area: gfx.TitleBarAreaOverlay})
			uitest.Mount(t, env, ui.Box(ui.BoxProps{},
				ui.TitleBar.Props(ui.TitleBarProps{Title: "Sample"}),
			))

			bar := env.GetNodeByID("kite-titlebar")
			if bar == nil {
				t.Fatal("title bar not rendered")
			}
			c, ok := style.ComputedFor(bar)
			if !ok {
				t.Fatal("title bar has no computed style")
			}
			if got := c.Background.A == 255; got != tc.opaque {
				t.Errorf("title bar background %+v opaque = %v, want %v",
					c.Background, got, tc.opaque)
			}
		})
	}
}
