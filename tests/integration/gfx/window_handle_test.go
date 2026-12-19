package gfx_test

import (
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	"github.com/masterkeysrd/kite/kitex"
)

type stateRecorder struct {
	mu      sync.Mutex
	states  []gfx.WindowState
	changed []gfx.Changed
}

func (r *stateRecorder) record(s gfx.WindowState, c gfx.Changed) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.states = append(r.states, s)
	r.changed = append(r.changed, c)
}

func (r *stateRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.states)
}

func (r *stateRecorder) seen(flag gfx.Changed, match func(gfx.WindowState) bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, c := range r.changed {
		if c.Has(flag) && match(r.states[i]) {
			return true
		}
	}
	return false
}

func TestStateChangeReportsEachChange(t *testing.T) {
	_, win, _, fp := liveFixture(t)
	var rec stateRecorder
	var sub event.Subscription
	win.Post(func() {
		sub = win.AddEventListener(event.EventStateChange, func(ev event.Event) {
			change, ok := ev.(*gfx.WindowStateEvent)
			if !ok || ev.Target() != win {
				t.Errorf("unexpected state event %T on %T", ev, ev.Target())

				return
			}
			rec.record(change.State, change.Changed)
		})
	})
	fp.WaitForIdle()
	cancel := func() { win.Post(sub.Cancel) }

	tests := []struct {
		name  string
		apply func()
		flag  gfx.Changed
		match func(gfx.WindowState) bool
	}{
		{
			"title",
			func() { win.SetTitle("Renamed") },
			gfx.ChangedTitle,
			func(s gfx.WindowState) bool { return s.Title == "Renamed" },
		},
		{
			"opacity",
			func() { win.SetOpacity(0.5) },
			gfx.ChangedOpacity,
			func(s gfx.WindowState) bool { return s.Opacity == 0.5 },
		},
		{
			"hidden",
			win.Hide,
			gfx.ChangedVisible,
			func(s gfx.WindowState) bool { return !s.Visible },
		},
		{
			"shown",
			win.Show,
			gfx.ChangedVisible,
			func(s gfx.WindowState) bool { return s.Visible },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.apply()
			checkIdle(t, fp, func() bool { return rec.seen(tc.flag, tc.match) },
				"a change event carrying "+tc.flag.String())
		})
	}

	cancel()
	before := rec.count()
	win.SetTitle("After cancel")
	checkIdle(t, fp, func() bool { return win.State().Title == "After cancel" }, "the last title")
	if got := rec.count(); got != before {
		t.Errorf("listener ran %d more times after cancel", got-before)
	}
}

func TestStateChangeIsDispatchedOnTheHandle(t *testing.T) {
	_, win, _, fp := liveFixture(t)
	var rec stateRecorder
	win.Post(func() {
		win.AddEventListener(event.EventStateChange, func(ev event.Event) {
			if se, ok := ev.(*gfx.WindowStateEvent); ok {
				rec.record(se.State, se.Changed)
			}
		})
		win.SetTitle("Via DOM")
	})

	checkIdle(t, fp, func() bool {
		return rec.seen(gfx.ChangedTitle, func(s gfx.WindowState) bool {
			return s.Title == "Via DOM"
		})
	}, "the DOM event")
}

func TestUnsupportedWindowManagementWarns(t *testing.T) {
	fp := gfxtest.NewDriver()
	fp.NoWindowManagement()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := testWindow(app, gfx.WindowConfig{})
	stop := runApp(t, app)
	t.Cleanup(func() {
		if err := stop(); err != nil {
			t.Errorf("Run: %v", err)
		}
	})
	waitOpened(t, fp)
	waitCapsKnown(t, fp, win)
	tests := []struct {
		name  string
		call  func()
		field string
	}{
		{"maximize", win.Maximize, "Maximized"},
		{"restore", win.Restore, "Maximized"},
		{"minimize", win.Minimize, "Minimized"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.call()
			if got := warningsFor(app, tc.field); len(got) != 1 {
				t.Errorf("%s warnings = %q, want one deduplicated warning", tc.field, got)
			}
		})
	}
	if st := win.State(); st.Display != gfx.DisplayStateUnknown {
		t.Errorf("Display = %v, want unknown", st.Display)
	}
}

