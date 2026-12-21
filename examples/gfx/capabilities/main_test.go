package main

import (
	"image"
	"runtime"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/gfxtest"

	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

func TestMainWindowRendersAndAdaptsColorScheme(t *testing.T) {
	store := newCapabilitiesStore()

	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:       mainWindowWidth,
			Height:      mainWindowHeight,
			ColorScheme: gfx.ColorSchemeLight,
		},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))

	overview := []string{
		"overview-window", "overview-menus", "overview-tray",
		"overview-clipboard", "overview-dnd", "overview-open",
	}
	detail := []string{
		"card-theme-backdrop", "card-transparency", "card-titlebar", "card-glass",
		"card-menus", "card-context", "card-tray", "card-panel",
		"card-clipboard", "card-clipboard-mime", "card-dnd-pointer", "card-dnd-buckets",
		"card-dnd-files", "card-open",
	}
	screen := env.Screen()
	for _, id := range overview {
		domtest.Expect(t, screen.GetByID(id)).ToBeInTheDocument()
	}
	for _, id := range detail {
		domtest.ExpectNone(t, screen.QueryByID(id))
	}
	domtest.Expect(t, screen.GetByID("card-log")).ToBeInTheDocument()
	if env.PaintOf(env.Screen().GetByID("page")).Brightness() < 0.5 {
		t.Fatal("expected light background initially")
	}

	env.Window.SetColorScheme(gfx.ColorSchemeDark)
	env.Flush()
	if env.PaintOf(env.Screen().GetByID("page")).Brightness() >= 0.5 {
		t.Fatal("expected dark background after SetColorScheme(ColorSchemeDark)")
	}

	for _, tc := range []struct {
		nav  string
		want []string
	}{
		{"nav-window", []string{
			"card-theme-backdrop", "card-transparency", "card-titlebar", "card-glass",
		}},
		{"nav-menus", []string{"card-menus", "card-context"}},
		{"nav-tray", []string{"card-tray", "card-panel"}},
		{"nav-clipboard", []string{"card-clipboard", "card-clipboard-mime"}},
		{"nav-dnd", []string{"card-dnd-pointer", "card-dnd-buckets", "card-dnd-files"}},
		{"nav-open", []string{"card-open"}},
	} {
		env.User().Click(env.Screen().GetByID(tc.nav))
		absent := []string{}
		for _, id := range append(detail, overview...) {
			listed := false
			for _, w := range tc.want {
				listed = listed || w == id
			}
			if !listed {
				absent = append(absent, id)
			}
		}
		for _, id := range tc.want {
			domtest.Expect(t, screen.GetByID(id)).ToBeInTheDocument()
		}
		for _, id := range absent {
			domtest.ExpectNone(t, screen.QueryByID(id))
		}
		domtest.Expect(t, screen.GetByID("card-log")).ToBeInTheDocument()
	}

	env.User().Click(env.Screen().GetByID("nav-all"))
	for _, id := range overview {
		domtest.Expect(t, screen.GetByID(id)).ToBeInTheDocument()
	}
	for _, id := range detail {
		domtest.ExpectNone(t, screen.QueryByID(id))
	}
	domtest.Expect(t, screen.GetByID("card-log")).ToBeInTheDocument()
}

func TestOverviewDetailsButtonsSelectTheirTab(t *testing.T) {
	for _, tc := range []struct{ details, card string }{
		{"details-window", "card-theme-backdrop"},
		{"details-menus", "card-menus"},
		{"details-tray", "card-tray"},
		{"details-clipboard", "card-clipboard"},
		{"details-dnd", "card-dnd-pointer"},
		{"details-open", "card-open"},
	} {
		t.Run(tc.details, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Headless: gfxtest.WindowConfig{Width: mainWindowWidth, Height: mainWindowHeight},
			})
			uitest.Mount(t, env, App.Props(AppProps{Store: newCapabilitiesStore()}))

			env.User().Click(env.Screen().GetByID(tc.details))
			if env.GetNodeByID(tc.card) == nil {
				t.Fatalf("expected %q after clicking %q", tc.card, tc.details)
			}
			if env.GetNodeByID("overview-window") != nil {
				t.Fatal("did not expect the overview cards after opening details")
			}
		})
	}
}

