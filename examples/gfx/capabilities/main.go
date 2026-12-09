package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"runtime"
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

type AppProps struct {
	Store     *capabilitiesStore
	Actions   hostActions
	Clipboard gfx.Clipboard
}

var capabilitySections = []demoutil.NavItem{
	{
		ID:      string(tabAll),
		Label:   "1. Overview",
		Title:   "Desktop Capabilities",
		Summary: "Menus, Context Menu, System Tray, Floating Panel, Backdrops, Clipboard & Launcher.",
	},
	{
		ID:      string(tabMenus),
		Label:   "2. Menus",
		Title:   "Menus & Context Menu",
		Summary: "Declarative menu bars, portable shortcuts, and native or overlay context menus.",
	},
	{
		ID:      string(tabTray),
		Label:   "3. Tray & Panel",
		Title:   "System Tray & Panel",
		Summary: "Dynamic tray icon, title, tooltip updates, and auto-height floating tray panel.",
	},
	{
		ID:      string(tabAppearance),
		Label:   "4. Appearance",
		Title:   "Theme & Native Backdrops",
		Summary: "App color-scheme overrides, per-surface OS backdrops, and declarative style.Q().Backdrop() rules.",
	},
	{
		ID:      string(tabClipboard),
		Label:   "5. Clipboard",
		Title:   "Clipboard Workbench",
		Summary: "Read and write plain text, list MIME formats, read/write custom MIME payloads, and inspect paste events.",
	},
	{
		ID:      string(tabOpen),
		Label:   "6. Launcher",
		Title:   "Resource Launcher",
		Summary: "Open URLs in the default browser, open local files or directories, and reveal paths in the file manager.",
	},
}

