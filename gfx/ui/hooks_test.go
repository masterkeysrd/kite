package ui_test

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/clipboard"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/kitex"
)

func TestUseColorSchemeFollowsTheHost(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:       200,
			Height:      100,
			ColorScheme: gfx.ColorSchemeDark,
		},
	})
	renders := 0
	Probe := kitex.FC("SchemeProbe", func(kitex.NoProps) kitex.Node {
		renders++
		return ui.Box(ui.BoxProps{ID: "scheme"}, kitex.Text(ui.UseColorScheme().String()))
	})
	uitest.Mount(t, env, Probe())
	domtest.Expect(t, env.GetNodeByID("scheme")).ToHaveExactTextContent("dark")

	env.Window.SetColorScheme(gfx.ColorSchemeLight)
	env.Flush()
	domtest.Expect(t, env.GetNodeByID("scheme")).ToHaveExactTextContent("light")
	if renders < 2 {
		t.Fatalf("component rendered %d times, want a re-render on the scheme change", renders)
	}
}

func TestUseDocumentResolvesAfterMount(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 200, Height: 100},
	})
	var resolved bool
	Probe := kitex.FC("DocProbe", func(kitex.NoProps) kitex.Node {
		doc := ui.UseDocument()
		kitex.UseEffect(func() { resolved = doc() != nil })
		return ui.Box(ui.BoxProps{})
	})
	uitest.Mount(t, env, Probe())
	if !resolved {
		t.Fatal("UseDocument returned nil inside an effect")
	}
}

func TestUseViewportAndWindowStateSize(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 640, Height: 480},
	})
	renders := 0
	var gotViewport, gotWindow gfx.Size

	Probe := kitex.FC("ViewportProbe", func(kitex.NoProps) kitex.Node {
		renders++
		gotViewport = ui.UseViewport()
		gotWindow = ui.UseWindowState(func(s gfx.WindowState) gfx.Size {
			return s.Size
		})
		return ui.Box(ui.BoxProps{ID: "vp"},
			kitex.Text(fmt.Sprintf("%.0fx%.0f", gotViewport.Width, gotViewport.Height)),
		)
	})

	mounted := uitest.Mount(t, env, Probe())
	if gotViewport != (gfx.Size{Width: 640, Height: 480}) {
		t.Fatalf("initial UseViewport() = %+v, want 640x480", gotViewport)
	}
	if gotWindow != gotViewport {
		t.Fatalf("window state Size = %+v, want %+v", gotWindow, gotViewport)
	}
	domtest.Expect(t, env.GetNodeByID("vp")).ToHaveExactTextContent("640x480")

	rendersBefore := renders
	env.Resize(1024, 768, 2)
	if gotViewport != (gfx.Size{Width: 1024, Height: 768}) {
		t.Fatalf("resized UseViewport() = %+v, want 1024x768 (logical px)", gotViewport)
	}
	if gotWindow != gotViewport {
		t.Fatalf("resized window state Size = %+v, want %+v", gotWindow, gotViewport)
	}
	domtest.Expect(t, env.GetNodeByID("vp")).ToHaveExactTextContent("1024x768")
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
	mounted.Rerender(nil)
	env.Resize(320, 240, 1)
	if renders != rendersAtUnmount {
		t.Fatalf("resize after unmount triggered re-render: renders=%d, want %d", renders, rendersAtUnmount)
	}
}