func TestPopupHelp(t *testing.T) {
	var got gfx.Rect
	actions := hostActions{ShowPopup: func(anchor gfx.Rect) {
		got = anchor
	}}
	cfg := gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: mainWindowWidth, Height: mainWindowHeight},
	}
	env := uitest.Render(t, App.Props(AppProps{Actions: actions}), cfg)
	env.User().Click(env.Screen().GetByID("overview-popup"))
	want, ok := env.GetNodeByID("overview-popup").GetBoundingClientRect()
	if !ok || got != want || got.Size.Width <= 0 {
		t.Fatalf("popup anchor = %+v, want %+v", got, want)
	}
	help := uitest.Render(t, popupHelp(), gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 280, Height: 92},
	})
	domtest.Expect(t, help.Screen().GetByID("popup-help")).ToHaveTextContent("Escape")
}

func TestOverviewQuickActions(t *testing.T) {
	store := newCapabilitiesStore()
	shown := false
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{
		Store: store,
		Actions: hostActions{
			ShowCustomTitleBarWindow: func() { shown = true },
		},
	}))

	env.User().Click(env.Screen().GetByID("overview-open-sample"))
	if !shown {
		t.Fatal("expected the window quick action to open the sample window")
	}

	env.User().Click(env.Screen().GetByID("overview-cycle-icon"))
	if got := store.snapshot().Badge; got != badgeActive {
		t.Fatalf("badge after tray quick action = %v, want active", got)
	}
	domtest.Expect(t, env.Screen().GetByID("overview-tray-summary")).
		ToHaveTextContent("Badge: Active")

	env.User().Click(env.Screen().GetByID("overview-context-menu"))
	if env.QueryContextMenu() == nil {
		t.Fatal("expected the menus quick action to open the context menu")
	}
}

