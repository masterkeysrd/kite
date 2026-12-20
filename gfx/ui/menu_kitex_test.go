package ui_test

import (
	"fmt"
	"image"
	"runtime"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	domfixture "github.com/masterkeysrd/kite/internal/domtest"
	"github.com/masterkeysrd/kite/kitex"
)

type testMenuFace struct{ ui.DefaultKitexMenuRenderer }

var _ ui.KitexMenuRenderer = &testMenuFace{}

func (testMenuFace) Face(chrome.MenuFaceProps) kitex.Node { return kitex.Text("menu") }

type queuedMenuFace struct {
	ui.DefaultKitexMenuRenderer
	content kitex.Node
}

var _ ui.KitexMenuRenderer = (*queuedMenuFace)(nil)

func (f *queuedMenuFace) Face(chrome.MenuFaceProps) kitex.Node { return f.content }

func TestDetachedMenuRootQueuesFirstRender(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	doc := env.Window.Body().OwnerDocument()
	props := chrome.MenuFaceProps{Env: chrome.MenuEnv{Document: doc}}
	renders := 0
	Content := kitex.FC("MenuContent", func(kitex.NoProps) kitex.Node {
		renders++

		return kitex.Text("menu")
	})

	face := ui.KitexMenu(&queuedMenuFace{content: Content()}).CreateFace(props)
	if face.IsConnected() || face.OwnerDocument() != doc {
		t.Fatal("expected a detached menu host owned by the window document")
	}
	if renders != 0 || face.HasChildNodes() {
		t.Fatal("first render ran inline")
	}

	env.Flush()
	if renders != 1 || face.IsConnected() || face.TextContent() != "menu" {
		t.Fatalf("next turn: renders = %d, content = %q", renders, face.TextContent())
	}
}

func TestMenuRootDisconnect(t *testing.T) {
	for _, action := range []string{"move", "remove"} {
		t.Run(action, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Headless: gfxtest.WindowConfig{Width: 100, Height: 80},
			})
			doc := gfx.NewDocument()
			loop := internaldom.LoopFor(env.Window.Document())
			host := domfixture.NewStandaloneHost(doc, loop, nil)
			internaldom.BindHost(doc, host)
			body := doc.Body()
			props := chrome.MenuFaceProps{Env: chrome.MenuEnv{Document: doc}}
			face := ui.KitexMenu(&testMenuFace{}).CreateFace(props)
			body.AppendChild(face)
			env.Flush()
			if face.FirstChild() == nil {
				t.Fatal("menu did not mount")
			}
			host.Unavailable = true
			if doc.Host() != nil || internaldom.LoopFor(doc) != nil {
				t.Fatal("host and loop must be unavailable during disconnect")
			}
			body.RemoveChild(face)
			if action == "move" {
				body.AppendChild(face)
			}
			host.Unavailable = false
			env.Flush()
			if face.HasChildNodes() != (action == "move") {
				t.Errorf("unexpected menu content after %s: %q", action, face.TextContent())
			}
		})
	}
}

func TestOverlayContextMenuClickKeyboardSubmenuAndDismiss(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 500, Height: 400},
	})
	uitest.Mount(t, env, ui.Box(ui.BoxProps{
		ID:    "root",
		Style: style.S().Width(style.Px(500)).Height(style.Px(400)),
	}))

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
	if env.QueryContextMenu() == nil {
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
	domtest.Expect(t, offBtn).ToBeDisabled(true)
	domtest.Expect(t, offBtn).ToBeVisible()
	if env.User().TryClick(offBtn) == nil {
		t.Fatal("disabled menu accepted click")
	}

	if disabledHits != 0 {
		t.Fatal("disabled item should not fire OnClick")
	}
	if env.QueryContextMenu() == nil {
		t.Fatal("clicking disabled item should not close menu")
	}

	// Click Copy item -> invokes OnClick and closes overlay.
	env.User().Click(copyBtn)

	if copyHits != 1 {
		t.Fatalf("copyHits = %d, want 1", copyHits)
	}
	if env.QueryContextMenu() != nil {
		t.Fatal("expected context menu to close after clicking item")
	}

	// Keyboard navigation: Down -> skips disabled -> More submenu -> Right -> Enter.
	env.ShowContextMenu(ctxMenu, 20, 20)
	env.Play("<Down>", "<Right>", "<Enter>")
	if subHits != 1 {
		t.Fatalf("subHits = %d, want 1 via keyboard submenu navigation", subHits)
	}
	if env.QueryContextMenu() != nil {
		t.Fatal("expected context menu to close after submenu Enter")
	}

	// Escape closes menu.
	env.ShowContextMenu(ctxMenu, 20, 20)
	env.Play("<Esc>")
	if env.QueryContextMenu() != nil {
		t.Fatal("expected Escape to close context menu")
	}

	// Click outside closes menu.
	env.ShowContextMenu(ctxMenu, 20, 20)
	env.Click(450, 350)
	if env.QueryContextMenu() != nil {
		t.Fatal("expected click outside to close context menu")
	}
}

