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

// AppStyle holds the styles for App.
type AppStyle struct {
	Content style.Style
}

var appStyle = AppStyle{
	Content: style.S().
		Flex(1, 1, style.Px(0)).
		Width(style.Pct(100)).
		MinHeight(style.Px(0)),
}

// App is the capabilities showcase: menus, tray, appearance, clipboard and launcher.
var App = kitex.FC("CapabilitiesApp", func(p AppProps) kitex.Node {
	l := appStyle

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
	s = applyPageBackgroundOpacity(s, pal, snap.BgOpacity)
	fullBackdropQ := style.Q().Backdrop(style.BackdropWindow, style.BackdropPanel)
	darkFullBackdropQ := style.Q().Dark().Backdrop(style.BackdropWindow, style.BackdropPanel)
	s = applyGlassBackdropStyles(s, snap.SurfaceOpacity, fullBackdropQ, darkFullBackdropQ)

	// Declarative reduced-transparency rules: OS reduce-transparency turns the
	// frosted translucent glass cards and page into crisp opaque surfaces.
	s = applyReducedTransparencyStyles(s, pal, snap.BgOpacity)

	tr := gfx.UseTray()
	getDoc := gfx.UseDocument()
	appMenuHosted := gfx.UseAppMenuHosted()
	winCtrl := gfx.UseWindowControls()

	kitex.UseEffect(func() {
		store.update(func(st *capabilitiesSnapshot) {
			st.AppMenuHosted = appMenuHosted
		})
	}, appMenuHosted)

	// Expose the mounted document so callbacks outside the render phase can
	// reach the hosting engine (e.g. the in-window menu toggles).
	kitex.UseEffectEveryRender(func() {
		store.document = getDoc
	})

	gfx.UseAppMenu(buildMainMenuBar(store, snap, p.Actions))

	// Push initial/updated tray metadata when mounted directly on a single engine
	// (e.g. gfxtest).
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
			host, ok := dom.HostAs[interface{ SetColorSchemePreference(gfx.Preference) }](doc)
			if ok {
				host.SetColorSchemePreference(pref)
			}
		}
	}

	setMainOpacity := func(v float32) {
		if p.Actions.SetMainOpacity != nil {
			p.Actions.SetMainOpacity(v)
		} else if doc := getDoc(); doc != nil {
			if eng, ok := dom.HostAs[*gfx.Engine](doc); ok {
				eng.SetOpacity(v)
			}
		}
		store.log(fmt.Sprintf("MainWindow: opacity -> %.0f%%", v*100))
	}

	setMainBackdrop := func(b gfx.Backdrop) {
		active := false
		if p.Actions.SetMainBackdrop != nil {
			active = p.Actions.SetMainBackdrop(b)
		} else if doc := getDoc(); doc != nil {
			host, ok := dom.HostAs[interface{ SetBackdrop(gfx.Backdrop) bool }](doc)
			if ok {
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

	setCustomTitleBar := func(custom bool) {
		titleBarStyle := gfx.TitleBarNative
		if custom {
			titleBarStyle = gfx.TitleBarCustom
			// The "Custom (≡)" toggle always promises the ≡ hamburger, so
			// drop back to Auto App Menu when the in-window MenuBar mode was
			// previously selected — the user can still re-pick App Menu:
			// Custom afterwards to swap Leading back to the inline MenuBar.
			if store.snapshot().AppMenuPref == gfx.AppMenuCustom {
				if p.Actions.SetAppMenuPreference != nil {
					p.Actions.SetAppMenuPreference(gfx.AppMenuAuto)
				} else if doc := getDoc(); doc != nil {
					if eng, ok := dom.HostAs[*gfx.Engine](doc); ok {
						gfx.SetAppMenuPreference(eng, gfx.AppMenuAuto)
					}
				}
			}
		}
		// Switch the native OS window chrome live so the native titlebar is
		// hidden/merged instead of stacking above the Kite-drawn headerbar.
		winCtrl.SetTitleBarStyle(titleBarStyle)
		store.update(func(st *capabilitiesSnapshot) {
			st.CustomTitleBar = custom
			if custom && st.AppMenuPref == gfx.AppMenuCustom {
				st.AppMenuPref = gfx.AppMenuAuto
			}
			if custom {
				st.LastMenuEvent = "TitleBar: Custom (≡) — Kite-drawn headerbar with hamburger menu"
			} else {
				st.LastMenuEvent = "TitleBar: Native — OS chrome, no in-app headerbar"
			}
			store.appendLogLocked(st, st.LastMenuEvent)
		})
	}

	showCustomWindow := func() {
		if p.Actions.ShowCustomTitleBarWindow != nil {
			p.Actions.ShowCustomTitleBarWindow()
			store.log("TitleBar: revealed OS custom-titlebar companion window")
		}
	}

	selectSection := func(id string) {
		store.update(func(st *capabilitiesSnapshot) {
			st.ActiveTab = sectionTab(id)
		})
	}

	cur := currentSection(snap.ActiveTab)

	content := TabContentProps{
		Store:           store,
		Snap:            snap,
		Styles:          s,
		Palette:         pal,
		Actions:         p.Actions,
		Clipboard:       p.Clipboard,
		Tray:            tr,
		ShowContextMenu: showContextMenu,
		Appearance: AppearanceSectionProps{
			Store:             store,
			Snap:              snap,
			Styles:            s,
			Theme:             th,
			MainBackdrop:      effectiveBackdrop,
			SetThemePref:      setThemePref,
			SetMainOpacity:    setMainOpacity,
			SetMainBackdrop:   setMainBackdrop,
			SetPanelBackdrop:  setPanelBackdrop,
			SetCustomTitleBar: setCustomTitleBar,
			ShowCustomWindow:  showCustomWindow,
		},
	}

	return gfx.View(gfx.ViewProps{ID: "page", Style: s.Page},
		WindowChrome.Props(WindowChromeProps{
			Styles:     s,
			Custom:     snap.CustomTitleBar,
			InlineMenu: snap.AppMenuPref == gfx.AppMenuCustom,
			Pill: fmt.Sprintf("Max=%v Left=%v Inset=%.0f",
				winCtrl.Maximized, winCtrl.ControlsOnLeft, winCtrl.SafeInset.Top),
		}),
		gfx.View.Style(l.Content,
			demoutil.Showcase.Props(demoutil.ShowcaseProps{
				Brand:        "Capabilities",
				Eyebrow:      "KITE  /  GFX",
				SidebarWidth: 204,
				Hint: "Menus, Context Menu, Tray, Backdrops, Clipboard & Launcher (" +
					pal.Name + " theme).",
				Items:         capabilitySections,
				ActiveID:      cur.ID,
				TransparentBg: snap.BgOpacity != bgOpacityAuto,
				OnSelect:      selectSection,
				Title:         cur.Title,
				Summary:       cur.Summary,
				HeaderExtra: HeaderControls.Props(HeaderControlsProps{
					Styles:     s,
					Preference: th.Preference,
					Backdrop:   effectiveBackdrop,
					OnPref:     setThemePref,
				}),
			},
				TabContent.Props(content),
				EventLogSection.Props(SectionProps{
					Store:   store,
					Snap:    snap,
					Styles:  s,
					Palette: pal,
				}),
			),
		),
	)
})

// WindowChromeProps configures WindowChrome.
type WindowChromeProps struct {
	Styles     Styles
	Custom     bool
	InlineMenu bool
	Pill       string
}

// WindowChrome shows the Kite-drawn title bar, or the in-window menu bar.
var WindowChrome = kitex.FC("WindowChrome", func(p WindowChromeProps) kitex.Node {
	s := p.Styles

	return kitex.IfElseFn(p.Custom,
		func() kitex.Node {
			return gfx.TitleBar.Props(gfx.TitleBarProps{
				ID:    "cap-titlebar",
				Title: "Kite Capabilities",
				Leading: TitleBarLeading.Props(TitleBarLeadingProps{
					InlineMenu: p.InlineMenu,
				}),
				Trailing: gfx.View(gfx.ViewProps{ID: "cap-titlebar-pill", Style: s.Pill},
					kitex.Text(p.Pill),
				),
			})
		},
		func() kitex.Node {
			// The MenuBar auto-binds the registered AppMenu and renders only when
			// the OS global bar is NOT hosting it.
			return gfx.MenuBar.Props(gfx.MenuBarProps{ID: "window-menubar"})
		},
	)
})

// TitleBarLeadingStyle holds the styles for TitleBarLeading.
type TitleBarLeadingStyle struct {
	MenuBar style.Style
}

var titleBarLeadingStyle = TitleBarLeadingStyle{
	MenuBar: style.S().Background(style.Transparent).Border(style.Border{}),
}

// TitleBarLeadingProps configures TitleBarLeading.
type TitleBarLeadingProps struct {
	InlineMenu bool
}

// TitleBarLeading picks the menu control that leads the custom title bar.
var TitleBarLeading = kitex.FC("TitleBarLeading", func(p TitleBarLeadingProps) kitex.Node {
	s := titleBarLeadingStyle

	return kitex.IfElseFn(p.InlineMenu,
		func() kitex.Node {
			// Explicit in-window MenuBar replaces the ≡ hamburger inline inside
			// the custom titlebar — never stack both menus at once. The MenuBar
			// auto-binds the registered AppMenu and hides itself while the OS
			// global bar hosts it.
			return gfx.MenuBar.Props(gfx.MenuBarProps{
				ID:    "window-menubar",
				Style: s.MenuBar,
			})
		},
		func() kitex.Node {
			// The MenuButton auto-binds the registered AppMenu and takes over
			// hosting from the OS global bar while mounted.
			return gfx.MenuButton.Props(gfx.MenuButtonProps{ID: "cap-menu-btn"})
		},
	)
})

// HeaderControlsProps configures HeaderControls.
type HeaderControlsProps struct {
	Styles     Styles
	Preference gfx.Preference
	Backdrop   gfx.Backdrop
	OnPref     func(gfx.Preference)
}

// HeaderControls picks the color scheme and shows the active backdrop.
var HeaderControls = kitex.FC("HeaderControls", func(p HeaderControlsProps) kitex.Node {
	s := p.Styles

	chips := chipsOf(prefChoices, p.Preference, p.OnPref)

	return gfx.View.Style(s.WrapRow,
		kitex.Map(chips, func(c chipSpec, _ int) kitex.Node {
			return ChipButton.Props(ChipButtonProps{Key: c.ID, Styles: s, Spec: c})
		}),
		gfx.View(gfx.ViewProps{ID: "cap-backdrop-pill", Style: s.Pill},
			kitex.Text(backdropDisplayLabel(p.Backdrop)),
		),
	)
})

// TabContentProps configures TabContent.
type TabContentProps struct {
	Store           *capabilitiesStore
	Snap            capabilitiesSnapshot
	Styles          Styles
	Palette         palette
	Actions         hostActions
	Clipboard       gfx.Clipboard
	Tray            tray.Tray
	ShowContextMenu func(x, y float32)
	Appearance      AppearanceSectionProps
}

// TabContent renders the sections that belong to the active tab.
var TabContent = kitex.FC("TabContent", func(p TabContentProps) kitex.Node {
	tab := p.Snap.ActiveTab
	inGrid := tab == tabAll || tab == tabMenus || tab == tabTray

	return kitex.Fragment(
		kitex.If(inGrid, func() kitex.Node {
			return SectionGrid.Props(p)
		}),
		kitex.If(tab == tabClipboard, func() kitex.Node {
			return ClipboardSection.Props(ClipboardSectionProps{
				Store:     p.Store,
				Styles:    p.Styles,
				Clipboard: p.Clipboard,
			})
		}),
		kitex.If(tab == tabOpen, func() kitex.Node {
			return OpenSection.Props(OpenSectionProps{
				Store:   p.Store,
				Styles:  p.Styles,
				Actions: p.Actions,
			})
		}),
		kitex.If(tab == tabAll || tab == tabAppearance, func() kitex.Node {
			return AppearanceSection.Props(p.Appearance)
		}),
	)
})

// SectionGrid lays out the overview cards for the all, menus and tray tabs.
var SectionGrid = kitex.FC("SectionGrid", func(p TabContentProps) kitex.Node {
	s := p.Styles
	tab := p.Snap.ActiveTab

	traySection := TraySectionProps{
		Store:   p.Store,
		Snap:    p.Snap,
		Styles:  s,
		Palette: p.Palette,
		Actions: p.Actions,
		Tray:    p.Tray,
	}

	return gfx.View(gfx.ViewProps{ID: "sections-grid", Style: s.Grid},
		kitex.If(tab == tabAll || tab == tabMenus, func() kitex.Node {
			return kitex.Fragment(
				MenusSection.Props(SectionProps{
					Store:   p.Store,
					Snap:    p.Snap,
					Styles:  s,
					Palette: p.Palette,
					Actions: p.Actions,
				}),
				ContextMenuSection.Props(ContextSectionProps{
					Store:           p.Store,
					Snap:            p.Snap,
					Styles:          s,
					Actions:         p.Actions,
					ShowContextMenu: p.ShowContextMenu,
				}),
			)
		}),
		kitex.If(tab == tabAll || tab == tabTray, func() kitex.Node {
			return kitex.Fragment(
				TraySection.Props(traySection),
				TrayPanelSection.Props(TraySectionProps{
					Store:   p.Store,
					Snap:    p.Snap,
					Styles:  s,
					Actions: p.Actions,
					Tray:    p.Tray,
				}),
			)
		}),
		kitex.If(tab == tabAll, func() kitex.Node {
			return kitex.Fragment(
				ClipboardSection.Props(ClipboardSectionProps{
					Store:     p.Store,
					Styles:    s,
					Clipboard: p.Clipboard,
					Compact:   true,
				}),
				OpenSection.Props(OpenSectionProps{
					Store:   p.Store,
					Styles:  s,
					Actions: p.Actions,
				}),
			)
		}),
	)
})

// EventLogSection lists the recorded events, newest first.
var EventLogSection = kitex.FC("EventLogSection", func(p SectionProps) kitex.Node {
	s := p.Styles

	events := slices.Clone(p.Snap.Events)
	slices.Reverse(events)

	clearLog := func() {
		p.Store.clearLog()
	}

	return gfx.View(gfx.ViewProps{ID: "card-log", Style: s.LogCard},
		gfx.View.Style(s.LogHeader,
			gfx.View.Style(s.CardTitle,
				kitex.Text("Event Log"),
			),
			gfx.Button(gfx.ButtonProps{
				ID:      "btn-clear-log",
				Style:   s.Chip,
				OnPress: clearLog,
			},
				kitex.Text("Clear"),
			),
		),
		gfx.View(gfx.ViewProps{ID: "event-log", Style: s.LogWell},
			kitex.IfElseFn(len(events) == 0,
				func() kitex.Node {
					return gfx.View.Style(s.LogLine,
						kitex.Text("No events recorded."),
					)
				},
				func() kitex.Node {
					return kitex.Map(events, func(ev string, i int) kitex.Node {
						return gfx.View(gfx.ViewProps{
							Key:   fmt.Sprintf("event-%d", i),
							Style: s.LogLine,
						},
							kitex.Text(ev),
						)
					})
				},
			),
		),
	)
})

func currentSection(tab sectionTab) demoutil.NavItem {
	for _, sec := range capabilitySections {
		if sec.ID == string(tab) {
			return sec
		}
	}

	return capabilitySections[0]
}

var capabilitySections = []demoutil.NavItem{
	{
		ID:    string(tabAll),
		Label: "1. Overview",
		Title: "Desktop Capabilities",
		Summary: "Menus, Context Menu, System Tray, Floating Panel, Backdrops, " +
			"Clipboard & Launcher.",
	},
	{
		ID:    string(tabMenus),
		Label: "2. Menus",
		Title: "Menus & Context Menu",
		Summary: "Declarative menu bars, portable shortcuts, and native or overlay " +
			"context menus.",
	},
	{
		ID:    string(tabTray),
		Label: "3. Tray & Panel",
		Title: "System Tray & Panel",
		Summary: "Dynamic tray icon, title, tooltip updates, and auto-height " +
			"floating tray panel.",
	},
	{
		ID:    string(tabAppearance),
		Label: "4. Appearance",
		Title: "Theme & Native Backdrops",
		Summary: "App color-scheme overrides, per-surface OS backdrops, and " +
			"declarative style.Q().Backdrop() rules.",
	},
	{
		ID:    string(tabClipboard),
		Label: "5. Clipboard",
		Title: "Clipboard Workbench",
		Summary: "Read and write plain text, list MIME formats, read/write custom " +
			"MIME payloads, and inspect paste events.",
	},
	{
		ID:    string(tabOpen),
		Label: "6. Launcher",
		Title: "Resource Launcher",
		Summary: "Open URLs in the default browser, open local files or " +
			"directories, and reveal paths in the file manager.",
	},
}

var prefChoices = []choice[gfx.Preference]{
	{"cap-pref-" + gfx.PreferenceSystem.String(), "System", gfx.PreferenceSystem},
	{"cap-pref-" + gfx.PreferenceLight.String(), "Light", gfx.PreferenceLight},
	{"cap-pref-" + gfx.PreferenceDark.String(), "Dark", gfx.PreferenceDark},
}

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

	trayCfg := gfx.TrayConfig{
		Icon:    trayIconFor(badgeIdle),
		Title:   trayTitles[0],
		Tooltip: "Kite Capabilities (Tray Only)",
		Menu:    buildTrayMenu(store, store.snapshot(), actions, true),
	}
	panelCfg := gfx.PanelConfig{
		Width:      trayPanelWidth,
		Height:     trayPanelHeight,
		AutoHeight: gfx.HeightRange{Min: trayPanelMinH, Max: trayPanelMaxH},
		Backdrop:   gfx.BackdropPanel,
	}
	return gfx.RunTray(context.Background(), trayCfg, panelCfg, func(p *gfx.PanelHandle) {
		eng = p.Engine()
		gfx.CreateRoot(eng).Render(TrayPanelView.Props(TrayPanelProps{
			Store:    store,
			Actions:  actions,
			TrayOnly: true,
		}))
	})
}