func TestAppMenuAndShortcuts(t *testing.T) {
	store := newCapabilitiesStore()
	var quitCalls, hideCalls int
	var ctxPrefChanges []gfx.Presentation
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{
		Store: store,
		Actions: hostActions{
			Quit:           func() { quitCalls++ },
			HideMainWindow: func() { hideCalls++ },
			SetContextMenuPresentation: func(p gfx.Presentation) gfx.Presentation {
				ctxPrefChanges = append(ctxPrefChanges, p)
				return p
			},
		},
	}))
	env.User().Click(env.Screen().GetByID("nav-menus"))

	mb := env.RegisteredAppMenu()
	for _, id := range []string{
		"file-new", "file-refresh", "close", "minimize", "about", "quit",
		"cut", "copy", "paste", "edit-clear-log",
		"view-menubar", "view-pin-panel", "view-disabled",
		"act-cycle-icon", "act-cycle-title", "act-toggle-panel", "menu-badge-active",
	} {
		if _, ok := mb.FindByID(id); !ok {
			t.Fatalf("expected app menu item %q", id)
		}
	}

	if item, ok := mb.FindByID("view-pin-panel"); !ok || !item.Checkable || item.Checked {
		t.Fatalf(
			"expected view-pin-panel initially checkable & unchecked, got %+v (ok=%v)",
			item,
			ok,
		)
	}
	user := env.User()
	user.Click(env.AppMenu().GetByRole(dom.RoleMenuItem, "View"))
	if user.TryClick(env.ContextMenu().GetByID("kite-menu-item-view-disabled")) == nil {
		t.Fatal("disabled action accepted")
	}
	user.Click(env.ContextMenu().GetByRole(dom.RoleMenuItem, "Pin Tray Panel"))

	if item, ok := env.RegisteredAppMenu().FindByID("view-pin-panel"); !ok || !item.Checked {
		t.Fatalf("expected view-pin-panel checked after trigger, got %+v", item)
	}
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("MenuBar: tray panel pinned = true")

	user.Click(env.AppMenu().GetByRole(dom.RoleMenuItem, "Edit"))
	user.Click(env.ContextMenu().GetByID("kite-menu-item-copy"))

	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("MenuBar: Copy")

	// Portable shortcut should trigger the bound menu bar action.
	refreshShortcut := "<Ctrl+r>"
	if runtime.GOOS == "darwin" {
		refreshShortcut = "<Cmd+r>"
	}
	env.Play(refreshShortcut)
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("MenuBar: Refresh Capabilities")

	user.Click(env.AppMenu().GetByRole(dom.RoleMenuItem, "File"))
	user.Click(env.ContextMenu().GetByID("kite-menu-item-close"))
	if hideCalls != 1 {
		t.Fatalf("expected close role to trigger HideMainWindow (hideCalls=%d)", hideCalls)
	}
	user.Click(env.AppMenu().GetByRole(dom.RoleMenuItem, "File"))
	user.Click(env.ContextMenu().GetByID("kite-menu-item-quit"))
	if quitCalls != 1 {
		t.Fatalf("expected quit role to trigger Quit (quitCalls=%d)", quitCalls)
	}

	// Simulate OS Global AppMenu hosting -> hides in-window MenuBar, updates
	// the status pill, and keeps compiled shortcuts active.
	env.SetAppMenuHosted(true)
	domtest.Expect(t, env.GetNodeByID("appmenu-host-pill")).
		ToHaveExactTextContent("Host: OS Global Bar")
	if env.GetNodeByID("kite-menubar") != nil {
		t.Fatal("expected the AppMenu slot to render nothing when the OS hosts the menu")
	}
	env.Play(refreshShortcut)
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("MenuBar: Refresh Capabilities")

	// Toggling the context menu presentation (Auto | Native | Managed) must NOT
	// alter AppMenu hosting.
	env.User().Click(env.Screen().GetByID("btn-ctxmenu-managed"))
	domtest.Expect(t, env.GetNodeByID("context-pref-pill")).
		ToHaveExactTextContent("Managed / Popup")
	domtest.Expect(t, env.GetNodeByID("appmenu-host-pill")).
		ToHaveExactTextContent("Host: OS Global Bar")
	env.User().Click(env.Screen().GetByID("btn-ctxmenu-native"))
	domtest.Expect(t, env.GetNodeByID("context-pref-pill")).ToHaveExactTextContent("Native / Popup")
	env.User().Click(env.Screen().GetByID("btn-ctxmenu-auto"))
	domtest.Expect(t, env.GetNodeByID("context-pref-pill")).ToHaveExactTextContent("Auto / Popup")
	if len(ctxPrefChanges) != 3 ||
		ctxPrefChanges[0] != gfx.PresentManaged ||
		ctxPrefChanges[1] != gfx.PresentNative ||
		ctxPrefChanges[2] != gfx.PresentAuto {
		t.Fatalf(
			"ctxPrefChanges = %v, want [PresentManaged PresentNative PresentAuto]",
			ctxPrefChanges,
		)
	}

	env.Window.SetCaps(backend.CapAppMenu)
	env.User().Click(env.Screen().GetByID("btn-appmenu-bar"))
	if env.GetNodeByID("kite-menubar") == nil {
		t.Fatal("expected the in-window bar visible when Bar is selected")
	}
	if !env.AppMenuHosted() {
		t.Fatal("expected OS global bar retained while the in-window bar is active")
	}
	if _, ok := env.RegisteredAppMenu().FindByID("file-refresh"); !ok {
		t.Fatal("expected registered AppMenu to stay alive while the in-window bar is active")
	}
	env.Play(refreshShortcut)
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("MenuBar: Refresh Capabilities")
	env.User().Click(env.Screen().GetByID("btn-appmenu-none"))
	if env.GetNodeByID("kite-menubar") != nil {
		t.Fatal("expected the in-window bar hidden when None is selected and OS-hosted")
	}
	if !env.AppMenuHosted() {
		t.Fatal("expected OS global bar restored when no in-window menu is active")
	}
	env.User().Click(env.Screen().GetByID("btn-appmenu-auto"))

	// Without OS hosting the slot shows the bar again.
	env.SetAppMenuHosted(false)
	domtest.Expect(t, env.GetNodeByID("appmenu-host-pill")).
		ToHaveExactTextContent("Host: In-Window MenuBar")
	if env.GetNodeByID("kite-menubar") == nil {
		t.Fatal("expected the in-window bar visible when the OS does not host the menu")
	}
}

