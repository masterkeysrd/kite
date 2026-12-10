package main

import (
	"runtime"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/kitex"
)

func buildMainMenuBar(
	store *capabilitiesStore,
	snap capabilitiesSnapshot,
	actions hostActions,
) menu.Menu {
	return menu.New(
		menu.Item{
			ID:    "file",
			Label: "File",
			Submenu: menu.New(
				menu.Item{
					ID:       "file-new",
					Label:    "New Workspace",
					Icon:     menu.TemplateIcon(actionIcons["kite"]),
					Shortcut: "primary+n",
					OnClick: func() {
						store.log("MenuBar: New Workspace")
					},
				},
				menu.Item{
					ID:       "file-refresh",
					Label:    "Refresh Capabilities",
					Icon:     menu.ImageIcon(actionIcons["refresh"]),
					Shortcut: "primary+r",
					OnClick: func() {
						store.log("MenuBar: Refresh Capabilities")
					},
				},
				menu.Separator(),
				menu.Item{
					Role: menu.RoleClose,
					OnClick: func() {
						store.log("MenuBar: Close Window")
						if actions.HideMainWindow != nil {
							actions.HideMainWindow()
						}
					},
				},
				menu.Item{
					Role: menu.RoleMinimize,
					OnClick: func() {
						store.log("MenuBar: Minimize Window")
					},
				},
				menu.Separator(),
				menu.Item{
					Role: menu.RoleAbout,
					OnClick: func() {
						store.log("MenuBar: About Kite Capabilities")
					},
				},
				menu.Item{
					Role: menu.RoleQuit,
					OnClick: func() {
						store.log("MenuBar: Quit")
						if actions.Quit != nil {
							actions.Quit()
						}
					},
				},
			),
		},
		menu.Item{
			ID:    "edit",
			Label: "Edit",
			Submenu: menu.New(
				menu.Item{Role: menu.RoleCut, OnClick: func() {
					store.log("MenuBar: Cut")
				}},
				menu.Item{Role: menu.RoleCopy, OnClick: func() {
					store.log("MenuBar: Copy")
				}},
				menu.Item{Role: menu.RolePaste, OnClick: func() {
					store.log("MenuBar: Paste")
				}},
				menu.Separator(),
				menu.Item{
					ID:       "edit-clear-log",
					Label:    "Clear Event Log",
					Shortcut: "primary+k",
					OnClick: func() {
						store.clearLog()
					},
				},
			),
		},
		menu.Item{
			ID:    "view",
			Label: "View",
			Submenu: menu.New(
				menu.Item{
					ID:        "view-menubar",
					Label:     "Show In-Window Menu Bar",
					Checkable: true,
					Checked:   snap.AppMenuPref == gfx.AppMenuCustom,
					OnClick: func() {
						store.toggleInWindowBar("MenuBar")
					},
				},
				menu.Item{
					ID:        "view-pin-panel",
					Label:     "Pin Tray Panel",
					Checkable: true,
					Checked:   snap.Pinned,
					Shortcut:  "primary+shift+p",
					OnClick: func() {
						next := !store.snapshot().Pinned
						store.setPinned(next, "MenuBar")
						if actions.SetPanelPinned != nil {
							actions.SetPanelPinned(next)
						}
					},
				},
				menu.Separator(),
				menu.Item{
					ID:       "view-disabled",
					Label:    "Experimental Feature (Disabled)",
					Disabled: true,
					OnClick: func() {
						store.log("MenuBar: unreachable disabled item")
					},
				},
			),
		},
		menu.Item{
			ID:    "actions",
			Label: "Actions",
			Submenu: menu.New(
				menu.Item{
					ID:       "act-cycle-icon",
					Label:    "Cycle Tray Icon",
					Icon:     menu.ImageIcon(actionIcons["badge"]),
					Shortcut: "primary+1",
					OnClick: func() {
						store.cycleIcon("MenuBar")
						syncTrayWithHost(store.snapshot(), actions, nil)
					},
				},
				menu.Item{
					ID:       "act-cycle-title",
					Label:    "Cycle Tray Title",
					Icon:     menu.TemplateIcon(actionIcons["layers"]),
					Shortcut: "primary+2",
					OnClick: func() {
						store.cycleTitle("MenuBar")
						syncTrayWithHost(store.snapshot(), actions, nil)
					},
				},
				menu.Item{
					ID:       "act-toggle-panel",
					Label:    "Toggle Tray Panel",
					Icon:     menu.TemplateIcon(actionIcons["panel"]),
					Shortcut: "primary+p",
					OnClick: func() {
						store.log("MenuBar: Toggle Tray Panel")
						if actions.TogglePanel != nil {
							actions.TogglePanel()
						}
					},
				},
				menu.Separator(),
				menu.Submenu("Tray Badge",
					menu.Item{
						ID:        "menu-badge-idle",
						Label:     "Idle (Template)",
						Checkable: true,
						Checked:   snap.Badge == badgeIdle,
						OnClick: func() {
							store.setBadge(badgeIdle, "MenuBar")
							syncTrayWithHost(store.snapshot(), actions, nil)
						},
					},
					menu.Item{
						ID:        "menu-badge-active",
						Label:     "Active (Green Dot)",
						Checkable: true,
						Checked:   snap.Badge == badgeActive,
						OnClick: func() {
							store.setBadge(badgeActive, "MenuBar")
							syncTrayWithHost(store.snapshot(), actions, nil)
						},
					},
					menu.Item{
						ID:        "menu-badge-alert",
						Label:     "Alert (Red Dot)",
						Checkable: true,
						Checked:   snap.Badge == badgeAlert,
						OnClick: func() {
							store.setBadge(badgeAlert, "MenuBar")
							syncTrayWithHost(store.snapshot(), actions, nil)
						},
					},
				),
			),
		},
	)
}

