package gfx_test

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/kitex"
)

func TestUseColorSchemeFollowsTheHost(t *testing.T) {
	env := gfxtest.New(t, 200, 100, gfx.WithColorScheme(gfx.ColorSchemeDark))
	renders := 0
	Probe := kitex.FC("SchemeProbe", func(kitex.NoProps) kitex.Node {
		renders++
		return gfx.View(gfx.ViewProps{ID: "scheme"}, kitex.Text(gfx.UseColorScheme().String()))
	})
	env.Render(Probe())
	gfxtest.Expect(t, env.GetNodeByID("scheme")).ToHaveTextContent("dark")

	env.Engine.SetColorScheme(gfx.ColorSchemeLight)
	env.Flush()
	gfxtest.Expect(t, env.GetNodeByID("scheme")).ToHaveTextContent("light")
	if renders < 2 {
		t.Fatalf("component rendered %d times, want a re-render on the scheme change", renders)
	}
}

func TestUseDocumentResolvesAfterMount(t *testing.T) {
	env := gfxtest.New(t, 200, 100)
	var resolved bool
	Probe := kitex.FC("DocProbe", func(kitex.NoProps) kitex.Node {
		doc := gfx.UseDocument()
		kitex.UseEffect(func() { resolved = doc() != nil })
		return gfx.View(gfx.ViewProps{})
	})
	env.Render(Probe())
	if !resolved {
		t.Fatal("UseDocument returned nil inside an effect")
	}
}
