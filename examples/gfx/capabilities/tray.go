package main

import (
	"fmt"
	"runtime"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

func buildTrayMenu(store *capabilitiesStore, snap capabilitiesSnapshot, actions hostActions, trayOnly bool) menu.Menu {
	var items []menu.Item
	if !trayOnly {
		items = append(items, menu.Item{
			ID:    "tray-show-main",
			Label: "Show Main Window",
			Icon:  menu.TemplateIcon(actionIcons["kite"]),
			OnClick: func() {
				store.log("TrayMenu: Show Main Window")
				if actions.ShowMainWindow != nil {
					actions.ShowMainWindow()
				}
			},
		})
	}
	items = append(items,
		menu.Item{
			ID:    "tray-toggle-panel",
			Label: "Toggle Tray Panel",
			Icon:  menu.TemplateIcon(actionIcons["panel"]),
			OnClick: func() {
				store.log("TrayMenu: Toggle Tray Panel")
				if actions.TogglePanel != nil {
					actions.TogglePanel()
				}
			},
		},
		menu.Separator(),
		menu.Item{
			ID:        "tray-badge-idle",
			Label:     "Badge: Idle",
			Checkable: true,
			Checked:   snap.Badge == badgeIdle,
			OnClick: func() {
				store.setBadge(badgeIdle, "TrayMenu")
				syncTrayWithHost(store.snapshot(), actions, nil)
			},
		},
		menu.Item{
			ID:        "tray-badge-active",
			Label:     "Badge: Active",
			Checkable: true,
			Checked:   snap.Badge == badgeActive,
			OnClick: func() {
				store.setBadge(badgeActive, "TrayMenu")
				syncTrayWithHost(store.snapshot(), actions, nil)
			},
		},
		menu.Item{
			ID:        "tray-badge-alert",
			Label:     "Badge: Alert",
			Checkable: true,
			Checked:   snap.Badge == badgeAlert,
			OnClick: func() {
				store.setBadge(badgeAlert, "TrayMenu")
				syncTrayWithHost(store.snapshot(), actions, nil)
			},
		},
		menu.Separator(),
		menu.Item{
			Role: menu.RoleQuit,
			OnClick: func() {
				store.log("TrayMenu: Quit")
				if actions.Quit != nil {
					actions.Quit()
				}
			},
		},
	)
	return menu.New(items...)
}

func syncTrayWithHost(snap capabilitiesSnapshot, actions hostActions, directTray tray.Tray) {
	if actions.UpdateTray != nil {
		actions.UpdateTray(snap)
	}
	if directTray != nil {
		directTray.SetIcon(snap.TrayIcon())
		directTray.SetTitle(snap.TrayTitle())
		directTray.SetTooltip(snap.TrayTooltip())
	}
}

type TraySectionProps struct {
	Store   *capabilitiesStore
	Snap    capabilitiesSnapshot
	Styles  Styles
	Palette palette
	Actions hostActions
	Tray    tray.Tray
}

var TraySection = kitex.FC("TraySection", func(p TraySectionProps) kitex.Node {
	s := p.Styles
	icon := p.Snap.TrayIcon()
	modeLabel := "Template: true"
	if !icon.Template {
		modeLabel = "Template: false"
	}

	return gfx.View(gfx.ViewProps{ID: "card-tray", Style: s.Card},
		gfx.View(gfx.ViewProps{Style: s.CardHeader},
			gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("System Tray & Dynamic Icon")),
			gfx.View(gfx.ViewProps{ID: "tray-badge-pill", Style: s.Pill}, kitex.Text(p.Snap.Badge.Label())),
		),
		gfx.View(gfx.ViewProps{Style: s.PreviewBox},
			gfx.Image(gfx.ImageProps{ID: "tray-preview-img", Source: previewTrayIconFor(p.Snap.Badge, p.Palette), Style: s.TrayPreviewImg}),
			gfx.View(gfx.ViewProps{},
				gfx.View(gfx.ViewProps{ID: "tray-title-readout", Style: s.Mono},
					kitex.Text("Title: "+p.Snap.TrayTitle()+" ("+modeLabel+")"),
				),
				gfx.View(gfx.ViewProps{ID: "tray-tooltip-readout", Style: s.ContextHint},
					kitex.Text(p.Snap.TrayTooltip()),
				),
			),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.Button(gfx.ButtonProps{
				ID:    "btn-cycle-icon",
				Style: s.Primary,
				OnPress: func() {
					p.Store.cycleIcon("MainWindow")
					syncTrayWithHost(p.Store.snapshot(), p.Actions, p.Tray)
				},
			}, kitex.Text("Cycle Icon")),
			gfx.Button(gfx.ButtonProps{
				ID:    "btn-cycle-title",
				Style: s.Quiet,
				OnPress: func() {
					p.Store.cycleTitle("MainWindow")
					syncTrayWithHost(p.Store.snapshot(), p.Actions, p.Tray)
				},
			}, kitex.Text("Cycle Title")),
			gfx.Button(gfx.ButtonProps{
				ID:    "btn-cycle-tooltip",
				Style: s.Quiet,
				OnPress: func() {
					p.Store.cycleTooltip("MainWindow")
					syncTrayWithHost(p.Store.snapshot(), p.Actions, p.Tray)
				},
			}, kitex.Text("Update Tooltip")),
		),
	)
})