func buildContextMenu(
	store *capabilitiesStore,
	snap capabilitiesSnapshot,
	actions hostActions,
	tr tray.Tray,
) menu.Menu {
	return menu.New(
		menu.Item{
			ID:       "ctx-cycle-icon",
			Label:    "Cycle Tray Icon",
			Icon:     menu.ImageIcon(actionIcons["badge"]),
			Shortcut: "primary+1",
			OnClick: func() {
				store.cycleIcon("ContextMenu")
				syncTrayWithHost(store.snapshot(), actions, tr)
			},
		},
		menu.Item{
			ID:        "ctx-pin-panel",
			Label:     "Pin Tray Panel",
			Icon:      menu.TemplateIcon(actionIcons["refresh"]),
			Checkable: true,
			Checked:   snap.Pinned,
			OnClick: func() {
				next := !store.snapshot().Pinned
				store.setPinned(next, "ContextMenu")
				if actions.SetPanelPinned != nil {
					actions.SetPanelPinned(next)
				}
			},
		},
		menu.Item{
			ID:    "ctx-toggle-panel",
			Label: "Toggle Tray Panel",
			Icon:  menu.TemplateIcon(actionIcons["panel"]),
			OnClick: func() {
				store.log("ContextMenu: Toggle Tray Panel")
				if actions.TogglePanel != nil {
					actions.TogglePanel()
				}
			},
		},
		menu.Separator(),
		menu.Submenu("Set Tray Badge",
			menu.Item{
				ID:        "ctx-badge-idle",
				Label:     "Idle (Monochrome)",
				Checkable: true,
				Checked:   snap.Badge == badgeIdle,
				OnClick: func() {
					store.setBadge(badgeIdle, "ContextMenu")
					syncTrayWithHost(store.snapshot(), actions, tr)
				},
			},
			menu.Item{
				ID:        "ctx-badge-active",
				Label:     "Active",
				Checkable: true,
				Checked:   snap.Badge == badgeActive,
				OnClick: func() {
					store.setBadge(badgeActive, "ContextMenu")
					syncTrayWithHost(store.snapshot(), actions, tr)
				},
			},
			menu.Item{
				ID:        "ctx-badge-alert",
				Label:     "Alert",
				Checkable: true,
				Checked:   snap.Badge == badgeAlert,
				OnClick: func() {
					store.setBadge(badgeAlert, "ContextMenu")
					syncTrayWithHost(store.snapshot(), actions, tr)
				},
			},
		),
		menu.Item{
			ID:       "ctx-disabled",
			Label:    "Unavailable Action",
			Disabled: true,
		},
		menu.Separator(),
		menu.Item{
			ID:    "ctx-clear-log",
			Label: "Clear Event Log",
			Icon:  menu.TemplateIcon(actionIcons["kite"]),
			OnClick: func() {
				store.clearLog()
			},
		},
	)
}

