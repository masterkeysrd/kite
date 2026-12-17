package gfx_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	"github.com/masterkeysrd/kite/kitex"
)

var windowsTraits = backend.Traits{
	ShortcutOS:     "windows",
	TitleBarChrome: backend.TitleBarChromeWindows,
	MenuOverlay:    backend.MenuOverlayWindows,
}

func newBarEnv(
	t testing.TB,
	traits backend.Traits,
	cfg gfx.TitleBarConfig,
) *gfxtest.Environment {
	t.Helper()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{
			Width:  480,
			Height: 320,
			Traits: traits,
		},
	})
	env.SetTitleBar(cfg)
	return env
}

var overlayManaged = gfx.TitleBarConfig{
	Area:     gfx.TitleBarAreaOverlay,
	Controls: gfx.PresentManaged,
}

func renderBar(t testing.TB, env *gfxtest.Environment, props ui.TitleBarProps) {
	app := kitex.FC("BarApp", func(kitex.NoProps) kitex.Node {
		return ui.Box(ui.BoxProps{Style: style.S().Width(style.Px(480)).Height(style.Px(320))},
			ui.TitleBar.Props(props),
		)
	})
	uitest.Mount(t, env, app())
}

func mountBar(
	t *testing.T,
	env *gfxtest.Environment,
	opts chrome.TitleBarOptions,
) *chrome.TitleBar {
	t.Helper()
	win := gfx.WindowOf(env.Window.Document())
	bar := chrome.NewTitleBar(win, opts)
	env.Window.Body().AppendChild(bar.Element())
	env.Flush()
	env.Flush()
	return bar
}

func emptyBarPoint(t *testing.T, env *gfxtest.Environment) (float32, float32) {
	t.Helper()
	bar := env.GetNodeByID("kite-titlebar")
	if bar == nil {
		t.Fatal("expected the titlebar to render")
	}
	r := visibleRectOf(t, bar)
	return r.Origin.X + r.Size.Width*0.3, r.Origin.Y + r.Size.Height/2
}

func BenchmarkTitleBarStateUpdate(b *testing.B) {
	env := newBarEnv(b, windowsTraits, overlayManaged)
	renderBar(b, env, ui.TitleBarProps{Title: "App"})
	b.ReportAllocs()
	maximized := false
	for b.Loop() {
		maximized = !maximized
		env.SetMaximized(maximized)
	}
}

func TestTitleBarRendersNothingForNativeArea(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 480, Height: 320},
	})
	renderBar(t, env, ui.TitleBarProps{Title: "App"})
	if env.GetNodeByID("kite-titlebar") != nil {
		t.Fatal("a native titlebar area must render nothing")
	}
	for _, cfg := range []gfx.TitleBarConfig{
		{Area: gfx.TitleBarAreaOverlay},
		{Area: gfx.TitleBarAreaNone},
	} {
		env.SetTitleBar(cfg)
		if env.GetNodeByID("kite-titlebar") == nil {
			t.Fatalf("area %v must mount the titlebar", cfg.Area)
		}
	}
	env.SetTitleBar(gfx.TitleBarConfig{})
	if env.GetNodeByID("kite-titlebar") != nil {
		t.Fatal("switching back to the OS titlebar must unmount the bar")
	}
}

func TestTitleBarStateReportsResolvedConfig(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 480, Height: 320},
	})
	win := gfx.WindowOf(env.Window.Document())
	if got := win.State().TitleBar; got.Area != gfx.TitleBarAreaNative ||
		got.Controls != gfx.PresentNative {
		t.Fatalf("initial TitleBar state = %+v, want native area and controls", got)
	}
	env.SetTitleBar(gfx.TitleBarConfig{Area: gfx.TitleBarAreaNone})
	got := win.State().TitleBar
	if got.Area != gfx.TitleBarAreaNone || got.Controls != gfx.PresentManaged {
		t.Fatalf("TitleBar state = %+v, want none area and managed controls", got)
	}
}

func TestTitleBarDragStartsOnEmptyBar(t *testing.T) {
	env := newBarEnv(t, windowsTraits, overlayManaged)
	renderBar(t, env, ui.TitleBarProps{Title: "App"})
	x, y := emptyBarPoint(t, env)
	env.Click(x, y)
	if env.DragCount() != 1 {
		t.Fatalf("DragCount = %d, want 1 after pressing the empty bar", env.DragCount())
	}
}

