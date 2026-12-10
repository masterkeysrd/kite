package gfx_test

import (
	"context"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/kitex"
)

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
			c.Traits = platform.Traits{ShortcutOS: "linux", MenuBarAltKeys: altKeys}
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
	env.Engine.SendKey(k)
	env.Flush()
}

func focusedID(env *gfxtest.Environment) string {
	if el := env.Engine.Document().CurrentFocus(); el != nil {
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
	el := element.NewView(env.Engine.Document()).Style(size)
	env.Mount(el)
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
	win := app.AddWindow(gfx.WindowConfig{
		Title:   "Managed",
		Width:   400,
		Height:  300,
		AppMenu: barMenu(),
	})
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
	<-pApp.ready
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
		gfx.CreateRoot(win.Engine()).Render(gfx.AppMenu.Props(gfx.AppMenuProps{}))
		win.Engine().Flush()
	})
	time.Sleep(600 * time.Millisecond)
	if n := appMenuWarnings(app); n != 0 {
		t.Fatalf("recorded %d AppMenu warnings with a slot mounted, want 0", n)
	}
}