func TestContextMenuButtonAndRightClick(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store, Tray: env.App.TrayHandle}))
	env.User().Click(env.Screen().GetByID("nav-menus"))

	// Open via button click.
	env.User().Click(env.Screen().GetByRole(dom.RoleButton, "Show context menu"))
	user := env.User()
	ctxMenu := env.ContextMenu()
	ctxMenu.GetByID("kite-menu-item-ctx-cycle-icon")
	if user.TryClick(ctxMenu.GetByID("kite-menu-item-ctx-disabled")) == nil {
		t.Fatal("disabled item accepted")
	}
	user.Click(env.ContextMenu().GetByRole(dom.RoleMenuItem, "Pin Tray Panel"))
	if env.QueryContextMenu() != nil {
		t.Fatal("menu stayed open")
	}

	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("ContextMenu: tray panel pinned = true")

	// Open via right-click inside #context-zone.
	env.User().ContextClick(env.Screen().GetByID("context-zone"))
	user.Click(env.ContextMenu().GetByRole(dom.RoleMenuItem, "Set Tray Badge"))
	user.Click(env.ContextMenu().GetByRole(dom.RoleMenuItem, "Active"))
	if env.QueryContextMenu() != nil {
		t.Fatal("expected context menu closed after ctx-badge-active")
	}
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("ContextMenu: tray badge -> Active")
	env.User().Click(env.Screen().GetByID("nav-tray"))
	domtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveExactTextContent("Active")
	if env.Tray().Icon().Template {
		t.Fatal("expected active tray badge icon to have Template=false")
	}
}

func TestDynamicTrayUpdates(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store, Tray: env.App.TrayHandle}))
	env.User().Click(env.Screen().GetByID("nav-tray"))

	mt := env.Tray()
	if mt == nil {
		t.Fatal("expected auto-wired MemoryTray")
	}
	if mt.Title() != "Kite" {
		t.Fatalf("initial tray title = %q, want %q", mt.Title(), "Kite")
	}
	if !mt.Icon().Template || mt.Icon().Image == nil {
		t.Fatalf("expected initial template tray icon, got %+v", mt.Icon())
	}

	// Cycle badge states: Idle -> Active -> Alert -> Idle.
	env.User().Click(env.Screen().GetByID("btn-cycle-icon"))
	domtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveExactTextContent("Active")
	if mt.Icon().Template {
		t.Fatal("expected Active tray icon to use Template=false")
	}

	env.User().Click(env.Screen().GetByID("btn-cycle-icon"))
	domtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveExactTextContent("Alert")
	if mt.Icon().Template {
		t.Fatal("expected Alert tray icon to use Template=false")
	}

	env.User().Click(env.Screen().GetByID("btn-cycle-icon"))
	domtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveExactTextContent("Idle")
	if !mt.Icon().Template {
		t.Fatal("expected Idle tray icon to return to Template=true")
	}

	// Cycle title & tooltip.
	env.User().Click(env.Screen().GetByID("btn-cycle-title"))
	if got := mt.Title(); got != "Kite: Ready" {
		t.Fatalf("updated tray title = %q, want %q", got, "Kite: Ready")
	}
	domtest.Expect(t, env.GetNodeByID("tray-title-readout")).
		ToHaveExactTextContent("Title: Kite: Ready (Template: true)")

	prevTip := mt.Tooltip()
	env.User().Click(env.Screen().GetByID("btn-cycle-tooltip"))
	if got := mt.Tooltip(); got == prevTip || got == "" {
		t.Fatalf("expected tray tooltip to change from %q, got %q", prevTip, got)
	}
}

func TestTrayBadgeIsSharedAcrossSurfaces(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store, Tray: env.App.TrayHandle}))
	env.User().Click(env.Screen().GetByID("nav-tray"))

	domtest.Expect(t, env.Screen().GetByID("tray-badge-also-in")).ToHaveTextContent("Also in:")

	env.User().Click(env.Screen().GetByID("btn-tray-badge-alert"))
	domtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveExactTextContent("Alert")
	if got := store.snapshot().Badge; got != badgeAlert {
		t.Fatalf("store badge = %v, want alert", got)
	}
	if env.Tray().Icon().Template {
		t.Fatal("expected the tray icon to follow the badge chip")
	}
	if item, ok := env.RegisteredAppMenu().FindByID("menu-badge-alert"); !ok || !item.Checked {
		t.Fatalf("expected the app menu check item to follow the badge, got %+v", item)
	}
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("MainWindow: tray badge -> Alert")

	// The app menu drives the same state back into the tab.
	user := env.User()
	user.Click(env.AppMenu().GetByRole(dom.RoleMenuItem, "Actions"))
	user.Click(env.ContextMenu().GetByRole(dom.RoleMenuItem, "Tray Badge"))
	user.Click(env.ContextMenu().GetByRole(dom.RoleMenuItem, "Active (Green Dot)"))

	domtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveExactTextContent("Active")
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("MenuBar: tray badge -> Active")
}

