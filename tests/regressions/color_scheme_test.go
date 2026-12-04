// Regression tests for Engine media styles — covers PROD-017 live color scheme repainting.
package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestColorSchemeRepaintsNestedMediaRules(t *testing.T) {
	env := termtest.New(t, 20, 5)
	defer env.Close()

	dark, light := style.RGB(20, 30, 40), style.RGB(240, 230, 220)
	panel := style.S().
		Media(style.Query().ColorScheme(style.ColorSchemeDark), style.S().Background(dark)).
		Media(style.Query().ColorScheme(style.ColorSchemeLight), style.S().Background(light))
	env.Mount(element.Box(element.Box("text").Style(panel)))
	env.Flush()

	for _, scheme := range []style.ColorScheme{style.ColorSchemeDark, style.ColorSchemeLight, style.ColorSchemeDark} {
		env.SetColorScheme(scheme)
		env.Flush()

		want := dark
		if scheme == style.ColorSchemeLight {
			want = light
		}
		termtest.ExpectScreen(t, env).Region(0, 0, 4, 1).ToHaveBackground(want)
	}
}