func TestMediaRulesInvalidateOnResizeAndColorScheme(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:       480,
			Height:      400,
			ColorScheme: gfx.ColorSchemeLight,
		},
	})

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
		return ui.Box(ui.BoxProps{ID: "shell", Style: responsiveBox},
			ui.Box(ui.BoxProps{ID: "side", Style: sidebarStyle}),
			ui.Box(ui.BoxProps{ID: "a", Style: itemStyle}),
			ui.Box(ui.BoxProps{ID: "b", Style: itemStyle}),
		)
	})

	uitest.Mount(t, env, App())

	// Narrow light: column layout, sidebar hidden, white background.
	shell := env.GetNodeByID("shell")
	cs, ok := env.GetComputedStyle(shell)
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
	sideCS, _ := env.GetComputedStyle(env.GetNodeByID("side"))
	if sideCS.Display != style.DisplayNone {
		t.Fatalf("narrow sidebar display = %v, want none", sideCS.Display)
	}

	// Resize to wide: row layout, sidebar visible — without re-rendering component!
	env.Resize(900, 500, 1)
	cs, _ = env.GetComputedStyle(shell)
	if cs.FlexDirection != style.FlexRow {
		t.Fatalf("wide FlexDirection = %v, want row", cs.FlexDirection)
	}
	sideCS, _ = env.GetComputedStyle(env.GetNodeByID("side"))
	if sideCS.Display != style.DisplayBlock {
		t.Fatalf("wide sidebar display = %v, want block", sideCS.Display)
	}
	aRect, _ = env.GetNodeByID("a").GetBoundingClientRect()
	bRect, _ = env.GetNodeByID("b").GetBoundingClientRect()
	if bRect.Origin.X <= aRect.Origin.X {
		t.Fatalf("wide row layout expected b right of a: a=%+v b=%+v", aRect, bRect)
	}

	// Switch to dark scheme: background updates declaratively via @media.
	env.Window.SetColorScheme(gfx.ColorSchemeDark)
	env.Flush()
	cs, _ = env.GetComputedStyle(shell)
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
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:          480,
			Height:         320,
			Theme:          initial,
			Backdrop:       gfx.BackdropWindow,
			BackdropActive: true,
		},
	})

	var seenThemes []gfx.Theme
	var seenBackdrops []bool
	Probe := kitex.FC("ThemeProbe", func(kitex.NoProps) kitex.Node {
		th := ui.UseTheme()
		bg := ui.UseWindowState(func(s gfx.WindowState) bool {
			return s.Backdrop != gfx.BackdropOpaque
		})
		seenThemes = append(seenThemes, th)
		seenBackdrops = append(seenBackdrops, bg)
		return ui.Box(ui.BoxProps{ID: "probe"},
			kitex.Textf("scheme=%s sys=%s pref=%s rm=%v hc=%v bd=%v",
				th.Scheme, th.SystemScheme, th.Preference, th.ReducedMotion, th.HighContrast, bg),
		)
	})

	mounted := uitest.Mount(t, env, Probe())
	domtest.Expect(t, env.GetNodeByID("probe")).
		ToHaveExactTextContent("scheme=dark sys=dark pref=system rm=true hc=false bd=true")

	// App overrides preference to light while OS stays dark.
	env.SetColorSchemePreference(gfx.PreferenceLight)
	domtest.Expect(t, env.GetNodeByID("probe")).
		ToHaveExactTextContent("scheme=light sys=dark pref=light rm=true hc=false bd=true")

	// OS updates accessibility and switches backdrop off.
	env.SetTheme(gfx.Theme{
		SystemScheme:  gfx.ColorSchemeLight,
		Preference:    gfx.PreferenceLight,
		Accent:        color.RGBA{R: 255, G: 69, B: 58, A: 255},
		ReducedMotion: false,
		HighContrast:  true,
	})
	env.SetBackdropActive(false)
	domtest.Expect(t, env.GetNodeByID("probe")).
		ToHaveExactTextContent("scheme=light sys=light pref=light rm=false hc=true bd=false")

	// Unmount and confirm listeners were cleaned up.
	mounted.Rerender(ui.Box(ui.BoxProps{ID: "empty"}))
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
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:          400,
			Height:         300,
			ColorScheme:    gfx.ColorSchemeDark,
			Backdrop:       gfx.BackdropWindow,
			BackdropActive: true,
		},
	})

	paneStyle := style.S().
		Width(style.Px(200)).
		Height(style.Px(100)).
		Background(style.Hex("#0f172a")).
		Media(style.Q().Backdrop(style.BackdropWindow, style.BackdropPanel), style.S().Background(style.Transparent))

	Probe := kitex.FC("BackdropProbe", func(kitex.NoProps) kitex.Node {
		b := ui.UseWindowState(func(s gfx.WindowState) gfx.Backdrop {
			return s.Backdrop
		})
		return ui.Box(ui.BoxProps{ID: "pane", Style: paneStyle},
			kitex.Text(b.String()),
		)
	})

	uitest.Mount(t, env, Probe())
	domtest.Expect(t, env.GetNodeByID("pane")).ToHaveExactTextContent("window")
	if got := env.LastScene().CanvasColor(); got.A != 0 {
		t.Fatalf("canvas alpha under BackdropWindow = %v, want 0", got.A)
	}
	if len(env.LastScene().Rects) != 0 {
		t.Fatalf("expected transparent pane under BackdropWindow (0 background quads), got %d", len(env.LastScene().Rects))
	}

	// Switching to BackdropSidebar updates UseBackdrop() and makes pane opaque via Q().Backdrop(Window, Panel).
	if !env.SetBackdrop(gfx.BackdropSidebar) {
		t.Fatal("SetBackdrop(BackdropSidebar) returned false")
	}
	domtest.Expect(t, env.GetNodeByID("pane")).ToHaveExactTextContent("sidebar")
	if env.PaintOf(env.Screen().GetByID("pane")).Background.A != 1 {
		t.Fatalf("expected opaque pane under BackdropSidebar, got quads=%+v", env.LastScene().Rects)
	}

	// Switching to BackdropOpaque restores the opaque canvas and reports opaque.
	if env.SetBackdrop(gfx.BackdropOpaque) {
		t.Fatal("SetBackdrop(BackdropOpaque) returned true")
	}
	domtest.Expect(t, env.GetNodeByID("pane")).ToHaveExactTextContent("opaque")
	if got := env.LastScene().CanvasColor(); got.A != 1 {
		t.Fatalf("canvas alpha under BackdropOpaque = %v, want 1", got.A)
	}

	// BackdropTransparent is see-through without a material: the canvas is not
	// painted and the Backdrop media query matches like any active backdrop.
	if !env.SetBackdrop(gfx.BackdropTransparent) {
		t.Fatal("SetBackdrop(BackdropTransparent) returned false")
	}
	domtest.Expect(t, env.GetNodeByID("pane")).ToHaveExactTextContent("transparent")
	if got := env.LastScene().CanvasColor(); got.A != 0 {
		t.Fatalf("canvas alpha under BackdropTransparent = %v, want 0", got.A)
	}
}