func TestSettersAreSafeAcrossGoroutines(t *testing.T) {
	_, win, panel, fp := liveFixture(t)
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			for j := range 20 {
				win.SetTitle(fmt.Sprintf("title %d-%d", i, j))
				win.SetOpacity(float32(j%10) / 10)
				win.SetBackdrop(gfx.BackdropWindow)
				win.SetColorSchemePreference(gfx.PreferenceDark)
				panel.SetOpacity(0.5)
				panel.SetPinned(j%2 == 0)
				_ = win.State()
				_ = panel.Config()
			}
		})
	}
	wg.Wait()

	win.SetTitle("final")
	win.SetOpacity(0.75)
	checkIdle(t, fp, func() bool {
		st := win.State()
		return st.Title == "final" && st.Opacity == 0.75
	}, "the last values to be applied")
}

func TestWindowOfFindsTheHandle(t *testing.T) {
	_, win, panel, _ := liveFixture(t)
	var checks sync.WaitGroup
	checks.Add(2)
	win.Post(func() {
		defer checks.Done()
		if got := gfx.WindowOf(win.Document()); got != win {
			t.Errorf("WindowOf(window document) = %p, want %p", got, win)
		}
	})
	panel.RequestAnimationFrame(func(time.Time) {
		defer checks.Done()
		if got := gfx.WindowOf(panel.Document()); got != nil {
			t.Errorf("WindowOf(panel document) = %p, want nil", got)
		}
		if got := gfx.PanelOf(panel.Document()); got != panel {
			t.Errorf("PanelOf(panel document) = %p, want %p", got, panel)
		}
	})
	panel.Show()
	checks.Wait()
}

// useOpacityFromPublicAPI is ui.UseWindowState rebuilt from WindowOf and
// AddEventListener only, to show the hook adds nothing the imperative API lacks.
func useOpacityFromPublicAPI() float32 {
	getDoc := ui.UseDocument()
	opacity, setOpacity := kitex.UseState(gfx.WindowOf(getDoc()).State().Opacity)
	kitex.UseEffectCleanup(func() func() {
		win := gfx.WindowOf(getDoc())
		sub := win.AddEventListener(event.EventStateChange, func(event.Event) {
			s := win.State()
			if s.Opacity != opacity() {
				setOpacity(s.Opacity)
			}
		})

		return sub.Cancel
	})
	return opacity()
}

func TestAppMenuPresentationChangeIsReported(t *testing.T) {
	fp := gfxtest.NewDriver()
	fp.HostAppMenu()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := testWindow(app, gfx.WindowConfig{})
	stop := runApp(t, app)
	t.Cleanup(func() {
		if err := stop(); err != nil {
			t.Errorf("Run: %v", err)
		}
	})
	waitOpened(t, fp)
	waitCapsKnown(t, fp, win)

	var rec stateRecorder
	var sub event.Subscription
	win.Post(func() {
		sub = win.AddEventListener(event.EventStateChange, func(ev event.Event) {
			change, ok := ev.(*gfx.WindowStateEvent)
			if !ok || ev.Target() != win {
				t.Errorf("unexpected state event %T on %T", ev, ev.Target())

				return
			}
			rec.record(change.State, change.Changed)
		})
	})
	fp.WaitForIdle()
	cancel := func() { win.Post(sub.Cancel) }
	defer cancel()
	if got := win.State().AppMenu; got != gfx.PresentNative {
		t.Fatalf("State().AppMenu = %v, want Native on an OS-hosted window", got)
	}
	win.SetAppMenuForm(gfx.AppMenuBar)
	checkIdle(t, fp, func() bool {
		return rec.seen(gfx.ChangedAppMenu, func(s gfx.WindowState) bool {
			return s.AppMenuForm == gfx.AppMenuBar && s.AppMenu == gfx.PresentNative
		})
	}, "a change event carrying AppMenu")
	if got := win.Config().AppMenu; got != gfx.AppMenuBar {
		t.Errorf("Config().AppMenu = %v, want Bar", got)
	}
}