var App = kitex.FC("CapabilitiesApp", func(p AppProps) kitex.Node {
	store := p.Store
	if store == nil {
		store = kitex.UseMemo(newCapabilitiesStore)
	}
	snap := useCapabilitiesStore(store)
	th := gfx.UseTheme()
	effectiveBackdrop := gfx.UseBackdrop()
	pal := resolveThemePalette(th)
	s := themed(pal)

	// Declarative backdrop rules: transparent page under any active backdrop,
	// frosted glass cards & inner wells under full-window/panel backdrops
	// (automatically solid under Sidebar or None).
	s.Page = s.Page.Media(style.Q().Backdrop(), style.S().Background(style.Transparent))
	fullBackdropQ := style.Q().Backdrop(style.BackdropWindow, style.BackdropPanel)
	darkFullBackdropQ := style.Q().Dark().Backdrop(style.BackdropWindow, style.BackdropPanel)
	s = applyGlassBackdropStyles(s, snap.SurfaceOpacity, fullBackdropQ, darkFullBackdropQ)

	tr := gfx.UseTray()
	getDoc := gfx.UseDocument()
	appMenuHosted := gfx.UseAppMenuHosted()

	kitex.UseEffect(func() {
		store.update(func(st *capabilitiesSnapshot) {
			st.AppMenuHosted = appMenuHosted
			if st.AppMenuPref == appMenuCustom {
				st.InWindowBar = true
			} else {
				st.InWindowBar = !appMenuHosted
			}
		})
	}, appMenuHosted)

	appMenu := buildMainMenuBar(store, snap, p.Actions)
	gfx.UseAppMenu(appMenu)

	// Push initial/updated tray metadata when mounted directly on a single engine (e.g. gfxtest).
	kitex.UseEffect(func() {
		if tr != nil {
			tr.SetIcon(snap.TrayIcon())
			tr.SetTitle(snap.TrayTitle())
			tr.SetTooltip(snap.TrayTooltip())
		}
	}, tr, snap.Badge, snap.TitleIdx, snap.TooltipIdx)

	showContextMenu := func(x, y float32) {
		doc := getDoc()
		if doc == nil {
			return
		}
		if host, ok := dom.HostAs[contextMenuHost](doc); ok {
			ctxMenu := buildContextMenu(store, store.snapshot(), p.Actions, tr)
			host.ShowContextMenu(ctxMenu, x, y)
			store.log(fmt.Sprintf("ContextMenu: opened at (%.0f, %.0f)", x, y))
		}
	}

	setThemePref := func(pref gfx.Preference) {
		store.log("Theme: preference -> " + pref.String())
		if p.Actions.SetColorSchemePreference != nil {
			p.Actions.SetColorSchemePreference(pref)
			return
		}
		if doc := getDoc(); doc != nil {
			if host, ok := dom.HostAs[interface{ SetColorSchemePreference(gfx.Preference) }](doc); ok {
				host.SetColorSchemePreference(pref)
			}
		}
	}

	setMainBackdrop := func(b gfx.Backdrop) {
		active := false
		if p.Actions.SetMainBackdrop != nil {
			active = p.Actions.SetMainBackdrop(b)
		} else if doc := getDoc(); doc != nil {
			if host, ok := dom.HostAs[interface{ SetBackdrop(gfx.Backdrop) bool }](doc); ok {
				active = host.SetBackdrop(b)
			}
		}
		store.log(fmt.Sprintf("MainWindow: backdrop -> %s (active=%v)", b, active))
	}

	setPanelBackdrop := func(b gfx.Backdrop) {
		active := false
		if p.Actions.SetPanelBackdrop != nil {
			active = p.Actions.SetPanelBackdrop(b)
		}
		store.update(func(st *capabilitiesSnapshot) {
			st.PanelBackdrop = b
			msg := fmt.Sprintf("TrayPanel: backdrop -> %s (active=%v)", b, active)
			st.LastMenuEvent = msg
			store.appendLogLocked(st, msg)
		})
	}

	var topBar kitex.Node = kitex.Empty()
	if snap.InWindowBar {
		topBar = gfx.MenuBar.Props(gfx.MenuBarProps{
			ID:   "window-menubar",
			Menu: appMenu,
		})
	}

	curSection := capabilitySections[0]
	for _, sec := range capabilitySections {
		if sec.ID == string(snap.ActiveTab) {
			curSection = sec
			break
		}
	}

	var cards []kitex.Node
	if snap.ActiveTab == tabAll || snap.ActiveTab == tabMenus {
		cards = append(cards,
			MenusSection.Props(SectionProps{Store: store, Snap: snap, Styles: s, Palette: pal, Actions: p.Actions}),
			ContextMenuSection.Props(ContextSectionProps{
				Store:           store,
				Snap:            snap,
				Styles:          s,
				Actions:         p.Actions,
				ShowContextMenu: showContextMenu,
			}),
		)
	}
	if snap.ActiveTab == tabAll || snap.ActiveTab == tabTray {
		cards = append(cards,
			TraySection.Props(TraySectionProps{
				Store:   store,
				Snap:    snap,
				Styles:  s,
				Palette: pal,
				Actions: p.Actions,
				Tray:    tr,
			}),
			TrayPanelSection.Props(TraySectionProps{
				Store:   store,
				Snap:    snap,
				Styles:  s,
				Actions: p.Actions,
				Tray:    tr,
			}),
		)
	}
	if snap.ActiveTab == tabAll {
		cards = append(cards,
			ClipboardSection.Props(ClipboardSectionProps{
				Store:     store,
				Styles:    s,
				Clipboard: p.Clipboard,
				Compact:   true,
			}),
			OpenSection.Props(OpenSectionProps{
				Store:   store,
				Styles:  s,
				Actions: p.Actions,
			}),
		)
	}

	var clipboardNode kitex.Node = kitex.Empty()
	if snap.ActiveTab == tabClipboard {
		clipboardNode = ClipboardSection.Props(ClipboardSectionProps{
			Store:     store,
			Styles:    s,
			Clipboard: p.Clipboard,
		})
	}
	var openNode kitex.Node = kitex.Empty()
	if snap.ActiveTab == tabOpen {
		openNode = OpenSection.Props(OpenSectionProps{
			Store:   store,
			Styles:  s,
			Actions: p.Actions,
		})
	}
	var appearanceNode kitex.Node = kitex.Empty()
	if snap.ActiveTab == tabAll || snap.ActiveTab == tabAppearance {
		appearanceNode = AppearanceSection.Props(AppearanceSectionProps{
			Store:            store,
			Snap:             snap,
			Styles:           s,
			Theme:            th,
			MainBackdrop:     effectiveBackdrop,
			SetThemePref:     setThemePref,
			SetMainBackdrop:  setMainBackdrop,
			SetPanelBackdrop: setPanelBackdrop,
		})
	}

	var gridNode kitex.Node = kitex.Empty()
	if len(cards) > 0 {
		gridNode = gfx.View(gfx.ViewProps{ID: "sections-grid", Style: s.Grid}, cards...)
	}

	prefDefs := []struct {
		pref  gfx.Preference
		label string
	}{
		{gfx.PreferenceSystem, "System"},
		{gfx.PreferenceLight, "Light"},
		{gfx.PreferenceDark, "Dark"},
	}
	headerControls := make([]kitex.Node, 0, len(prefDefs)+1)
	for _, pd := range prefDefs {
		pref := pd.pref
		btnStyle := s.Chip
		if th.Preference == pref {
			btnStyle = s.ChipActive
		}
		headerControls = append(headerControls, gfx.Button(gfx.ButtonProps{
			ID:      "cap-pref-" + pref.String(),
			Style:   btnStyle,
			OnPress: func() { setThemePref(pref) },
		}, kitex.Text(pd.label)))
	}

	headerControls = append(headerControls,
		gfx.View(gfx.ViewProps{ID: "cap-backdrop-pill", Style: s.Pill}, kitex.Text(backdropDisplayLabel(effectiveBackdrop))),
	)

	return gfx.View(gfx.ViewProps{ID: "page", Style: s.Page},
		topBar,
		gfx.View(gfx.ViewProps{
			Style: style.S().
				Flex(1, 1, style.Px(0)).
				Width(style.Pct(100)).
				MinHeight(style.Px(0)),
		},
			demoutil.Showcase.Props(demoutil.ShowcaseProps{
				Brand:        "Capabilities",
				Eyebrow:      "KITE  /  GFX",
				SidebarWidth: 204,
				Hint:         "Menus, Context Menu, Tray, Backdrops, Clipboard & Launcher (" + pal.Name + " theme).",
				Items:        capabilitySections,
				ActiveID:     curSection.ID,
				OnSelect:     func(id string) { store.update(func(st *capabilitiesSnapshot) { st.ActiveTab = sectionTab(id) }) },
				Title:        curSection.Title,
				Summary:      curSection.Summary,
				HeaderExtra:  gfx.View(gfx.ViewProps{Style: s.WrapRow}, headerControls...),
			},
				gridNode,
				clipboardNode,
				openNode,
				appearanceNode,
				EventLogSection.Props(SectionProps{Store: store, Snap: snap, Styles: s, Palette: pal}),
			),
		),
	)
})

