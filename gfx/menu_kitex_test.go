package gfx_test

import (
	"context"
	"fmt"
	"image"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/kitex"
)

func TestOverlayContextMenuClickKeyboardSubmenuAndDismiss(t *testing.T) {
	env := gfxtest.New(t, 500, 400)
	env.Render(gfx.View(gfx.ViewProps{ID: "root", Style: style.S().Width(style.Px(500)).Height(style.Px(400))}))

	var copyHits, disabledHits, subHits int
	ic := image.NewRGBA(image.Rect(0, 0, 12, 12))
	ctxMenu := menu.New(
		menu.Item{
			ID:       "copy",
			Label:    "Copy",
			Icon:     menu.ImageIcon(ic),
			Checked:  true,
			Shortcut: "primary+c",
			OnClick:  func() { copyHits++ },
		},
		menu.Separator(),
		menu.Item{
			ID:       "off",
			Label:    "Disabled Item",
			Disabled: true,
			OnClick:  func() { disabledHits++ },
		},
		menu.Submenu("More",
			menu.Item{ID: "sub1", Label: "Sub Action", OnClick: func() { subHits++ }},
		),
	)

	env.ShowContextMenu(ctxMenu, 20, 20)
	if _, _, open := env.ContextMenu(); !open {
		t.Fatal("expected context menu open")
	}

	popup := env.GetNodeByID("kite-menu")
	if popup == nil {
		t.Fatal("expected kite-menu overlay element")
	}

	copyBtn := env.GetNodeByID("kite-menu-item-copy")
	if copyBtn == nil {
		t.Fatal("expected kite-menu-item-copy")
	}
	// Verify checkmark attribute/icon, label, and formatted shortcut are rendered inside copyBtn.
	wantShortcut := menu.FormatShortcut("primary+c", runtime.GOOS)
	txt := copyBtn.TextContent()
	if !strings.Contains(txt, "Copy") || !strings.Contains(txt, wantShortcut) {
		t.Fatalf("copy button text = %q, expected Copy and %q", txt, wantShortcut)
	}

	// Verify ImageElement was created for checkmark and item icon.
	if !hasElementTag(copyBtn, "image") {
		t.Fatal("expected image element inside menu item with icon")
	}

	// Clicking disabled item does not trigger or close.
	offBtn := env.GetNodeByID("kite-menu-item-off")
	gfxtest.Expect(t, offBtn).ToBeDisabled(true)
	if rect, ok := offBtn.(interface{ GetBoundingClientRect() (geom.Rect, bool) }); ok {
		r, found := rect.GetBoundingClientRect()
		if !found {
			t.Fatal("missing bounds for disabled item")
		}
		env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
	}
	if disabledHits != 0 {
		t.Fatal("disabled item should not fire OnClick")
	}
	if _, _, open := env.ContextMenu(); !open {
		t.Fatal("clicking disabled item should not close menu")
	}

	// Click Copy item -> invokes OnClick and closes overlay.
	if r, ok := copyBtn.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect(); ok {
		env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
	}
	if copyHits != 1 {
		t.Fatalf("copyHits = %d, want 1", copyHits)
	}
	if _, _, open := env.ContextMenu(); open {
		t.Fatal("expected context menu to close after clicking item")
	}

	// Keyboard navigation: Down -> skips disabled -> More submenu -> Right -> Enter.
	env.ShowContextMenu(ctxMenu, 20, 20)
	env.Play("<Down>", "<Right>", "<Enter>")
	if subHits != 1 {
		t.Fatalf("subHits = %d, want 1 via keyboard submenu navigation", subHits)
	}
	if _, _, open := env.ContextMenu(); open {
		t.Fatal("expected context menu to close after submenu Enter")
	}

	// Escape closes menu.
	env.ShowContextMenu(ctxMenu, 20, 20)
	env.Play("<Esc>")
	if _, _, open := env.ContextMenu(); open {
		t.Fatal("expected Escape to close context menu")
	}

	// Click outside closes menu.
	env.ShowContextMenu(ctxMenu, 20, 20)
	env.Click(450, 350)
	if _, _, open := env.ContextMenu(); open {
		t.Fatal("expected click outside to close context menu")
	}
}

func TestDeclarativeMenuBarComponent(t *testing.T) {
	env := gfxtest.New(t, 400, 300)
	var hits int
	m := menu.New(
		menu.Item{
			ID:    "file",
			Label: "File",
			Submenu: menu.New(
				menu.Item{ID: "open", Label: "Open", Shortcut: "primary+o", OnClick: func() { hits++ }},
			),
		},
	)

	App := kitex.FC("MenuBarApp", func(kitex.NoProps) kitex.Node {
		return gfx.View(
			gfx.ViewProps{Style: style.S().Width(style.Px(400)).Height(style.Px(300))},
			gfx.MenuBar.Props(gfx.MenuBarProps{ID: "main-bar", Menu: m}),
		)
	})
	env.Render(App())

	fileBtn := env.GetNodeByID("kite-menubar-item-file")
	if fileBtn == nil {
		t.Fatal("expected top-level menu bar button")
	}
	r, ok := fileBtn.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for File button")
	}
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)

	openItem := env.GetNodeByID("kite-menu-item-open")
	if openItem == nil {
		t.Fatal("expected File dropdown item 'open' to render in overlay")
	}
	ir, ok := openItem.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for Open dropdown item")
	}
	env.Click(ir.Origin.X+ir.Size.Width/2, ir.Origin.Y+ir.Size.Height/2)
	if hits != 1 {
		t.Fatalf("hits = %d, want 1", hits)
	}
	if env.GetNodeByID("kite-menu-item-open") != nil {
		t.Fatal("expected dropdown to close after clicking item")
	}
}

