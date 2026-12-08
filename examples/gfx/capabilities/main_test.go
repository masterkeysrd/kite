package main

import (
	"image"
	"runtime"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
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
	env.Engine.SendMouse(x, y, event.ButtonRight, false, false)
	env.Engine.SendMouse(x, y, event.ButtonRight, true, false)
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

func pageBrightness(env *gfxtest.Environment) float32 {
	bg := env.LastScene().Quads[0].Background
	return (bg.R + bg.G + bg.B) / 3
}

func TestMainWindowRendersAndAdaptsColorScheme(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, mainWindowWidth, mainWindowHeight, gfx.WithColorScheme(gfx.ColorSchemeLight))
	env.Render(App.Props(AppProps{Store: store}))

	for _, id := range []string{"card-menus", "card-context", "card-tray", "card-panel", "card-log"} {
		if env.GetNodeByID(id) == nil {
			t.Fatalf("expected section card %q to render", id)
		}
	}
	if pageBrightness(env) < 0.5 {
		t.Fatal("expected light background initially")
	}

	env.Engine.SetColorScheme(gfx.ColorSchemeDark)
	env.Flush()
	if pageBrightness(env) >= 0.5 {
		t.Fatal("expected dark background after SetColorScheme(ColorSchemeDark)")
	}
	expectContains(t, env, "page", "dark theme")

	// Sidebar sections filter visible cards cleanly.
	click(t, env, "nav-menus")
	if env.GetNodeByID("card-menus") == nil || env.GetNodeByID("card-context") == nil {
		t.Fatal("expected menu cards in Menus tab")
	}
	if env.GetNodeByID("card-tray") != nil || env.GetNodeByID("card-panel") != nil {
		t.Fatal("did not expect tray cards in Menus tab")
	}

	click(t, env, "nav-tray")
	if env.GetNodeByID("card-tray") == nil || env.GetNodeByID("card-panel") == nil {
		t.Fatal("expected tray cards in Tray tab")
	}
	if env.GetNodeByID("card-menus") != nil {
		t.Fatal("did not expect menu card in Tray tab")
	}

	click(t, env, "nav-all")
	if env.GetNodeByID("card-menus") == nil || env.GetNodeByID("card-tray") == nil {
		t.Fatal("expected all cards restored in Overview tab")
	}
}

func TestMenuBarAndShortcuts(t *testing.T) {
	store := newCapabilitiesStore()
	var quitCalls, hideCalls int
	var styleChanges []gfx.MenuStyle
	env := gfxtest.New(t, mainWindowWidth, mainWindowHeight)
	env.Render(App.Props(AppProps{
		Store: store,
		Actions: hostActions{
			Quit:           func() { quitCalls++ },
			HideMainWindow: func() { hideCalls++ },
			SetMenuStyle: func(st gfx.MenuStyle) gfx.MenuStyle {
				styleChanges = append(styleChanges, st)
				return st
			},
		},
	}))

	mb := env.MenuBar()
	for _, id := range []string{
		"file-new", "file-refresh", "close", "minimize", "about", "quit",
		"cut", "copy", "paste", "edit-clear-log",
		"view-auto-refresh", "view-compact", "view-disabled",
		"act-cycle-icon", "act-cycle-title", "act-toggle-panel", "menu-badge-active",
	} {
		if _, ok := mb.FindByID(id); !ok {
			t.Fatalf("expected menu bar item %q", id)
		}
	}

	if item, ok := mb.FindByID("view-auto-refresh"); !ok || !item.Checked {
		t.Fatalf("expected view-auto-refresh initially checked, got %+v (ok=%v)", item, ok)
	}
	if env.TriggerMenu("view-disabled") {
		t.Fatal("expected disabled menu item to return false on TriggerMenu")
	}

	if !env.TriggerMenu("view-auto-refresh") {
		t.Fatal("expected TriggerMenu(view-auto-refresh) to succeed")
	}
	if item, ok := env.MenuBar().FindByID("view-auto-refresh"); !ok || item.Checked {
		t.Fatalf("expected view-auto-refresh unchecked after trigger, got %+v", item)
	}
	gfxtest.Expect(t, env.GetNodeByID("btn-toggle-autorefresh")).ToHaveTextContent("Auto-Refresh: Off")
	expectContains(t, env, "event-log", "MenuBar: Auto-Refresh = false")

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

	// Start with simulated native menus so the toggle exercises Native -> Custom -> Native.
	env.SetMenuStyle(gfx.MenuStyleNative)
	gfxtest.Expect(t, env.GetNodeByID("btn-toggle-menu-style")).ToHaveTextContent("Menus: Native")
	if env.GetNodeByID("window-menubar") != nil {
		t.Fatal("expected in-window MenuBar hidden under MenuStyleNative")
	}
	click(t, env, "btn-toggle-menu-style")
	gfxtest.Expect(t, env.GetNodeByID("btn-toggle-menu-style")).ToHaveTextContent("Menus: Custom")
	if env.GetNodeByID("window-menubar") == nil {
		t.Fatal("expected in-window MenuBar visible after switching to Custom Menus")
	}
	click(t, env, "btn-toggle-menu-style")
	gfxtest.Expect(t, env.GetNodeByID("btn-toggle-menu-style")).ToHaveTextContent("Menus: Native")
	if len(styleChanges) != 2 || styleChanges[0] != gfx.MenuStyleCustom || styleChanges[1] != gfx.MenuStyleNative {
		t.Fatalf("styleChanges = %v, want [MenuStyleCustom MenuStyleNative]", styleChanges)
	}
}

