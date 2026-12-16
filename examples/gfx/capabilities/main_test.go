package main

import (
	"image"
	"runtime"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

func click(t *testing.T, env *gfxtest.Environment, id string) {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r, ok := el.GetBoundingClientRect()
	if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 {
		t.Fatalf("element %q has non-clickable bounds: %+v (ok=%v)", id, r, ok)
	}
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
	env.Flush()
}

func rightClick(t *testing.T, env *gfxtest.Environment, id string) {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r, ok := el.GetBoundingClientRect()
	if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 {
		t.Fatalf("element %q has non-clickable bounds: %+v (ok=%v)", id, r, ok)
	}
	x := r.Origin.X + r.Size.Width/2
	y := r.Origin.Y + r.Size.Height/2
	env.Window.SendMouse(x, y, event.ButtonRight, false, false)
	env.Window.SendMouse(x, y, event.ButtonRight, true, false)
	env.Flush()
}

func expectContains(t *testing.T, env *gfxtest.Environment, id, substr string) {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	got := el.TextContent()
	if !strings.Contains(got, substr) {
		t.Fatalf("element %q text = %q, want substring %q", id, got, substr)
	}
}

func expectCards(t *testing.T, env *gfxtest.Environment, tab string, want, absent []string) {
	t.Helper()
	for _, id := range want {
		if env.GetNodeByID(id) == nil {
			t.Fatalf("expected card %q in %s tab", id, tab)
		}
	}
	for _, id := range absent {
		if env.GetNodeByID(id) != nil {
			t.Fatalf("did not expect card %q in %s tab", id, tab)
		}
	}
	if env.GetNodeByID("card-log") == nil {
		t.Fatalf("expected the event log rail to stay visible in %s tab", tab)
	}
}

func pageBrightness(env *gfxtest.Environment) float32 {
	bg := env.LastScene().Rects[1].Background
	return (bg.R + bg.G + bg.B) / 3
}

func TestMainWindowRendersAndAdaptsColorScheme(t *testing.T) {
	store := newCapabilitiesStore()

	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{
			Width:       mainWindowWidth,
			Height:      mainWindowHeight,
			ColorScheme: gfx.ColorSchemeLight,
		},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))

	overview := []string{
		"overview-window", "overview-menus", "overview-tray",
		"overview-clipboard", "overview-open",
	}
	detail := []string{
		"card-theme-backdrop", "card-transparency", "card-titlebar", "card-glass",
		"card-menus", "card-context", "card-tray", "card-panel",
		"card-clipboard", "card-clipboard-mime", "card-open",
	}
	expectCards(t, env, "All", overview, detail)
	if pageBrightness(env) < 0.5 {
		t.Fatal("expected light background initially")
	}

	env.Window.SetColorScheme(gfx.ColorSchemeDark)
	env.Flush()
	if pageBrightness(env) >= 0.5 {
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
		{"nav-open", []string{"card-open"}},
	} {
		click(t, env, tc.nav)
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
		expectCards(t, env, tc.nav, tc.want, absent)
	}

	click(t, env, "nav-all")
	expectCards(t, env, "All", overview, detail)
}

func TestOverviewDetailsButtonsSelectTheirTab(t *testing.T) {
	for _, tc := range []struct{ details, card string }{
		{"details-window", "card-theme-backdrop"},
		{"details-menus", "card-menus"},
		{"details-tray", "card-tray"},
		{"details-clipboard", "card-clipboard"},
		{"details-open", "card-open"},
	} {
		t.Run(tc.details, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
			})
			uitest.Mount(t, env, App.Props(AppProps{Store: newCapabilitiesStore()}))

			click(t, env, tc.details)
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
	cfg := gfxtest.Config{Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight}}
	env := uitest.Render(t, App.Props(AppProps{Actions: actions}), cfg)
	click(t, env.Environment, "overview-popup")
	want, ok := env.GetNodeByID("overview-popup").GetBoundingClientRect()
	if !ok || got != want || got.Size.Width <= 0 {
		t.Fatalf("popup anchor = %+v, want %+v", got, want)
	}
	help := uitest.Render(t, popupHelp(), gfxtest.Config{
		Offscreen: offscreen.Config{Width: 280, Height: 92},
	})
	expectContains(t, help.Environment, "popup-help", "Escape")
}