func TestTitleBarButtonInsideDoesNotDrag(t *testing.T) {
	env := newBarEnv(t, windowsTraits, overlayManaged)
	renderBar(t, env, ui.TitleBarProps{
		Title:   "App",
		Leading: ui.Button(ui.ButtonProps{ID: "lead-btn"}, kitex.Text("Go")),
	})
	env.User().Click(env.Screen().GetByID("lead-btn"))
	if env.DragCount() != 0 {
		t.Fatalf("DragCount = %d, want 0: a focusable button must opt out of drag", env.DragCount())
	}
}

var fixedBox = style.S().
	Flex(0, 0, style.Auto).
	Width(style.Px(60)).
	Height(style.Px(30))

type noDragBar struct{ chrome.DefaultTitleBarRenderer }

func (r *noDragBar) CreateTitleBar(p chrome.TitleBarFaceProps) dom.Element {
	bar := r.DefaultTitleBarRenderer.CreateTitleBar(p)
	plain := element.NewBox(p.Env.Document)
	plain.SetID("plain")
	plain.SetStyle(fixedBox)
	marked := element.NewBox(p.Env.Document)
	marked.SetID("marked-nodrag")
	marked.SetStyle(fixedBox)
	p.Regions.MarkNoDrag(marked)
	btn := element.NewButton(p.Env.Document)
	btn.SetID("marked-drag")
	btn.SetStyle(fixedBox)
	p.Regions.MarkDrag(btn)
	bar.AppendChild(plain)
	bar.AppendChild(marked)
	bar.AppendChild(btn)
	return bar
}

func TestTitleBarRegionsMarkDragAndNoDrag(t *testing.T) {
	env := newBarEnv(t, windowsTraits, overlayManaged)
	mountBar(t, env, chrome.TitleBarOptions{Title: "App", Renderer: &noDragBar{}})

	env.User().Click(env.Screen().GetByID("marked-nodrag"))
	if env.DragCount() != 0 {
		t.Fatalf("DragCount = %d, want 0 on an element marked no-drag", env.DragCount())
	}
	env.User().Click(env.Screen().GetByID("marked-drag"))
	if env.DragCount() != 1 {
		t.Fatalf("DragCount = %d, want 1: MarkDrag overrides the button opt-out", env.DragCount())
	}
	env.User().Click(env.Screen().GetByID("plain"))
	if env.DragCount() != 2 {
		t.Fatalf("DragCount = %d, want 2 on a plain element of the bar", env.DragCount())
	}
}

func TestTitleBarControlsActOnTheWindow(t *testing.T) {
	env := newBarEnv(t, windowsTraits, overlayManaged)
	renderBar(t, env, ui.TitleBarProps{Title: "App"})

	env.User().Click(env.Screen().GetByID("kite-titlebar-minimize"))
	if !env.Minimized() {
		t.Fatal("the minimize control must minimize the window")
	}
	env.User().Click(env.Screen().GetByID("kite-titlebar-maximize"))
	if !env.Maximized() {
		t.Fatal("the maximize control must maximize the window")
	}
	if env.GetNodeByID("kite-titlebar-restore") == nil {
		t.Fatal("a maximized window must show the restore control")
	}
	env.User().Click(env.Screen().GetByID("kite-titlebar-restore"))
	if env.Maximized() {
		t.Fatal("the restore control must restore the window")
	}
	env.User().Click(env.Screen().GetByID("kite-titlebar-close"))
	if !env.CloseRequested() {
		t.Fatal("the close control must ask the window to close")
	}
	if env.DragCount() != 0 {
		t.Fatalf("DragCount = %d, want 0: controls never start a drag", env.DragCount())
	}
}

func TestTitleBarPublishesControlRegions(t *testing.T) {
	env := newBarEnv(t, windowsTraits, overlayManaged)
	renderBar(t, env, ui.TitleBarProps{Title: "App"})
	env.Flush()

	kinds := map[backend.ControlKind]bool{}
	for _, r := range env.ControlRegions() {
		if r.Rect.Size.Width <= 0 || r.Rect.Size.Height <= 0 {
			t.Fatalf("region %+v has no area", r)
		}
		kinds[r.Kind] = true
	}
	for _, want := range []backend.ControlKind{
		backend.ControlMinimize, backend.ControlMaximize, backend.ControlClose,
	} {
		if !kinds[want] {
			t.Errorf("control regions = %v, missing kind %d", env.ControlRegions(), want)
		}
	}

	env.SetTitleBar(gfx.TitleBarConfig{})
	if got := env.ControlRegions(); len(got) != 0 {
		t.Fatalf("regions after the bar unmounted = %v, want none", got)
	}
}

