package gfxtest_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

func rectOf(t *testing.T, el interface{ GetBoundingClientRect() (geom.Rect, bool) }) geom.Rect {
	t.Helper()
	r, ok := el.GetBoundingClientRect()
	if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 {
		t.Fatalf("element has non-clickable bounds: %+v (ok=%v)", r, ok)
	}
	return r
}

func TestUseWindowControlsHookStateAndActions(t *testing.T) {
	env := gfxtest.New(t, 400, 300)

	App := kitex.FC("WinCtrlApp", func(kitex.NoProps) kitex.Node {
		ctrl := gfx.UseWindowControls()
		ws := gfx.UseWindowState(func(s gfx.WindowState) gfx.WindowState {
			return s
		})
		left := ws.ControlsSide == gfx.ControlsLeft
		custom := ws.TitleBar == gfx.TitleBarCustom
		maxLabel := boolLabel("Maximized", ws.Maximized)
		leftLabel := boolLabel("ControlsOnLeft", left)
		customLabel := boolLabel("CustomTitleBar", custom)
		return gfx.View(gfx.ViewProps{ID: "wc-root", Style: style.S().Padding(10)},
			gfx.View(gfx.ViewProps{ID: "wc-max-label", Style: style.S()}, kitex.Text(maxLabel)),
			gfx.View(gfx.ViewProps{ID: "wc-left-label", Style: style.S()}, kitex.Text(leftLabel)),
			gfx.View(gfx.ViewProps{ID: "wc-inset-label", Style: style.S()},
				kitex.Text(insetLabel(ws.SafeInset))),
			gfx.View(gfx.ViewProps{ID: "wc-custom-label", Style: style.S()},
				kitex.Text(customLabel)),
			gfx.Button(gfx.ButtonProps{
				ID:      "wc-drag",
				OnPress: ctrl.StartDrag,
			}, kitex.Text("drag")),
			gfx.Button(gfx.ButtonProps{
				ID:      "wc-resize",
				OnPress: func() { ctrl.StartResize(gfx.ResizeEdgeBottomRight) },
			}, kitex.Text("resize")),
			gfx.Button(gfx.ButtonProps{
				ID:      "wc-min",
				OnPress: ctrl.Minimize,
			}, kitex.Text("min")),
			gfx.Button(gfx.ButtonProps{
				ID: "wc-max",
				OnPress: func() {
					ctrl.ToggleMaximize()
				},
			}, kitex.Text("max")),
			gfx.Button(gfx.ButtonProps{
				ID:      "wc-close",
				OnPress: ctrl.Close,
			}, kitex.Text("close")),
			gfx.Button(gfx.ButtonProps{
				ID: "wc-menu",
				OnPress: func() {
					ctrl.ShowWindowMenu(11, 22)
				},
			}, kitex.Text("menu")),
		)
	})
	env.Render(App())

	expectWC := func(id, want string) {
		t.Helper()
		gfxtest.Expect(t, env.GetNodeByID(id)).ToHaveTextContent(want)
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
	env.SetCustomTitleBar(true)
	expectWC("wc-custom-label", "CustomTitleBar: true")

	clickWC := func(id string) {
		t.Helper()
		el := env.GetNodeByID(id)
		if el == nil {
			t.Fatalf("missing element %q", id)
		}
		r := rectOf(t, el)
		env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
	}

	clickWC("wc-drag")
	if env.DragCount() != 1 {
		t.Fatalf("DragCount = %d, want 1", env.DragCount())
	}
	clickWC("wc-resize")
	if env.LastResizeEdge() != gfx.ResizeEdgeBottomRight {
		t.Fatalf("LastResizeEdge = %v, want ResizeEdgeBottomRight", env.LastResizeEdge())
	}
	clickWC("wc-min")
	if !env.Minimized() {
		t.Fatal("expected Minimized() = true after clicking minimize")
	}
	before := env.Maximized()
	clickWC("wc-max")
	if env.Maximized() == before {
		t.Fatal("expected ToggleMaximize to flip maximize state")
	}
	clickWC("wc-max")
	if env.Maximized() != before {
		t.Fatal("expected second ToggleMaximize to restore maximize state")
	}
	clickWC("wc-close")
	if !env.CloseRequested() {
		t.Fatal("expected CloseRequested() = true")
	}
	clickWC("wc-menu")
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

func TestTitleBarDragDoubleClickAndCaptionButtons(t *testing.T) {
	env := gfxtest.New(t, 480, 320)

	App := kitex.FC("TitleBarApp", func(kitex.NoProps) kitex.Node {
		return gfx.View(gfx.ViewProps{Style: style.S().Width(style.Px(480)).Height(style.Px(320))},
			gfx.TitleBar.Props(gfx.TitleBarProps{
				ID:    "tb",
				Title: "My App",
			}),
		)
	})
	env.Render(App())

	bar := env.GetNodeByID("tb")
	if bar == nil {
		t.Fatal("expected titlebar to render")
	}
	br := rectOf(t, bar)

	// Left-press on the empty titlebar surface starts a drag.
	env.Click(br.Origin.X+br.Size.Width/2, br.Origin.Y+br.Size.Height/2)
	if env.DragCount() != 1 {
		t.Fatalf("DragCount = %d, want 1 after titlebar press", env.DragCount())
	}

	// Right-click opens the window system menu.
	env.Engine.SendMouse(br.Origin.X+br.Size.Width/2, br.Origin.Y+br.Size.Height/2, event.ButtonRight, false, false)
	env.Engine.SendMouse(br.Origin.X+br.Size.Width/2, br.Origin.Y+br.Size.Height/2, event.ButtonRight, true, false)
	env.Flush()
	calls := env.WindowMenuCalls()
	if len(calls) != 1 {
		t.Fatalf("WindowMenuCalls = %v, want one entry", calls)
	}

	// Caption buttons act without triggering drags.
	dragsBefore := env.DragCount()
	clickWC(t, env, "tb-minimize")
	if !env.Minimized() {
		t.Fatal("expected minimize caption button to minimize")
	}
	if env.DragCount() != dragsBefore {
		t.Fatalf("minimize caption button triggered a drag (%d -> %d)", dragsBefore, env.DragCount())
	}

	clickWC(t, env, "tb-maximize")
	if env.DragCount() != dragsBefore {
		t.Fatalf("maximize caption button triggered a drag (%d -> %d)", dragsBefore, env.DragCount())
	}

	clickWC(t, env, "tb-close")
	if !env.CloseRequested() {
		t.Fatal("expected close caption button to close")
	}
	if env.DragCount() != dragsBefore {
		t.Fatalf("close caption button triggered a drag (%d -> %d)", dragsBefore, env.DragCount())
	}
}

func TestTitleBarDoubleClickMaximizes(t *testing.T) {
	env := gfxtest.New(t, 480, 320)

	App := kitex.FC("TitleBarDblApp", func(kitex.NoProps) kitex.Node {
		return gfx.View(gfx.ViewProps{Style: style.S().Width(style.Px(480)).Height(style.Px(320))},
			gfx.TitleBar.Props(gfx.TitleBarProps{
				ID:    "tb2",
				Title: "My App",
			}),
		)
	})
	env.Render(App())

	bar := env.GetNodeByID("tb2")
	if bar == nil {
		t.Fatal("expected titlebar to render")
	}
	br := rectOf(t, bar)

	before := env.Maximized()
	env.DoubleClick(br.Origin.X+br.Size.Width/2, br.Origin.Y+br.Size.Height/2)
	if env.Maximized() == before {
		t.Fatal("expected double-click on titlebar to toggle maximize")
	}
	if env.DragCount() != 1 {
		t.Fatalf("DragCount = %d, want 1 (double-click must drag once, then toggle)", env.DragCount())
	}
}

func TestTitleBarMacOSControlsOnLeft(t *testing.T) {
	env := gfxtest.New(t, 480, 320)
	env.SetControlsOnLeft(true)
	env.SetSafeInset(geom.Edges{Top: 28, Left: 70})

	App := kitex.FC("TitleBarMacApp", func(kitex.NoProps) kitex.Node {
		return gfx.View(gfx.ViewProps{Style: style.S().Width(style.Px(480)).Height(style.Px(320))},
			gfx.TitleBar.Props(gfx.TitleBarProps{
				ID:    "tbmac",
				Title: "Mac App",
			}),
		)
	})
	env.Render(App())

	// macOS caption buttons must be omitted automatically.
	if env.GetNodeByID("tbmac-minimize") != nil ||
		env.GetNodeByID("tbmac-maximize") != nil ||
		env.GetNodeByID("tbmac-close") != nil {
		t.Fatal("expected caption buttons hidden when ControlsOnLeft is true")
	}

	// The titlebar height honors the safe top inset.
	bar := env.GetNodeByID("tbmac")
	br := rectOf(t, bar)
	if br.Size.Height < 28 {
		t.Fatalf("titlebar height = %v, want >= SafeInset.Top (28)", br.Size.Height)
	}

	// Leading content clears the traffic lights.
	App2 := kitex.FC("TitleBarMacLeadingApp", func(kitex.NoProps) kitex.Node {
		return gfx.View(gfx.ViewProps{Style: style.S().Width(style.Px(480)).Height(style.Px(320))},
			gfx.TitleBar.Props(gfx.TitleBarProps{
				ID:      "tbmac2",
				Title:   "Mac App",
				Leading: gfx.MenuButton.Props(gfx.MenuButtonProps{ID: "tbmac-menu"}),
			}),
		)
	})
	env.Render(App2())
	menuBtn := env.GetNodeByID("tbmac-menu")
	if menuBtn == nil {
		t.Fatal("expected leading MenuButton to render")
	}
	mr := rectOf(t, menuBtn)
	if mr.Origin.X < 70 {
		t.Fatalf("leading content X = %v, want >= SafeInset.Left (70) so it clears traffic lights", mr.Origin.X)
	}
}

func TestTitleBarCenterIsHorizontallyCentered(t *testing.T) {
	macosEnv := func() *gfxtest.Environment {
		env := gfxtest.New(t, 480, 320)
		env.SetControlsOnLeft(true)
		env.SetSafeInset(geom.Edges{Top: 38, Left: 78})
		return env
	}

	// Leading MenuButton without any Trailing content: the center title must
	// still sit at the titlebar's horizontal midpoint.
	Env1 := macosEnv()
	App1 := kitex.FC("TitleBarCenterApp", func(kitex.NoProps) kitex.Node {
		return gfx.View(gfx.ViewProps{Style: style.S().Width(style.Px(480)).Height(style.Px(320))},
			gfx.TitleBar.Props(gfx.TitleBarProps{
				ID:      "tbc1",
				Title:   "Centered Title",
				Leading: gfx.MenuButton.Props(gfx.MenuButtonProps{ID: "tbc1-menu"}),
			}),
		)
	})
	Env1.Render(App1())
	bar1 := rectOf(t, Env1.GetNodeByID("tbc1"))
	title1 := rectOf(t, Env1.GetNodeByID("tbc1-title"))
	menu1 := rectOf(t, Env1.GetNodeByID("tbc1-menu"))
	if d := absF((title1.Origin.X + title1.Size.Width/2) - (bar1.Origin.X + bar1.Size.Width/2)); d > 2 {
		t.Fatalf("title midpoint off-center by %v (title=%+v bar=%+v), want <= 2px", d, title1, bar1)
	}
	if menu1.Origin.X < 78 {
		t.Fatalf("leading MenuButton X = %v, want >= SafeInset.Left (78)", menu1.Origin.X)
	}

	// A wide Trailing pill must not drag the centered title off-axis.
	Env2 := macosEnv()
	App2 := kitex.FC("TitleBarCenterTrailingApp", func(kitex.NoProps) kitex.Node {
		return gfx.View(gfx.ViewProps{Style: style.S().Width(style.Px(480)).Height(style.Px(320))},
			gfx.TitleBar.Props(gfx.TitleBarProps{
				ID:      "tbc2",
				Title:   "Centered Title",
				Leading: gfx.MenuButton.Props(gfx.MenuButtonProps{ID: "tbc2-menu"}),
				Trailing: gfx.View(gfx.ViewProps{
					Style: style.S().
						Width(style.Px(180)).
						Height(style.Px(22)).
						Background(style.Hex("#888888")),
				}),
			}),
		)
	})
	Env2.Render(App2())
	bar2 := rectOf(t, Env2.GetNodeByID("tbc2"))
	title2 := rectOf(t, Env2.GetNodeByID("tbc2-title"))
	menu2 := rectOf(t, Env2.GetNodeByID("tbc2-menu"))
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

func clickWC(t *testing.T, env *gfxtest.Environment, id string) {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r := rectOf(t, el)
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
}

func TestMenuButtonOpensMenuAndInvokesActions(t *testing.T) {
	env := gfxtest.New(t, 400, 300)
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
		return gfx.View(gfx.ViewProps{Style: style.S().Width(style.Px(400)).Height(style.Px(300))},
			gfx.MenuButton.Props(gfx.MenuButtonProps{ID: "mb", Menu: m}),
		)
	})
	env.Render(App())

	// Clicking the hamburger opens the in-viewport overlay menu.
	clickWC(t, env, "mb")
	openItem := env.GetNodeByID("kite-menu-item-mb-open")
	if openItem == nil {
		t.Fatal("expected MenuButton dropdown item 'mb-open' after clicking hamburger")
	}

	// Clicking the item invokes its action and closes the menu.
	ir := rectOf(t, openItem)
	env.Click(ir.Origin.X+ir.Size.Width/2, ir.Origin.Y+ir.Size.Height/2)
	if actionHits != 1 {
		t.Fatalf("actionHits = %d, want 1", actionHits)
	}
	if env.GetNodeByID("kite-menu-item-mb-open") != nil {
		t.Fatal("expected dropdown to close after clicking item")
	}

	// Reopen and navigate into the submenu.
	clickWC(t, env, "mb")
	subRow := env.GetNodeByID("kite-menu-item-mb-more")
	if subRow == nil {
		t.Fatalf("expected submenu row 'mb-more' after reopening")
	}
	srr := rectOf(t, subRow)
	// Hovering the submenu row cascades the child menu open (matching the
	// MenuBar interaction model).
	env.MoveTo(srr.Origin.X+srr.Size.Width/2, srr.Origin.Y+srr.Size.Height/2)
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		if env.GetNodeByID("kite-menu-item-mb-sub") != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
		env.Flush()
	}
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
	lr := rectOf(t, leaf)
	env.Click(lr.Origin.X+lr.Size.Width/2, lr.Origin.Y+lr.Size.Height/2)
	if subHits != 1 {
		t.Fatalf("subHits = %d, want 1", subHits)
	}
	if env.GetNodeByID("kite-menu-item-mb-open") != nil {
		t.Fatal("expected menu closed after clicking submenu leaf")
	}

	// Clicking the hamburger again dismisses the menu.
	clickWC(t, env, "mb")
	clickWC(t, env, "mb")
	if env.GetNodeByID("kite-menu-item-mb-open") != nil {
		t.Fatal("expected menu dismissed after clicking hamburger twice")
	}
}

