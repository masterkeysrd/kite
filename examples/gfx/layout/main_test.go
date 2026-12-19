package main

import (
	"math"
	"testing"

	"github.com/masterkeysrd/kite/core/color"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

const (
	windowWidth  = 960
	windowHeight = 680
)

func boundsOf(t *testing.T, env *gfxtest.Environment, id string) geom.Rect {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("missing bounds for %q", id)
	}
	return r
}

func TestTableHeaderClip(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: windowWidth, Height: windowHeight},
	})
	uitest.Mount(t, env, App())
	env.Flush()
	env.User().Click(env.Screen().GetByID("nav-table"))
	header := boundsOf(t, env, "table-head-Group")
	snap := func(x float32) float32 { return float32(math.Round(float64(x))) }
	left, top := snap(header.Origin.X), snap(header.Origin.Y)
	right := snap(header.Origin.X + header.Size.Width)
	bottom := snap(header.Origin.Y + header.Size.Height)
	for _, tc := range []struct {
		id   string
		clip style.BackgroundClip
		x, y float32
		r, b float32
	}{
		{"", style.BackgroundClipBorderBox, 0.5, 0.5, 0, 0},
		{"table-clip-padding", style.BackgroundClipPaddingBox, 1, 1, 1, 1},
		{"table-clip-content", style.BackgroundClipContentBox, 13, 9, 13, 9},
		{"table-clip-border", style.BackgroundClipBorderBox, 0.5, 0.5, 0, 0},
	} {
		if tc.id != "" {
			env.User().Click(env.Screen().GetByID(tc.id))
		}
		c, ok := env.GetComputedStyle(env.GetNodeByID("table-head-Group"))
		if !ok || c.BackgroundClip != tc.clip {
			t.Fatalf("%q: expected header clip %s", tc.id, tc.clip)
		}
		want := geom.Rect{
			Origin: geom.Point{X: left + tc.x, Y: top + tc.y},
			Size: geom.Size{
				Width:  right - left - tc.x - tc.r,
				Height: bottom - top - tc.y - tc.b,
			},
		}
		bg := c.Background
		color := backend.RGBA8(bg.R, bg.G, bg.B, bg.A)
		canvas := geom.Rect{Size: geom.Size{Width: windowWidth, Height: windowHeight}}
		var fills []geom.Rect
		for _, q := range env.LastScene().Rects {
			if q.Bounds != canvas && q.Background == color && q.Bounds.Overlaps(header) {
				fills = append(fills, q.Bounds)
			}
		}
		if len(fills) != 1 || fills[0] != want {
			t.Errorf("%q: header fills = %v, want %v", tc.id, fills, want)
		}
	}
}

func TestThemeHoverContrast(t *testing.T) {
	for _, scheme := range []gfx.ColorScheme{gfx.ColorSchemeLight, gfx.ColorSchemeDark} {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{
				Width:       windowWidth,
				Height:      windowHeight,
				ColorScheme: scheme,
			},
		})
		uitest.Mount(t, env, App())
		env.Flush()
		env.User().Click(env.Screen().GetByID("nav-table"))
		for _, id := range []string{"table-separate", "table-collapse", "nav-grid"} {
			el := env.GetNodeByID(id)
			env.MoveTo(1, 1)
			env.Flush()
			idle, ok := env.BackgroundColor(el)
			if !ok {
				t.Fatalf("%v %s: unknown idle background", scheme, id)
			}

			r := boundsOf(t, env, id)
			env.MoveTo(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
			env.Flush()

			hover, ok := env.BackgroundColor(el)
			if !ok {
				t.Fatalf("%v %s: unknown hover background", scheme, id)
			}

			minimum := color.LevelAA.Min(color.TextNormal)
			if got, known := env.Contrast(el); !known || got < minimum {
				t.Errorf("%v %s: hover text contrast %.2f, want >= %g", scheme, id, got, minimum)
			}

			const kiteHoverChange = 1.25 // Kite visibility guideline, not WCAG.
			if got := color.Ratio(idle, hover); got < kiteHoverChange {
				t.Errorf("%v %s: hover change %.2f, want >= %g", scheme, id, got, kiteHoverChange)
			}
		}
	}
}