func TestTitleBarDoubleClickFollowsTrait(t *testing.T) {
	tests := []struct {
		name         string
		trait        backend.TitleBarDoubleClick
		wantMax      bool
		wantMinimize bool
	}{
		{"maximize", backend.TitleBarDoubleClickMaximize, true, false},
		{"minimize", backend.TitleBarDoubleClickMinimize, false, true},
		{"none", backend.TitleBarDoubleClickNone, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			traits := windowsTraits
			traits.TitleBarDoubleClick = tc.trait
			env := newBarEnv(t, traits, overlayManaged)
			renderBar(t, env, ui.TitleBarProps{Title: "App"})
			x, y := emptyBarPoint(t, env)
			env.DoubleClick(x, y)
			if env.Maximized() != tc.wantMax || env.Minimized() != tc.wantMinimize {
				t.Fatalf("maximized=%v minimized=%v, want %v %v",
					env.Maximized(), env.Minimized(), tc.wantMax, tc.wantMinimize)
			}
		})
	}
}

func TestTitleBarRightClickFollowsTrait(t *testing.T) {
	env := newBarEnv(t, windowsTraits, overlayManaged)
	renderBar(t, env, ui.TitleBarProps{Title: "App"})
	env.User().ContextClick(env.Screen().GetByID("kite-titlebar"))

	if got := env.WindowMenuCalls(); len(got) != 1 {
		t.Fatalf("WindowMenuCalls = %v, want one entry", got)
	}

	mac := windowsTraits
	mac.TitleBarRightClick = backend.TitleBarRightClickNone
	env2 := newBarEnv(t, mac, overlayManaged)
	renderBar(t, env2, ui.TitleBarProps{Title: "App"})
	env2.User().ContextClick(env2.Screen().GetByID("kite-titlebar"))

	if got := env2.WindowMenuCalls(); len(got) != 0 {
		t.Fatalf("WindowMenuCalls = %v, want none without the right-click convention", got)
	}
}

func TestTitleBarResizesFramelessWindowFromEdges(t *testing.T) {
	env := newBarEnv(t, windowsTraits, gfx.TitleBarConfig{Area: gfx.TitleBarAreaNone})
	renderBar(t, env, ui.TitleBarProps{Title: "App"})
	env.Click(2, 160)
	if env.LastResizeEdge() != gfx.ResizeEdgeLeft {
		t.Fatalf("LastResizeEdge = %v, want left", env.LastResizeEdge())
	}
	env.Click(478, 318)
	if env.LastResizeEdge() != gfx.ResizeEdgeBottomRight {
		t.Fatalf("LastResizeEdge = %v, want bottom-right", env.LastResizeEdge())
	}

	over := newBarEnv(t, windowsTraits, overlayManaged)
	renderBar(t, over, ui.TitleBarProps{Title: "App"})
	over.Click(2, 160)
	if over.LastResizeEdge() != gfx.ResizeEdgeNone {
		t.Fatalf("an overlaid window keeps the OS frame, got edge %v", over.LastResizeEdge())
	}
}

type brandControls struct {
	chrome.DefaultWindowControlsRenderer
	created []chrome.ControlKind
}

func (r *brandControls) CreateControl(p chrome.WindowControlProps) dom.Element {
	r.created = append(r.created, p.Kind)
	btn := element.NewButton(p.Env.Document)
	btn.SetID("brand-" + p.Kind.String())
	btn.SetStyle(style.S().Width(style.Px(40)).Height(style.Px(30)))
	return btn
}

func TestOverridingOnlyCreateControlRestylesDefaultControls(t *testing.T) {
	env := newBarEnv(t, windowsTraits, overlayManaged)
	brand := &brandControls{}
	mountBar(t, env, chrome.TitleBarOptions{Title: "App", Controls: brand})

	if len(brand.created) < 3 {
		t.Fatalf("CreateControl calls = %v, want one per control", brand.created)
	}
	for _, id := range []string{"brand-minimize", "brand-maximize", "brand-close"} {
		if env.GetNodeByID(id) == nil {
			t.Fatalf("missing %s: the default group must build controls through the controller", id)
		}
	}
	env.User().Click(env.Screen().GetByID("brand-close"))
	if !env.CloseRequested() {
		t.Fatal("a restyled control keeps the window action")
	}
}