type SectionProps struct {
	Store   *capabilitiesStore
	Snap    capabilitiesSnapshot
	Styles  Styles
	Palette palette
	Actions hostActions
}

// MenusSection chooses the app-menu and context-menu hosting modes.
var MenusSection = kitex.FC("MenusSection", func(p SectionProps) kitex.Node {
	s := p.Styles

	hostLabel := "Host: In-Window MenuBar"
	hostPill := s.PillMuted
	if p.Snap.AppMenuHosted {
		hostLabel = "Host: OS Global Bar"
		hostPill = s.Pill
	}

	shortcutRefresh := menu.FormatShortcut("primary+r", runtime.GOOS)
	shortcutPanel := menu.FormatShortcut("primary+p", runtime.GOOS)

	setAppMenu := func(mode gfx.AppMenuPreference) {
		if p.Actions.SetAppMenuPreference != nil {
			p.Actions.SetAppMenuPreference(mode)
		} else if doc := p.Store.doc(); doc != nil {
			if eng, ok := dom.HostAs[*gfx.Engine](doc); ok {
				gfx.SetAppMenuPreference(eng, mode)
			}
		}
		p.Store.update(func(st *capabilitiesSnapshot) {
			st.AppMenuPref = mode
			st.LastMenuEvent = appMenuEvent(mode)
			p.Store.appendLogLocked(st, st.LastMenuEvent)
		})
	}

	setContextMenu := func(mode gfx.ContextMenuPreference) {
		effective := mode
		if p.Actions.SetContextMenuPreference != nil {
			effective = p.Actions.SetContextMenuPreference(mode)
		}
		p.Store.update(func(st *capabilitiesSnapshot) {
			st.ContextMenuPref = effective
			st.LastMenuEvent = contextMenuEvent(effective)
			p.Store.appendLogLocked(st, st.LastMenuEvent)
		})
	}

	return gfx.View(gfx.ViewProps{ID: "card-menus", Style: s.Card},
		CardHeader.Props(CardHeaderProps{
			Styles: s,
			Title:  "Menus & Shortcuts",
			Pill: gfx.View.Style(s.WrapRow,
				gfx.View(gfx.ViewProps{ID: "appmenu-host-pill", Style: hostPill},
					kitex.Text(hostLabel),
				),
				gfx.View.Style(s.Pill,
					kitex.Text(shortcutRefresh+" / "+shortcutPanel),
				),
			),
		}),
		gfx.View.Style(s.Body,
			kitex.Text("Declarative AppMenu with OS roles, icons, disabled items, and "+
				"portable shortcuts. Global bar is OS-hosted on macOS & KDE; in-window "+
				"MenuBar renders elsewhere."),
		),
		ChipRow.Props(ChipRowProps{
			Styles: s,
			Label:  "App Menu:",
			Chips:  chipsOf(appMenuChoices, p.Snap.AppMenuPref, setAppMenu),
		}),
		ChipRow.Props(ChipRowProps{
			Styles: s,
			Label:  "Context Menu:",
			Chips:  chipsOf(contextMenuChoices, p.Snap.ContextMenuPref, setContextMenu),
		}),
		gfx.View(gfx.ViewProps{ID: "menu-status", Style: s.Mono},
			kitex.Text(p.Snap.LastMenuEvent),
		),
	)
})

type ContextSectionProps struct {
	Store           *capabilitiesStore
	Snap            capabilitiesSnapshot
	Styles          Styles
	Actions         hostActions
	ShowContextMenu func(x, y float32)
}

type buttonRefFn func(kitex.HostNode)

func (fn buttonRefFn) SetHostRef(n kitex.HostNode) { fn(n) }