func TestMenuBarSubmenusAlignmentAndBarClearance(t *testing.T) {
	env := gfxtest.New(t, 500, 360)
	var subHits int
	m := menu.New(
		menu.Item{
			ID:    "actions",
			Label: "Actions",
			Submenu: menu.New(
				menu.Item{ID: "checked-item", Label: "Checked", Checked: true, Shortcut: "primary+r"},
				menu.Item{ID: "unchecked-item", Label: "Unchecked", Shortcut: "primary+shift+c"},
				menu.Item{ID: "long-item", Label: "Experimental Feature (Disabled)"},
				menu.Item{
					ID:    "badge-sub",
					Label: "Badge",
					Submenu: menu.New(
						menu.Item{ID: "badge-active", Label: "Active", OnClick: func() { subHits++ }},
					),
				},
			),
		},
	)

	App := kitex.FC("MenuBarSubApp", func(kitex.NoProps) kitex.Node {
		return gfx.View(
			gfx.ViewProps{Style: style.S().Width(style.Px(500)).Height(style.Px(360))},
			gfx.MenuBar.Props(gfx.MenuBarProps{ID: "main-bar", Menu: m}),
		)
	})
	env.Render(App())

	bar := env.GetNodeByID("main-bar")
	br, ok := bar.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for main-bar")
	}
	actBtn := env.GetNodeByID("kite-menubar-item-actions")
	ar, ok := actBtn.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for Actions button")
	}
	env.Click(ar.Origin.X+ar.Size.Width/2, ar.Origin.Y+ar.Size.Height/2)

	checkedEl := env.GetNodeByID("kite-menu-item-checked-item")
	uncheckedEl := env.GetNodeByID("kite-menu-item-unchecked-item")
	if checkedEl == nil || uncheckedEl == nil {
		t.Fatal("expected dropdown items to render")
	}
	cr, _ := checkedEl.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	// Dropdown row must sit below the bottom edge of the menu bar (not overlap its border).
	if cr.Origin.Y < br.Origin.Y+br.Size.Height {
		t.Fatalf("dropdown item top (%v) overlaps menu bar bottom (%v)", cr.Origin.Y, br.Origin.Y+br.Size.Height)
	}

	// Labels of checked and unchecked items must align horizontally at the same X.
	checkedLabel := checkedEl.FirstChild().LastChild()
	uncheckedLabel := uncheckedEl.FirstChild().LastChild()
	clr, ok1 := checkedLabel.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	ulr, ok2 := uncheckedLabel.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !ok1 || !ok2 {
		t.Fatal("missing bounds for dropdown labels")
	}
	if clr.Origin.X != ulr.Origin.X {
		t.Fatalf("checked label X (%v) != unchecked label X (%v)", clr.Origin.X, ulr.Origin.X)
	}

	// Shortcuts must align in their own dedicated right column, and long titles
	// without shortcuts must end cleanly before the shortcut column starts.
	checkedShortcut := checkedEl.LastChild()
	uncheckedShortcut := uncheckedEl.LastChild()
	csr, okS1 := checkedShortcut.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	usr, okS2 := uncheckedShortcut.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !okS1 || !okS2 {
		t.Fatal("missing bounds for shortcut columns")
	}
	if csr.Origin.X != usr.Origin.X {
		t.Fatalf("shortcut column X mismatch: %v != %v", csr.Origin.X, usr.Origin.X)
	}
	longEl := env.GetNodeByID("kite-menu-item-long-item")
	if longEl == nil {
		t.Fatal("expected long-item")
	}
	longLabel := longEl.FirstChild().LastChild()
	llr, okL := longLabel.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !okL {
		t.Fatal("missing bounds for long label")
	}
	if llr.Origin.X+llr.Size.Width > csr.Origin.X {
		t.Fatalf("long label right (%v) intrudes into shortcut column (%v)", llr.Origin.X+llr.Size.Width, csr.Origin.X)
	}

	// Opening nested submenu and clicking leaf item invokes its action and closes the bar.
	subBtn := env.GetNodeByID("kite-menu-item-badge-sub")
	if subBtn == nil {
		t.Fatal("expected nested submenu item 'badge-sub'")
	}
	sr, _ := subBtn.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	env.Click(sr.Origin.X+sr.Size.Width/2, sr.Origin.Y+sr.Size.Height/2)

	leaf := env.GetNodeByID("kite-menu-item-badge-active")
	if leaf == nil {
		t.Fatal("expected nested submenu leaf 'badge-active' to open")
	}
	lr, _ := leaf.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	env.Click(lr.Origin.X+lr.Size.Width/2, lr.Origin.Y+lr.Size.Height/2)
	if subHits != 1 {
		t.Fatalf("subHits = %d, want 1", subHits)
	}
	if env.GetNodeByID("kite-menu-item-badge-active") != nil {
		t.Fatal("expected nested submenu to close after clicking leaf item")
	}
}