func TestTableLinesVisible(t *testing.T) {
	for _, scheme := range []gfx.ColorScheme{gfx.ColorSchemeLight, gfx.ColorSchemeDark} {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{
				Width:       windowWidth,
				Height:      windowHeight,
				ColorScheme: scheme,
			},
		})
		uitest.Mount(t, env, App())
		env.Flush()
		env.User().Click(env.Screen().GetByID("nav-table"))
		for _, theme := range []string{"table-solid", "table-rgba", "table-mixed"} {
			env.User().Click(env.Screen().GetByID(theme))
			cell := env.GetNodeByID("table-head-Group")
			c, ok := env.GetComputedStyle(cell)
			if !ok {
				t.Fatalf("%v %s: missing header style", scheme, theme)
			}

			bg, ok := env.BackgroundColor(cell)
			if !ok {
				t.Fatalf("%v %s: unknown header background", scheme, theme)
			}

			minimum := color.LevelAA.Min(color.TextNormal)
			if got, known := env.Contrast(cell); !known || got < minimum {
				t.Errorf("%v %s: header contrast %.2f, want >= %g", scheme, theme, got, minimum)
			}

			if theme == "table-solid" && c.Border.Color.A != 255 {
				t.Errorf("%v %s: line %v is translucent", scheme, theme, c.Border.Color)
			}

			const minLineContrast = 1.2
			if got := color.Ratio(c.Border.Color, bg); got < minLineContrast {
				t.Errorf("%v %s: line ratio %.2f, want >= %g", scheme, theme, got, minLineContrast)
			}
		}
	}
}

func TestLayoutShowcase_TabsAndInteractiveToggles(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: windowWidth, Height: windowHeight},
	})
	uitest.Mount(t, env, App())
	env.Flush()

	// 1. Default tab: Flexbox.
	domtest.Expect(t, env.GetNodeByID("section-title")).ToHaveExactTextContent("Flexbox layout")
	env.User().Click(env.Screen().GetByID("flex-justify-center"))
	env.User().Click(env.Screen().GetByID("flex-wrap-off"))
	if env.GetNodeByID("flex-wrap-stage") == nil {
		t.Fatal("expected flex-wrap-stage")
	}

	// 2. Grid tab: toggling gap increases grid stage height.
	env.User().Click(env.Screen().GetByID("nav-grid"))
	domtest.Expect(t, env.GetNodeByID("section-title")).ToHaveExactTextContent("CSS Grid layout")
	env.User().Click(env.Screen().GetByID("grid-gap-8"))
	h8 := boundsOf(t, env, "grid-stage").Size.Height
	env.User().Click(env.Screen().GetByID("grid-gap-16"))
	h16 := boundsOf(t, env, "grid-stage").Size.Height
	if h16 <= h8 {
		t.Fatalf("expected 16px grid gap height (%g) > 8px height (%g)", h16, h8)
	}

	// 3. Table tab: switching Separate vs Collapse changes row height due to collapsed borders.
	env.User().Click(env.Screen().GetByID("nav-table"))
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveExactTextContent("Table border collapse")
	collapsedH := boundsOf(t, env, "layout-table").Size.Height
	env.User().Click(env.Screen().GetByID("table-separate"))
	separateH := boundsOf(t, env, "layout-table").Size.Height
	if separateH <= collapsedH {
		t.Fatalf(
			"expected BorderSeparate height (%g) > BorderCollapse height (%g)",
			separateH,
			collapsedH,
		)
	}
	env.User().Click(env.Screen().GetByID("table-collapse"))
	env.User().Click(env.Screen().GetByID("table-rgba"))
	env.User().Click(env.Screen().GetByID("table-mixed"))

	// 4. Lists tab: switching markers renders interactive & nested UL/OL lists.
	env.User().Click(env.Screen().GetByID("nav-list"))
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveExactTextContent("List layout & markers")
	for _, id := range []string{
		"list-circle", "list-square", "list-decimal", "list-none", "list-disc",
	} {
		env.User().Click(env.Screen().GetByID(id))
	}
	if env.GetNodeByID("list-nested-ul") == nil || env.GetNodeByID("list-nested-ol") == nil {
		t.Fatal("expected nested UL and OL lists")
	}

	// 5. Scrollbars tab: switching Classic -> Overlay widens inner content by gutter width,
	// and dragging the vertical thumb scrolls the container.
	env.User().Click(env.Screen().GetByID("nav-scroll"))
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveExactTextContent("Overflow & scrollbars")
	classicW := boundsOf(t, env, "scroll-vertical-inner").Size.Width
	env.User().Click(env.Screen().GetByID("sb-overlay"))
	overlayW := boundsOf(t, env, "scroll-vertical-inner").Size.Width
	if overlayW <= classicW {
		t.Fatalf("expected Overlay content width (%g) > Classic width (%g)", overlayW, classicW)
	}

	env.User().Click(env.Screen().GetByID("sb-amber"))
	sbBox := boundsOf(t, env, "scroll-vertical")
	scrollEl := env.GetNodeByID("scroll-vertical")
	// Vertical scrollbar sits flush inside right border (1px border, 12px amber width).
	trackX := sbBox.Origin.X + sbBox.Size.Width - 6
	env.DragAndDrop(trackX, sbBox.Origin.Y+15, trackX, sbBox.Origin.Y+120)

	if _, sy := scrollEl.Scroll(); sy <= 0 {
		t.Fatalf("expected thumb drag to scroll vertical container, got scrollY=%g", sy)
	}
}

