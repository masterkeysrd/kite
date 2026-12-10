package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"runtime"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// AppProps configures App.
type AppProps struct {
	Store     *capabilitiesStore
	Actions   hostActions
	Clipboard gfx.Clipboard
}

// AppStyle holds the styles for App.
type AppStyle struct {
	Page, Shell, Main, Split, Content, Grid style.Style
}

var appStyle = AppStyle{
	Page: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Pct(100)).
		Height(style.Pct(100)).
		Background(demoutil.PageBg).
		Color(demoutil.Ink).
		Media(darkQ, style.S().
			Background(demoutil.DarkPageBg).
			Color(demoutil.DarkInk)),
	Shell: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		Flex(1, 1, style.Px(0)).
		Width(style.Pct(100)).
		MinHeight(style.Px(0)),
	Main: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Flex(1, 1, style.Px(0)).
		MinWidth(style.Px(0)).
		MinHeight(style.Px(0)),
	Split: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		Flex(1, 1, style.Px(0)).
		MinHeight(style.Px(0)),
	Content: style.S().
		Flex(1, 1, style.Px(0)).
		MinWidth(style.Px(0)).
		Padding(0, 16, 20, 24).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden).
		ScrollbarY(true),
	Grid: style.S().
		Display(style.DisplayGrid).
		GridTemplateColumns(style.Fr(1), style.Fr(1)).
		GridGap(12),
}

// App is the capabilities showcase: window, menus, tray, clipboard and launcher.
var App = kitex.FC("CapabilitiesApp", func(p AppProps) kitex.Node {
	s := appStyle

	store := p.Store
	if store == nil {
		store = kitex.UseMemo(newCapabilitiesStore)
	}
	snap := useCapabilitiesStore(store)

	tr := gfx.UseTray()
	getDoc := gfx.UseDocument()
	appMenuHosted := gfx.UseAppMenuHosted()
	th := gfx.UseTheme()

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

	// Push tray metadata when mounted directly on a single engine (gfxtest).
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

	selectSection := func(id string) {
		store.update(func(st *capabilitiesSnapshot) {
			st.ActiveTab = sectionTab(id)
		})
	}

	cur := currentSection(snap.ActiveTab)

	return bgOpacityCtx.Provider(snap.BgOpacity,
		gfx.View(gfx.ViewProps{ID: "page", Style: pageStyleFor(snap.BgOpacity)},
			WindowChrome.Props(WindowChromeProps{
				Custom:     snap.CustomTitleBar,
				InlineMenu: snap.AppMenuPref == gfx.AppMenuCustom,
			}),
			gfx.View.Style(s.Shell,
				demoutil.Sidebar.Props(demoutil.SidebarProps{
					Brand:       "Capabilities",
					Width:       168,
					Translucent: snap.BgOpacity != bgOpacityAuto,
					Items:       capabilitySections,
					ActiveID:    cur.ID,
					OnSelect:    selectSection,
				}),
				gfx.View.Style(s.Main,
					demoutil.TopBar.Props(demoutil.TopBarProps{
						Title: cur.Title,
						Extra: ThemeSwitch.Props(ThemeSwitchProps{
							Preference: th.Preference,
							OnPref:     setThemePref,
						}),
					}),
					gfx.View.Style(s.Split,
						gfx.View.Style(s.Content,
							TabContent.Props(TabContentProps{
								Store:           store,
								Snap:            snap,
								Actions:         p.Actions,
								Clipboard:       p.Clipboard,
								Tray:            tr,
								Custom:          snap.CustomTitleBar,
								ShowContextMenu: showContextMenu,
								OnSelect:        selectSection,
							}),
						),
						EventLog.Props(EventLogProps{Store: store, Events: snap.Events}),
					),
				),
			),
		),
	)
})

// WindowChromeProps configures WindowChrome.
type WindowChromeProps struct {
	Custom     bool
	InlineMenu bool
}