func TestManagedContextMenuSkipsNativeContextMenu(t *testing.T) {
	pApp := newMockPlatformApp()
	pApp.hasAppMenuHost = true
	app := newMockApp(t, gfx.AppConfig{}, pApp)

	initialMenu := menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"}))
	win := app.TestWindow(gfx.WindowConfig{
		Title:       "CustomContextMenus",
		Width:       500,
		Height:      360,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
		AppMenu:     initialMenu,
	})

	pApp.hostOn(testHost(win))

	done := make(chan error, 1)
	go func() {
		done <- app.Run(context.Background())
	}()

	waitUntil(t, func() bool {
		pApp.mu.Lock()
		defer pApp.mu.Unlock()
		return len(pApp.windows) == 1
	}, "custom-context-menu window to open")

	pApp.mu.Lock()
	mw := pApp.windows[0]
	mw.mu.Lock()
	mw.nativeCtxMenu = true
	openedWithAppMenu := mw.opts.AppMenu != nil
	mw.mu.Unlock()
	pApp.mu.Unlock()

	// A managed context menu must NEVER suppress AppMenu hosting or WindowOptions.AppMenu.
	if !openedWithAppMenu {
		t.Fatal("expected a managed context menu to still pass WindowOptions.AppMenu to native window")
	}
	inspect := func(check func(*host.Window) bool) bool {
		answer := make(chan bool, 1)
		win.Post(func() { answer <- check(testHost(win)) })
		return <-answer
	}
	if win.State().AppMenu != gfx.PresentNative || !inspect(host.AppMenuHosted) {
		t.Fatal("expected the app menu to stay OS-hosted under a managed context menu")
	}

	// Updating AppMenu still pushes to the native AppMenuTarget even under a managed context menu.
	pApp.post(func() {
		win.SetAppMenu(menu.New(menu.Submenu("Edit", menu.Item{ID: "copy", Label: "Copy"})))
	})
	waitUntil(t, func() bool {
		mw.mu.Lock()
		defer mw.mu.Unlock()
		_, ok := mw.appMenu.FindByID("copy")
		return ok
	}, "native AppMenuTarget updated under a managed context menu")
	if !inspect(func(e *host.Window) bool {
		_, ok := e.AppMenu().FindByID("copy")
		return ok
	}) {
		t.Fatal("expected engine AppMenu to retain items")
	}

	// Context menu must bypass native ContextMenuTarget and open Kite's overlay instead.
	var clicked atomic.Int32
	ctxMenu := menu.New(menu.Item{ID: "act", Label: "Custom Action", OnClick: func() { clicked.Add(1) }})
	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool {
		return inspect(func(e *host.Window) bool {
			_, _, open := host.ContextMenu(e)
			return open
		})
	}, "Kite overlay context menu to open")

	if got := mw.ctxMenuCalls.Load(); got != 0 {
		t.Fatalf("native ContextMenuTarget calls = %d, want 0 under a managed context menu", got)
	}
	triggered := make(chan bool, 1)
	pApp.post(func() {
		triggered <- testHost(win).TriggerMenu("act")
	})
	if !<-triggered {
		t.Fatal("expected TriggerMenu(act) to succeed on overlay context menu")
	}
	waitUntil(t, func() bool { return clicked.Load() == 1 }, "overlay context menu callback")

	// Switching live to PresentNative restores native ContextMenuTarget without clearing
	// AppMenu. Native rather than Auto: Auto follows the host OS's Traits, and only
	// macOS prefers native context menus, so Auto stays Managed on Linux and Windows.
	pApp.post(func() {
		win.SetContextMenuPresentation(gfx.PresentNative)
	})
	waitUntil(t, func() bool {
		return win.Config().ContextMenu.Presentation == gfx.PresentNative
	}, "context menu presentation updated to Native")
	flushMacros(t, win)

	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool { return mw.ctxMenuCalls.Load() == 1 }, "native ContextMenuTarget invoked after switch")
	mw.mu.Lock()
	_, appMenuStillPopulated := mw.appMenu.FindByID("copy")
	mw.mu.Unlock()
	if !appMenuStillPopulated || win.State().AppMenu != gfx.PresentNative {
		t.Fatal("expected AppMenu hosting to remain intact after SetContextMenuPresentation")
	}

	// Switching live back to PresentManaged still keeps AppMenu hosted while bypassing native ContextMenuTarget.
	pApp.post(func() {
		win.SetContextMenuPresentation(gfx.PresentManaged)
	})
	waitUntil(t, func() bool {
		return win.Config().ContextMenu.Presentation == gfx.PresentManaged
	}, "context menu presentation updated back to Managed")
	flushMacros(t, win)
	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool {
		return inspect(func(e *host.Window) bool {
			_, _, open := host.ContextMenu(e)
			return open
		})
	}, "overlay context menu reopened after switching back to Custom")
	if got := mw.ctxMenuCalls.Load(); got != 1 {
		t.Fatalf("native ContextMenuTarget calls = %d, want 1 after switching back to Custom", got)
	}
	if win.State().AppMenu != gfx.PresentNative {
		t.Fatal("expected the app menu to stay OS-hosted after switching back to PresentManaged")
	}

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
}