func TestOverviewQuickActions(t *testing.T) {
	store := newCapabilitiesStore()
	shown := false
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{
		Store: store,
		Actions: hostActions{
			ShowCustomTitleBarWindow: func() { shown = true },
		},
	}))

	click(t, env, "overview-open-sample")
	if !shown {
		t.Fatal("expected the window quick action to open the sample window")
	}

	click(t, env, "overview-cycle-icon")
	if got := store.snapshot().Badge; got != badgeActive {
		t.Fatalf("badge after tray quick action = %v, want active", got)
	}
	expectContains(t, env, "overview-tray-summary", "Badge: Active")

	click(t, env, "overview-context-menu")
	if _, _, open := env.ContextMenu(); !open {
		t.Fatal("expected the menus quick action to open the context menu")
	}
}

func TestAppMenuAndShortcuts(t *testing.T) {
	store := newCapabilitiesStore()
	var quitCalls, hideCalls int
	var ctxPrefChanges []gfx.Presentation
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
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
	click(t, env, "nav-menus")

	mb := env.AppMenu()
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
	if env.TriggerMenu("view-disabled") {
		t.Fatal("expected disabled menu item to return false on TriggerMenu")
	}

	if !env.TriggerMenu("view-pin-panel") {
		t.Fatal("expected TriggerMenu(view-pin-panel) to succeed")
	}
	if item, ok := env.AppMenu().FindByID("view-pin-panel"); !ok || !item.Checked {
		t.Fatalf("expected view-pin-panel checked after trigger, got %+v", item)
	}
	expectContains(t, env, "event-log", "MenuBar: tray panel pinned = true")

	if !env.TriggerMenu("copy") {
		t.Fatal("expected TriggerMenu(copy) to succeed")
	}
	expectContains(t, env, "event-log", "MenuBar: Copy")

	// Portable shortcut should trigger the bound menu bar action.
	refreshShortcut := "<Ctrl+r>"
	if runtime.GOOS == "darwin" {
		refreshShortcut = "<Cmd+r>"
	}
	env.Play(refreshShortcut)
	expectContains(t, env, "event-log", "MenuBar: Refresh Capabilities")

	if !env.TriggerMenu("close") || hideCalls != 1 {
		t.Fatalf("expected close role to trigger HideMainWindow (hideCalls=%d)", hideCalls)
	}
	if !env.TriggerMenu("quit") || quitCalls != 1 {
		t.Fatalf("expected quit role to trigger Quit (quitCalls=%d)", quitCalls)
	}

	// Simulate OS Global AppMenu hosting -> hides in-window MenuBar, updates
	// the status pill, and keeps compiled shortcuts active.
	env.SetAppMenuHosted(true)
	domtest.Expect(t, env.GetNodeByID("appmenu-host-pill")).ToHaveTextContent("Host: OS Global Bar")
	if env.GetNodeByID("kite-menubar") != nil {
		t.Fatal("expected the AppMenu slot to render nothing when the OS hosts the menu")
	}
	env.Play(refreshShortcut)
	expectContains(t, env, "event-log", "MenuBar: Refresh Capabilities")

	// Toggling the context menu presentation (Auto | Native | Managed) must NOT
	// alter AppMenu hosting.
	click(t, env, "btn-ctxmenu-managed")
	domtest.Expect(t, env.GetNodeByID("context-pref-pill")).ToHaveTextContent("Managed / Popup")
	domtest.Expect(t, env.GetNodeByID("appmenu-host-pill")).ToHaveTextContent("Host: OS Global Bar")
	click(t, env, "btn-ctxmenu-native")
	domtest.Expect(t, env.GetNodeByID("context-pref-pill")).ToHaveTextContent("Native / Popup")
	click(t, env, "btn-ctxmenu-auto")
	domtest.Expect(t, env.GetNodeByID("context-pref-pill")).ToHaveTextContent("Auto / Popup")
	if len(ctxPrefChanges) != 3 ||
		ctxPrefChanges[0] != gfx.PresentManaged ||
		ctxPrefChanges[1] != gfx.PresentNative ||
		ctxPrefChanges[2] != gfx.PresentAuto {
		t.Fatalf(
			"ctxPrefChanges = %v, want [PresentManaged PresentNative PresentAuto]",
			ctxPrefChanges,
		)
	}

	// Managed shows the slot's bar even when the backend has an OS global bar
	// and clears the OS bar so only one menu is active, while the registered
	// AppMenu and its shortcuts stay alive.
	env.Window.SetCaps(backend.CapAppMenu)
	click(t, env, "btn-appmenu-managed")
	if env.GetNodeByID("kite-menubar") == nil {
		t.Fatal("expected the in-window bar visible when App Menu is Managed")
	}
	if env.AppMenuHosted() {
		t.Fatal("expected OS global bar cleared while the in-window bar is active")
	}
	if _, ok := env.AppMenu().FindByID("file-refresh"); !ok {
		t.Fatal("expected registered AppMenu to stay alive while the in-window bar is active")
	}
	env.Play(refreshShortcut)
	expectContains(t, env, "event-log", "MenuBar: Refresh Capabilities")
	click(t, env, "btn-appmenu-native")
	if env.GetNodeByID("kite-menubar") != nil {
		t.Fatal("expected the in-window bar hidden when App Menu is Native and OS-hosted")
	}
	if !env.AppMenuHosted() {
		t.Fatal("expected OS global bar restored when no in-window menu is active")
	}
	click(t, env, "btn-appmenu-auto")

	// Without OS hosting the slot shows the bar again.
	env.SetAppMenuHosted(false)
	domtest.Expect(t, env.GetNodeByID("appmenu-host-pill")).
		ToHaveTextContent("Host: In-Window MenuBar")
	if env.GetNodeByID("kite-menubar") == nil {
		t.Fatal("expected the in-window bar visible when the OS does not host the menu")
	}
}