func TestDeclarativeMenuBarComponent(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 400, Height: 300},
	})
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
		return ui.Box(
			ui.BoxProps{Style: style.S().Width(style.Px(400)).Height(style.Px(300))},
			ui.MenuBar.Props(ui.MenuBarProps{ID: "main-bar", Menu: m}),
		)
	})
	uitest.Mount(t, env, App())

	fileBtn := env.GetNodeByID("kite-menubar-item-file")
	if fileBtn == nil {
		t.Fatal("expected top-level menu bar button")
	}
	env.User().Click(fileBtn)

	openItem := env.GetNodeByID("kite-menu-item-open")
	if openItem == nil {
		t.Fatal("expected File dropdown item 'open' to render in overlay")
	}
	env.User().Click(openItem)

	if hits != 1 {
		t.Fatalf("hits = %d, want 1", hits)
	}
	if env.GetNodeByID("kite-menu-item-open") != nil {
		t.Fatal("expected dropdown to close after clicking item")
	}
}

func TestMenuBarSubmenusAlignmentAndBarClearance(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 500, Height: 360},
	})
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
		return ui.Box(
			ui.BoxProps{Style: style.S().Width(style.Px(500)).Height(style.Px(360))},
			ui.MenuBar.Props(ui.MenuBarProps{ID: "main-bar", Menu: m}),
		)
	})
	uitest.Mount(t, env, App())

	bar := env.GetNodeByID("main-bar")
	br, ok := bar.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for main-bar")
	}
	actBtn := env.GetNodeByID("kite-menubar-item-actions")
	env.User().Click(actBtn)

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
	env.User().Click(subBtn)

	leaf := env.GetNodeByID("kite-menu-item-badge-active")
	if leaf == nil {
		t.Fatal("expected nested submenu leaf 'badge-active' to open")
	}
	env.User().Click(leaf)

	if subHits != 1 {
		t.Fatalf("subHits = %d, want 1", subHits)
	}
	if env.GetNodeByID("kite-menu-item-badge-active") != nil {
		t.Fatal("expected nested submenu to close after clicking leaf item")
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
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:   500,
			Height:  300,
			AppMenu: barMenu(),
			Traits:  backend.Traits{ShortcutOS: "linux", MenuBarAltKeys: altKeys},
		},
	})
	gfx.WindowOf(env.Window.Document()).SetAppMenuForm(gfx.AppMenuBar)
	uitest.Mount(t, env, ui.Box(ui.BoxProps{},
		ui.Button(ui.ButtonProps{ID: "prev"}, kitex.Text("prev")),
		ui.AppMenu.Props(ui.AppMenuProps{}),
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
	if el := env.Window.Document().ActiveElement(); el != nil {
		return el.ID()
	}
	return ""
}

func TestWindowMenuForms(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		form                       gfx.AppMenuForm
		native, title, bar, button bool
	}{
		{"windows", gfx.AppMenuAuto, false, false, true, false},
		{"gnome", gfx.AppMenuAuto, false, false, false, true},
		{"native", gfx.AppMenuAuto, true, false, false, false},
		{"none", gfx.AppMenuNone, false, false, false, false},
		{"bar", gfx.AppMenuBar, true, false, true, false},
		{"button", gfx.AppMenuButton, false, false, false, true},
		{"title", gfx.AppMenuTitleBar, false, true, false, true},
		{"outside", gfx.AppMenuTitleBar, false, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			traits := backend.Traits{TitleBarChrome: backend.TitleBarChromeWindows}
			if tc.name == "gnome" {
				traits = backend.Traits{
					ShortcutOS: "linux", TitleBarChrome: backend.TitleBarChromeGNOME,
				}
			}
			env := gfxtest.New(t, gfxtest.Config{
				Headless: gfxtest.WindowConfig{
					Width: 500, Height: 300, AppMenu: barMenu(), Traits: traits,
				},
			})
			env.SetAppMenuHosted(tc.native)
			win := gfx.WindowOf(env.Window.Document())
			win.SetAppMenuForm(tc.form)
			if tc.title {
				env.SetTitleBar(gfx.TitleBarConfig{Area: gfx.TitleBarAreaOverlay})
				uitest.Mount(t, env, ui.TitleBar.Props(ui.TitleBarProps{Leading: ui.AppMenu()}))
			} else {
				uitest.Mount(t, env, ui.AppMenu())
			}
			bar := env.GetNodeByID("kite-menubar") != nil
			button := env.GetNodeByID("kite-menubutton") != nil
			if bar != tc.bar || button != tc.button || env.AppMenuHosted() != tc.native {
				t.Fatalf("bar=%v button=%v hosted=%v", bar, button, env.AppMenuHosted())
			}
			win.SetMenu(menu.Menu{})
			env.Flush()
			if env.GetNodeByID("kite-menubar") != nil || env.GetNodeByID("kite-menubutton") != nil {
				t.Fatal("slot retained the cleared menu")
			}
		})
	}
}