func TestLayoutShowcase_ResponsiveTab(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:       windowWidth,
			Height:      windowHeight,
			ColorScheme: gfx.ColorSchemeLight,
		},
	})
	uitest.Mount(t, env, App())
	env.Flush()

	// Navigate to the Responsive tab at 960x680 (medium breakpoint: >= 760px, < 1040px).
	env.User().Click(env.Screen().GetByID("nav-responsive"))
	domtest.Expect(t, env.GetNodeByID("section-title")).
		ToHaveExactTextContent("Responsive @media & viewport")
	domtest.Expect(t, env.GetNodeByID("responsive-viewport")).ToHaveExactTextContent("960 x 680 px")
	domtest.Expect(t, env.GetNodeByID("responsive-breakpoint")).
		ToHaveExactTextContent("Medium (760–1039px)")

	ws := env.GetNodeByID("responsive-workspace")
	wsStyle, ok := env.GetComputedStyle(ws)
	if !ok || wsStyle.FlexDirection != style.FlexRow {
		t.Fatalf("at 960px expected row workspace, got ok=%v dir=%v", ok, wsStyle.FlexDirection)
	}
	sideStyle, _ := env.GetComputedStyle(env.GetNodeByID("responsive-sidebar"))
	if sideStyle.Display != style.DisplayFlex {
		t.Fatalf("at 960px expected sidebar DisplayFlex, got %v", sideStyle.Display)
	}
	c1 := boundsOf(t, env, "resp-card-1")
	c2 := boundsOf(t, env, "resp-card-2")
	if c2.Origin.X <= c1.Origin.X {
		t.Fatalf("at 960px (2-col grid) expected card 2 right of card 1: c1=%+v c2=%+v", c1, c2)
	}

	// Resize to narrow viewport (600x680): column layout, hidden sidebar, 1-column grid.
	env.Resize(600, 680, 1)
	domtest.Expect(t, env.GetNodeByID("responsive-viewport")).ToHaveExactTextContent("600 x 680 px")
	domtest.Expect(t, env.GetNodeByID("responsive-breakpoint")).
		ToHaveExactTextContent("Compact (< 760px)")

	wsStyle, _ = env.GetComputedStyle(ws)
	if wsStyle.FlexDirection != style.FlexColumn {
		t.Fatalf("at 600px expected column workspace, got %v", wsStyle.FlexDirection)
	}
	sideStyle, _ = env.GetComputedStyle(env.GetNodeByID("responsive-sidebar"))
	if sideStyle.Display != style.DisplayNone {
		t.Fatalf("at 600px expected sidebar hidden, got %v", sideStyle.Display)
	}
	c1 = boundsOf(t, env, "resp-card-1")
	c2 = boundsOf(t, env, "resp-card-2")
	if c2.Origin.Y <= c1.Origin.Y {
		t.Fatalf("at 600px (1-col grid) expected card 2 below card 1: c1=%+v c2=%+v", c1, c2)
	}

	// Resize to wide viewport (1120x680): 3-column grid with all 3 cards side by side.
	env.Resize(1120, 680, 1)
	domtest.Expect(t, env.GetNodeByID("responsive-viewport")).
		ToHaveExactTextContent("1120 x 680 px")
	domtest.Expect(t, env.GetNodeByID("responsive-breakpoint")).
		ToHaveExactTextContent("Wide (>= 1040px)")

	c1 = boundsOf(t, env, "resp-card-1")
	c2 = boundsOf(t, env, "resp-card-2")
	c3 := boundsOf(t, env, "resp-card-3")
	if !(c1.Origin.X < c2.Origin.X && c2.Origin.X < c3.Origin.X) {
		t.Fatalf(
			"at 1120px (3-col grid) expected 3 side-by-side cards: c1=%+v c2=%+v c3=%+v",
			c1,
			c2,
			c3,
		)
	}

	// Switch to dark color scheme: workspace background adapts via @media.
	env.Window.SetColorScheme(gfx.ColorSchemeDark)
	env.Flush()
	domtest.Expect(t, env.GetNodeByID("responsive-scheme")).ToHaveExactTextContent("Scheme: dark")
	wsStyle, _ = env.GetComputedStyle(ws)
	if wsStyle.Background != style.Hex("#161d2b") {
		t.Fatalf("dark mode workspace background = %v, want #161d2b", wsStyle.Background)
	}
}