func TestContextMenuButtonAndRightClick(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))
	click(t, env, "nav-menus")

	// Open via button click.
	click(t, env, "btn-context-menu")
	ctxMenu, _, open := env.ContextMenu()
	if !open {
		t.Fatal("expected context menu open after clicking Show Context Menu")
	}
	if _, ok := ctxMenu.FindByID("ctx-cycle-icon"); !ok {
		t.Fatal("expected ctx-cycle-icon in context menu")
	}
	if env.TriggerMenu("ctx-disabled") {
		t.Fatal("disabled context menu item should not trigger")
	}
	if _, _, stillOpen := env.ContextMenu(); !stillOpen {
		t.Fatal("context menu should remain open after disabled item attempt")
	}

	if !env.TriggerMenu("ctx-pin-panel") {
		t.Fatal("expected ctx-pin-panel to trigger")
	}
	if _, _, stillOpen := env.ContextMenu(); stillOpen {
		t.Fatal("expected context menu to close after triggering item")
	}
	expectContains(t, env, "event-log", "ContextMenu: tray panel pinned = true")

	// Open via right-click inside #context-zone.
	rightClick(t, env, "context-zone")
	if _, _, open := env.ContextMenu(); !open {
		t.Fatal("expected context menu open after right-clicking context-zone")
	}
	if !env.TriggerMenu("ctx-badge-active") {
		t.Fatal("expected ctx-badge-active submenu item to trigger")
	}
	if _, _, open := env.ContextMenu(); open {
		t.Fatal("expected context menu closed after ctx-badge-active")
	}
	expectContains(t, env, "event-log", "ContextMenu: tray badge -> Active")
	click(t, env, "nav-tray")
	domtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveTextContent("Active")
	if env.Tray().Icon().Template {
		t.Fatal("expected active tray badge icon to have Template=false")
	}
}

func TestDynamicTrayUpdates(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))
	click(t, env, "nav-tray")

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
	click(t, env, "btn-cycle-icon")
	domtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveTextContent("Active")
	if mt.Icon().Template {
		t.Fatal("expected Active tray icon to use Template=false")
	}

	click(t, env, "btn-cycle-icon")
	domtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveTextContent("Alert")
	if mt.Icon().Template {
		t.Fatal("expected Alert tray icon to use Template=false")
	}

	click(t, env, "btn-cycle-icon")
	domtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveTextContent("Idle")
	if !mt.Icon().Template {
		t.Fatal("expected Idle tray icon to return to Template=true")
	}

	// Cycle title & tooltip.
	click(t, env, "btn-cycle-title")
	if got := mt.Title(); got != "Kite: Ready" {
		t.Fatalf("updated tray title = %q, want %q", got, "Kite: Ready")
	}
	domtest.Expect(t, env.GetNodeByID("tray-title-readout")).
		ToHaveTextContent("Title: Kite: Ready (Template: true)")

	prevTip := mt.Tooltip()
	click(t, env, "btn-cycle-tooltip")
	if got := mt.Tooltip(); got == prevTip || got == "" {
		t.Fatalf("expected tray tooltip to change from %q, got %q", prevTip, got)
	}
}