func TestInWindowMenuBarDropdownsWorkUnderPresentAuto(t *testing.T) {
	baseApp := newMockPlatformApp()
	pApp := &mockScreenCoordsApp{
		mockPlatformApp: baseApp,
		origin:          geom.Point{X: 100, Y: 80},
	}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentAuto},
	})

	baseApp.hostOn(testHost(win))

	done := make(chan error, 1)
	go func() {
		done <- app.Run(context.Background())
	}()
	<-baseApp.ready

	barMenu := menu.New(
		menu.Item{ID: "file", Label: "File", Submenu: menu.New(menu.Item{ID: "mb-new", Label: "New"})},
	)
	var mounted atomic.Bool
	pApp.post(func() {
		gfx.CreateRoot(win.Body()).Render(gfx.MenuBar.Props(gfx.MenuBarProps{
			ID:   "auto-bar",
			Menu: barMenu,
		}))
		testHost(win).Flush()
		mounted.Store(testHost(win).Document().GetElementByID("kite-menubar-item-file") != nil)
	})
	waitUntil(t, mounted.Load, "MenuBar mounted")

	pApp.post(func() {
		fileBtn := testHost(win).Document().GetElementByID("kite-menubar-item-file")
		r, ok := fileBtn.GetBoundingClientRect()
		if !ok {
			return
		}
		cx, cy := r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2
		testHost(win).SendMouse(cx, cy, event.ButtonLeft, false, false)
	})
	waitUntil(t, func() bool {
		baseApp.mu.Lock()
		defer baseApp.mu.Unlock()
		return len(baseApp.windows) == 2 && baseApp.windows[1].Visible()
	}, "in-window MenuBar floating dropdown to open under PresentAuto")

	baseApp.mu.Lock()
	popupWin := baseApp.windows[1]
	baseApp.mu.Unlock()
	if popupWin.opts.Backdrop != gfx.BackdropPanel {
		t.Fatalf("floating MenuBar dropdown backdrop = %v, want BackdropPanel", popupWin.opts.Backdrop)
	}

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
}

func barMenu() menu.Menu {
	return menu.New(
		menu.Item{
			ID: "file", Label: "&File", Kind: menu.KindSubmenu,
			Submenu: menu.New(menu.Item{ID: "open", Label: "Open"}),
		},
		menu.Item{
			ID: "edit", Label: "&Edit", Kind: menu.KindSubmenu,
			Submenu: menu.New(menu.Item{ID: "copy", Label: "Copy"}),
		},
	)
}

func newBarEnv(t *testing.T, altKeys bool) *gfxtest.Environment {
	t.Helper()
	env := gfxtest.New(t, 500, 300,
		gfxtest.WithAppMenu(barMenu()),
		gfxtest.WithConfig(func(c *offscreen.Config) {
			c.Traits = backend.Traits{ShortcutOS: "linux", MenuBarAltKeys: altKeys}
		}),
	)
	env.Render(gfx.View(gfx.ViewProps{},
		gfx.Button(gfx.ButtonProps{ID: "prev"}, kitex.Text("prev")),
		gfx.AppMenu.Props(gfx.AppMenuProps{}),
	))
	env.GetNodeByID("prev").Focus()
	env.Flush()
	return env
}

func sendKey(env *gfxtest.Environment, k key.Key) {
	env.Window.SendKey(k)
	env.Flush()
}

func focusedID(env *gfxtest.Environment) string {
	if el := env.Window.Document().CurrentFocus(); el != nil {
		return el.ID()
	}
	return ""
}

func clickID(t *testing.T, env *gfxtest.Environment, id string) {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("element %q has no bounds", id)
	}
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
}

func TestAutoFormPicksBarAtTopLevelAndButtonInTitleBar(t *testing.T) {
	env := gfxtest.New(t, 500, 300, gfxtest.WithAppMenu(barMenu()))
	env.SetAppMenuHosted(false)
	env.Render(gfx.AppMenu.Props(gfx.AppMenuProps{}))
	if env.GetNodeByID("kite-menubar") == nil || env.GetNodeByID("kite-menubutton") != nil {
		t.Fatal("expected a bar and no button at the top level")
	}

	env.SetTitleBar(gfx.TitleBarConfig{Area: gfx.TitleBarAreaOverlay})
	env.Render(gfx.TitleBar.Props(gfx.TitleBarProps{
		Leading: gfx.AppMenu.Props(gfx.AppMenuProps{}),
	}))
	if env.GetNodeByID("kite-menubutton") == nil || env.GetNodeByID("kite-menubar") != nil {
		t.Fatal("expected a button and no bar inside a titlebar")
	}
}