func TestHooksAreThinWrappersOverTheImperativeAPI(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 300, Height: 200},
	})
	var hookHandle ui.WindowControls
	Probe := kitex.FC("WrapperProbe", func(kitex.NoProps) kitex.Node {
		hookHandle = ui.UseWindow()
		viaHook := ui.UseWindowState(func(s gfx.WindowState) float32 {
			return s.Opacity
		})
		viaAPI := useOpacityFromPublicAPI()
		return ui.Box(ui.BoxProps{ID: "wrap"},
			kitex.Text(fmt.Sprintf("hook=%v api=%v", viaHook, viaAPI)),
		)
	})
	uitest.Mount(t, env, Probe())
	domtest.Expect(t, env.GetNodeByID("wrap")).ToHaveExactTextContent("hook=1 api=1")
	if want := gfx.WindowOf(env.Window.Document()); hookHandle == nil || hookHandle != want {
		t.Errorf("UseWindow() = %p, want WindowOf(document) = %p", hookHandle, want)
	}

	for _, v := range []float32{0.5, 0.25} {
		env.SetOpacity(v)
		want := fmt.Sprintf("hook=%v api=%v", v, v)
		domtest.Expect(t, env.GetNodeByID("wrap")).ToHaveExactTextContent(want)
	}
}

func visibleRectOf(t *testing.T, el interface{ GetBoundingClientRect() (geom.Rect, bool) }) geom.Rect {
	t.Helper()
	r, ok := el.GetBoundingClientRect()
	if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 {
		t.Fatalf("element has non-clickable bounds: %+v (ok=%v)", r, ok)
	}
	return r
}

func TestWindowHandleStateAndActions(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})

	App := kitex.FC("WinCtrlApp", func(kitex.NoProps) kitex.Node {
		ctrl := ui.UseWindow()
		ws := ui.UseWindowState(func(s gfx.WindowState) gfx.WindowState {
			return s
		})
		left := ws.ControlsSide == gfx.ControlsLeft
		custom := ws.TitleBar.Area == gfx.TitleBarAreaOverlay
		maxLabel := boolLabel("Maximized", ws.Display == gfx.DisplayStateMaximized)
		leftLabel := boolLabel("ControlsOnLeft", left)
		customLabel := boolLabel("CustomTitleBar", custom)
		return ui.Box(ui.BoxProps{ID: "wc-root", Style: style.S().Padding(10)},
			ui.Box(ui.BoxProps{ID: "wc-max-label", Style: style.S()}, kitex.Text(maxLabel)),
			ui.Box(ui.BoxProps{ID: "wc-left-label", Style: style.S()}, kitex.Text(leftLabel)),
			ui.Box(ui.BoxProps{ID: "wc-inset-label", Style: style.S()},
				kitex.Text(insetLabel(ws.SafeInset))),
			ui.Box(ui.BoxProps{ID: "wc-custom-label", Style: style.S()},
				kitex.Text(customLabel)),
			ui.Button(ui.ButtonProps{
				ID:      "wc-drag",
				OnPress: ctrl.StartDrag,
			}, kitex.Text("drag")),
			ui.Button(ui.ButtonProps{
				ID:      "wc-resize",
				OnPress: func() { ctrl.StartResize(gfx.ResizeEdgeBottomRight) },
			}, kitex.Text("resize")),
			ui.Button(ui.ButtonProps{
				ID: "wc-max",
				OnPress: func() {
					ctrl.ToggleMaximize()
				},
			}, kitex.Text("max")),
			ui.Button(ui.ButtonProps{
				ID: "wc-menu",
				OnPress: func() {
					ctrl.ShowWindowMenu(11, 22)
				},
			}, kitex.Text("menu")),
		)
	})
	uitest.Mount(t, env, App())

	expectWC := func(id, want string) {
		t.Helper()
		domtest.Expect(t, env.GetNodeByID(id)).ToHaveExactTextContent(want)
	}
	expectWC("wc-max-label", "Maximized: false")
	expectWC("wc-left-label", "ControlsOnLeft: false")
	expectWC("wc-inset-label", "SafeInset: 0/0/0/0")
	expectWC("wc-custom-label", "CustomTitleBar: false")

	env.SetMaximized(true)
	expectWC("wc-max-label", "Maximized: true")
	env.SetControlsOnLeft(true)
	expectWC("wc-left-label", "ControlsOnLeft: true")
	env.SetSafeInset(geom.Edges{Top: 28, Left: 70})
	expectWC("wc-inset-label", "SafeInset: 28/0/0/70")
	env.SetTitleBar(gfx.TitleBarConfig{Area: gfx.TitleBarAreaOverlay})
	expectWC("wc-custom-label", "CustomTitleBar: true")

	env.User().Click(env.Screen().GetByID("wc-drag"))
	if env.DragCount() != 1 {
		t.Fatalf("DragCount = %d, want 1", env.DragCount())
	}
	env.User().Click(env.Screen().GetByID("wc-resize"))
	if env.LastResizeEdge() != gfx.ResizeEdgeBottomRight {
		t.Fatalf("LastResizeEdge = %v, want ResizeEdgeBottomRight", env.LastResizeEdge())
	}
	before := env.Maximized()
	env.User().Click(env.Screen().GetByID("wc-max"))
	if env.Maximized() == before {
		t.Fatal("expected ToggleMaximize to flip maximize state")
	}
	env.User().Click(env.Screen().GetByID("wc-max"))
	if env.Maximized() != before {
		t.Fatal("expected second ToggleMaximize to restore maximize state")
	}
	env.User().Click(env.Screen().GetByID("wc-menu"))
	calls := env.WindowMenuCalls()
	if len(calls) != 1 || calls[0] != (geom.Point{X: 11, Y: 22}) {
		t.Fatalf("WindowMenuCalls = %v, want [{11 22}]", calls)
	}
}