func TestTrayBadgeIsSharedAcrossSurfaces(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))
	click(t, env, "nav-tray")

	expectContains(t, env, "tray-badge-also-in", "Also in:")

	click(t, env, "btn-tray-badge-alert")
	domtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveTextContent("Alert")
	if got := store.snapshot().Badge; got != badgeAlert {
		t.Fatalf("store badge = %v, want alert", got)
	}
	if env.Tray().Icon().Template {
		t.Fatal("expected the tray icon to follow the badge chip")
	}
	if item, ok := env.AppMenu().FindByID("menu-badge-alert"); !ok || !item.Checked {
		t.Fatalf("expected the app menu check item to follow the badge, got %+v", item)
	}
	expectContains(t, env, "event-log", "MainWindow: tray badge -> Alert")

	// The app menu drives the same state back into the tab.
	if !env.TriggerMenu("menu-badge-active") {
		t.Fatal("expected menu-badge-active to trigger")
	}
	domtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveTextContent("Active")
	expectContains(t, env, "event-log", "MenuBar: tray badge -> Active")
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
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))

	store.log("Clipboard: copied text (3 runes)")
	store.log("TrayPanel: Close")
	env.Flush()
	expectContains(t, env, "event-log", "clipboardClipboard: copied text (3 runes)")
	expectContains(t, env, "event-log", "panelTrayPanel: Close")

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
		Offscreen: offscreen.Config{Width: trayPanelWidth, Height: trayPanelHeight},
	})
	env.SetAutoHeight(true)
	uitest.Mount(t, env, TrayPanelView.Props(TrayPanelProps{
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
	domtest.Expect(t, env.GetNodeByID("panel-vis-state")).ToHaveTextContent("Paused while hidden")
	domtest.Expect(t, env.GetNodeByID("panel-open-count")).ToHaveTextContent("Opens: 0")

	// Left-click tray opens panel and increments the panel open counter.
	env.ClickTray(tray.ClickEvent{Button: tray.ButtonLeft})
	if !env.Visible() {
		t.Fatal("expected panel visible after left-click on tray")
	}
	domtest.Expect(t, env.GetNodeByID("panel-vis-state")).ToHaveTextContent("Active (visible)")
	domtest.Expect(t, env.GetNodeByID("panel-open-count")).ToHaveTextContent("Opens: 1")

	// Second left-click hides panel; third re-opens and increments count.
	env.ClickTray(tray.ClickEvent{Button: tray.ButtonLeft})
	if env.Visible() {
		t.Fatal("expected panel hidden after second left-click")
	}
	env.ClickTray(tray.ClickEvent{Button: tray.ButtonLeft})
	domtest.Expect(t, env.GetNodeByID("panel-open-count")).ToHaveTextContent("Opens: 2")

	// Adding and removing rows changes measured height for auto-height panels.
	hBase := env.MeasureContentHeight(trayPanelWidth)
	click(t, env, "panel-add-row")
	click(t, env, "panel-add-row")
	hGrown := env.MeasureContentHeight(trayPanelWidth)
	if hGrown <= hBase {
		t.Fatalf("expected panel height to grow after adding rows: base=%v grown=%v", hBase, hGrown)
	}
	click(t, env, "panel-remove-row")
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
		click(t, env, "panel-add-row")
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
	click(t, env, "panel-badge-alert")
	if got := store.snapshot().Badge; got != badgeAlert {
		t.Fatalf("store badge after panel chip = %v, want alert", got)
	}

	// Right-click tray menu actions update tray state and invoke host callbacks.
	mt := env.Tray()
	if !mt.TriggerMenu("tray-badge-alert") {
		t.Fatal("expected tray-badge-alert to trigger")
	}
	env.Flush()
	if mt.Icon().Template {
		t.Fatal("expected tray-badge-alert to set non-template alert icon")
	}
	if !mt.TriggerMenu("tray-show-main") || showMainCalls != 1 {
		t.Fatalf("expected tray-show-main to invoke ShowMainWindow (calls=%d)", showMainCalls)
	}
	if !mt.TriggerMenu("quit") || quitCalls != 1 {
		t.Fatalf("expected tray menu quit to invoke Quit (calls=%d)", quitCalls)
	}
}

func TestTrayOnlyOmitsShowMainWindow(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.NewTrayPanel(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: trayPanelWidth, Height: trayPanelHeight},
	})
	uitest.Mount(t, env, TrayPanelView.Props(TrayPanelProps{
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
		Offscreen: offscreen.Config{
			Width:          mainWindowWidth,
			Height:         mainWindowHeight,
			ColorScheme:    gfx.ColorSchemeLight,
			Backdrop:       gfx.BackdropWindow,
			BackdropActive: false,
		},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))
	click(t, env, "nav-window")

	domtest.Expect(t, env.GetNodeByID("cap-backdrop-pill")).ToHaveTextContent("Backdrop: Opaque")
	if got := env.LastScene().CanvasColor(); got.A != 1 {
		t.Fatalf("inactive backdrop canvas alpha = %v, want 1", got.A)
	}

	// Activating native backdrop after initial mount must paint no canvas.
	env.SetBackdropActive(true)
	domtest.Expect(t, env.GetNodeByID("cap-backdrop-pill")).ToHaveTextContent("Backdrop: Window")
	if got := env.LastScene().CanvasColor(); got.A != 0 {
		t.Fatalf("active backdrop canvas alpha = %v, want 0", got.A)
	}

	// The header switch is the only place the theme preference lives.
	click(t, env, "cap-pref-dark")
	if got := env.Theme().Scheme; got != gfx.ColorSchemeDark {
		t.Fatalf("after clicking Dark chip, scheme = %v, want dark", got)
	}
	if got := env.LastScene().CanvasColor(); got.A != 0 {
		t.Fatalf("dark active backdrop canvas alpha = %v, want 0", got.A)
	}
	click(t, env, "cap-pref-system")

	click(t, env, "btn-win-backdrop-sidebar")
	if got := env.EffectiveBackdrop(); got != gfx.BackdropSidebar {
		t.Fatalf("after clicking Sidebar chip, EffectiveBackdrop = %v, want sidebar", got)
	}
	domtest.Expect(t, env.GetNodeByID("cap-backdrop-pill")).ToHaveTextContent("Backdrop: Sidebar")

	// The glass card previews the CSS backdrop filter in a modal overlay.
	click(t, env, "btn-css-blur-24")
	click(t, env, "btn-toggle-css-glass")
	if env.GetNodeByID("css-glass-dialog") == nil {
		t.Fatal("expected css-glass-dialog to open")
	}
	click(t, env, "btn-close-css-glass")
	if env.GetNodeByID("css-glass-dialog") != nil {
		t.Fatal("expected css-glass-dialog to close")
	}

	click(t, env, "btn-win-backdrop-opaque")
	domtest.Expect(t, env.GetNodeByID("cap-backdrop-pill")).ToHaveTextContent("Backdrop: Opaque")
	if got := env.LastScene().CanvasColor(); got.A != 1 {
		t.Fatalf("opaque backdrop canvas alpha = %v, want 1", got.A)
	}
}

func TestTrayPanelBackdropLivesInTrayTab(t *testing.T) {
	store := newCapabilitiesStore()
	var panelBackdrops []gfx.Backdrop
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{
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

	click(t, env, "nav-window")
	if env.GetNodeByID("btn-panel-backdrop-opaque") != nil {
		t.Fatal("did not expect the panel backdrop in the Window tab")
	}

	click(t, env, "nav-tray")
	click(t, env, "btn-panel-backdrop-opaque")
	if len(panelBackdrops) != 1 || panelBackdrops[0] != gfx.BackdropOpaque {
		t.Fatalf("panelBackdrops = %v, want [opaque]", panelBackdrops)
	}
	if got := store.snapshot().PanelBackdrop; got != gfx.BackdropOpaque {
		t.Fatalf("store panel backdrop = %v, want opaque", got)
	}
	expectContains(t, env, "event-log", "TrayPanel: backdrop -> opaque")
	// The main window backdrop is independent of the panel backdrop.
	if got := env.EffectiveBackdrop(); got != gfx.BackdropWindow {
		t.Fatalf("main window backdrop drifted to %v after panel backdrop change", got)
	}
}