func TestExplicitFormsIgnoreTitleBar(t *testing.T) {
	env := gfxtest.New(t, 500, 300, gfxtest.WithAppMenu(barMenu()))
	env.SetAppMenuHosted(false)
	env.Render(gfx.AppMenu.Props(gfx.AppMenuProps{Form: chrome.ButtonForm{Label: "Menu"}}))
	if env.GetNodeByID("kite-menubutton") == nil {
		t.Fatal("expected ButtonForm to render a button at the top level")
	}
}

func TestAppMenuSlotRendersNothingWhenNative(t *testing.T) {
	env := gfxtest.New(t, 500, 300, gfxtest.WithAppMenu(barMenu()))
	env.SetAppMenuHosted(true)
	env.Render(gfx.AppMenu.Props(gfx.AppMenuProps{}))
	if env.GetNodeByID("kite-menubar") != nil {
		t.Fatal("expected no bar while the OS shows the menu")
	}
}

func TestMenuBarKeyboard(t *testing.T) {
	env := newBarEnv(t, true)

	sendKey(env, key.Key{Code: key.KeyF10})
	if got := focusedID(env); got != "kite-menubar-item-file" {
		t.Fatalf("F10 focused %q, want the first entry", got)
	}
	sendKey(env, key.Key{Code: key.KeyRight})
	if got := focusedID(env); got != "kite-menubar-item-edit" {
		t.Fatalf("Right focused %q, want the second entry", got)
	}
	sendKey(env, key.Key{Code: key.KeyDown})
	if env.GetNodeByID("kite-menu-item-copy") == nil {
		t.Fatal("Down did not open the focused entry's menu")
	}
	sendKey(env, key.Key{Code: key.KeyLeft})
	hasOpen := env.GetNodeByID("kite-menu-item-open") != nil
	hasCopy := env.GetNodeByID("kite-menu-item-copy") != nil
	if !hasOpen || hasCopy {
		t.Fatal("Left in an open menu did not move to the previous menu")
	}
	sendKey(env, key.Key{Code: key.KeyRight})
	if env.GetNodeByID("kite-menu-item-copy") == nil {
		t.Fatal("Right in an open menu did not move to the next menu")
	}
	sendKey(env, key.Key{Code: key.KeyEscape})
	if menuOpen(env) {
		t.Fatal("Escape did not close the open menu")
	}
}

func TestMenuBarEscapeReturnsFocus(t *testing.T) {
	env := newBarEnv(t, true)
	sendKey(env, key.Key{Code: key.KeyF10})
	if focusedID(env) != "kite-menubar-item-file" {
		t.Fatalf("F10 focused %q", focusedID(env))
	}
	sendKey(env, key.Key{Code: key.KeyEscape})
	if got := focusedID(env); got != "prev" {
		t.Fatalf("Escape focused %q, want focus returned to prev", got)
	}
}

