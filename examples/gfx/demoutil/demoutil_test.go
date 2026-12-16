package demoutil_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	"github.com/masterkeysrd/kite/kitex"
)

func TestShowcaseAndSectionCardRenderAndAdaptToColorScheme(t *testing.T) {
	items := []demoutil.NavItem{
		{ID: "one", Label: "One", Title: "Section One", Summary: "First section"},
		{ID: "two", Label: "Two", Title: "Section Two", Summary: "Second section"},
	}

	var TestApp = kitex.FC("TestApp", func(_ kitex.NoProps) kitex.Node {
		active, setActive := kitex.UseState("one")
		cur := items[0]
		if active() == "two" {
			cur = items[1]
		}
		return demoutil.Showcase.Props(demoutil.ShowcaseProps{
			Brand:    "Demo",
			Items:    items,
			ActiveID: cur.ID,
			OnSelect: setActive,
			Title:    cur.Title,
			Summary:  cur.Summary,
		},
			demoutil.SectionCard.Props(demoutil.SectionCardProps{
				ID:    "card-1",
				Title: "Controls",
				Controls: ui.Box.Style(demoutil.ControlsStyle,
					demoutil.Chip.Props(demoutil.ChipProps{
						ID:     "chip-a",
						Label:  "Alpha",
						Active: true,
					}),
				),
			},
				ui.Box.Style(demoutil.StageStyle,
					kitex.Text("Stage body"),
				),
			),
		)
	})

	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{
			Width:       640,
			Height:      420,
			ColorScheme: gfx.ColorSchemeLight,
		},
	})
	uitest.Mount(t, env, TestApp())
	env.Flush()

	domtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("Section One")

	card := env.GetNodeByID("card-1")
	cLight, _ := style.ComputedFor(card)
	if cLight.Background != demoutil.SurfaceBg {
		t.Fatalf("light card background = %v, want %v", cLight.Background, demoutil.SurfaceBg)
	}

	env.Window.SetColorScheme(gfx.ColorSchemeDark)
	env.Flush()
	cDark, _ := style.ComputedFor(card)
	if cDark.Background != demoutil.DarkSurfaceBg {
		t.Fatalf("dark card background = %v, want %v", cDark.Background, demoutil.DarkSurfaceBg)
	}

	navTwo := env.GetNodeByID("nav-two")
	r, ok := navTwo.GetBoundingClientRect()
	if !ok {
		t.Fatal("missing nav-two bounds")
	}
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
	env.Flush()
	domtest.Expect(t, env.GetNodeByID("section-title")).ToHaveTextContent("Section Two")
}