type hookFakeClipboard struct{}

func (hookFakeClipboard) ReadText(_ context.Context) *promise.Promise[string] {
	return promise.Resolved("ok")
}
func (hookFakeClipboard) WriteText(context.Context, string) *promise.Void {
	return promise.Resolved(promise.None{})
}
func (hookFakeClipboard) ListFormats(_ context.Context) *promise.Promise[[]string] {
	return promise.Resolved([]string{"text/plain"})
}
func (hookFakeClipboard) Read(context.Context, string) *promise.Promise[[]byte] {
	return promise.Resolved([]byte("ok"))
}
func (hookFakeClipboard) Write(_ context.Context, item clipboard.Item) *promise.Promise[[]string] {
	if len(item) == 0 {
		return promise.RejectedPromise[[]string](errors.ErrUnsupported)
	}

	return promise.Resolved(item.Formats())
}

func TestUseClipboardResolvesHostProvider(t *testing.T) {
	var gotNil, gotBound gfx.Clipboard

	Probe := func(dst *gfx.Clipboard) kitex.Node {
		C := kitex.FC("ClipboardProbe", func(kitex.NoProps) kitex.Node {
			*dst = ui.UseClipboard()
			return ui.Box(ui.BoxProps{ID: "clip-probe"})
		})
		return C()
	}

	envNil := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 200, Height: 100},
	})
	uitest.Mount(t, envNil, Probe(&gotNil))
	if gotNil != nil {
		t.Fatalf("expected nil clipboard without WithClipboard, got %v", gotNil)
	}

	fake := hookFakeClipboard{}
	envBound := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:     200,
			Height:    100,
			Clipboard: fake,
		},
	})
	uitest.Mount(t, envBound, Probe(&gotBound))
	if gotBound != gfx.Clipboard(fake) {
		t.Fatalf("UseClipboard() = %v, want %v", gotBound, fake)
	}
}

func TestUseWindowStateVisible(t *testing.T) {
	env := gfxtest.NewTrayPanel(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 240, Height: 120},
	})
	Probe := kitex.FC("VisibleProbe", func(kitex.NoProps) kitex.Node {
		vis := ui.UseWindowState(func(s gfx.WindowState) bool {
			return s.Visible
		})
		txt := "hidden"
		if vis {
			txt = "visible"
		}
		return ui.Box(ui.BoxProps{ID: "vis-state"}, kitex.Text(txt))
	})
	uitest.Mount(t, env, Probe())
	domtest.Expect(t, env.GetNodeByID("vis-state")).ToHaveExactTextContent("hidden")

	env.SetVisible(true)
	domtest.Expect(t, env.GetNodeByID("vis-state")).ToHaveExactTextContent("visible")

	env.SetVisible(false)
	domtest.Expect(t, env.GetNodeByID("vis-state")).ToHaveExactTextContent("hidden")
}