func boolLabel(name string, v bool) string {
	if v {
		return name + ": true"
	}
	return name + ": false"
}

func insetLabel(e geom.Edges) string {
	return fmt.Sprintf("SafeInset: %g/%g/%g/%g", e.Top, e.Right, e.Bottom, e.Left)
}

func TestTitleBarCenterIsHorizontallyCentered(t *testing.T) {
	macosEnv := func() *gfxtest.Environment {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{Width: 480, Height: 320},
		})
		env.SetControlsOnLeft(true)
		env.SetSafeInset(geom.Edges{Top: 38, Left: 78})
		env.SetTitleBar(gfx.TitleBarConfig{
			Area:     gfx.TitleBarAreaOverlay,
			Controls: gfx.PresentNative,
		})
		return env
	}

	// Leading MenuButton without any Trailing content: the center title must
	// still sit at the titlebar's horizontal midpoint.
	Env1 := macosEnv()
	App1 := kitex.FC("TitleBarCenterApp", func(kitex.NoProps) kitex.Node {
		return ui.Box(ui.BoxProps{Style: style.S().Width(style.Px(480)).Height(style.Px(320))},
			ui.TitleBar.Props(ui.TitleBarProps{
				Title:   "Centered Title",
				Leading: ui.MenuButton.Props(ui.MenuButtonProps{ID: "tbc1-menu"}),
			}),
		)
	})
	uitest.Mount(t, Env1, App1())
	bar1 := visibleRectOf(t, Env1.GetNodeByID("kite-titlebar"))
	title1 := visibleRectOf(t, Env1.GetNodeByID("kite-titlebar-title"))
	menu1 := visibleRectOf(t, Env1.GetNodeByID("tbc1-menu"))
	if d := absF((title1.Origin.X + title1.Size.Width/2) - (bar1.Origin.X + bar1.Size.Width/2)); d > 2 {
		t.Fatalf("title midpoint off-center by %v (title=%+v bar=%+v), want <= 2px", d, title1, bar1)
	}
	if menu1.Origin.X < 78 {
		t.Fatalf("leading MenuButton X = %v, want >= SafeInset.Left (78)", menu1.Origin.X)
	}

	// A wide Trailing pill must not drag the centered title off-axis.
	Env2 := macosEnv()
	App2 := kitex.FC("TitleBarCenterTrailingApp", func(kitex.NoProps) kitex.Node {
		return ui.Box(ui.BoxProps{Style: style.S().Width(style.Px(480)).Height(style.Px(320))},
			ui.TitleBar.Props(ui.TitleBarProps{
				Title:   "Centered Title",
				Leading: ui.MenuButton.Props(ui.MenuButtonProps{ID: "tbc2-menu"}),
				Trailing: ui.Box(ui.BoxProps{
					Style: style.S().
						Width(style.Px(180)).
						Height(style.Px(22)).
						Background(style.Hex("#888888")),
				}),
			}),
		)
	})
	uitest.Mount(t, Env2, App2())
	bar2 := visibleRectOf(t, Env2.GetNodeByID("kite-titlebar"))
	title2 := visibleRectOf(t, Env2.GetNodeByID("kite-titlebar-title"))
	menu2 := visibleRectOf(t, Env2.GetNodeByID("tbc2-menu"))
	if d := absF((title2.Origin.X + title2.Size.Width/2) - (bar2.Origin.X + bar2.Size.Width/2)); d > 2 {
		t.Fatalf("title midpoint off-center by %v with wide trailing (title=%+v bar=%+v), want <= 2px", d, title2, bar2)
	}
	if menu2.Origin.X < 78 {
		t.Fatalf("leading MenuButton X = %v, want >= SafeInset.Left (78)", menu2.Origin.X)
	}
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestMenuButtonOpensMenuAndInvokesActions(t *testing.T) {
	synctest.Test(t, testMenuButton)
}