func TestContextMenuButtonAndRightClick(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, mainWindowWidth, mainWindowHeight)
	env.Render(App.Props(AppProps{Store: store}))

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

	if !env.TriggerMenu("ctx-auto-refresh") {
		t.Fatal("expected ctx-auto-refresh to trigger")
	}
	if _, _, stillOpen := env.ContextMenu(); stillOpen {
		t.Fatal("expected context menu to close after triggering item")
	}
	gfxtest.Expect(t, env.GetNodeByID("btn-toggle-autorefresh")).ToHaveTextContent("Auto-Refresh: Off")
	expectContains(t, env, "event-log", "ContextMenu: Auto-Refresh = false")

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
	gfxtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveTextContent("Active")
	if env.Tray().Icon().Template {
		t.Fatal("expected active tray badge icon to have Template=false")
	}
}

func TestDynamicTrayUpdates(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, mainWindowWidth, mainWindowHeight)
	env.Render(App.Props(AppProps{Store: store}))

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
	gfxtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveTextContent("Active")
	if mt.Icon().Template {
		t.Fatal("expected Active tray icon to use Template=false")
	}

	click(t, env, "btn-cycle-icon")
	gfxtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveTextContent("Alert")
	if mt.Icon().Template {
		t.Fatal("expected Alert tray icon to use Template=false")
	}

	click(t, env, "btn-cycle-icon")
	gfxtest.Expect(t, env.GetNodeByID("tray-badge-pill")).ToHaveTextContent("Idle")
	if !mt.Icon().Template {
		t.Fatal("expected Idle tray icon to return to Template=true")
	}

	// Cycle title & tooltip.
	click(t, env, "btn-cycle-title")
	if got := mt.Title(); got != "Kite: Ready" {
		t.Fatalf("updated tray title = %q, want %q", got, "Kite: Ready")
	}
	gfxtest.Expect(t, env.GetNodeByID("tray-title-readout")).ToHaveTextContent("Title: Kite: Ready (Template: true)")

	prevTip := mt.Tooltip()
	click(t, env, "btn-cycle-tooltip")
	if got := mt.Tooltip(); got == prevTip || got == "" {
		t.Fatalf("expected tray tooltip to change from %q, got %q", prevTip, got)
	}
}

