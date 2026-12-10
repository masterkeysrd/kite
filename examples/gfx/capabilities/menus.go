package main

import (
	"runtime"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// menuCtx bundles what every menu builder needs to act on shared state.
type menuCtx struct {
	store   *capabilitiesStore
	snap    capabilitiesSnapshot
	actions hostActions
	tray    tray.Tray
	source  string
}

func (m menuCtx) logOnly(msg string) func() {
	return func() {
		m.store.log(msg)
	}
}

func (m menuCtx) badge(id, label string, state trayBadgeState) menu.Item {
	return menu.Item{
		ID:        id,
		Label:     label,
		Checkable: true,
		Checked:   m.snap.Badge == state,
		OnClick: func() {
			m.store.setBadge(state, m.source)
			syncTrayWithHost(m.store.snapshot(), m.actions, m.tray)
		},
	}
}

func (m menuCtx) pin(item menu.Item) menu.Item {
	item.Checkable = true
	item.Checked = m.snap.Pinned
	item.OnClick = func() {
		next := !m.store.snapshot().Pinned
		m.store.setPinned(next, m.source)
		if m.actions.SetPanelPinned != nil {
			m.actions.SetPanelPinned(next)
		}
	}

	return item
}

func (m menuCtx) togglePanel(item menu.Item) menu.Item {
	item.OnClick = func() {
		m.store.log(m.source + ": Toggle Tray Panel")
		if m.actions.TogglePanel != nil {
			m.actions.TogglePanel()
		}
	}

	return item
}

func (m menuCtx) cycleIcon(item menu.Item) menu.Item {
	item.OnClick = func() {
		m.store.cycleIcon(m.source)
		syncTrayWithHost(m.store.snapshot(), m.actions, m.tray)
	}

	return item
}

func buildMainMenuBar(
	store *capabilitiesStore,
	snap capabilitiesSnapshot,
	actions hostActions,
) menu.Menu {
	m := menuCtx{store: store, snap: snap, actions: actions, source: "MenuBar"}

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
					OnClick:  m.logOnly("MenuBar: New Workspace"),
				},
				menu.Item{
					ID:       "file-refresh",
					Label:    "Refresh Capabilities",
					Icon:     menu.ImageIcon(actionIcons["refresh"]),
					Shortcut: "primary+r",
					OnClick:  m.logOnly("MenuBar: Refresh Capabilities"),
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
				menu.Item{Role: menu.RoleMinimize, OnClick: m.logOnly("MenuBar: Minimize Window")},
				menu.Separator(),
				menu.Item{
					Role:    menu.RoleAbout,
					OnClick: m.logOnly("MenuBar: About Kite Capabilities"),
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
				menu.Item{Role: menu.RoleCut, OnClick: m.logOnly("MenuBar: Cut")},
				menu.Item{Role: menu.RoleCopy, OnClick: m.logOnly("MenuBar: Copy")},
				menu.Item{Role: menu.RolePaste, OnClick: m.logOnly("MenuBar: Paste")},
				menu.Separator(),
				menu.Item{
					ID:       "edit-clear-log",
					Label:    "Clear Event Log",
					Shortcut: "primary+k",
					OnClick:  store.clearLog,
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
				m.pin(menu.Item{
					ID:       "view-pin-panel",
					Label:    "Pin Tray Panel",
					Shortcut: "primary+shift+p",
				}),
				menu.Separator(),
				menu.Item{
					ID:       "view-disabled",
					Label:    "Experimental Feature (Disabled)",
					Disabled: true,
					OnClick:  m.logOnly("MenuBar: unreachable disabled item"),
				},
			),
		},
		menu.Item{
			ID:    "actions",
			Label: "Actions",
			Submenu: menu.New(
				m.cycleIcon(menu.Item{
					ID:       "act-cycle-icon",
					Label:    "Cycle Tray Icon",
					Icon:     menu.ImageIcon(actionIcons["badge"]),
					Shortcut: "primary+1",
				}),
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
				m.togglePanel(menu.Item{
					ID:       "act-toggle-panel",
					Label:    "Toggle Tray Panel",
					Icon:     menu.TemplateIcon(actionIcons["panel"]),
					Shortcut: "primary+p",
				}),
				menu.Separator(),
				menu.Submenu("Tray Badge",
					m.badge("menu-badge-idle", "Idle (Template)", badgeIdle),
					m.badge("menu-badge-active", "Active (Green Dot)", badgeActive),
					m.badge("menu-badge-alert", "Alert (Red Dot)", badgeAlert),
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
	m := menuCtx{store: store, snap: snap, actions: actions, tray: tr, source: "ContextMenu"}

	return menu.New(
		m.cycleIcon(menu.Item{
			ID:       "ctx-cycle-icon",
			Label:    "Cycle Tray Icon",
			Icon:     menu.ImageIcon(actionIcons["badge"]),
			Shortcut: "primary+1",
		}),
		m.pin(menu.Item{
			ID:    "ctx-pin-panel",
			Label: "Pin Tray Panel",
			Icon:  menu.TemplateIcon(actionIcons["refresh"]),
		}),
		m.togglePanel(menu.Item{
			ID:    "ctx-toggle-panel",
			Label: "Toggle Tray Panel",
			Icon:  menu.TemplateIcon(actionIcons["panel"]),
		}),
		menu.Separator(),
		menu.Submenu("Set Tray Badge",
			m.badge("ctx-badge-idle", "Idle (Monochrome)", badgeIdle),
			m.badge("ctx-badge-active", "Active", badgeActive),
			m.badge("ctx-badge-alert", "Alert", badgeAlert),
		),
		menu.Item{ID: "ctx-disabled", Label: "Unavailable Action", Disabled: true},
		menu.Separator(),
		menu.Item{
			ID:      "ctx-clear-log",
			Label:   "Clear Event Log",
			Icon:    menu.TemplateIcon(actionIcons["kite"]),
			OnClick: store.clearLog,
		},
	)
}

// MenusCardProps configures MenusCard.
type MenusCardProps struct {
	Store   *capabilitiesStore
	Snap    capabilitiesSnapshot
	Actions hostActions
}

// MenusCard chooses where the app menu is hosted.
var MenusCard = kitex.FC("MenusCard", func(p MenusCardProps) kitex.Node {
	hostLabel := "Host: In-Window MenuBar"
	hostMuted := true
	if p.Snap.AppMenuHosted {
		hostLabel = "Host: OS Global Bar"
		hostMuted = false
	}

	refresh := menu.FormatShortcut("primary+r", runtime.GOOS)
	panel := menu.FormatShortcut("primary+p", runtime.GOOS)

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

	return Card.Props(CardProps{
		ID:    "card-menus",
		Title: "App menu",
		Tag: Pill.Props(PillProps{
			ID:    "appmenu-host-pill",
			Text:  hostLabel,
			Muted: hostMuted,
		}),
	},
		ChipRow.Props(ChipRowProps{
			Label: "Hosting:",
			Chips: chipsOf(appMenuChoices, p.Snap.AppMenuPref, setAppMenu),
		}),
		Note.Props(NoteProps{
			Text: "Try " + refresh + " (refresh) or " + panel + " (panel). The OS hosts the " +
				"bar on macOS and KDE; elsewhere it renders in the window.",
		}),
	)
})

// ContextMenuCardProps configures ContextMenuCard.
type ContextMenuCardProps struct {
	Store           *capabilitiesStore
	Snap            capabilitiesSnapshot
	Actions         hostActions
	ShowContextMenu func(x, y float32)
}

// ContextZoneStyle holds the styles of ContextMenuCard.
type ContextZoneStyle struct {
	Zone style.Style
}

var contextZoneStyle = ContextZoneStyle{
	Zone: wellSurface.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		RowGap(2).
		Padding(12),
}

// ContextMenuCard picks the context menu mode and offers a right-click zone.
var ContextMenuCard = kitex.FC("ContextMenuCard", func(p ContextMenuCardProps) kitex.Node {
	s := contextZoneStyle

	mode := "Auto"
	switch p.Snap.ContextMenuPref {
	case gfx.ContextMenuNative:
		mode = "Native"
	case gfx.ContextMenuCustom:
		mode = "Custom"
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

	openAtCursor := func(ev *event.MouseEvent) {
		if ev.Button == event.ButtonRight && p.ShowContextMenu != nil {
			ev.PreventDefault()
			ev.StopPropagation()
			p.ShowContextMenu(ev.Screen.X, ev.Screen.Y)
		}
	}

	return Card.Props(CardProps{
		ID:    "card-context",
		Title: "Context menu",
		Tag: Pill.Props(PillProps{
			ID:    "context-pref-pill",
			Text:  mode + " / Popup",
			Muted: true,
		}),
	},
		ChipRow.Props(ChipRowProps{
			Label: "Mode:",
			Chips: chipsOf(contextMenuChoices, p.Snap.ContextMenuPref, setContextMenu),
		}),
		gfx.View(gfx.ViewProps{
			ID:          "context-zone",
			Style:       s.Zone,
			OnMouseDown: openAtCursor,
		},
			gfx.Text.Style(cardStyle.Title,
				kitex.Text("Right-click here"),
			),
			Note.Props(NoteProps{Text: "or use the button below"}),
		),
		ButtonRow(
			ContextMenuButton.Props(ContextMenuButtonProps{
				ID:    "btn-context-menu",
				Label: "Show context menu",
				Kind:  actionPrimary,
				Show:  p.ShowContextMenu,
			}),
		),
	)
})

type buttonRefFn func(kitex.HostNode)

func (fn buttonRefFn) SetHostRef(n kitex.HostNode) { fn(n) }

// ContextMenuButtonProps configures ContextMenuButton.
type ContextMenuButtonProps struct {
	ID    string
	Label string
	Kind  actionKind
	Show  func(x, y float32)
}

// ContextMenuButton opens the context menu right below itself.
var ContextMenuButton = kitex.FC("ContextMenuButton", func(p ContextMenuButtonProps) kitex.Node {
	btnRef := kitex.UseRef[*element.ButtonElement](nil)

	trackButton := buttonRefFn(func(n kitex.HostNode) {
		btn, _ := n.(*element.ButtonElement)
		btnRef.Current = btn
	})

	openBelowButton := func() {
		x, y := float32(420), float32(250)
		if btnRef.Current != nil {
			if r, ok := btnRef.Current.GetBoundingClientRect(); ok {
				x = r.Origin.X
				y = r.Origin.Y + r.Size.Height + 4
			}
		}
		if p.Show != nil {
			p.Show(x, y)
		}
	}

	look := buttonStyle.Quiet
	if p.Kind == actionPrimary {
		look = buttonStyle.Primary
	}

	return gfx.Button(gfx.ButtonProps{
		ID:      p.ID,
		Style:   look,
		Ref:     trackButton,
		OnPress: openBelowButton,
	},
		kitex.Text(p.Label),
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
