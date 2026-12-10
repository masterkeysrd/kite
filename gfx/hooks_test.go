package gfx_test

import (
	"fmt"
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

func TestUseColorSchemeFollowsTheHost(t *testing.T) {
	env := gfxtest.New(t, 200, 100, gfxtest.WithColorScheme(gfx.ColorSchemeDark))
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

func TestUseViewportAndWindowStateSize(t *testing.T) {
	env := gfxtest.New(t, 640, 480)
	renders := 0
	var gotViewport, gotWindow gfx.Size

	Probe := kitex.FC("ViewportProbe", func(kitex.NoProps) kitex.Node {
		renders++
		gotViewport = gfx.UseViewport()
		gotWindow = gfx.UseWindowState(func(s gfx.WindowState) gfx.Size {
			return s.Size
		})
		return gfx.View(gfx.ViewProps{ID: "vp"},
			kitex.Text(fmt.Sprintf("%.0fx%.0f", gotViewport.Width, gotViewport.Height)),
		)
	})

	env.Render(Probe())
	if gotViewport != (gfx.Size{Width: 640, Height: 480}) {
		t.Fatalf("initial UseViewport() = %+v, want 640x480", gotViewport)
	}
	if gotWindow != gotViewport {
		t.Fatalf("window state Size = %+v, want %+v", gotWindow, gotViewport)
	}
	gfxtest.Expect(t, env.GetNodeByID("vp")).ToHaveTextContent("640x480")

	rendersBefore := renders
	env.Resize(1024, 768, 2)
	if gotViewport != (gfx.Size{Width: 1024, Height: 768}) {
		t.Fatalf("resized UseViewport() = %+v, want 1024x768 (logical px)", gotViewport)
	}
	if gotWindow != gotViewport {
		t.Fatalf("resized window state Size = %+v, want %+v", gotWindow, gotViewport)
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
	env := gfxtest.New(t, 480, 400, gfxtest.WithColorScheme(gfx.ColorSchemeLight))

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

func TestUseThemeAndUseBackdropActive(t *testing.T) {
	initial := gfx.Theme{
		SystemScheme:  gfx.ColorSchemeDark,
		Accent:        color.RGBA{R: 10, G: 132, B: 255, A: 255},
		ReducedMotion: true,
	}
	env := gfxtest.New(t, 480, 320,
		gfxtest.WithTheme(initial),
		gfxtest.WithBackdrop(gfx.BackdropWindow, true),
	)

	var seenThemes []gfx.Theme
	var seenBackdrops []bool
	Probe := kitex.FC("ThemeProbe", func(kitex.NoProps) kitex.Node {
		th := gfx.UseTheme()
		bg := gfx.UseWindowState(func(s gfx.WindowState) bool {
			return s.Backdrop != gfx.BackdropNone
		})
		seenThemes = append(seenThemes, th)
		seenBackdrops = append(seenBackdrops, bg)
		return gfx.View(gfx.ViewProps{ID: "probe"},
			kitex.Textf("scheme=%s sys=%s pref=%s rm=%v hc=%v bd=%v",
				th.Scheme, th.SystemScheme, th.Preference, th.ReducedMotion, th.HighContrast, bg),
		)
	})

	env.Render(Probe())
	gfxtest.Expect(t, env.GetNodeByID("probe")).ToHaveTextContent("scheme=dark sys=dark pref=system rm=true hc=false bd=true")

	// App overrides preference to light while OS stays dark.
	env.SetColorSchemePreference(gfx.PreferenceLight)
	gfxtest.Expect(t, env.GetNodeByID("probe")).ToHaveTextContent("scheme=light sys=dark pref=light rm=true hc=false bd=true")

	// OS updates accessibility and switches backdrop off.
	env.SetTheme(gfx.Theme{
		SystemScheme:  gfx.ColorSchemeLight,
		Preference:    gfx.PreferenceLight,
		Accent:        color.RGBA{R: 255, G: 69, B: 58, A: 255},
		ReducedMotion: false,
		HighContrast:  true,
	})
	env.SetBackdropActive(false)
	gfxtest.Expect(t, env.GetNodeByID("probe")).ToHaveTextContent("scheme=light sys=light pref=light rm=false hc=true bd=false")

	// Unmount and confirm listeners were cleaned up.
	env.Render(gfx.View(gfx.ViewProps{ID: "empty"}))
	beforeThemes := len(seenThemes)
	beforeBackdrops := len(seenBackdrops)
	env.SetColorSchemePreference(gfx.PreferenceDark)
	env.SetBackdropActive(true)
	if len(seenThemes) != beforeThemes || len(seenBackdrops) != beforeBackdrops {
		t.Fatalf("expected unmounted ThemeProbe not to re-render: themes %d->%d backdrops %d->%d",
			beforeThemes, len(seenThemes), beforeBackdrops, len(seenBackdrops))
	}
}

func TestUseBackdropAndMediaQueryBackdrop(t *testing.T) {
	env := gfxtest.New(t, 400, 300,
		gfxtest.WithColorScheme(gfx.ColorSchemeDark),
		gfxtest.WithBackdrop(gfx.BackdropWindow, true),
	)

	paneStyle := style.S().
		Width(style.Px(200)).
		Height(style.Px(100)).
		Background(style.Hex("#0f172a")).
		Media(style.Q().Backdrop(style.BackdropWindow, style.BackdropPanel), style.S().Background(style.Transparent))

	Probe := kitex.FC("BackdropProbe", func(kitex.NoProps) kitex.Node {
		b := gfx.UseWindowState(func(s gfx.WindowState) gfx.Backdrop {
			return s.Backdrop
		})
		return gfx.View(gfx.ViewProps{ID: "pane", Style: paneStyle},
			kitex.Text(b.String()),
		)
	})

	env.Render(Probe())
	gfxtest.Expect(t, env.GetNodeByID("pane")).ToHaveTextContent("window")
	if got := env.LastScene().ClearColor; got.A != 0 {
		t.Fatalf("clear alpha under BackdropWindow = %v, want 0", got.A)
	}
	if len(env.LastScene().Quads) != 0 {
		t.Fatalf("expected transparent pane under BackdropWindow (0 background quads), got %d", len(env.LastScene().Quads))
	}

	// Switching to BackdropSidebar updates UseBackdrop() and makes pane opaque via Q().Backdrop(Window, Panel).
	if !env.SetBackdrop(gfx.BackdropSidebar) {
		t.Fatal("SetBackdrop(BackdropSidebar) returned false")
	}
	gfxtest.Expect(t, env.GetNodeByID("pane")).ToHaveTextContent("sidebar")
	if len(env.LastScene().Quads) == 0 || env.LastScene().Quads[0].Background.A != 1 {
		t.Fatalf("expected opaque pane under BackdropSidebar, got quads=%+v", env.LastScene().Quads)
	}

	// Switching to BackdropNone restores opaque ClearColor and reports none.
	if env.SetBackdrop(gfx.BackdropNone) {
		t.Fatal("SetBackdrop(BackdropNone) returned true")
	}
	gfxtest.Expect(t, env.GetNodeByID("pane")).ToHaveTextContent("none")
	if got := env.LastScene().ClearColor; got.A != 1 {
		t.Fatalf("clear alpha under BackdropNone = %v, want 1", got.A)
	}
}

type hookFakeClipboard struct{}

func (hookFakeClipboard) ReadText() *promise.Promise[string] {
	return promise.Resolved("ok")
}
func (hookFakeClipboard) WriteText(string) *promise.Promise[struct{}] {
	return promise.Resolved(struct{}{})
}
func (hookFakeClipboard) ListFormats() *promise.Promise[[]string] {
	return promise.Resolved([]string{"text/plain"})
}
func (hookFakeClipboard) Read(string) *promise.Promise[[]byte] {
	return promise.Resolved([]byte("ok"))
}
func (hookFakeClipboard) Write(string, []byte) *promise.Promise[struct{}] {
	return promise.Resolved(struct{}{})
}

func TestUseClipboardResolvesHostProvider(t *testing.T) {
	var gotNil, gotBound gfx.Clipboard

	Probe := func(dst *gfx.Clipboard) kitex.Node {
		C := kitex.FC("ClipboardProbe", func(kitex.NoProps) kitex.Node {
			*dst = gfx.UseClipboard()
			return gfx.View(gfx.ViewProps{ID: "clip-probe"})
		})
		return C()
	}

	envNil := gfxtest.New(t, 200, 100)
	envNil.Render(Probe(&gotNil))
	if gotNil != nil {
		t.Fatalf("expected nil clipboard without WithClipboard, got %v", gotNil)
	}

	fake := hookFakeClipboard{}
	envBound := gfxtest.New(t, 200, 100, gfxtest.WithClipboard(fake))
	envBound.Render(Probe(&gotBound))
	if gotBound != gfx.Clipboard(fake) {
		t.Fatalf("UseClipboard() = %v, want %v", gotBound, fake)
	}
}