// WindowChrome shows the Kite-drawn title bar, or the in-window menu bar.
var WindowChrome = kitex.FC("WindowChrome", func(p WindowChromeProps) kitex.Node {
	return kitex.IfElseFn(p.Custom,
		func() kitex.Node {
			return gfx.TitleBar.Props(gfx.TitleBarProps{
				ID:      "cap-titlebar",
				Title:   "Kite Capabilities",
				Leading: TitleBarLeading.Props(TitleBarLeadingProps{InlineMenu: p.InlineMenu}),
			})
		},
		func() kitex.Node {
			// The MenuBar auto-binds the registered AppMenu and renders only
			// when the OS global bar is NOT hosting it.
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
			// An explicit in-window MenuBar replaces the ≡ hamburger inside the
			// custom title bar; both menus are never stacked.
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

// ThemeSwitchProps configures ThemeSwitch.
type ThemeSwitchProps struct {
	Preference gfx.Preference
	OnPref     func(gfx.Preference)
}

// ThemeSwitch is the single place where the color scheme is picked.
var ThemeSwitch = kitex.FC("ThemeSwitch", func(p ThemeSwitchProps) kitex.Node {
	s := controlStyle

	chips := chipsOf(prefChoices, p.Preference, p.OnPref)

	return gfx.View.Style(s.Wrap,
		kitex.Map(chips, func(c chipSpec, _ int) kitex.Node {
			return ChipButton.Props(ChipButtonProps{Key: c.ID, Spec: c})
		}),
	)
})

// TabContentProps configures TabContent.
type TabContentProps struct {
	Store           *capabilitiesStore
	Snap            capabilitiesSnapshot
	Actions         hostActions
	Clipboard       gfx.Clipboard
	Tray            tray.Tray
	Custom          bool
	ShowContextMenu func(x, y float32)
	OnSelect        func(string)
}

// TabContent renders the cards of the active tab.
var TabContent = kitex.FC("TabContent", func(p TabContentProps) kitex.Node {
	s := appStyle
	tab := p.Snap.ActiveTab

	window := WindowCardProps{Store: p.Store, Actions: p.Actions, Custom: p.Custom}

	return gfx.View(gfx.ViewProps{ID: "sections-grid", Style: s.Grid},
		kitex.If(tab == tabAll, func() kitex.Node {
			return Overview.Props(OverviewProps{
				Store:           p.Store,
				Snap:            p.Snap,
				Actions:         p.Actions,
				Tray:            p.Tray,
				ShowContextMenu: p.ShowContextMenu,
				OnSelect:        p.OnSelect,
			})
		}),
		kitex.If(tab == tabWindow, func() kitex.Node {
			return kitex.Fragment(
				ThemeBackdropCard.Props(window),
				TransparencyCard.Props(window),
				TitleBarCard.Props(window),
				GlassCard.Props(window),
			)
		}),
		kitex.If(tab == tabMenus, func() kitex.Node {
			return kitex.Fragment(
				MenusCard.Props(MenusCardProps{
					Store:   p.Store,
					Snap:    p.Snap,
					Actions: p.Actions,
				}),
				ContextMenuCard.Props(ContextMenuCardProps{
					Store:           p.Store,
					Snap:            p.Snap,
					Actions:         p.Actions,
					ShowContextMenu: p.ShowContextMenu,
				}),
			)
		}),
		kitex.If(tab == tabTray, func() kitex.Node {
			return kitex.Fragment(
				TrayCard.Props(TrayCardProps{
					Store:   p.Store,
					Snap:    p.Snap,
					Actions: p.Actions,
					Tray:    p.Tray,
				}),
				TrayPanelCard.Props(TrayPanelCardProps{
					Store:   p.Store,
					Snap:    p.Snap,
					Actions: p.Actions,
				}),
			)
		}),
		kitex.If(tab == tabClipboard, func() kitex.Node {
			return ClipboardTab.Props(ClipboardTabProps{
				Store:     p.Store,
				Clipboard: p.Clipboard,
			})
		}),
		kitex.If(tab == tabOpen, func() kitex.Node {
			return OpenCard.Props(OpenCardProps{Store: p.Store, Actions: p.Actions})
		}),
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
	{ID: string(tabAll), Label: "All", Title: "All capabilities"},
	{ID: string(tabWindow), Label: "Window", Title: "Window"},
	{ID: string(tabMenus), Label: "Menus", Title: "Menus"},
	{ID: string(tabTray), Label: "Tray", Title: "Tray"},
	{ID: string(tabClipboard), Label: "Clipboard", Title: "Clipboard"},
	{ID: string(tabOpen), Label: "Open", Title: "Open"},
}

var prefChoices = []choice[gfx.Preference]{
	{"cap-pref-" + gfx.PreferenceSystem.String(), "System", gfx.PreferenceSystem},
	{"cap-pref-" + gfx.PreferenceLight.String(), "Light", gfx.PreferenceLight},
	{"cap-pref-" + gfx.PreferenceDark.String(), "Dark", gfx.PreferenceDark},
}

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
	// so with Backdrop: None and background opacity < 100% the desktop shows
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
	gfx.CreateRoot(customWin.Engine()).Render(SampleWindowView.Props(SampleWindowProps{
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
			*customTitleBar = true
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