var EventLogSection = kitex.FC("EventLogSection", func(p SectionProps) kitex.Node {
	s := p.Styles
	lines := make([]kitex.Node, 0, len(p.Snap.Events))
	for _, ev := range slices.Backward(p.Snap.Events) {
		lines = append(lines, gfx.View(gfx.ViewProps{Style: s.LogLine}, kitex.Text(ev)))
	}
	if len(lines) == 0 {
		lines = append(lines, gfx.View(gfx.ViewProps{Style: s.LogLine}, kitex.Text("No events recorded.")))
	}

	return gfx.View(gfx.ViewProps{ID: "card-log", Style: s.LogCard},
		gfx.View(gfx.ViewProps{Style: s.LogHeader},
			gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("Event Log")),
			gfx.Button(gfx.ButtonProps{
				ID:      "btn-clear-log",
				Style:   s.Chip,
				OnPress: func() { p.Store.clearLog() },
			}, kitex.Text("Clear")),
		),
		gfx.View(gfx.ViewProps{ID: "event-log", Style: s.LogWell}, lines...),
	)
})

// --- Entrypoints -------------------------------------------------------------

func runTrayOnly(store *capabilitiesStore) error {
	var eng *gfx.Engine
	actions := hostActions{
		HidePanel: func() {
			if eng != nil {
				eng.SetVisible(false)
			}
		},
		Quit: func() {
			if eng != nil {
				eng.Close()
			}
		},
	}

	cfg := gfx.TrayPanelConfig{
		Panel: gfx.PanelConfig{
			Width:      trayPanelWidth,
			Height:     trayPanelHeight,
			AutoHeight: gfx.HeightRange{Min: trayPanelMinH, Max: trayPanelMaxH},
			Backdrop:   gfx.BackdropPanel,
		},
		Tray: gfx.TrayConfig{
			Icon:    trayIconFor(badgeIdle),
			Title:   trayTitles[0],
			Tooltip: "Kite Capabilities (Tray Only)",
			Menu:    buildTrayMenu(store, store.snapshot(), actions, true),
		},
	}
	if runtime.GOOS == "js" {
		cfg.Tray.Backend = tray.NewMemoryTray()
	}

	eng = gfx.New(gfx.TrayPanel(cfg))
	gfx.CreateRoot(eng).Render(TrayPanelView.Props(TrayPanelProps{
		Store:    store,
		Actions:  actions,
		TrayOnly: true,
	}))
	return eng.Run(context.Background())
}