func TestUseAppMenuMountUpdateUnmount(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 300, Height: 200},
	})
	var setShowMenu func(bool)
	var setLabel func(string)

	MenuOwner := kitex.FC("MenuOwner", func(p struct{ Label string }) kitex.Node {
		ui.UseAppMenu(menu.New(
			menu.Submenu("App", menu.Item{ID: "act", Label: p.Label}),
		))
		return ui.Box(ui.BoxProps{ID: "owner"})
	})
	App := kitex.FC("App", func(kitex.NoProps) kitex.Node {
		show, ss := kitex.UseState(true)
		lbl, sl := kitex.UseState("First")
		setShowMenu = ss
		setLabel = sl
		if !show() {
			return ui.Box(ui.BoxProps{ID: "empty"})
		}
		return MenuOwner.Props(struct{ Label string }{Label: lbl()})
	})

	uitest.Mount(t, env, App())
	if it, ok := env.RegisteredAppMenu().FindByID("act"); !ok || it.Label != "First" {
		t.Fatalf("expected initial menu item First, got %+v (ok=%v)", it, ok)
	}

	setLabel("Second")
	env.Flush()
	if it, ok := env.RegisteredAppMenu().FindByID("act"); !ok || it.Label != "Second" {
		t.Fatalf("expected updated menu item Second, got %+v (ok=%v)", it, ok)
	}

	setShowMenu(false)
	env.Flush()
	if !env.RegisteredAppMenu().IsEmpty() {
		t.Fatalf("expected app menu cleared on unmount, got %+v", env.RegisteredAppMenu())
	}
}

func TestUseTrayHooksAndNilSafety(t *testing.T) {
	// With nil tray: all hooks must safely no-op.
	envNil := gfxtest.New(t, gfxtest.Config{
		NoTray: true, Headless: gfxtest.WindowConfig{Width: 200, Height: 100},
	})
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	type props struct {
		Tray  *gfx.TrayHandle
		Title string
	}
	renders := 0
	var observed tray.Tray
	TrayConsumer := kitex.FC("TrayConsumer", func(p props) kitex.Node {
		renders++
		tr := ui.UseTray(p.Tray)
		observed = tr
		ui.UseTrayIcon(p.Tray, tray.Icon{Image: img, Template: true})
		ui.UseTrayTitle(p.Tray, p.Title)
		ui.UseTrayTooltip(p.Tray, "Tip: "+p.Title)
		ui.UseTrayMenu(p.Tray, menu.New(menu.Item{ID: "q", Label: "Quit"}))
		label := "none"
		if tr != nil {
			label = "bound"
		}

		return ui.Box(ui.BoxProps{ID: "tray-status"}, kitex.Text(label))
	})

	mounted := uitest.Mount(t, envNil, TrayConsumer.Props(props{Title: "0"}))
	domtest.Expect(t, envNil.GetNodeByID("tray-status")).ToHaveExactTextContent("none")

	lateTray := tray.NewMemoryTray()
	handle := envNil.App.RegisterTray(lateTray)
	mounted.Rerender(TrayConsumer.Props(props{Tray: handle, Title: "0"}))
	domtest.Expect(t, envNil.GetNodeByID("tray-status")).ToHaveExactTextContent("bound")
	if lateTray.Title() != "0" || lateTray.Tooltip() != "Tip: 0" || lateTray.Icon().Image != img {
		t.Fatalf(
			"late-bound tray mismatch: title=%q tooltip=%q icon=%v",
			lateTray.Title(),
			lateTray.Tooltip(),
			lateTray.Icon(),
		)
	}
	if _, ok := lateTray.Menu().FindByID("q"); !ok {
		t.Fatal("expected late-bound tray menu item 'q'")
	}

	envNil.Flush()
	before := renders
	envNil.App.RegisterTray(tray.NewMemoryTray())
	envNil.Flush()
	if renders <= before || observed != lateTray {
		t.Fatal("traychange must refresh the component without changing its tray")
	}

	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 200, Height: 100},
	})
	uitest.Mount(t, env, TrayConsumer.Props(props{Tray: env.App.TrayHandle, Title: "42"}))
	mt := env.Tray()
	if mt.Title() != "42" || mt.Tooltip() != "Tip: 42" {
		t.Fatalf("tray mismatch: title=%q tooltip=%q", mt.Title(), mt.Tooltip())
	}
}