func TestEventLogTagsEntriesBySource(t *testing.T) {
	for _, tc := range []struct{ msg, want string }{
		{"MenuBar: Copy", "menu"},
		{"ContextMenu: opened at (1, 2)", "menu"},
		{"TrayMenu: Quit", "tray"},
		{"Tray: click (button=left)", "tray"},
		{"TrayPanel: Close", "panel"},
		{"Tray Panel: opened (#1)", "panel"},
		{"MainWindow: opacity -> 75%", "window"},
		{"TitleBar: Native", "window"},
		{"Clipboard: copied text", "clipboard"},
		{"Launcher: request sent.", "open"},
		{"App: initialized", "app"},
	} {
		if got := sourceOf(tc.msg); got != tc.want {
			t.Errorf("sourceOf(%q) = %q, want %q", tc.msg, got, tc.want)
		}
	}

	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))

	store.log("Clipboard: copied text (3 runes)")
	store.log("TrayPanel: Close")
	env.Flush()
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("clipboardClipboard: copied text (3 runes)")
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("panelTrayPanel: Close")

	// Newest first.
	got := env.GetNodeByID("event-log").TextContent()
	if strings.Index(got, "TrayPanel: Close") > strings.Index(got, "Clipboard: copied text") {
		t.Fatalf("expected newest entry first, got %q", got)
	}
}

func TestTrayPanelVisibilityAutoHeightAndTrayMenu(t *testing.T) {
	store := newCapabilitiesStore()
	var showMainCalls, quitCalls int
	env := gfxtest.NewTrayPanel(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: trayPanelWidth, Height: trayPanelHeight},
	})
	env.SetAutoHeight(true)
	uitest.Mount(t, env, TrayPanelView.Props(TrayPanelProps{
		Tray:  env.App.TrayHandle,
		Store: store,
		Actions: hostActions{
			ShowMainWindow: func() { showMainCalls++ },
			Quit:           func() { quitCalls++ },
		},
		TrayOnly: false,
	}))

	if env.Visible() {
		t.Fatal("expected tray panel to start hidden")
	}
	domtest.Expect(t, env.GetNodeByID("panel-vis-state")).
		ToHaveExactTextContent("Paused while hidden")
	domtest.Expect(t, env.GetNodeByID("panel-open-count")).ToHaveExactTextContent("Opens: 0")

	// Left-click tray opens panel and increments the panel open counter.
	env.ClickTray(tray.ClickEvent{Button: event.ButtonLeft})
	if !env.Visible() {
		t.Fatal("expected panel visible after left-click on tray")
	}
	domtest.Expect(t, env.GetNodeByID("panel-vis-state")).ToHaveExactTextContent("Active (visible)")
	domtest.Expect(t, env.GetNodeByID("panel-open-count")).ToHaveExactTextContent("Opens: 1")

	// Second left-click hides panel; third re-opens and increments count.
	env.ClickTray(tray.ClickEvent{Button: event.ButtonLeft})
	if env.Visible() {
		t.Fatal("expected panel hidden after second left-click")
	}
	env.ClickTray(tray.ClickEvent{Button: event.ButtonLeft})
	domtest.Expect(t, env.GetNodeByID("panel-open-count")).ToHaveExactTextContent("Opens: 2")

	// Adding and removing rows changes measured height for auto-height panels.
	hBase := env.MeasureContentHeight(trayPanelWidth)
	env.User().Click(env.Screen().GetByID("panel-add-row"))
	env.User().Click(env.Screen().GetByID("panel-add-row"))
	hGrown := env.MeasureContentHeight(trayPanelWidth)
	if hGrown <= hBase {
		t.Fatalf("expected panel height to grow after adding rows: base=%v grown=%v", hBase, hGrown)
	}
	env.User().Click(env.Screen().GetByID("panel-remove-row"))
	hShrunk := env.MeasureContentHeight(trayPanelWidth)
	if hShrunk >= hGrown {
		t.Fatalf(
			"expected panel height to shrink after removing row: grown=%v shrunk=%v",
			hGrown,
			hShrunk,
		)
	}

	// Adding many rows must scroll inside #panel-notes instead of exceeding trayPanelMaxH.
	for range 10 {
		env.User().Click(env.Screen().GetByID("panel-add-row"))
	}
	hMany := env.MeasureContentHeight(trayPanelWidth)
	if hMany > trayPanelMaxH {
		t.Fatalf(
			"expected panel content height (%v) <= trayPanelMaxH (%v) so footer never crops",
			hMany,
			trayPanelMaxH,
		)
	}

	// The panel badge row drives the shared badge state.
	env.User().Click(env.Screen().GetByID("panel-badge-alert"))
	if got := store.snapshot().Badge; got != badgeAlert {
		t.Fatalf("store badge after panel chip = %v, want alert", got)
	}

	// Right-click tray menu actions update tray state and invoke host callbacks.
	mt := env.Tray()
	env.User().Click(env.TrayMenu().GetByID("tray-badge-alert"))

	if mt.Icon().Template {
		t.Fatal("expected tray-badge-alert to set non-template alert icon")
	}
	env.User().Click(env.TrayMenu().GetByID("tray-show-main"))
	if showMainCalls != 1 {
		t.Fatalf("expected tray-show-main to invoke ShowMainWindow (calls=%d)", showMainCalls)
	}
	env.User().Click(env.TrayMenu().GetByID("quit"))
	if quitCalls != 1 {
		t.Fatalf("expected tray menu quit to invoke Quit (calls=%d)", quitCalls)
	}
}