// ContextMenuSection shows a right-click zone and a button that open the menu.
var ContextMenuSection = kitex.FC("ContextMenuSection", func(p ContextSectionProps) kitex.Node {
	s := p.Styles
	btnRef := kitex.UseRef[*element.ButtonElement](nil)

	ctxMode := "Auto"
	switch p.Snap.ContextMenuPref {
	case gfx.ContextMenuNative:
		ctxMode = "Native"
	case gfx.ContextMenuCustom:
		ctxMode = "Custom"
	}

	trackButton := buttonRefFn(func(n kitex.HostNode) {
		btn, _ := n.(*element.ButtonElement)
		btnRef.Current = btn
	})

	openAtCursor := func(ev *event.MouseEvent) {
		if ev.Button == event.ButtonRight && p.ShowContextMenu != nil {
			ev.PreventDefault()
			ev.StopPropagation()
			p.ShowContextMenu(ev.Screen.X, ev.Screen.Y)
		}
	}

	openBelowButton := func() {
		x, y := float32(420), float32(250)
		if btnRef.Current != nil {
			if r, ok := btnRef.Current.GetBoundingClientRect(); ok {
				x = r.Origin.X
				y = r.Origin.Y + r.Size.Height + 4
			}
		}
		if p.ShowContextMenu != nil {
			p.ShowContextMenu(x, y)
		}
	}

	return gfx.View(gfx.ViewProps{ID: "card-context", Style: s.Card},
		CardHeader.Props(CardHeaderProps{
			Styles: s,
			Title:  "Context Menu",
			Pill: gfx.View(gfx.ViewProps{ID: "context-pref-pill", Style: s.PillMuted},
				kitex.Text(ctxMode+" / Popup"),
			),
		}),
		gfx.View.Style(s.Body,
			kitex.Text("Uses native NSMenu on macOS (unless Custom) and Kite's OS-styled "+
				"floating GPU popups on Windows 11, Linux, Web & headless."),
		),
		gfx.View(gfx.ViewProps{
			ID:          "context-zone",
			Style:       s.ContextZone,
			OnMouseDown: openAtCursor,
		},
			gfx.Text.Style(s.CardTitle,
				kitex.Text("Right-click target area"),
			),
			gfx.Text.Style(s.ContextHint,
				kitex.Text("Right-click here or press Show Context Menu"),
			),
		),
		gfx.View.Style(s.Row,
			gfx.Button(gfx.ButtonProps{
				ID:      "btn-context-menu",
				Style:   s.Primary,
				Ref:     trackButton,
				OnPress: openBelowButton,
			},
				kitex.Text("Show Context Menu"),
			),
		),
	)
})

func appMenuEvent(mode gfx.AppMenuPreference) string {
	switch mode {
	case gfx.AppMenuCustom:
		return "AppMenu: Custom (in-window MenuBar)"
	case gfx.AppMenuNative:
		return "AppMenu: Native (OS global bar when available)"
	default:
		return "AppMenu: Auto (OS global bar when hosted, in-window otherwise)"
	}
}

func contextMenuEvent(mode gfx.ContextMenuPreference) string {
	switch mode {
	case gfx.ContextMenuCustom:
		return "ContextMenu: Custom (Kite GPU popups)"
	case gfx.ContextMenuNative:
		return "ContextMenu: Native (OS NSMenu on macOS, Kite GPU popups elsewhere)"
	default:
		return "ContextMenu: Auto (OS-native where modern, Kite GPU popups elsewhere)"
	}
}

var appMenuChoices = []choice[gfx.AppMenuPreference]{
	{"btn-appmenu-auto", "Auto", gfx.AppMenuAuto},
	{"btn-appmenu-native", "Native", gfx.AppMenuNative},
	{"btn-appmenu-custom", "Custom", gfx.AppMenuCustom},
}

var contextMenuChoices = []choice[gfx.ContextMenuPreference]{
	{"btn-ctxmenu-auto", "Auto", gfx.ContextMenuAuto},
	{"btn-ctxmenu-native", "Native", gfx.ContextMenuNative},
	{"btn-ctxmenu-custom", "Custom", gfx.ContextMenuCustom},
}