func testMenuButton(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})
	var actionHits, subHits int
	m := menu.New(
		menu.Item{ID: "mb-open", Label: "Open", OnClick: func() { actionHits++ }},
		menu.Item{
			ID:      "mb-more",
			Kind:    menu.KindSubmenu,
			Label:   "More",
			Submenu: menu.New(menu.Item{ID: "mb-sub", Label: "Sub Action", OnClick: func() { subHits++ }}),
		},
	)

	App := kitex.FC("MenuButtonApp", func(kitex.NoProps) kitex.Node {
		return ui.Box(ui.BoxProps{Style: style.S().Width(style.Px(400)).Height(style.Px(300))},
			ui.MenuButton.Props(ui.MenuButtonProps{ID: "mb", Menu: m}),
		)
	})
	uitest.Mount(t, env, App())

	// Clicking the hamburger opens the in-viewport overlay menu.
	env.User().Click(env.Screen().GetByID("mb"))
	openItem := env.GetNodeByID("kite-menu-item-mb-open")
	if openItem == nil {
		t.Fatal("expected MenuButton dropdown item 'mb-open' after clicking hamburger")
	}

	// Clicking the item invokes its action and closes the menu.
	env.User().Click(openItem)
	if actionHits != 1 {
		t.Fatalf("actionHits = %d, want 1", actionHits)
	}
	if env.GetNodeByID("kite-menu-item-mb-open") != nil {
		t.Fatal("expected dropdown to close after clicking item")
	}

	// Reopen and navigate into the submenu.
	env.User().Click(env.Screen().GetByID("mb"))
	subRow := env.GetNodeByID("kite-menu-item-mb-more")
	if subRow == nil {
		t.Fatalf("expected submenu row 'mb-more' after reopening")
	}
	srr := visibleRectOf(t, subRow)
	// Hovering the submenu row cascades the child menu open (matching the
	// MenuBar interaction model).
	env.MoveTo(srr.Origin.X+srr.Size.Width/2, srr.Origin.Y+srr.Size.Height/2)
	<-time.After(time.Second)
	env.Flush()

	if env.GetNodeByID("kite-menu-item-mb-sub") == nil {
		t.Fatal("expected submenu row 'mb-sub' after hovering 'More'")
	}
	if env.GetNodeByID("kite-menu-item-mb-open") == nil {
		t.Fatal("expected top-level dropdown to stay open while navigating submenu")
	}
	if subHits != 0 {
		t.Fatalf("subHits = %d, want 0 before clicking the submenu leaf", subHits)
	}
	// Clicking the leaf inside the cascaded submenu invokes its action and
	// closes the whole menu.
	leaf := env.GetNodeByID("kite-menu-item-mb-sub")
	if leaf == nil {
		t.Fatal("expected cascaded submenu leaf row to render")
	}
	env.User().Click(leaf)
	if subHits != 1 {
		t.Fatalf("subHits = %d, want 1", subHits)
	}
	if env.GetNodeByID("kite-menu-item-mb-open") != nil {
		t.Fatal("expected menu closed after clicking submenu leaf")
	}

	// Clicking the hamburger again dismisses the menu.
	env.User().Click(env.Screen().GetByID("mb"))
	env.User().Click(env.Screen().GetByID("mb"))
	if env.GetNodeByID("kite-menu-item-mb-open") != nil {
		t.Fatal("expected menu dismissed after clicking hamburger twice")
	}
}