func TestClosedMenuComponentsDoNotSwallowEscape(t *testing.T) {
	env := gfxtest.New(t, 400, 300)

	var escapeHits int
	var escapePrevented bool
	doc := env.Engine.Document()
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
		return gfx.View(gfx.ViewProps{Style: style.S().Width(style.Px(400)).Height(style.Px(300))},
			gfx.MenuButton.Props(gfx.MenuButtonProps{ID: "esc-btn", Menu: m}),
		)
	})
	env.Render(App())

	// Closed MenuButton: Escape must pass through untouched.
	env.Engine.SendKey(key.Key{Code: 0x1b}) // Escape
	env.Flush()
	if escapeHits != 1 {
		t.Fatalf("escapeHits = %d, want 1: closed MenuButton must not swallow Escape", escapeHits)
	}
	if escapePrevented {
		t.Fatal("expected Escape not to be DefaultPrevented by a closed MenuButton")
	}

	// While the menu is open, Escape closes it and is consumed.
	clickWC(t, env, "esc-btn")
	if env.GetNodeByID("kite-menu-item-esc-item") == nil {
		t.Fatal("expected dropdown to open")
	}
	escapeHits = 0
	env.Engine.SendKey(key.Key{Code: 0x1b})
	env.Flush()
	if escapeHits != 0 {
		t.Fatalf("escapeHits = %d, want 0: open MenuButton must consume Escape", escapeHits)
	}
	if env.GetNodeByID("kite-menu-item-esc-item") != nil {
		t.Fatal("expected Escape to close the open dropdown")
	}

	// After closing, Escape passes through again.
	escapePrevented = false
	env.Engine.SendKey(key.Key{Code: 0x1b})
	env.Flush()
	if escapeHits != 1 {
		t.Fatalf("escapeHits = %d, want 1 after menu closed", escapeHits)
	}
	if escapePrevented {
		t.Fatal("expected Escape not to be DefaultPrevented after the menu closed")
	}
}

