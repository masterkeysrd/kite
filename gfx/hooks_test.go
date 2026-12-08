package gfx_test

import (
	"fmt"
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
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

func TestUseViewportAndUseWindowSize(t *testing.T) {
	env := gfxtest.New(t, 640, 480)
	renders := 0
	var gotViewport, gotWindow gfx.Size

	Probe := kitex.FC("ViewportProbe", func(kitex.NoProps) kitex.Node {
		renders++
		gotViewport = gfx.UseViewport()
		gotWindow = gfx.UseWindowSize()
		return gfx.View(gfx.ViewProps{ID: "vp"},
			kitex.Text(fmt.Sprintf("%.0fx%.0f", gotViewport.Width, gotViewport.Height)),
		)
	})

	env.Render(Probe())
	if gotViewport != (gfx.Size{Width: 640, Height: 480}) {
		t.Fatalf("initial UseViewport() = %+v, want 640x480", gotViewport)
	}
	if gotWindow != gotViewport {
		t.Fatalf("UseWindowSize() = %+v, want %+v", gotWindow, gotViewport)
	}
	gfxtest.Expect(t, env.GetNodeByID("vp")).ToHaveTextContent("640x480")

	rendersBefore := renders
	env.Resize(1024, 768, 2)
	if gotViewport != (gfx.Size{Width: 1024, Height: 768}) {
		t.Fatalf("resized UseViewport() = %+v, want 1024x768 (logical px)", gotViewport)
	}
	if gotWindow != gotViewport {
		t.Fatalf("resized UseWindowSize() = %+v, want %+v", gotWindow, gotViewport)
	}
	gfxtest.Expect(t, env.GetNodeByID("vp")).ToHaveTextContent("1024x768")
	if renders <= rendersBefore {
		t.Fatalf("expected re-render on resize, renders stayed %d", renders)
	}

	// Resizing to the same logical dimensions (only scale factor changes) should not re-render.
	rendersSame := renders
	env.Resize(1024, 768, 1)
	if renders != rendersSame {
		t.Fatalf("unexpected re-render when logical size unchanged: renders=%d, want %d", renders, rendersSame)
	}

	// Unmount and verify resize listener is cleaned up.
	rendersAtUnmount := renders
	env.Render(nil)
	env.Resize(320, 240, 1)
	if renders != rendersAtUnmount {
		t.Fatalf("resize after unmount triggered re-render: renders=%d, want %d", renders, rendersAtUnmount)
	}
}

func TestMediaRulesInvalidateOnResizeAndColorScheme(t *testing.T) {
	env := gfxtest.New(t, 480, 400, gfx.WithColorScheme(gfx.ColorSchemeLight))

	responsiveBox := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Background(style.Hex("#ffffff")).
		Media(style.Q().MinWidth(700), style.S().
			FlexDirection(style.FlexRow)).
		Media(style.Q().Dark(), style.S().
			Background(style.Hex("#111827")))

	sidebarStyle := style.S().
		Display(style.DisplayNone).
		Width(style.Px(160)).
		Height(style.Px(80)).
		Media(style.Q().MinWidth(700), style.S().
			Display(style.DisplayBlock))

	itemStyle := style.S().Width(style.Px(120)).Height(style.Px(40))

	App := kitex.FC("ResponsiveApp", func(kitex.NoProps) kitex.Node {
		return gfx.View(gfx.ViewProps{ID: "shell", Style: responsiveBox},
			gfx.View(gfx.ViewProps{ID: "side", Style: sidebarStyle}),
			gfx.View(gfx.ViewProps{ID: "a", Style: itemStyle}),
			gfx.View(gfx.ViewProps{ID: "b", Style: itemStyle}),
		)
	})

	env.Render(App())

	// Narrow light: column layout, sidebar hidden, white background.
	shell := env.GetNodeByID("shell")
	cs, ok := style.ComputedFor(shell)
	if !ok {
		t.Fatal("missing computed style for shell")
	}
	if cs.FlexDirection != style.FlexColumn || cs.Background != style.Hex("#ffffff") {
		t.Fatalf("narrow light computed = (dir=%v, bg=%v), want (column, #ffffff)", cs.FlexDirection, cs.Background)
	}
	aRect, _ := env.GetNodeByID("a").GetBoundingClientRect()
	bRect, _ := env.GetNodeByID("b").GetBoundingClientRect()
	if bRect.Origin.Y <= aRect.Origin.Y {
		t.Fatalf("narrow column layout expected b below a: a=%+v b=%+v", aRect, bRect)
	}
	sideCS, _ := style.ComputedFor(env.GetNodeByID("side"))
	if sideCS.Display != style.DisplayNone {
		t.Fatalf("narrow sidebar display = %v, want none", sideCS.Display)
	}

	// Resize to wide: row layout, sidebar visible — without re-rendering component!
	env.Resize(900, 500, 1)
	cs, _ = style.ComputedFor(shell)
	if cs.FlexDirection != style.FlexRow {
		t.Fatalf("wide FlexDirection = %v, want row", cs.FlexDirection)
	}
	sideCS, _ = style.ComputedFor(env.GetNodeByID("side"))
	if sideCS.Display != style.DisplayBlock {
		t.Fatalf("wide sidebar display = %v, want block", sideCS.Display)
	}
	aRect, _ = env.GetNodeByID("a").GetBoundingClientRect()
	bRect, _ = env.GetNodeByID("b").GetBoundingClientRect()
	if bRect.Origin.X <= aRect.Origin.X {
		t.Fatalf("wide row layout expected b right of a: a=%+v b=%+v", aRect, bRect)
	}

	// Switch to dark scheme: background updates declaratively via @media.
	env.Engine.SetColorScheme(gfx.ColorSchemeDark)
	env.Flush()
	cs, _ = style.ComputedFor(shell)
	if cs.Background != style.Hex("#111827") {
		t.Fatalf("dark Background = %v, want #111827", cs.Background)
	}
}