func TestClosedMenuComponentsDoNotSwallowEscape(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})

	var escapeHits int
	var escapePrevented bool
	doc := env.Window.Document()
	doc.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		if ke, ok := ev.(*event.KeyEvent); ok && ke.MatchString("escape") {
			escapeHits++
			if ev.DefaultPrevented() {
				escapePrevented = true
			}
		}
	})

	App := kitex.FC("EscapeProbeApp", func(kitex.NoProps) kitex.Node {
		m := menu.New(menu.Item{ID: "esc-item", Label: "Item"})
		return ui.Box(ui.BoxProps{Style: style.S().Width(style.Px(400)).Height(style.Px(300))},
			ui.MenuButton.Props(ui.MenuButtonProps{ID: "esc-btn", Menu: m}),
		)
	})
	uitest.Mount(t, env, App())

	// Closed MenuButton: Escape must pass through untouched.
	env.Window.SendKey(key.Key{Code: 0x1b}) // Escape
	env.Flush()
	if escapeHits != 1 {
		t.Fatalf("escapeHits = %d, want 1: closed MenuButton must not swallow Escape", escapeHits)
	}
	if escapePrevented {
		t.Fatal("expected Escape not to be DefaultPrevented by a closed MenuButton")
	}

	// While the menu is open, Escape closes it and is consumed.
	env.User().Click(env.Screen().GetByID("esc-btn"))
	if env.GetNodeByID("kite-menu-item-esc-item") == nil {
		t.Fatal("expected dropdown to open")
	}
	escapeHits = 0
	env.Window.SendKey(key.Key{Code: 0x1b})
	env.Flush()
	if escapeHits != 0 {
		t.Fatalf("escapeHits = %d, want 0: open MenuButton must consume Escape", escapeHits)
	}
	if env.GetNodeByID("kite-menu-item-esc-item") != nil {
		t.Fatal("expected Escape to close the open dropdown")
	}

	// After closing, Escape passes through again.
	escapePrevented = false
	env.Window.SendKey(key.Key{Code: 0x1b})
	env.Flush()
	if escapeHits != 1 {
		t.Fatalf("escapeHits = %d, want 1 after menu closed", escapeHits)
	}
	if escapePrevented {
		t.Fatal("expected Escape not to be DefaultPrevented after the menu closed")
	}
}

func TestWindowHandleRuntimeSetTitleBar(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})

	App := kitex.FC("TitleBarStyleApp", func(kitex.NoProps) kitex.Node {
		win := ui.UseWindow()
		custom := ui.UseWindowState(func(s gfx.WindowState) bool {
			return s.TitleBar.Area == gfx.TitleBarAreaOverlay
		})
		label := boolLabel("CustomTitleBar", custom)
		return ui.Box(ui.BoxProps{ID: "tb-root", Style: style.S().Padding(10)},
			ui.Box(ui.BoxProps{ID: "tb-custom-label", Style: style.S()}, kitex.Text(label)),
			ui.Button(ui.ButtonProps{
				ID: "tb-to-custom",
				OnPress: func() {
					win.SetTitleBar(gfx.TitleBarConfig{Area: gfx.TitleBarAreaOverlay})
				},
			}, kitex.Text("custom")),
			ui.Button(ui.ButtonProps{
				ID: "tb-to-native",
				OnPress: func() {
					win.SetTitleBar(gfx.TitleBarConfig{})
				},
			}, kitex.Text("native")),
		)
	})
	uitest.Mount(t, env, App())

	expectTB := func(id, want string) {
		t.Helper()
		domtest.Expect(t, env.GetNodeByID(id)).ToHaveExactTextContent(want)
	}
	expectTB("tb-custom-label", "CustomTitleBar: false")
	if env.TitleBar().Area != gfx.TitleBarAreaNative {
		t.Fatal("expected simulated window to start with native chrome")
	}

	env.User().Click(env.Screen().GetByID("tb-to-custom"))
	if env.TitleBar().Area != gfx.TitleBarAreaOverlay {
		t.Fatal("expected overlay titlebar after switching to custom chrome")
	}
	expectTB("tb-custom-label", "CustomTitleBar: true")

	env.User().Click(env.Screen().GetByID("tb-to-native"))
	if env.TitleBar().Area != gfx.TitleBarAreaNative {
		t.Fatal("expected native titlebar after switching back to native chrome")
	}
	expectTB("tb-custom-label", "CustomTitleBar: false")
}