var TrayPanelSection = kitex.FC("TrayPanelSection", func(p TraySectionProps) kitex.Node {
	s := p.Styles
	pinLabel := "Pin Panel"
	pinStyle := s.Quiet
	if p.Snap.Pinned {
		pinLabel = "Unpin Panel"
		pinStyle = s.ChipActive
	}
	visLabel := "Hidden"
	if p.Snap.PanelVisible {
		visLabel = "Visible"
	}

	return gfx.View(gfx.ViewProps{ID: "card-panel", Style: s.Card},
		gfx.View(gfx.ViewProps{Style: s.CardHeader},
			gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("Tray Panel")),
			gfx.View(gfx.ViewProps{ID: "main-panel-status", Style: s.PillMuted},
				kitex.Text(fmt.Sprintf("%s • Opens: %d", visLabel, p.Snap.PanelOpens)),
			),
		),
		gfx.View(gfx.ViewProps{Style: s.Body},
			kitex.Text("Persistent floating panel bound to the tray icon with auto-height sizing, Escape/blur hide, and pin control."),
		),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.Button(gfx.ButtonProps{
				ID:    "btn-toggle-panel",
				Style: s.Primary,
				OnPress: func() {
					p.Store.log("MainWindow: Toggle Tray Panel")
					if p.Actions.TogglePanel != nil {
						p.Actions.TogglePanel()
					}
				},
			}, kitex.Text("Toggle Tray Panel")),
			gfx.Button(gfx.ButtonProps{
				ID:    "btn-toggle-pin",
				Style: pinStyle,
				OnPress: func() {
					next := !p.Store.snapshot().Pinned
					p.Store.setPinned(next, "MainWindow")
					if p.Actions.SetPanelPinned != nil {
						p.Actions.SetPanelPinned(next)
					}
				},
			}, kitex.Text(pinLabel)),
		),
		gfx.View(gfx.ViewProps{Style: s.ContextHint},
			kitex.Text("Run with --tray-only for accessory mode (no Dock icon)."),
		),
	)
})

type TrayPanelProps struct {
	Store    *capabilitiesStore
	Actions  hostActions
	TrayOnly bool
}

