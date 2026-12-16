package main

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

func TestDashboardSnapshot(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 640, Height: 420},
	})
	uitest.Mount(t, env, App())
	frame := env.LastScene()
	if len(frame.Images) != 1 ||
		len(frame.Clips) < 2 ||
		len(frame.Glyphs) == 0 ||
		len(frame.Shadows) < 4 {
		t.Fatal("expected a badge, clipped station list, glyphs and four card shadows")
	}
	list := env.GetNodeByID("stations")
	domtest.Expect(t, list).ToHaveID("stations")
	r, ok := list.GetBoundingClientRect()
	if !ok {
		t.Fatal("station list has no bounds")
	}
	env.Wheel(r.Origin.X+4, r.Origin.Y+4, 0, 30)
	if _, y := list.Scroll(); y != 30 {
		t.Errorf("scroll = %g, want 30", y)
	}
	svg := env.DumpSVG()
	decoder := xml.NewDecoder(strings.NewReader(svg))
	for {
		_, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, feature := range []string{
		"data:image/png;base64,", "<use ", "<clipPath ", "<feGaussianBlur ",
	} {
		if !strings.Contains(svg, feature) {
			t.Errorf("SVG missing %q", feature)
		}
	}
}