func runMultiSurface(store *capabilitiesStore, customMenus bool) error {
	app := gfx.NewApp()

	var mainWin *gfx.WindowHandle
	var panel *gfx.PanelHandle
	var trayHandle *gfx.TrayHandle

	actions := hostActions{
		ShowMainWindow: func() {
			if mainWin != nil {
				mainWin.Show()
			}
		},
		HideMainWindow: func() {
			if mainWin != nil {
				mainWin.Hide()
			}
		},
		TogglePanel: func() {
			if panel != nil {
				panel.Toggle()
			}
		},
		HidePanel: func() {
			if panel != nil {
				panel.Hide()
			}
		},
		SetPanelPinned: func(v bool) {
			if panel != nil {
				panel.SetPinned(v)
			}
		},
		SetContextMenuPreference: func(p gfx.ContextMenuPreference) gfx.ContextMenuPreference {
			if mainWin != nil {
				mainWin.SetContextMenuPreference(p)
				return mainWin.ContextMenuPreference()
			}
			return p
		},
		SetColorSchemePreference: func(pref gfx.Preference) {
			app.SetColorSchemePreference(pref)
		},
		SetMainBackdrop: func(b gfx.Backdrop) bool {
			if mainWin != nil {
				return mainWin.SetBackdrop(b)
			}
			return false
		},
		SetPanelBackdrop: func(b gfx.Backdrop) bool {
			if panel != nil {
				return panel.SetBackdrop(b)
			}
			return false
		},
		UpdateTray: func(snap capabilitiesSnapshot) {
			if trayHandle != nil {
				trayHandle.SetIcon(snap.TrayIcon())
				trayHandle.SetTitle(snap.TrayTitle())
				trayHandle.SetTooltip(snap.TrayTooltip())
			}
		},
		Quit: func() {
			app.Quit()
		},
	}

	initialSnap := store.snapshot()
	ctxPref := gfx.ContextMenuAuto
	if customMenus {
		ctxPref = gfx.ContextMenuCustom
	}
	mainWin = app.AddWindow(gfx.WindowConfig{
		Title:                 "Kite Capabilities",
		Width:                 mainWindowWidth,
		Height:                mainWindowHeight,
		Backdrop:              gfx.BackdropWindow,
		ContextMenuPreference: ctxPref,
		AppMenu:               buildMainMenuBar(store, initialSnap, actions),
	})
	mainWin.SetCloseHides(true)

	panel = app.AddPanel(gfx.PanelConfig{
		Width:      trayPanelWidth,
		Height:     trayPanelHeight,
		AutoHeight: gfx.HeightRange{Min: trayPanelMinH, Max: trayPanelMaxH},
		Backdrop:   gfx.BackdropPanel,
	})

	trayCfg := gfx.TrayConfig{
		Icon:    initialSnap.TrayIcon(),
		Title:   initialSnap.TrayTitle(),
		Tooltip: initialSnap.TrayTooltip(),
		Menu:    buildTrayMenu(store, initialSnap, actions, false),
		OnClick: func(ev tray.ClickEvent) {
			store.log(fmt.Sprintf("Tray: click (button=%v)", ev.Button))
		},
	}
	if runtime.GOOS == "js" {
		trayCfg.Backend = tray.NewMemoryTray()
	}
	trayHandle = app.AddTray(trayCfg)
	trayHandle.BindPanel(panel)

	gfx.CreateRoot(mainWin.Engine()).Render(App.Props(AppProps{
		Store:   store,
		Actions: actions,
	}))
	gfx.CreateRoot(panel.Engine()).Render(TrayPanelView.Props(TrayPanelProps{
		Store:    store,
		Actions:  actions,
		TrayOnly: false,
	}))

	return app.Run(context.Background())
}

func main() {
	trayOnly := flag.Bool("tray-only", false, "run as a tray-panel-only accessory app without a main window")
	customMenus := flag.Bool("custom-menus", false, "prefer Kite GPU floating popups for context menus instead of OS-native context menus")
	flag.Parse()

	store := newCapabilitiesStore()
	if *customMenus {
		store.update(func(st *capabilitiesSnapshot) {
			st.ContextMenuPref = gfx.ContextMenuCustom
		})
	}
	var err error
	if *trayOnly {
		err = runTrayOnly(store)
	} else {
		err = runMultiSurface(store, *customMenus)
	}
	if err != nil && !errors.Is(err, gfx.ErrUnsupportedPlatform) {
		log.Fatal(err)
	}
	if errors.Is(err, gfx.ErrUnsupportedPlatform) {
		snap := store.snapshot()
		fmt.Printf("Kite Capabilities: unsupported native platform (%s/%s); badge=%s title=%q\n",
			runtime.GOOS, runtime.GOARCH, snap.Badge.Label(), snap.TrayTitle())
	}
}