func TestMenuBarAccessKeyAndHoverSwitch(t *testing.T) {
	env := newBarEnv(t, true)
	sendKey(env, key.Key{Code: 'f', Text: "f", Mod: key.ModAlt})
	if env.GetNodeByID("kite-menu-item-open") == nil {
		t.Fatal("Alt+F did not open the &File menu")
	}
	edit := env.GetNodeByID("kite-menubar-item-edit")
	r, _ := edit.GetBoundingClientRect()
	env.MoveTo(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
	if env.GetNodeByID("kite-menu-item-copy") == nil {
		t.Fatal("hovering another entry while a menu is open did not switch menus")
	}
}

func TestMenuBarKeysOffWithoutTrait(t *testing.T) {
	env := newBarEnv(t, false)
	sendKey(env, key.Key{Code: key.KeyF10})
	if focusedID(env) != "prev" {
		t.Fatal("F10 moved focus although the trait is off")
	}
	sendKey(env, key.Key{Code: 'f', Text: "f", Mod: key.ModAlt})
	if menuOpen(env) {
		t.Fatal("Alt+F opened a menu although the trait is off")
	}
}

func TestMenuBarAndButtonClickAgainToClose(t *testing.T) {
	env := newBarEnv(t, false)
	clickID(t, env, "kite-menubar-item-file")
	if !menuOpen(env) {
		t.Fatal("click did not open the bar menu")
	}
	clickID(t, env, "kite-menubar-item-file")
	if menuOpen(env) {
		t.Fatal("clicking the entry again did not close its menu")
	}

	fileMenu := barMenu().Items[0].Submenu
	env.Render(gfx.MenuButton.Props(gfx.MenuButtonProps{ID: "btn", Menu: fileMenu}))
	clickID(t, env, "btn")
	if !menuOpen(env) {
		t.Fatal("click did not open the button menu")
	}
	clickID(t, env, "btn")
	if menuOpen(env) {
		t.Fatal("clicking the button again did not close its menu")
	}
}

func TestMenuTriggerIsOpenForOverlays(t *testing.T) {
	env := gfxtest.New(t, 300, 200)
	size := style.S().Width(style.Px(80)).Height(style.Px(30))
	el := element.NewView(env.Window.Document()).Style(size)
	env.Window.Body().AppendChild(el)
	env.Flush()
	items := menu.New(menu.Item{ID: "x", Label: "X"})
	trig := chrome.NewMenuTrigger(el, items, chrome.MenuTriggerOptions{})
	if trig.IsOpen() {
		t.Fatal("IsOpen before opening")
	}
	trig.Open()
	env.Flush()
	if !trig.IsOpen() {
		t.Fatal("IsOpen false for an open overlay menu")
	}
	trig.Close()
	env.Flush()
	if trig.IsOpen() {
		t.Fatal("IsOpen true after Close")
	}
}

type brandBar struct{ chrome.DefaultMenuBarRenderer }

func (*brandBar) CreateBarItem(p chrome.MenuBarItemProps) dom.Element {
	b := element.NewButton(p.Env.Document)
	b.SetID("brand-item-" + p.Item.ID)
	b.AddChild(p.Label)
	return b
}

type brandKitexBar struct {
	gfx.DefaultKitexMenuBarRenderer
}

func (*brandKitexBar) BarItem(p chrome.MenuBarItemProps) kitex.Node {
	return gfx.View(gfx.ViewProps{ID: "kbrand-item-" + p.Item.ID}, kitex.Text(p.Label))
}

type brandButton struct {
	chrome.DefaultMenuButtonRenderer
}

func (*brandButton) CreateButton(p chrome.MenuButtonProps) dom.Element {
	b := element.NewButton(p.Env.Document)
	b.SetID("brand-button")
	return b
}

type brandKitexButton struct {
	gfx.DefaultKitexMenuButtonRenderer
}

func (*brandKitexButton) Button(chrome.MenuButtonProps) kitex.Node {
	return gfx.Button(gfx.ButtonProps{ID: "kbrand-button"}, kitex.Text("menu"))
}

func TestOverridingOnlyTheBarItemRestylesTheDefaultBar(t *testing.T) {
	for _, tc := range []struct {
		name string
		r    chrome.MenuBarRenderer
		id   string
	}{
		{"imperative", &brandBar{}, "brand-item-file"},
		{"kitex", gfx.KitexMenuBar(&brandKitexBar{}), "kbrand-item-file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, 500, 300)
			env.Render(gfx.MenuBar.Props(gfx.MenuBarProps{Menu: barMenu(), Renderer: tc.r}))
			if env.GetNodeByID("kite-menubar") == nil {
				t.Fatal("the default bar was not used")
			}
			if env.GetNodeByID(tc.id) == nil {
				t.Fatalf("the overridden bar item %q was not drawn", tc.id)
			}
			if env.GetNodeByID("kite-menubar-item-file") != nil {
				t.Fatal("the default bar item was drawn instead of the override")
			}
		})
	}
}

func TestOverridingOnlyTheButtonRestylesTheDefaultAppMenuButton(t *testing.T) {
	for _, tc := range []struct {
		name string
		r    chrome.MenuButtonRenderer
		id   string
	}{
		{"imperative", &brandButton{}, "brand-button"},
		{"kitex", gfx.KitexMenuButton(&brandKitexButton{}), "kbrand-button"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, 500, 300, gfxtest.WithAppMenu(barMenu()))
			env.SetAppMenuHosted(false)
			env.Render(gfx.AppMenu.Props(gfx.AppMenuProps{
				Form: chrome.ButtonForm{Renderer: tc.r},
			}))
			if env.GetNodeByID(tc.id) == nil {
				t.Fatalf("the overridden button %q was not drawn", tc.id)
			}
			if env.GetNodeByID("kite-menubutton") != nil {
				t.Fatal("the default button was drawn instead of the override")
			}
		})
	}
}

func appMenuWarnings(app *gfx.App) int {
	n := 0
	for _, w := range app.ResolvedConfig().Warnings {
		if w.Field == "AppMenu" {
			n++
		}
	}
	return n
}

func runManagedAppMenuWindow(t *testing.T) (*mockPlatformApp, *gfx.App, *gfx.WindowHandle) {
	t.Helper()
	pApp := newMockPlatformApp()
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	win := app.TestWindow(gfx.WindowConfig{
		Title:   "Managed",
		Width:   400,
		Height:  300,
		AppMenu: barMenu(),
	})

	pApp.hostOn(testHost(win))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("app did not stop")
		}
	})
	waitWindow(win)
	return pApp, app, win
}

func TestManagedAppMenuWithoutSlotWarnsOnce(t *testing.T) {
	_, app, win := runManagedAppMenuWindow(t)
	waitUntil(t, func() bool { return appMenuWarnings(app) == 1 }, "the missing slot warning")
	time.Sleep(400 * time.Millisecond)
	if n := appMenuWarnings(app); n != 1 {
		t.Fatalf("recorded %d AppMenu warnings, want exactly 1", n)
	}
	if win.State().AppMenu != gfx.PresentManaged {
		t.Fatalf("State().AppMenu = %v, want Managed", win.State().AppMenu)
	}
}

