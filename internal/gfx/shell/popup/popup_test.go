package popup

import (
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

func TestPopupRootBackground(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts engine.Options
		want func(lvl *popupLevel) style.Color
	}{
		{
			"opaque popup paints the palette color on its root",
			engine.Options{},
			func(lvl *popupLevel) style.Color {
				return shell.PaletteFor(lvl.eng.Traits(), lvl.eng.Theme(), false).PopupBg
			},
		},
		{
			"see-through popup leaves its root transparent",
			engine.Options{Backdrop: theme.BackdropTransparent, BackdropActive: true},
			func(*popupLevel) style.Color { return style.Transparent },
		},
		{
			"material popup leaves its root transparent",
			engine.Options{Backdrop: theme.BackdropPanel, BackdropActive: true},
			func(*popupLevel) style.Color { return style.Transparent },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.opts.Width, tc.opts.Height, tc.opts.ScaleFactor = 100, 100, 1
			eng := engine.New(tc.opts)
			defer eng.Close()
			lvl := &popupLevel{eng: eng}
			if got, want := popupRootBackground(lvl), tc.want(lvl); got != want {
				t.Errorf("root background = %+v, want %+v", got, want)
			}
		})
	}
}

func TestPopupWrapStyleCarriesTheBackground(t *testing.T) {
	bg := style.RGB(10, 20, 30)
	computed := popupWrapStyle(false, bg).Apply(style.DefaultStyle())
	if computed.Background != bg {
		t.Errorf("wrap background = %+v, want %+v", computed.Background, bg)
	}
	computed = popupWrapStyle(true, style.Transparent).Apply(style.DefaultStyle())
	if computed.Background != style.Transparent {
		t.Errorf("client-shadow wrap background = %+v, want transparent", computed.Background)
	}
}

func TestMaterialBackdropIgnoresPlainTransparency(t *testing.T) {
	for _, tc := range []struct {
		name string
		b    theme.Backdrop
		want bool
	}{
		{"transparent has no material", theme.BackdropTransparent, false},
		{"panel is a material", theme.BackdropPanel, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eng := engine.New(engine.Options{
				Width: 100, Height: 100, ScaleFactor: 1,
				Backdrop: tc.b, BackdropActive: true,
			})
			defer eng.Close()
			if got := materialBackdrop(eng); got != tc.want {
				t.Errorf("materialBackdrop = %v, want %v", got, tc.want)
			}
		})
	}
}