var TrayPanelView = kitex.FC("TrayPanelView", func(p TrayPanelProps) kitex.Node {
	store := p.Store
	if store == nil {
		store = kitex.UseMemo(newCapabilitiesStore)
	}
	snap := useCapabilitiesStore(store)
	th := gfx.UseTheme()
	pal := resolveThemePalette(th)
	s := themed(pal)
	panelQ := style.Q().Backdrop()
	darkPanelQ := style.Q().Dark().Backdrop()
	s = applyGlassBackdropStyles(s, surfaceGlass, panelQ, darkPanelQ)
	lightPanelBorder := style.BorderRounded(1, demoutil.LightGlassBorder, 10)
	darkPanelBorder := style.BorderRounded(1, demoutil.DarkGlassBorder, 10)
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		// On macOS (NSGlassEffectView) and Windows 11 (DWM DWMWCP_ROUND), the OS
		// compositor provides the rounded silhouette and window border.
		lightPanelBorder = style.BorderRounded(0, style.Transparent, 0)
		darkPanelBorder = style.BorderRounded(0, style.Transparent, 0)
	}
	s.PanelRoot = s.PanelRoot.
		Media(panelQ, style.S().
			Background(style.RGBA(255, 255, 255, 115)).
			Border(lightPanelBorder)).
		Media(darkPanelQ, style.S().
			Background(style.RGBA(22, 26, 36, 28)).
			Border(darkPanelBorder))
	s.PanelRow = s.PanelRow.
		Media(panelQ, style.S().
			Background(style.RGBA(255, 255, 255, 86)).
			Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 22), 8))).
		Media(darkPanelQ, style.S().
			Background(style.RGBA(255, 255, 255, 20)).
			Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 28), 8)))
	s.PanelNoteRow = s.PanelNoteRow.
		Media(panelQ, style.S().
			Background(style.RGBA(255, 255, 255, 72)).
			Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 20), 7))).
		Media(darkPanelQ, style.S().
			Background(style.RGBA(255, 255, 255, 16)).
			Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 24), 7)))
	lightPanelQ := style.Q().Light().Backdrop()
	s.Chip = s.Chip.
		Media(lightPanelQ, style.S().
			Background(style.RGBA(255, 255, 255, 155)).
			Color(demoutil.Ink).
			Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 28), 6)))
	s.Quiet = s.Quiet.
		Media(lightPanelQ, style.S().
			Background(style.RGBA(255, 255, 255, 165)).
			Color(demoutil.Ink).
			Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 30), 7)))

	visible := gfx.UseVisible()
	kitex.UseEffect(func() {
		store.setPanelVisible(visible)
	}, visible)

	// Declaratively bind tray metadata and context menu from the panel component.
	gfx.UseTrayIcon(snap.TrayIcon())
	gfx.UseTrayTitle(snap.TrayTitle())
	gfx.UseTrayTooltip(snap.TrayTooltip())
	gfx.UseTrayMenu(buildTrayMenu(store, snap, p.Actions, p.TrayOnly))

	visSummary := "Paused while hidden"
	if visible {
		visSummary = "Active (visible)"
	}

	badgeButtons := make([]kitex.Node, 0, 3)
	for _, b := range []trayBadgeState{badgeIdle, badgeActive, badgeAlert} {
		btnStyle := s.Chip
		if snap.Badge == b {
			btnStyle = s.ChipActive
		}
		badge := b
		badgeButtons = append(badgeButtons, gfx.Button(gfx.ButtonProps{
			ID:    "panel-badge-" + badge.String(),
			Style: btnStyle,
			OnPress: func() {
				store.setBadge(badge, "TrayPanel")
				syncTrayWithHost(store.snapshot(), p.Actions, nil)
			},
		}, kitex.Text(badge.Label())))
	}

	noteNodes := make([]kitex.Node, 0, len(snap.PanelNotes))
	for i, note := range snap.PanelNotes {
		noteNodes = append(noteNodes, gfx.View(gfx.ViewProps{
			Key:   fmt.Sprintf("note-%d", i),
			Style: s.PanelNoteRow,
		},
			gfx.Text(gfx.TextProps{Style: s.Mono}, kitex.Text(note)),
		))
	}

	pinLabel := "Pin"
	pinStyle := s.Quiet
	if snap.Pinned {
		pinLabel = "Unpin"
		pinStyle = s.ChipActive
	}

	var showMainBtn kitex.Node = kitex.Empty()
	if !p.TrayOnly {
		showMainBtn = gfx.Button(gfx.ButtonProps{
			ID:    "panel-show-main",
			Style: s.Primary,
			OnPress: func() {
				store.log("TrayPanel: Show Main Window")
				if p.Actions.ShowMainWindow != nil {
					p.Actions.ShowMainWindow()
				}
			},
		}, kitex.Text("Show Main"))
	}

	return gfx.View(gfx.ViewProps{ID: "panel-root", Style: s.PanelRoot},
		gfx.View(gfx.ViewProps{Style: s.PanelCard},
			gfx.View(gfx.ViewProps{Style: s.PanelHeader},
				gfx.View(gfx.ViewProps{Style: s.Row},
					gfx.Image(gfx.ImageProps{Source: previewTrayIconFor(snap.Badge, pal), Style: s.TrayPreviewImg}),
					gfx.View(gfx.ViewProps{},
						gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("Tray Panel")),
						gfx.View(gfx.ViewProps{ID: "panel-vis-state", Style: s.ContextHint}, kitex.Text(visSummary)),
					),
				),
				gfx.View(gfx.ViewProps{Style: s.Row},
					gfx.View(gfx.ViewProps{ID: "panel-open-count", Style: s.Pill},
						kitex.Text(fmt.Sprintf("Opens: %d", snap.PanelOpens)),
					),
					gfx.Button(gfx.ButtonProps{
						ID:    "panel-close",
						Style: s.Chip,
						OnPress: func() {
							store.log("TrayPanel: Close")
							if p.Actions.HidePanel != nil {
								p.Actions.HidePanel()
							}
						},
					}, kitex.Text("Close")),
				),
			),
			gfx.View(gfx.ViewProps{Style: s.PanelRow},
				gfx.Text(gfx.TextProps{Style: s.ContextHint}, kitex.Text("Badge")),
				gfx.View(gfx.ViewProps{Style: s.Row}, badgeButtons...),
			),
			gfx.View(gfx.ViewProps{Style: s.PanelRow},
				gfx.Text(gfx.TextProps{Style: s.ContextHint},
					kitex.Text(fmt.Sprintf("Auto-height rows (%d)", len(snap.PanelNotes))),
				),
				gfx.View(gfx.ViewProps{Style: s.Row},
					gfx.Button(gfx.ButtonProps{
						ID:      "panel-add-row",
						Style:   s.Chip,
						OnPress: func() { store.addPanelNote() },
					}, kitex.Text("+ Row")),
					gfx.Button(gfx.ButtonProps{
						ID:       "panel-remove-row",
						Style:    s.Chip,
						Disabled: len(snap.PanelNotes) == 0,
						OnPress:  func() { store.removePanelNote() },
					}, kitex.Text("- Row")),
				),
			),
			gfx.View(gfx.ViewProps{
				ID: "panel-notes",
				Style: style.S().
					Display(style.DisplayFlex).
					FlexDirection(style.FlexColumn).
					RowGap(6).
					MaxHeight(style.Px(140)).
					OverflowY(style.OverflowAuto).
					OverflowX(style.OverflowHidden).
					ScrollbarY(true),
			}, noteNodes...),
			gfx.View(gfx.ViewProps{Style: s.Divider}),
			gfx.View(gfx.ViewProps{Style: s.PanelFooter},
				gfx.View(gfx.ViewProps{Style: s.Row},
					gfx.Button(gfx.ButtonProps{
						ID:    "panel-pin",
						Style: pinStyle,
						OnPress: func() {
							next := !store.snapshot().Pinned
							store.setPinned(next, "TrayPanel")
							if p.Actions.SetPanelPinned != nil {
								p.Actions.SetPanelPinned(next)
							}
						},
					}, kitex.Text(pinLabel)),
					showMainBtn,
				),
				gfx.Button(gfx.ButtonProps{
					ID:    "panel-quit",
					Style: s.Quiet,
					OnPress: func() {
						if p.Actions.Quit != nil {
							p.Actions.Quit()
						}
					},
				}, kitex.Text("Quit")),
			),
		),
	)
})