func TestManagedAppMenuWithSlotDoesNotWarn(t *testing.T) {
	pApp, app, win := runManagedAppMenuWindow(t)
	pApp.post(func() {
		gfx.CreateRoot(win.Body()).Render(gfx.AppMenu.Props(gfx.AppMenuProps{}))
		testHost(win).Flush()
	})
	time.Sleep(600 * time.Millisecond)
	if n := appMenuWarnings(app); n != 0 {
		t.Fatalf("recorded %d AppMenu warnings with a slot mounted, want 0", n)
	}
}

var zoneStyle = style.S().Width(style.Px(200)).Height(style.Px(80))

func contextTestMenu(subHits *int) menu.Menu {
	return menu.New(
		menu.Item{ID: "copy", Label: "Copy"},
		menu.Separator(),
		menu.Item{ID: "off", Label: "Off", Disabled: true},
		menu.Submenu("More",
			menu.Item{ID: "sub1", Label: "Sub", OnClick: func() { *subHits++ }},
		),
	)
}

func menuOpen(env *gfxtest.Environment) bool {
	_, _, open := env.ContextMenu()
	return open
}

func TestContextMenuKeyboardOpenNavigateAndDismiss(t *testing.T) {
	keys := []struct {
		name string
		k    key.Key
	}{
		{"shift+f10", key.Key{Code: key.KeyF10, Mod: key.ModShift}},
		{"menu key", key.Key{Code: key.KeyMenu}},
	}
	for _, tc := range keys {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, 500, 400)
			var subHits int
			env.Render(gfx.ContextMenu.Props(gfx.ContextMenuProps{
				ID:    "zone",
				Menu:  contextTestMenu(&subHits),
				Style: zoneStyle,
			}))
			env.GetNodeByID("zone").Focus()
			env.Flush()

			env.Window.SendKey(tc.k)
			env.Flush()
			if !menuOpen(env) {
				t.Fatalf("%s did not open the context menu", tc.name)
			}

			env.Play("<Down>", "<Right>")
			if env.GetNodeByID("kite-menu-1") == nil {
				t.Fatal("Right on the submenu row did not open the submenu level")
			}
			env.Play("<Esc>")
			if env.GetNodeByID("kite-menu-1") != nil {
				t.Fatal("Esc must close only the submenu level first")
			}
			if !menuOpen(env) {
				t.Fatal("root menu must stay open after closing the submenu")
			}

			env.Play("<Right>", "<Enter>")
			if subHits != 1 {
				t.Fatalf("submenu action hits = %d, want 1", subHits)
			}
			if menuOpen(env) {
				t.Fatal("activating an item must close the menu")
			}

			env.Window.SendKey(tc.k)
			env.Flush()
			env.Play("<Esc>")
			if menuOpen(env) {
				t.Fatal("Esc on the root level must close the menu")
			}

			env.Window.SendKey(tc.k)
			env.Flush()
			env.Click(450, 350)
			if menuOpen(env) {
				t.Fatal("a click outside must dismiss the menu")
			}
		})
	}
}

func TestContextMenuTypeAheadHighlightsMatchingRow(t *testing.T) {
	env := gfxtest.New(t, 500, 400)
	var hits int
	m := menu.New(
		menu.Item{ID: "alpha", Label: "Alpha"},
		menu.Item{ID: "beta", Label: "Beta", OnClick: func() { hits++ }},
	)
	env.Render(gfx.ContextMenu.Props(gfx.ContextMenuProps{
		ID: "zone", Menu: m, Style: zoneStyle,
	}))
	env.GetNodeByID("zone").Focus()
	env.Flush()
	env.Window.SendKey(key.Key{Code: key.KeyF10, Mod: key.ModShift})
	env.Flush()
	env.Play("b", "<Enter>")
	if hits != 1 {
		t.Fatalf("type-ahead + Enter hits = %d, want 1 for Beta", hits)
	}
}

type brandMenu struct{ chrome.DefaultMenuRenderer }

func (*brandMenu) CreateItem(p chrome.MenuItemProps) dom.Element {
	row := element.NewView(p.Env.Document)
	row.SetID("brand-" + p.Item.ID)
	row.AppendChild(element.NewText(p.Env.Document, p.Item.Label))
	return row
}