func TestTrayOnlyOmitsShowMainWindow(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.NewTrayPanel(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: trayPanelWidth, Height: trayPanelHeight},
	})
	uitest.Mount(t, env, TrayPanelView.Props(TrayPanelProps{
		Tray:     env.App.TrayHandle,
		Store:    store,
		TrayOnly: true,
	}))

	if env.GetNodeByID("panel-show-main") != nil {
		t.Fatal("did not expect Show Main button in --tray-only mode")
	}
	if _, ok := env.Tray().Menu().FindByID("tray-show-main"); ok {
		t.Fatal("did not expect tray-show-main menu item in --tray-only mode")
	}
}

func TestEmbeddedIconsHaveExpectedDimensionsAndPixels(t *testing.T) {
	for _, state := range []trayBadgeState{badgeIdle, badgeActive, badgeAlert} {
		ic := trayIconFor(state)
		if ic.Image == nil {
			t.Fatalf("trayIconFor(%v) has no image", state)
		}
		if got := ic.Image.Bounds().Size(); got != image.Pt(22, 22) {
			t.Fatalf("trayIconFor(%v) size = %v, want 22x22", state, got)
		}
		if wantTemplate := state == badgeIdle; ic.Template != wantTemplate {
			t.Fatalf("trayIconFor(%v).Template = %v, want %v", state, ic.Template, wantTemplate)
		}
		if !hasNonTransparentPixel(ic.Image) {
			t.Fatalf("trayIconFor(%v) produced an empty transparent image", state)
		}
		for _, dark := range []bool{false, true} {
			if img := previewTrayIconFor(state, dark); !hasNonTransparentPixel(img) {
				t.Fatalf("previewTrayIconFor(%v, dark=%v) is empty", state, dark)
			}
		}
	}

	for name, img := range actionIcons {
		if got := img.Bounds().Size(); got != image.Pt(16, 16) {
			t.Fatalf("actionIcons[%q] size = %v, want 16x16", name, got)
		}
		if !hasNonTransparentPixel(img) {
			t.Fatalf("actionIcons[%q] produced an empty transparent image", name)
		}
	}

	if got := badgeIdle.Label(); !strings.EqualFold(got, "idle") {
		t.Fatalf("badgeIdle.Label() = %q", got)
	}
}

func hasNonTransparentPixel(img image.Image) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
				return true
			}
		}
	}
	return false
}

