package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

type popupHelpStyle struct {
	Card style.Style
}

var helpStyle = popupHelpStyle{
	Card: style.S().Padding(16).Background(demoutil.PageBg).Color(demoutil.Ink),
}

var popupHelp = kitex.FC("PopupHelp", func(kitex.NoProps) kitex.Node {
	s := helpStyle
	return ui.Box.Style(s.Card,
		ui.Text(ui.TextProps{ID: "popup-help"},
			kitex.Text("Press Escape or click outside this popup to dismiss it."),
		),
	)
})

// AppProps configures App.
type AppProps struct {
	Tray      *gfx.TrayHandle
	Store     *capabilitiesStore
	Actions   hostActions
	Clipboard gfx.Clipboard
	Host      clipboardHost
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

	tr := ui.UseTray(p.Tray)
	getDoc := ui.UseDocument()
	appMenuHosted := ui.UseWindowState(selectAppMenuHosted)
	th := ui.UseTheme()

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

	ui.UseAppMenu(buildMainMenuBar(store, snap, p.Actions))

	ui.UseTrayIcon(p.Tray, snap.TrayIcon())
	ui.UseTrayTitle(p.Tray, snap.TrayTitle())
	ui.UseTrayTooltip(p.Tray, snap.TrayTooltip())

	showContextMenu := func(x, y float32) {
		if win := gfx.WindowOf(getDoc()); win != nil {
			ctxMenu := buildContextMenu(store, store.snapshot(), p.Actions, tr)
			win.ShowContextMenu(ctxMenu, gfx.Point{X: x, Y: y}, gfx.ContextMenuOptions{})
			store.log(fmt.Sprintf("ContextMenu: opened at (%.0f, %.0f)", x, y))
		}
	}

	setThemePref := func(pref gfx.Preference) {
		store.log("Theme: preference -> " + pref.String())
		if p.Actions.SetColorSchemePreference != nil {
			p.Actions.SetColorSchemePreference(pref)
			return
		}
		if win := gfx.WindowOf(getDoc()); win != nil {
			win.SetColorSchemePreference(pref)
		}
	}

	selectSection := func(id string) {
		store.update(func(st *capabilitiesSnapshot) {
			st.ActiveTab = sectionTab(id)
		})
	}

	cur := currentSection(snap.ActiveTab)

	return bgOpacityCtx.Provider(snap.BgOpacity,
		ui.Box(ui.BoxProps{ID: "page", Style: pageStyleFor(snap.BgOpacity)},
			WindowChrome.Props(WindowChromeProps{
				Custom: snap.CustomTitleBar,
			}),
			ui.Box.Style(s.Shell,
				demoutil.Sidebar.Props(demoutil.SidebarProps{
					Brand:       "Capabilities",
					Width:       168,
					Translucent: snap.BgOpacity != bgOpacityAuto,
					Items:       capabilitySections,
					ActiveID:    cur.ID,
					OnSelect:    selectSection,
				}),
				ui.Box.Style(s.Main,
					demoutil.TopBar.Props(demoutil.TopBarProps{
						Title: cur.Title,
						Extra: ThemeSwitch.Props(ThemeSwitchProps{
							Preference: th.Preference,
							OnPref:     setThemePref,
						}),
					}),
					ui.Box.Style(s.Split,
						ui.Box.Style(s.Content,
							TabContent.Props(TabContentProps{
								Store:           store,
								Snap:            snap,
								Actions:         p.Actions,
								Clipboard:       p.Clipboard,
								ClipboardHost:   p.Host,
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
	Custom bool
}

// WindowChrome places the app menu slot inside the managed title bar or above the body.
var WindowChrome = kitex.FC("WindowChrome", func(p WindowChromeProps) kitex.Node {
	return kitex.IfElseFn(p.Custom,
		func() kitex.Node {
			return ui.TitleBar.Props(ui.TitleBarProps{
				Title:   "Kite Capabilities",
				Leading: ui.AppMenu.Props(ui.AppMenuProps{}),
			})
		},
		func() kitex.Node {
			return ui.AppMenu.Props(ui.AppMenuProps{})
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

	return ui.Box.Style(s.Wrap,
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
	ClipboardHost   clipboardHost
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

	return ui.Box(ui.BoxProps{ID: "sections-grid", Style: s.Grid},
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
				WindowFrameCard.Props(window),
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
					Tray:            p.Tray,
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
				Host:      p.ClipboardHost,
			})
		}),
		kitex.If(tab == tabDnD, func() kitex.Node {
			return DnDTab.Props(DnDTabProps{Store: p.Store})
		}),
		kitex.If(tab == tabObservers, func() kitex.Node {
			return ObserversTab.Props(ObserversTabProps{Store: p.Store})
		}),
		kitex.If(tab == tabAnimA11y, func() kitex.Node {
			return AnimA11yTab.Props(AnimA11yTabProps{Store: p.Store})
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
	{ID: string(tabDnD), Label: "Pointer & DnD", Title: "Pointer & DnD"},
	{ID: string(tabObservers), Label: "Observers", Title: "Observers & View"},
	{ID: string(tabAnimA11y), Label: "Animations & A11y", Title: "Animations & A11y"},
	{ID: string(tabOpen), Label: "Open", Title: "Open"},
}

var prefChoices = []choice[gfx.Preference]{
	{"cap-pref-" + gfx.PreferenceSystem.String(), "System", gfx.PreferenceSystem},
	{"cap-pref-" + gfx.PreferenceLight.String(), "Light", gfx.PreferenceLight},
	{"cap-pref-" + gfx.PreferenceDark.String(), "Dark", gfx.PreferenceDark},
}

func runTrayOnly(store *capabilitiesStore, strictClipboard bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var panel *gfx.PanelHandle
	var app *gfx.App
	actions := hostActions{
		HidePanel: func() { panel.Hide() },
		Quit:      func() { app.Quit() },
	}

	trayCfg := gfx.TrayConfig{
		Icon:    trayIconFor(badgeIdle),
		Title:   trayTitles[0],
		Tooltip: "Kite Capabilities (Tray Only)",
		Menu:    buildTrayMenu(store, store.snapshot(), actions, true),
	}
	panelCfg := gfx.PanelConfig{
		Hidden:     true,
		Width:      trayPanelWidth,
		Height:     trayPanelHeight,
		AutoHeight: gfx.HeightRange{Min: trayPanelMinH, Max: trayPanelMaxH},
		Backdrop:   gfx.BackdropPanel,
	}

	b, err := newBackend()
	if err != nil {
		return err
	}
	app, err = gfx.New(b, gfx.AppConfig{
		Accessory:       true,
		StrictClipboard: strictClipboard,
	})
	if err != nil {
		_ = b.Close()
		return err
	}
	panel = app.CreatePanel(panelCfg)
	if addr, ok := installDevTools(ctx, map[string]gfx.Window{"Tray panel": panel}); ok {
		store.log("DevTools: F12 / Alt+P Pick • http://" + addr)
	}
	item := app.CreateTray(trayCfg)
	item.OnClick(item.TogglePanel(panel))
	app.OnStart(func(ctx context.Context) error {
		_, err := panel.Open().Await(ctx)
		return err
	})
	ui.CreateRoot(panel.Body()).Render(TrayPanelView.Props(TrayPanelProps{
		Store:    store,
		Actions:  actions,
		Tray:     item,
		TrayOnly: true,
	}))

	return app.Run(ctx)
}

func runMultiSurface(
	store *capabilitiesStore,
	customMenus, customTitleBar, transparent, strictClipboard bool,
) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	b, err := newBackend()
	if err != nil {
		return err
	}
	app, err := gfx.New(b, gfx.AppConfig{StrictClipboard: strictClipboard})
	if err != nil {
		_ = b.Close()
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
		SetContextMenuPresentation: func(p gfx.Presentation) gfx.Presentation {
			if mainWin != nil {
				mainWin.SetContextMenuPresentation(p)
				return mainWin.Config().ContextMenu.Presentation
			}
			return p
		},
		SetAppMenuForm: func(p gfx.AppMenuForm) {
			if mainWin != nil {
				mainWin.SetAppMenuForm(p)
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
		SetMainBackdrop: func(b gfx.Backdrop) {
			if mainWin != nil {
				mainWin.SetBackdrop(b)
			}
		},
		SetPanelBackdrop: func(b gfx.Backdrop) {
			if panel != nil {
				panel.SetBackdrop(b)
			}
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
	ctxPref := gfx.PresentAuto
	if customMenus {
		ctxPref = gfx.PresentManaged
	}
	mainWinCfg := gfx.WindowConfig{
		Title:       "Kite Capabilities",
		Width:       mainWindowWidth,
		Height:      mainWindowHeight,
		Backdrop:    gfx.BackdropWindow,
		ContextMenu: gfx.ContextMenuConfig{Presentation: ctxPref},
		CloseAction: gfx.CloseHide,
		AppMenu:     gfx.AppMenuAuto,
	}
	if customTitleBar {
		mainWinCfg.TitleBar = gfx.TitleBarConfig{Area: gfx.TitleBarAreaOverlay}
	}
	if transparent {
		mainWinCfg.Backdrop = gfx.BackdropTransparent
	}
	app.SetMenu(buildMainMenuBar(store, initialSnap, actions))
	mainWin = app.CreateWindow(mainWinCfg)
	popup := app.CreatePopup(mainWin, gfx.PopupConfig{Width: 280, Sizing: gfx.PopupSizingContent})
	ui.CreateRoot(popup.Body()).Render(popupHelp())
	actions.ShowPopup = func(anchor gfx.Rect) {
		popup.ShowAt(anchor, gfx.Placement{})
	}

	customWin = app.CreateWindow(gfx.WindowConfig{
		Title:       "Kite Custom Titlebar",
		AppMenu:     gfx.AppMenuTitleBar,
		Width:       760,
		Height:      480,
		Hidden:      true,
		Backdrop:    gfx.BackdropTransparent,
		TitleBar:    gfx.TitleBarConfig{Area: gfx.TitleBarAreaOverlay},
		ContextMenu: gfx.ContextMenuConfig{Presentation: ctxPref},
		CloseAction: gfx.CloseHide,
	})

	openCustom := app.Bind(customWin.Open)
	app.OnStart(func(ctx context.Context) error {
		if _, err := mainWin.Open().Await(ctx); err != nil {
			return err
		}
		if _, err := openCustom(ctx).Await(ctx); err != nil {
			return err
		}
		_, err := panel.Open().Await(ctx)
		return err
	})

	panel = app.CreatePanel(gfx.PanelConfig{
		Hidden:     true,
		Width:      trayPanelWidth,
		Height:     trayPanelHeight,
		AutoHeight: gfx.HeightRange{Min: trayPanelMinH, Max: trayPanelMaxH},
		Backdrop:   gfx.BackdropPanel,
	})

	if addr, ok := installDevTools(ctx, map[string]gfx.Window{
		"Capabilities":    mainWin,
		"Custom titlebar": customWin,
		"Tray panel":      panel,
	}); ok {
		store.log("DevTools: F12 / Alt+P Pick • http://" + addr)
	}

	trayCfg := gfx.TrayConfig{
		Icon:    initialSnap.TrayIcon(),
		Title:   initialSnap.TrayTitle(),
		Tooltip: initialSnap.TrayTooltip(),
		Menu:    buildTrayMenu(store, initialSnap, actions, false),
	}
	trayHandle = app.CreateTray(trayCfg)
	toggle := trayHandle.TogglePanel(panel)
	trayHandle.OnClick(func(ev tray.ClickEvent) {
		store.log(fmt.Sprintf("Tray: click (button=%v)", ev.Button))
		toggle(ev)
	})

	ui.CreateRoot(mainWin.Body()).
		Render(App.Props(AppProps{
			Tray:    trayHandle,
			Store:   store,
			Actions: actions,
			Host:    clipboardHost{Strict: strictClipboard},
		}))

	ui.CreateRoot(customWin.Body()).
		Render(SampleWindowView.Props(SampleWindowProps{
			Store:   store,
			Actions: actions,
		}))

	ui.CreateRoot(panel.Body()).
		Render(TrayPanelView.Props(TrayPanelProps{
			Store:    store,
			Actions:  actions,
			Tray:     trayHandle,
			TrayOnly: false,
		}))

	return app.Run(ctx)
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
	strictClipboard := flag.Bool(
		"strict-clipboard", false,
		"enforce the W3C clipboard policy: window focus, 5s user activation and HTML sanitizing",
	)
	flag.Parse()

	store := newCapabilitiesStore()
	if *customMenus {
		store.update(func(st *capabilitiesSnapshot) {
			st.ContextMenuPref = gfx.PresentManaged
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
			// macOS requires a frameless window, a panel, or an overlaid titlebar for
			// per-pixel transparent surfaces without a blur backdrop.
			*customTitleBar = true
			store.update(func(st *capabilitiesSnapshot) {
				st.CustomTitleBar = true
			})
		}
	}

	var err error
	if *trayOnly {
		err = runTrayOnly(store, *strictClipboard)
	} else {
		err = runMultiSurface(
			store, *customMenus, *customTitleBar, *transparent, *strictClipboard,
		)
	}
	if err != nil && !unsupportedPlatform(err) {
		log.Fatal(err)
	}
	if unsupportedPlatform(err) {
		snap := store.snapshot()
		fmt.Printf("Kite Capabilities: unsupported native platform (%s/%s); badge=%s title=%q\n",
			runtime.GOOS, runtime.GOARCH, snap.Badge.Label(), snap.TrayTitle())
	}
}