func TestOverridingOnlyCreateItemChangesRowsOfDefaultFace(t *testing.T) {
	env := gfxtest.New(t, 500, 400)
	var subHits int
	m := contextTestMenu(&subHits)
	zone := element.NewView(env.Window.Document())
	zone.SetID("zone")
	zone.SetStyle(zoneStyle)
	env.Window.Body().AppendChild(zone)
	env.Flush()
	detach := chrome.AttachContextMenu(zone, m, chrome.ContextMenuOptions{Renderer: &brandMenu{}})
	zone.Focus()
	env.Flush()

	env.Window.SendKey(key.Key{Code: key.KeyF10, Mod: key.ModShift})
	env.Flush()
	if !menuOpen(env) {
		t.Fatal("menu did not open")
	}
	if env.GetNodeByID("kite-menu") == nil {
		t.Fatal("the default face must still draw the level")
	}
	if env.GetNodeByID("brand-copy") == nil {
		t.Fatal("rows of the default face must come from the overridden CreateItem")
	}
	if env.GetNodeByID("kite-menu-item-copy") != nil {
		t.Fatal("the default row must not be drawn when CreateItem is overridden")
	}

	env.Play("<Down>", "<Right>")
	if env.GetNodeByID("brand-sub1") == nil {
		t.Fatal("submenu rows must use the overridden CreateItem as well")
	}
	env.Play("<Enter>")
	if subHits != 1 {
		t.Fatalf("custom rows must stay bound to activation, hits = %d", subHits)
	}

	detach()
	env.Window.SendKey(key.Key{Code: key.KeyF10, Mod: key.ModShift})
	env.Flush()
	if menuOpen(env) {
		t.Fatal("a detached trigger must not open the menu")
	}
}

type hookRowProps struct {
	ID    string
	Label string
	Hot   bool
}

var hookRow = kitex.FC("HookRow", func(p hookRowProps) kitex.Node {
	n, _ := kitex.UseState(7)
	return gfx.View(gfx.ViewProps{ID: "hook-" + p.ID},
		gfx.Text(gfx.TextProps{},
			kitex.Text(fmt.Sprintf("%s:%d:%t", p.Label, n(), p.Hot)),
		),
	)
})

type kitexBrand struct{ gfx.DefaultKitexMenuRenderer }

func (*kitexBrand) Item(p chrome.MenuItemProps) kitex.Node {
	return hookRow.Props(hookRowProps{
		ID:    p.Item.ID,
		Label: p.Item.Label,
		Hot:   p.State.Has(chrome.MenuItemHighlighted),
	})
}

func TestKitexRendererOverridingItemUsesHooksAndUpdates(t *testing.T) {
	env := gfxtest.New(t, 500, 400)
	var subHits int
	env.Render(gfx.ContextMenu.Props(gfx.ContextMenuProps{
		ID:       "zone",
		Menu:     contextTestMenu(&subHits),
		Renderer: gfx.KitexMenu(&kitexBrand{}),
		Style:    zoneStyle,
	}))
	env.GetNodeByID("zone").Focus()
	env.Flush()
	env.Window.SendKey(key.Key{Code: key.KeyF10, Mod: key.ModShift})
	env.Flush()

	row := env.GetNodeByID("hook-copy")
	if row == nil {
		t.Fatal("rows of the default Kitex face must come from the overridden Item")
	}
	if got := row.TextContent(); !strings.Contains(got, "Copy:7:true") {
		t.Fatalf("first row = %q, want hook state 7 and highlighted", got)
	}
	if env.GetNodeByID("kite-menu-item-copy") != nil {
		t.Fatal("the default row must not be drawn")
	}

	env.Play("<Down>")
	if got := env.GetNodeByID("hook-copy").TextContent(); !strings.Contains(got, "Copy:7:false") {
		t.Fatalf("first row after moving highlight = %q, want state kept, not highlighted", got)
	}
	if got := env.GetNodeByID("hook-sub1"); got != nil {
		t.Fatal("submenu rows must not exist before the submenu opens")
	}
	env.Play("<Right>")
	if env.GetNodeByID("hook-sub1") == nil {
		t.Fatal("submenu rows must be drawn by the same Kitex renderer")
	}
}

func TestNativeContextMenuFallsBackToManagedWithWarning(t *testing.T) {
	baseApp := newMockPlatformApp()
	pApp := &mockWaylandApp{mockPlatformApp: baseApp}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Fallback",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentNative},
	})

	baseApp.hostOn(testHost(win))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("app did not stop")
		}
	})
	<-baseApp.ready

	warned := func() int {
		n := 0
		for _, w := range app.ResolvedConfig().Warnings {
			if w.Field == "ContextMenu" {
				n++
			}
		}
		return n
	}
	waitUntil(t, func() bool { return warned() == 1 }, "ContextMenu fallback warning")
	if got := win.State().ContextMenu; got != gfx.PresentManaged {
		t.Fatalf("State().ContextMenu = %v, want Managed on a backend without native menus", got)
	}

	m := menu.New(menu.Item{ID: "one", Label: "One"})
	pApp.post(func() {
		win.ShowContextMenu(m, geom.Point{X: 20, Y: 20}, gfx.ContextMenuOptions{
			Renderer: &chrome.DefaultMenuRenderer{},
		})
	})
	waitUntil(t, func() bool {
		pApp.mu.Lock()
		mw := pApp.mainWin
		pApp.mu.Unlock()
		if mw == nil {
			return false
		}
		mw.popupMu.Lock()
		defer mw.popupMu.Unlock()
		return len(mw.popups) == 1 && mw.popups[0].Visible()
	}, "managed popup with a renderer")
	if n := warned(); n != 1 {
		t.Fatalf("opening with a renderer recorded %d ContextMenu warnings, want still 1", n)
	}
}