func TestTrayPanelVisibilityAutoHeightAndTrayMenu(t *testing.T) {
	store := newCapabilitiesStore()
	var showMainCalls, quitCalls int
	env := gfxtest.NewTrayPanel(t, trayPanelWidth, trayPanelHeight)
	env.SetAutoHeight(true)
	env.Render(TrayPanelView.Props(TrayPanelProps{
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
	gfxtest.Expect(t, env.GetNodeByID("panel-vis-state")).ToHaveTextContent("Paused while hidden")
	gfxtest.Expect(t, env.GetNodeByID("panel-open-count")).ToHaveTextContent("Opens: 0")

	// Left-click tray opens panel and increments UseVisible open counter.
	env.ClickTray(tray.ClickEvent{Button: tray.ButtonLeft})
	if !env.Visible() {
		t.Fatal("expected panel visible after left-click on tray")
	}
	gfxtest.Expect(t, env.GetNodeByID("panel-vis-state")).ToHaveTextContent("Active (visible)")
	gfxtest.Expect(t, env.GetNodeByID("panel-open-count")).ToHaveTextContent("Opens: 1")

	// Second left-click hides panel; third re-opens and increments count.
	env.ClickTray(tray.ClickEvent{Button: tray.ButtonLeft})
	if env.Visible() {
		t.Fatal("expected panel hidden after second left-click")
	}
	env.ClickTray(tray.ClickEvent{Button: tray.ButtonLeft})
	gfxtest.Expect(t, env.GetNodeByID("panel-open-count")).ToHaveTextContent("Opens: 2")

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
		t.Fatalf("expected panel height to shrink after removing row: grown=%v shrunk=%v", hGrown, hShrunk)
	}

	// Adding many rows must scroll inside #panel-notes instead of exceeding trayPanelMaxH.
	for range 10 {
		click(t, env, "panel-add-row")
	}
	hMany := env.MeasureContentHeight(trayPanelWidth)
	if hMany > trayPanelMaxH {
		t.Fatalf("expected panel content height (%v) <= trayPanelMaxH (%v) so footer never crops", hMany, trayPanelMaxH)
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
	env := gfxtest.NewTrayPanel(t, trayPanelWidth, trayPanelHeight)
	env.Render(TrayPanelView.Props(TrayPanelProps{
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

func TestProceduralIconsHaveExpectedDimensionsAndPixels(t *testing.T) {
	for _, state := range []trayBadgeState{badgeIdle, badgeActive, badgeAlert} {
		ic := trayIconFor(state)
		rgba, ok := ic.Image.(*image.RGBA)
		if !ok {
			t.Fatalf("trayIconFor(%v) type = %T, want *image.RGBA", state, ic.Image)
		}
		if got := rgba.Bounds().Size(); got != image.Pt(22, 22) {
			t.Fatalf("trayIconFor(%v) size = %v, want 22x22", state, got)
		}
		if wantTemplate := state == badgeIdle; ic.Template != wantTemplate {
			t.Fatalf("trayIconFor(%v).Template = %v, want %v", state, ic.Template, wantTemplate)
		}
		if !hasNonTransparentPixel(rgba) {
			t.Fatalf("trayIconFor(%v) produced an empty transparent image", state)
		}
	}

	for name, img := range actionIcons {
		rgba, ok := img.(*image.RGBA)
		if !ok {
			t.Fatalf("actionIcons[%q] type = %T, want *image.RGBA", name, img)
		}
		if got := rgba.Bounds().Size(); got != image.Pt(16, 16) {
			t.Fatalf("actionIcons[%q] size = %v, want 16x16", name, got)
		}
		if !hasNonTransparentPixel(rgba) {
			t.Fatalf("actionIcons[%q] produced an empty transparent image", name)
		}
	}

	if got := badgeIdle.Label(); !strings.EqualFold(got, "idle") {
		t.Fatalf("badgeIdle.Label() = %q", got)
	}
}

func hasNonTransparentPixel(img *image.RGBA) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y).A > 0 {
				return true
			}
		}
	}
	return false
}

func TestCapabilitiesThemeAndBackdrop(t *testing.T) {
	store := newCapabilitiesStore()
	var panelBackdrops []gfx.Backdrop
	// Start with pre-window defaults (Light, backdrop inactive) just like main()
	// before app.Run() opens the native window, then activate native backdrop.
	env := gfxtest.New(t, mainWindowWidth, mainWindowHeight,
		gfx.WithColorScheme(gfx.ColorSchemeLight),
		gfx.WithInitialBackdrop(gfx.BackdropWindow, false),
	)
	env.Render(App.Props(AppProps{
		Store: store,
		Actions: hostActions{
			SetPanelBackdrop: func(b gfx.Backdrop) bool {
				panelBackdrops = append(panelBackdrops, b)
				return b != gfx.BackdropNone
			},
		},
	}))

	gfxtest.Expect(t, env.GetNodeByID("cap-backdrop-pill")).ToHaveTextContent("Backdrop: Opaque")
	if got := env.LastScene().ClearColor; got.A != 1 {
		t.Fatalf("inactive backdrop clear alpha = %v, want 1", got.A)
	}

	// Activating native backdrop after initial mount must clear to transparent.
	env.SetBackdropActive(true)
	gfxtest.Expect(t, env.GetNodeByID("cap-backdrop-pill")).ToHaveTextContent("Backdrop: Window")
	if got := env.LastScene().ClearColor; got.A != 0 {
		t.Fatalf("active backdrop clear alpha = %v, want 0", got.A)
	}

	click(t, env, "cap-pref-dark")
	if got := env.Theme().Scheme; got != gfx.ColorSchemeDark {
		t.Fatalf("after clicking Dark chip, scheme = %v, want dark", got)
	}
	if got := env.LastScene().ClearColor; got.A != 0 {
		t.Fatalf("dark active backdrop clear alpha = %v, want 0", got.A)
	}

	// Switch to Appearance section and test live per-surface backdrop controls.
	click(t, env, "nav-appearance")
	if env.GetNodeByID("card-appearance") == nil {
		t.Fatal("expected card-appearance in Appearance tab")
	}
	if env.GetNodeByID("card-menus") != nil {
		t.Fatal("did not expect card-menus in Appearance tab")
	}

	click(t, env, "btn-win-backdrop-sidebar")
	if got := env.EffectiveBackdrop(); got != gfx.BackdropSidebar {
		t.Fatalf("after clicking Sidebar chip, EffectiveBackdrop = %v, want sidebar", got)
	}
	gfxtest.Expect(t, env.GetNodeByID("cap-backdrop-pill")).ToHaveTextContent("Backdrop: Sidebar")

	click(t, env, "btn-panel-backdrop-none")
	if len(panelBackdrops) != 1 || panelBackdrops[0] != gfx.BackdropNone {
		t.Fatalf("panelBackdrops = %v, want [none]", panelBackdrops)
	}
	// Main window backdrop remains Sidebar while tray panel switched to None.
	if got := env.EffectiveBackdrop(); got != gfx.BackdropSidebar {
		t.Fatalf("main window backdrop drifted to %v after panel backdrop change", got)
	}

	click(t, env, "btn-surface-ultra")
	expectContains(t, env, "event-log", "Appearance: card surface -> ultra")

	click(t, env, "btn-surface-glass")
	expectContains(t, env, "event-log", "Appearance: card surface -> glass")

	click(t, env, "btn-toggle-css-glass")
	if env.GetNodeByID("css-glass-dialog") == nil {
		t.Fatal("expected css-glass-dialog to open")
	}
	click(t, env, "btn-css-blur-24")
	click(t, env, "btn-css-alpha-46")
	click(t, env, "btn-close-css-glass")
	if env.GetNodeByID("css-glass-dialog") != nil {
		t.Fatal("expected css-glass-dialog to close")
	}

	click(t, env, "btn-win-backdrop-none")
	gfxtest.Expect(t, env.GetNodeByID("cap-backdrop-pill")).ToHaveTextContent("Backdrop: Opaque")
	if got := env.LastScene().ClearColor; got.A != 1 {
		t.Fatalf("opaque backdrop clear alpha = %v, want 1", got.A)
	}
}