func TestTrayHooksFollowHandlesBeforeStartup(t *testing.T) {
	type props struct {
		Primary, Secondary *gfx.TrayHandle
		Title              string
	}
	Status := kitex.FC("TrayStatus", func(p props) kitex.Node {
		ui.UseTrayTitle(p.Primary, p.Title)
		ui.UseTrayTooltip(p.Primary, "primary tip")
		ui.UseTrayMenu(p.Primary, menu.New(menu.Item{ID: "open", Label: "Open"}))
		ui.UseTrayTitle(p.Secondary, "secondary")
		ui.UseTrayTooltip(p.Secondary, "secondary tip")
		ui.UseTrayMenu(p.Secondary, menu.New(menu.Item{ID: "stop", Label: "Stop"}))

		return nil
	})

	for _, first := range []string{"primary", "secondary"} {
		t.Run(first+" first", func(t *testing.T) {
			driver := gfxtest.NewDriver()
			app := gfxtest.NewApp(t, gfx.AppConfig{}, driver)
			p := props{Title: "initial"}
			if first == "primary" {
				p.Primary = app.CreateTray(gfx.TrayConfig{})
				p.Secondary = app.CreateTray(gfx.TrayConfig{})
			} else {
				p.Secondary = app.CreateTray(gfx.TrayConfig{})
				p.Primary = app.CreateTray(gfx.TrayConfig{})
			}

			mounted := uitest.Render(t, Status.Props(p), gfxtest.Config{NoTray: true})
			p.Title = "updated"
			mounted.Rerender(Status.Props(p))
			app.OnStart(func(context.Context) error {
				app.Quit()

				return nil
			})
			if err := app.Run(t.Context()); err != nil {
				t.Fatal(err)
			}

			checkTrayMetadata(t, p.Primary, "updated", "primary tip", "open")
			checkTrayMetadata(t, p.Secondary, "secondary", "secondary tip", "stop")
		})
	}
}

func checkTrayMetadata(t *testing.T, h *gfx.TrayHandle, title, tip, id string) {
	t.Helper()
	mem, ok := h.Tray().(*tray.MemoryTray)
	if !ok {
		t.Fatalf("expected memory tray, got %T", h.Tray())
	}
	if mem.Title() != title || mem.Tooltip() != tip {
		t.Errorf("got %q / %q, want %q / %q", mem.Title(), mem.Tooltip(), title, tip)
	}
	if _, ok := mem.Menu().FindByID(id); !ok {
		t.Errorf("missing menu item %q", id)
	}
}

func TestTrayMenuCallbacksStayWithTheirHandle(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	other := tray.NewMemoryTray()
	second := env.App.RegisterTray(other)
	var clicked *gfx.TrayHandle
	Actions := kitex.FC("TrayActions", func(h *gfx.TrayHandle) kitex.Node {
		ui.UseTrayMenu(h, menu.New(menu.Item{
			ID:    "action",
			Label: "Action",
			OnClick: func() {
				clicked = h
			},
		}))

		return nil
	})

	mounted := uitest.Mount(t, env, Actions.Props(env.App.TrayHandle))
	mounted.Rerender(Actions.Props(second))
	if !env.Tray().TriggerMenu("action") || clicked != env.App.TrayHandle {
		t.Fatal("first tray lost its callback when the handle changed")
	}
	if !other.TriggerMenu("action") || clicked != second {
		t.Fatal("second tray did not receive its own callback")
	}
}

type countingTray struct {
	*tray.MemoryTray
	setMenuCalls atomic.Int32
}

func (c *countingTray) SetMenu(m menu.Menu) {
	c.setMenuCalls.Add(1)
	c.MemoryTray.SetMenu(m)
}