func TestWindowBackdropThemeAndGlassControls(t *testing.T) {
	store := newCapabilitiesStore()
	// Start with pre-window defaults (Light, backdrop inactive) just like main()
	// before app.Run() opens the native window, then activate native backdrop.
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:          mainWindowWidth,
			Height:         mainWindowHeight,
			ColorScheme:    gfx.ColorSchemeLight,
			Backdrop:       gfx.BackdropWindow,
			BackdropActive: false,
		},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))
	env.User().Click(env.Screen().GetByID("nav-window"))

	domtest.Expect(t, env.GetNodeByID("cap-backdrop-pill")).
		ToHaveExactTextContent("Backdrop: Opaque")
	if got := env.LastScene().CanvasColor(); got.A != 1 {
		t.Fatalf("inactive backdrop canvas alpha = %v, want 1", got.A)
	}

	// Activating native backdrop after initial mount must paint no canvas.
	env.SetBackdropActive(true)
	domtest.Expect(t, env.GetNodeByID("cap-backdrop-pill")).
		ToHaveExactTextContent("Backdrop: Window")
	if got := env.LastScene().CanvasColor(); got.A != 0 {
		t.Fatalf("active backdrop canvas alpha = %v, want 0", got.A)
	}

	// The header switch is the only place the theme preference lives.
	env.User().Click(env.Screen().GetByID("cap-pref-dark"))
	if got := env.Theme().Scheme; got != gfx.ColorSchemeDark {
		t.Fatalf("after clicking Dark chip, scheme = %v, want dark", got)
	}
	if got := env.LastScene().CanvasColor(); got.A != 0 {
		t.Fatalf("dark active backdrop canvas alpha = %v, want 0", got.A)
	}
	env.User().Click(env.Screen().GetByID("cap-pref-system"))

	env.User().Click(env.Screen().GetByID("btn-win-backdrop-sidebar"))
	if got := env.EffectiveBackdrop(); got != gfx.BackdropSidebar {
		t.Fatalf("after clicking Sidebar chip, EffectiveBackdrop = %v, want sidebar", got)
	}
	domtest.Expect(t, env.GetNodeByID("cap-backdrop-pill")).
		ToHaveExactTextContent("Backdrop: Sidebar")

	// The glass card previews the CSS backdrop filter in a modal overlay.
	env.User().Click(env.Screen().GetByID("btn-css-blur-24"))
	env.User().Click(env.Screen().GetByID("btn-toggle-css-glass"))
	if env.GetNodeByID("css-glass-dialog") == nil {
		t.Fatal("expected css-glass-dialog to open")
	}
	env.User().Click(env.Screen().GetByID("btn-close-css-glass"))
	if env.GetNodeByID("css-glass-dialog") != nil {
		t.Fatal("expected css-glass-dialog to close")
	}

	env.User().Click(env.Screen().GetByID("btn-win-backdrop-opaque"))
	domtest.Expect(t, env.GetNodeByID("cap-backdrop-pill")).
		ToHaveExactTextContent("Backdrop: Opaque")
	if got := env.LastScene().CanvasColor(); got.A != 1 {
		t.Fatalf("opaque backdrop canvas alpha = %v, want 1", got.A)
	}
}

func TestTrayPanelBackdropLivesInTrayTab(t *testing.T) {
	store := newCapabilitiesStore()
	var panelBackdrops []gfx.Backdrop
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:          mainWindowWidth,
			Height:         mainWindowHeight,
			Backdrop:       gfx.BackdropWindow,
			BackdropActive: true,
		},
	})
	uitest.Mount(t, env, App.Props(AppProps{
		Store: store,
		Actions: hostActions{
			SetPanelBackdrop: func(b gfx.Backdrop) {
				panelBackdrops = append(panelBackdrops, b)
			},
		},
	}))

	env.User().Click(env.Screen().GetByID("nav-window"))
	if env.GetNodeByID("btn-panel-backdrop-opaque") != nil {
		t.Fatal("did not expect the panel backdrop in the Window tab")
	}

	env.User().Click(env.Screen().GetByID("nav-tray"))
	env.User().Click(env.Screen().GetByID("btn-panel-backdrop-opaque"))
	if len(panelBackdrops) != 1 || panelBackdrops[0] != gfx.BackdropOpaque {
		t.Fatalf("panelBackdrops = %v, want [opaque]", panelBackdrops)
	}
	if got := store.snapshot().PanelBackdrop; got != gfx.BackdropOpaque {
		t.Fatalf("store panel backdrop = %v, want opaque", got)
	}
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("TrayPanel: backdrop -> opaque")
	// The main window backdrop is independent of the panel backdrop.
	if got := env.EffectiveBackdrop(); got != gfx.BackdropWindow {
		t.Fatalf("main window backdrop drifted to %v after panel backdrop change", got)
	}
}