func runMultiSurface(
	store *capabilitiesStore,
	customMenus, customTitleBar, transparent bool,
) error {
	app, err := gfx.NewApp(gfx.AppConfig{})
	if err != nil {
		return err
	}

	var mainWin *gfx.WindowHandle
	var customWin *gfx.WindowHandle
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
		SetAppMenuPreference: func(p gfx.AppMenuPreference) {
			if mainWin != nil {
				mainWin.SetAppMenuPreference(p)
			}
		},
		ShowCustomTitleBarWindow: func() {
			if customWin != nil {
				customWin.Show()
			}
		},
		SetColorSchemePreference: func(pref gfx.Preference) {
			app.SetColorSchemePreference(pref)
		},
		SetMainOpacity: func(v float32) {
			if mainWin != nil {
				mainWin.SetOpacity(v)
			}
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
	mainWinCfg := gfx.WindowConfig{
		Title:                 "Kite Capabilities",
		Width:                 mainWindowWidth,
		Height:                mainWindowHeight,
		Backdrop:              gfx.BackdropWindow,
		Transparent:           true,
		ContextMenuPreference: ctxPref,
		AppMenu:               buildMainMenuBar(store, initialSnap, actions),
	}
	// Transparent: true keeps the per-pixel transparent surface armed at all
	// times; on macOS the window stays opaque until TitleBarCustom is active,
	// so with Backdrop: None and Background Opacity < 100% the desktop shows
	// straight through once the custom chrome is switched on.
	if customTitleBar {
		mainWinCfg.TitleBarStyle = gfx.TitleBarCustom
	}
	if transparent {
		mainWinCfg.Backdrop = gfx.BackdropNone
	}
	mainWin = app.AddWindow(mainWinCfg)
	mainWin.SetCloseHides(true)

	if addr, ok := installDevTools(mainWin.Engine()); ok {
		store.log("DevTools: F12 / Alt+P Pick • http://" + addr)
	}

	customWin = app.AddWindow(gfx.WindowConfig{
		Title:                 "Kite Custom Titlebar",
		Width:                 760,
		Height:                480,
		Hidden:                true,
		Transparent:           true,
		Backdrop:              gfx.BackdropNone,
		TitleBarStyle:         gfx.TitleBarCustom,
		ContextMenuPreference: ctxPref,
	})
	customWin.SetCloseHides(true)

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
	trayHandle = app.AddTray(trayCfg)
	trayHandle.BindPanel(panel)

	gfx.CreateRoot(mainWin.Engine()).Render(App.Props(AppProps{
		Store:   store,
		Actions: actions,
	}))
	gfx.CreateRoot(customWin.Engine()).Render(CustomTitleBarWindowView.Props(SectionProps{
		Store:   store,
		Snap:    store.snapshot(),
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
	trayOnly := flag.Bool(
		"tray-only", false,
		"run as a tray-panel-only accessory app without a main window",
	)
	customMenus := flag.Bool(
		"custom-menus", false,
		"prefer Kite GPU floating popups for context menus instead of OS-native context menus",
	)
	customTitleBar := flag.Bool(
		"custom-titlebar", false,
		"open the main window with OS-extended custom titlebar chrome",
	)
	transparent := flag.Bool(
		"transparent", false,
		"open the main window with a per-pixel transparent surface (no backdrop)",
	)
	flag.Parse()

	store := newCapabilitiesStore()
	if *customMenus {
		store.update(func(st *capabilitiesSnapshot) {
			st.ContextMenuPref = gfx.ContextMenuCustom
		})
	}
	if *customTitleBar {
		store.update(func(st *capabilitiesSnapshot) {
			st.CustomTitleBar = true
		})
	}
	if *transparent {
		// Launch with a crisp UI over a 65% tinted transparent desktop so both
		// opacity modes are immediately visible without extra CLI flags.
		store.update(func(st *capabilitiesSnapshot) {
			st.BgOpacity = bgOpacity65
		})
		if runtime.GOOS == "darwin" {
			// macOS requires Frameless, WindowRolePanel, or TitleBarCustom for
			// per-pixel transparent surfaces without a blur backdrop.
			customTitleBar = &[]bool{true}[0]
			store.update(func(st *capabilitiesSnapshot) {
				st.CustomTitleBar = true
			})
		}
	}
	var err error
	if *trayOnly {
		err = runTrayOnly(store)
	} else {
		err = runMultiSurface(store, *customMenus, *customTitleBar, *transparent)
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