func TestUseAppMenuAndUseTrayMenuSkipUnchangedRebuilds(t *testing.T) {
	ct := &countingTray{MemoryTray: tray.NewMemoryTray()}
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:  300,
			Height: 200,
			Tray:   ct,
		},
	})

	var barRebuildCount atomic.Int32
	eng, _ := runtime.FromDocument(env.Window.Body().OwnerDocument())
	runtime.ConfigureMenuDriver(eng, func(h *runtime.MenuDriver) {
		h.OnAppMenu = func(m menu.Menu) {
			if !m.IsEmpty() {
				barRebuildCount.Add(1)
			}
		}
	})
	// Simulate an OS shell able to host the AppMenu so the host handler is
	// notified of menu registrations.
	env.SetAppMenuHosted(true)

	var setTick func(int)
	var setChecked func(bool)
	var lastBarTick, lastTrayTick int

	App := kitex.FC("MenuRebuildTest", func(h *gfx.TrayHandle) kitex.Node {
		tick, st := kitex.UseState(1)
		checked, sc := kitex.UseState(false)
		setTick = st
		setChecked = sc
		curTick := tick()
		curChecked := checked()

		ui.UseAppMenu(menu.New(
			menu.Submenu("File",
				menu.Item{
					ID:      "act",
					Label:   "Run",
					Checked: curChecked,
					OnClick: func() { lastBarTick = curTick },
				},
			),
		))
		ui.UseTrayMenu(h, menu.New(
			menu.Item{
				ID:      "tact",
				Label:   "Tray Run",
				Checked: curChecked,
				OnClick: func() { lastTrayTick = curTick },
			},
		))
		return ui.Box(ui.BoxProps{ID: "tick"})
	})

	uitest.Mount(t, env, App.Props(env.App.TrayHandle))
	if barRebuildCount.Load() != 1 || ct.setMenuCalls.Load() != 1 {
		t.Fatalf("initial rebuilds = bar:%d tray:%d, want 1/1", barRebuildCount.Load(), ct.setMenuCalls.Load())
	}

	// Re-rendering with new closures but identical menu structure must NOT rebuild OS menus.
	setTick(2)
	env.Flush()
	setTick(3)
	env.Flush()
	if barRebuildCount.Load() != 1 || ct.setMenuCalls.Load() != 1 {
		t.Fatalf("unchanged structure caused extra rebuilds: bar:%d tray:%d, want 1/1", barRebuildCount.Load(), ct.setMenuCalls.Load())
	}

	// Triggering items must invoke the LATEST closure (tick=3), not the initial closure (tick=1).
	env.SetAppMenuHosted(true)
	env.User().Click(env.AppMenu().GetByID("act"))
	if lastBarTick != 3 {
		t.Fatalf("AppMenu click invoked tick %d, want 3", lastBarTick)
	}
	if !ct.TriggerMenu("tact") || lastTrayTick != 3 {
		t.Fatalf("TrayMenu click invoked tick %d, want 3", lastTrayTick)
	}

	// Changing a structural/visual property (Checked) MUST trigger a rebuild.
	setChecked(true)
	env.Flush()
	if barRebuildCount.Load() != 2 || ct.setMenuCalls.Load() != 2 {
		t.Fatalf("after Checked change rebuilds = bar:%d tray:%d, want 2/2", barRebuildCount.Load(), ct.setMenuCalls.Load())
	}
}

func TestAppMenuHostedHookReactsToChanges(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 300, Height: 200},
	})

	View := kitex.FC("AppMenuHostedConsumer", func(kitex.NoProps) kitex.Node {
		label := "in-window"
		hosted := ui.UseWindowState(func(s gfx.WindowState) bool {
			return s.AppMenu == gfx.PresentNative
		})
		if hosted {
			label = "os-hosted"
		}
		return ui.Box(ui.BoxProps{ID: "appmenu-host-state"}, kitex.Text(label))
	})

	uitest.Mount(t, env, View())
	domtest.Expect(t, env.GetNodeByID("appmenu-host-state")).ToHaveExactTextContent("in-window")

	env.SetAppMenuHosted(true)
	domtest.Expect(t, env.GetNodeByID("appmenu-host-state")).ToHaveExactTextContent("os-hosted")

	env.SetAppMenuHosted(false)
	domtest.Expect(t, env.GetNodeByID("appmenu-host-state")).ToHaveExactTextContent("in-window")
}