func TestControlsRendererIsNotCalledForNativeControls(t *testing.T) {
	env := newBarEnv(t, windowsTraits, gfx.TitleBarConfig{
		Area:     gfx.TitleBarAreaOverlay,
		Controls: gfx.PresentNative,
	})
	brand := &brandControls{}
	mountBar(t, env, chrome.TitleBarOptions{Title: "App", Controls: brand})
	if len(brand.created) != 0 {
		t.Fatalf("CreateControl calls = %v, want none while the OS draws them", brand.created)
	}
	if env.GetNodeByID("brand-close") != nil || env.GetNodeByID("kite-titlebar-close") != nil {
		t.Fatal("no controls may render while the OS draws them")
	}
}

func TestControlsVisibilityHidesDrawnControls(t *testing.T) {
	env := newBarEnv(t, windowsTraits, overlayManaged)
	renderBar(t, env, ui.TitleBarProps{Title: "App", ControlsVisibility: ui.ControlsHidden})
	if env.GetNodeByID("kite-titlebar-close") != nil {
		t.Fatal("ControlsHidden must hide the controls Kite draws")
	}
	if env.GetNodeByID("kite-titlebar") == nil {
		t.Fatal("the bar itself stays")
	}
}

type brandKitexControls struct {
	ui.DefaultKitexWindowControlsRenderer
}

func (*brandKitexControls) Control(p chrome.WindowControlProps) kitex.Node {
	return ui.Box(ui.BoxProps{
		ID:    "kx-" + p.Kind.String(),
		Style: style.S().Width(style.Px(40)).Height(style.Px(30)),
	})
}

func TestKitexControlsRendererOverridesOnlyControl(t *testing.T) {
	env := newBarEnv(t, windowsTraits, overlayManaged)
	renderBar(t, env, ui.TitleBarProps{
		Title:    "App",
		Controls: ui.KitexWindowControls(&brandKitexControls{}),
	})
	env.Flush()
	for _, id := range []string{"kx-minimize", "kx-maximize", "kx-close"} {
		if env.GetNodeByID(id) == nil {
			t.Fatalf("missing %s: the Kitex group must build controls through the controller", id)
		}
	}
	env.User().Click(env.Screen().GetByID("kx-minimize"))
	if !env.Minimized() {
		t.Fatal("a Kitex control is bound to the window action")
	}
	if env.DragCount() != 0 {
		t.Fatalf("DragCount = %d, want 0", env.DragCount())
	}
}

type regionsBar struct {
	ui.DefaultKitexTitleBarRenderer
}

func (*regionsBar) TitleBar(p chrome.TitleBarFaceProps) kitex.Node {
	ctl := ui.NewTitleBarCtl(p)
	noDrag := ctl.NoDragProps()
	noDrag.ID = "kx-nodrag"
	noDrag.Style = style.S().Width(style.Px(80)).Height(style.Px(30))
	drag := ctl.DragRegionProps()
	drag.ID = "kx-drag"
	drag.Style = style.S().Width(style.Px(80)).Height(style.Px(30))
	return ui.Box(ui.BoxProps{
		ID:    "kite-titlebar",
		Style: chrome.DefaultTitleBarStyle(p),
	},
		ui.Box(noDrag),
		ui.Box(drag),
	)
}

func TestKitexRegionProps(t *testing.T) {
	env := newBarEnv(t, windowsTraits, overlayManaged)
	renderBar(t, env, ui.TitleBarProps{Renderer: ui.KitexTitleBar(&regionsBar{})})
	env.Flush()

	env.User().Click(env.Screen().GetByID("kx-nodrag"))
	if env.DragCount() != 0 {
		t.Fatalf("DragCount = %d, want 0 on NoDragProps", env.DragCount())
	}
	env.User().Click(env.Screen().GetByID("kx-drag"))
	if env.DragCount() != 1 {
		t.Fatalf("DragCount = %d, want 1 on DragRegionProps", env.DragCount())
	}
}

func TestTitleBarFollowsWindowActivity(t *testing.T) {
	env := newBarEnv(t, windowsTraits, overlayManaged)
	renderBar(t, env, ui.TitleBarProps{Title: "App"})
	title := env.GetNodeByID("kite-titlebar-title")
	if title == nil {
		t.Fatal("expected the title to render")
	}
	active := title.(*element.TextElement).RawStyle().ColorOpt()
	env.SetActive(false)
	env.Flush()
	title = env.GetNodeByID("kite-titlebar-title")
	if title == nil {
		t.Fatal("the title must stay while inactive")
	}
	inactive := title.(*element.TextElement).RawStyle().ColorOpt()
	if active == inactive {
		t.Fatalf("title colour %v did not change while the window is inactive", active)
	}
}