func TestWindowFormSelectsBarAndTitleBarButton(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:   500,
			Height:  300,
			AppMenu: barMenu(),
		},
	})
	env.SetAppMenuHosted(false)
	mounted := uitest.Mount(t, env, ui.AppMenu.Props(ui.AppMenuProps{}))
	if env.GetNodeByID("kite-menubar") == nil || env.GetNodeByID("kite-menubutton") != nil {
		t.Fatal("expected a bar and no button at the top level")
	}

	env.SetTitleBar(gfx.TitleBarConfig{Area: gfx.TitleBarAreaOverlay})
	gfx.WindowOf(env.Window.Document()).SetAppMenuForm(gfx.AppMenuTitleBar)
	mounted.Rerender(ui.TitleBar.Props(ui.TitleBarProps{
		Leading: ui.AppMenu.Props(ui.AppMenuProps{}),
	}))
	if env.GetNodeByID("kite-menubutton") == nil || env.GetNodeByID("kite-menubar") != nil {
		t.Fatal("expected a button and no bar inside a titlebar")
	}
}

func TestExplicitFormsIgnoreTitleBar(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:   500,
			Height:  300,
			AppMenu: barMenu(),
		},
	})
	env.SetAppMenuHosted(false)
	gfx.WindowOf(env.Window.Document()).SetAppMenuForm(gfx.AppMenuButton)
	uitest.Mount(t, env, ui.AppMenu.Props(ui.AppMenuProps{Form: chrome.ButtonForm{Label: "Menu"}}))
	if env.GetNodeByID("kite-menubutton") == nil {
		t.Fatal("expected ButtonForm to render a button at the top level")
	}
}

func TestAppMenuSlotRendersNothingWhenNative(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:   500,
			Height:  300,
			AppMenu: barMenu(),
		},
	})
	env.SetAppMenuHosted(true)
	uitest.Mount(t, env, ui.AppMenu.Props(ui.AppMenuProps{}))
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
	env.User().Click(env.Screen().GetByID("kite-menubar-item-file"))
	if !menuOpen(env) {
		t.Fatal("click did not open the bar menu")
	}
	env.User().Click(env.Screen().GetByID("kite-menubar-item-file"))
	if menuOpen(env) {
		t.Fatal("clicking the entry again did not close its menu")
	}

	fileMenu := barMenu().Items[0].Submenu
	uitest.Mount(t, env, ui.MenuButton.Props(ui.MenuButtonProps{ID: "btn", Menu: fileMenu}))
	env.User().Click(env.Screen().GetByID("btn"))
	if !menuOpen(env) {
		t.Fatal("click did not open the button menu")
	}
	env.User().Click(env.Screen().GetByID("btn"))
	if menuOpen(env) {
		t.Fatal("clicking the button again did not close its menu")
	}
}

func TestMenuTriggerIsOpenForOverlays(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 300, Height: 200},
	})
	size := style.S().Width(style.Px(80)).Height(style.Px(30))
	el := element.NewBox(env.Window.Document()).Style(size)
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
	ui.DefaultKitexMenuBarRenderer
}

func (*brandKitexBar) BarItem(p chrome.MenuBarItemProps) kitex.Node {
	return ui.Box(ui.BoxProps{ID: "kbrand-item-" + p.Item.ID}, kitex.Text(p.Label))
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
	ui.DefaultKitexMenuButtonRenderer
}

func (*brandKitexButton) Button(chrome.MenuButtonProps) kitex.Node {
	return ui.Button(ui.ButtonProps{ID: "kbrand-button"}, kitex.Text("menu"))
}