func TestUseWindowControlsRuntimeSetTitleBarStyle(t *testing.T) {
	env := gfxtest.New(t, 400, 300)

	App := kitex.FC("TitleBarStyleApp", func(kitex.NoProps) kitex.Node {
		win := gfx.UseWindow()
		custom := gfx.UseWindowState(func(s gfx.WindowState) bool {
			return s.TitleBar == gfx.TitleBarCustom
		})
		label := boolLabel("CustomTitleBar", custom)
		return gfx.View(gfx.ViewProps{ID: "tb-root", Style: style.S().Padding(10)},
			gfx.View(gfx.ViewProps{ID: "tb-custom-label", Style: style.S()}, kitex.Text(label)),
			gfx.Button(gfx.ButtonProps{
				ID: "tb-to-custom",
				OnPress: func() {
					win.SetTitleBarStyle(gfx.TitleBarCustom)
				},
			}, kitex.Text("custom")),
			gfx.Button(gfx.ButtonProps{
				ID: "tb-to-native",
				OnPress: func() {
					win.SetTitleBarStyle(gfx.TitleBarNative)
				},
			}, kitex.Text("native")),
		)
	})
	env.Render(App())

	expectTB := func(id, want string) {
		t.Helper()
		gfxtest.Expect(t, env.GetNodeByID(id)).ToHaveTextContent(want)
	}
	expectTB("tb-custom-label", "CustomTitleBar: false")
	if env.CustomTitleBar() {
		t.Fatal("expected simulated window to start with native chrome")
	}

	clickTB := func(id string) {
		t.Helper()
		el := env.GetNodeByID(id)
		if el == nil {
			t.Fatalf("missing element %q", id)
		}
		r := rectOf(t, el)
		env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
	}

	clickTB("tb-to-custom")
	if !env.CustomTitleBar() {
		t.Fatal("expected CustomTitleBar() = true after switching to custom chrome")
	}
	expectTB("tb-custom-label", "CustomTitleBar: true")

	clickTB("tb-to-native")
	if env.CustomTitleBar() {
		t.Fatal("expected CustomTitleBar() = false after switching back to native chrome")
	}
	expectTB("tb-custom-label", "CustomTitleBar: false")
}