func TestOverridingOnlyTheBarItemRestylesTheDefaultBar(t *testing.T) {
	for _, tc := range []struct {
		name string
		r    chrome.MenuBarRenderer
		id   string
	}{
		{"imperative", &brandBar{}, "brand-item-file"},
		{"kitex", ui.KitexMenuBar(&brandKitexBar{}), "kbrand-item-file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Headless: gfxtest.WindowConfig{Width: 500, Height: 300},
			})
			uitest.Mount(t, env, ui.MenuBar.Props(ui.MenuBarProps{Menu: barMenu(), Renderer: tc.r}))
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
		{"kitex", ui.KitexMenuButton(&brandKitexButton{}), "kbrand-button"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Headless: gfxtest.WindowConfig{
					Width:   500,
					Height:  300,
					AppMenu: barMenu(),
				},
			})
			env.SetAppMenuHosted(false)
			gfx.WindowOf(env.Window.Document()).SetAppMenuForm(gfx.AppMenuButton)
			uitest.Mount(t, env, ui.AppMenu.Props(ui.AppMenuProps{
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
	return env.QueryContextMenu() != nil
}

func TestContextMenuCancellation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cancel event.EventType
		want   int
	}{
		{"pointer", event.EventContextMenu, 1},
		{"keyboard", event.EventContextMenu, 1},
		{"keydown", event.EventKeyDown, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Headless: gfxtest.WindowConfig{Width: 500, Height: 400},
			})
			zone := element.Box().Style(zoneStyle)
			env.Window.Body().AppendChild(zone)
			opts := chrome.ContextMenuOptions{}
			detach := chrome.AttachContextMenu(zone, contextTestMenu(new(int)), opts)
			t.Cleanup(detach)
			requests := 0
			zone.AddEventListener(event.EventContextMenu, func(ev event.Event) {
				requests++
				if tc.name == "keyboard" {
					m, ok := ev.(*event.MouseEvent)
					r, found := zone.GetBoundingClientRect()
					if !ok || !found || m.Screen.Y != r.Origin.Y+r.Size.Height ||
						m.Screen.X != r.Origin.X {
						t.Errorf("menu not below focused box: %+v, bounds %+v", m, r)
					}
				}
			})
			zone.AddEventListener(tc.cancel, func(ev event.Event) { ev.PreventDefault() })
			zone.Focus()
			env.Flush()
			if tc.name == "pointer" {
				env.User().ContextClick(zone)
			} else {
				env.Window.SendKey(key.Key{Code: key.KeyMenu})
				env.Flush()
			}
			if requests != tc.want || menuOpen(env) {
				t.Errorf("requests = %d, want %d and no menu", requests, tc.want)
			}
		})
	}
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
			env := gfxtest.New(t, gfxtest.Config{
				Headless: gfxtest.WindowConfig{Width: 500, Height: 400},
			})
			var subHits int
			uitest.Mount(t, env, ui.ContextMenu.Props(ui.ContextMenuProps{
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
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 500, Height: 400},
	})
	var hits int
	m := menu.New(
		menu.Item{ID: "alpha", Label: "Alpha"},
		menu.Item{ID: "beta", Label: "Beta", OnClick: func() { hits++ }},
	)
	uitest.Mount(t, env, ui.ContextMenu.Props(ui.ContextMenuProps{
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
	row := element.NewBox(p.Env.Document)
	row.SetID("brand-" + p.Item.ID)
	row.AppendChild(element.NewText(p.Env.Document, p.Item.Label))
	return row
}

func TestOverridingOnlyCreateItemChangesRowsOfDefaultFace(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 500, Height: 400},
	})
	var subHits int
	m := contextTestMenu(&subHits)
	zone := element.NewBox(env.Window.Document())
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
	return ui.Box(ui.BoxProps{ID: "hook-" + p.ID},
		ui.Text(ui.TextProps{},
			kitex.Text(fmt.Sprintf("%s:%d:%t", p.Label, n(), p.Hot)),
		),
	)
})

type kitexBrand struct{ ui.DefaultKitexMenuRenderer }

func (*kitexBrand) Item(p chrome.MenuItemProps) kitex.Node {
	return hookRow.Props(hookRowProps{
		ID:    p.Item.ID,
		Label: p.Item.Label,
		Hot:   p.State.Has(chrome.MenuItemHighlighted),
	})
}

func TestKitexRendererOverridingItemUsesHooksAndUpdates(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 500, Height: 400},
	})
	var subHits int
	uitest.Mount(t, env, ui.ContextMenu.Props(ui.ContextMenuProps{
		ID:       "zone",
		Menu:     contextTestMenu(&subHits),
		Renderer: ui.KitexMenu(&kitexBrand{}),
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

func hasElementTag(root dom.Node, tag string) bool {
	if root == nil {
		return false
	}
	if root.Kind() == dom.KindElement && root.NodeName() == tag {
		return true
	}
	for c := root.FirstChild(); c != nil; c = c.NextSibling() {
		if hasElementTag(c, tag) {
			return true
		}
	}
	return false
}
