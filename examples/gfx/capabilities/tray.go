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

func buildTrayMenu(
	store *capabilitiesStore,
	snap capabilitiesSnapshot,
	actions hostActions,
	trayOnly bool,
) menu.Menu {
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

// TraySection previews the tray icon and cycles its icon, title and tooltip.
var TraySection = kitex.FC("TraySection", func(p TraySectionProps) kitex.Node {
	s := p.Styles

	modeLabel := "Template: true"
	if !p.Snap.TrayIcon().Template {
		modeLabel = "Template: false"
	}

	cycleIcon := func() {
		p.Store.cycleIcon("MainWindow")
		syncTrayWithHost(p.Store.snapshot(), p.Actions, p.Tray)
	}

	cycleTitle := func() {
		p.Store.cycleTitle("MainWindow")
		syncTrayWithHost(p.Store.snapshot(), p.Actions, p.Tray)
	}

	cycleTooltip := func() {
		p.Store.cycleTooltip("MainWindow")
		syncTrayWithHost(p.Store.snapshot(), p.Actions, p.Tray)
	}

	return gfx.View(gfx.ViewProps{ID: "card-tray", Style: s.Card},
		CardHeader.Props(CardHeaderProps{
			Styles: s,
			Title:  "System Tray & Dynamic Icon",
			Pill: gfx.View(gfx.ViewProps{ID: "tray-badge-pill", Style: s.Pill},
				kitex.Text(p.Snap.Badge.Label()),
			),
		}),
		gfx.View.Style(s.PreviewBox,
			gfx.Image(gfx.ImageProps{
				ID:     "tray-preview-img",
				Source: previewTrayIconFor(p.Snap.Badge, p.Palette),
				Style:  s.TrayPreviewImg,
			}),
			gfx.View(gfx.ViewProps{},
				gfx.View(gfx.ViewProps{ID: "tray-title-readout", Style: s.Mono},
					kitex.Text("Title: "+p.Snap.TrayTitle()+" ("+modeLabel+")"),
				),
				gfx.View(gfx.ViewProps{ID: "tray-tooltip-readout", Style: s.ContextHint},
					kitex.Text(p.Snap.TrayTooltip()),
				),
			),
		),
		gfx.View.Style(s.WrapRow,
			gfx.Button(gfx.ButtonProps{
				ID:      "btn-cycle-icon",
				Style:   s.Primary,
				OnPress: cycleIcon,
			},
				kitex.Text("Cycle Icon"),
			),
			gfx.Button(gfx.ButtonProps{
				ID:      "btn-cycle-title",
				Style:   s.Quiet,
				OnPress: cycleTitle,
			},
				kitex.Text("Cycle Title"),
			),
			gfx.Button(gfx.ButtonProps{
				ID:      "btn-cycle-tooltip",
				Style:   s.Quiet,
				OnPress: cycleTooltip,
			},
				kitex.Text("Update Tooltip"),
			),
		),
	)
})

// TrayPanelSection controls the floating tray panel from the main window.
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

	togglePanel := func() {
		p.Store.log("MainWindow: Toggle Tray Panel")
		if p.Actions.TogglePanel != nil {
			p.Actions.TogglePanel()
		}
	}

	togglePin := func() {
		next := !p.Store.snapshot().Pinned
		p.Store.setPinned(next, "MainWindow")
		if p.Actions.SetPanelPinned != nil {
			p.Actions.SetPanelPinned(next)
		}
	}

	return gfx.View(gfx.ViewProps{ID: "card-panel", Style: s.Card},
		CardHeader.Props(CardHeaderProps{
			Styles: s,
			Title:  "Tray Panel",
			Pill: gfx.View(gfx.ViewProps{ID: "main-panel-status", Style: s.PillMuted},
				kitex.Textf("%s • Opens: %d", visLabel, p.Snap.PanelOpens),
			),
		}),
		gfx.View.Style(s.Body,
			kitex.Text("Persistent floating panel bound to the tray icon with auto-height "+
				"sizing, Escape/blur hide, and pin control."),
		),
		gfx.View.Style(s.WrapRow,
			gfx.Button(gfx.ButtonProps{
				ID:      "btn-toggle-panel",
				Style:   s.Primary,
				OnPress: togglePanel,
			},
				kitex.Text("Toggle Tray Panel"),
			),
			gfx.Button(gfx.ButtonProps{
				ID:      "btn-toggle-pin",
				Style:   pinStyle,
				OnPress: togglePin,
			},
				kitex.Text(pinLabel),
			),
		),
		gfx.View.Style(s.ContextHint,
			kitex.Text("Run with --tray-only for accessory mode (no Dock icon)."),
		),
	)
})

type TrayPanelProps struct {
	Store    *capabilitiesStore
	Actions  hostActions
	TrayOnly bool
}

// TrayPanelView is the content of the floating tray panel.
var TrayPanelView = kitex.FC("TrayPanelView", func(p TrayPanelProps) kitex.Node {
	store := p.Store
	if store == nil {
		store = kitex.UseMemo(newCapabilitiesStore)
	}
	snap := useCapabilitiesStore(store)
	th := gfx.UseTheme()
	pal := resolveThemePalette(th)
	s := panelStyles(themed(pal))

	visible := gfx.UseVisible()
	kitex.UseEffect(func() {
		store.setPanelVisible(visible)
	}, visible)

	// Declaratively bind tray metadata and context menu from the panel component.
	gfx.UseTrayIcon(snap.TrayIcon())
	gfx.UseTrayTitle(snap.TrayTitle())
	gfx.UseTrayTooltip(snap.TrayTooltip())
	gfx.UseTrayMenu(buildTrayMenu(store, snap, p.Actions, p.TrayOnly))

	setBadge := func(b trayBadgeState) {
		store.setBadge(b, "TrayPanel")
		syncTrayWithHost(store.snapshot(), p.Actions, nil)
	}

	closePanel := func() {
		store.log("TrayPanel: Close")
		if p.Actions.HidePanel != nil {
			p.Actions.HidePanel()
		}
	}

	addRow := func() {
		store.addPanelNote()
	}

	removeRow := func() {
		store.removePanelNote()
	}

	togglePin := func() {
		next := !store.snapshot().Pinned
		store.setPinned(next, "TrayPanel")
		if p.Actions.SetPanelPinned != nil {
			p.Actions.SetPanelPinned(next)
		}
	}

	showMain := func() {
		store.log("TrayPanel: Show Main Window")
		if p.Actions.ShowMainWindow != nil {
			p.Actions.ShowMainWindow()
		}
	}

	quit := func() {
		if p.Actions.Quit != nil {
			p.Actions.Quit()
		}
	}

	return gfx.View(gfx.ViewProps{ID: "panel-root", Style: s.PanelRoot},
		gfx.View.Style(s.PanelCard,
			PanelHeader.Props(PanelHeaderProps{
				Styles:  s,
				Palette: pal,
				Badge:   snap.Badge,
				Visible: visible,
				Opens:   snap.PanelOpens,
				OnClose: closePanel,
			}),
			BadgeRow.Props(BadgeRowProps{
				Styles:  s,
				Current: snap.Badge,
				OnPick:  setBadge,
			}),
			NotesControls.Props(NotesControlsProps{
				Styles:   s,
				Count:    len(snap.PanelNotes),
				OnAdd:    addRow,
				OnRemove: removeRow,
			}),
			NotesList.Props(NotesListProps{Styles: s, Notes: snap.PanelNotes}),
			gfx.View.Style(s.Divider),
			PanelFooter.Props(PanelFooterProps{
				Styles:     s,
				Pinned:     snap.Pinned,
				TrayOnly:   p.TrayOnly,
				OnPin:      togglePin,
				OnShowMain: showMain,
				OnQuit:     quit,
			}),
		),
	)
})

// panelStyles adapts the themed styles to the translucent tray panel surface.
func panelStyles(s Styles) Styles {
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

	return s
}

// PanelHeaderProps configures a PanelHeader.
type PanelHeaderProps struct {
	Styles  Styles
	Palette palette
	Badge   trayBadgeState
	Visible bool
	Opens   int
	OnClose func()
}

// PanelHeader shows the tray icon, the visibility state and a close button.
var PanelHeader = kitex.FC("PanelHeader", func(p PanelHeaderProps) kitex.Node {
	s := p.Styles

	visSummary := "Paused while hidden"
	if p.Visible {
		visSummary = "Active (visible)"
	}

	return gfx.View.Style(s.PanelHeader,
		gfx.View.Style(s.Row,
			gfx.Image(gfx.ImageProps{
				Source: previewTrayIconFor(p.Badge, p.Palette),
				Style:  s.TrayPreviewImg,
			}),
			gfx.View(gfx.ViewProps{},
				gfx.View.Style(s.CardTitle,
					kitex.Text("Tray Panel"),
				),
				gfx.View(gfx.ViewProps{ID: "panel-vis-state", Style: s.ContextHint},
					kitex.Text(visSummary),
				),
			),
		),
		gfx.View.Style(s.Row,
			gfx.View(gfx.ViewProps{ID: "panel-open-count", Style: s.Pill},
				kitex.Textf("Opens: %d", p.Opens),
			),
			gfx.Button(gfx.ButtonProps{
				ID:      "panel-close",
				Style:   s.Chip,
				OnPress: p.OnClose,
			},
				kitex.Text("Close"),
			),
		),
	)
})

// BadgeRowProps configures a BadgeRow.
type BadgeRowProps struct {
	Styles  Styles
	Current trayBadgeState
	OnPick  func(trayBadgeState)
}

// BadgeRow picks the badge shown on the tray icon.
var BadgeRow = kitex.FC("BadgeRow", func(p BadgeRowProps) kitex.Node {
	s := p.Styles

	chips := chipsOf(badgeChoices, p.Current, p.OnPick)

	return gfx.View.Style(s.PanelRow,
		gfx.Text.Style(s.ContextHint,
			kitex.Text("Badge"),
		),
		gfx.View.Style(s.Row,
			kitex.Map(chips, func(c chipSpec, _ int) kitex.Node {
				return ChipButton.Props(ChipButtonProps{Key: c.ID, Styles: s, Spec: c})
			}),
		),
	)
})

// NotesControlsProps configures NotesControls.
type NotesControlsProps struct {
	Styles   Styles
	Count    int
	OnAdd    func()
	OnRemove func()
}

// NotesControls adds and removes the auto-height rows of the panel.
var NotesControls = kitex.FC("NotesControls", func(p NotesControlsProps) kitex.Node {
	s := p.Styles

	return gfx.View.Style(s.PanelRow,
		gfx.Text.Style(s.ContextHint,
			kitex.Textf("Auto-height rows (%d)", p.Count),
		),
		gfx.View.Style(s.Row,
			gfx.Button(gfx.ButtonProps{
				ID:      "panel-add-row",
				Style:   s.Chip,
				OnPress: p.OnAdd,
			},
				kitex.Text("+ Row"),
			),
			gfx.Button(gfx.ButtonProps{
				ID:       "panel-remove-row",
				Style:    s.Chip,
				Disabled: p.Count == 0,
				OnPress:  p.OnRemove,
			},
				kitex.Text("- Row"),
			),
		),
	)
})

// NotesListStyle holds the styles for NotesList.
type NotesListStyle struct {
	List style.Style
}

var notesListStyle = NotesListStyle{
	List: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(6).
		MaxHeight(style.Px(140)).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden).
		ScrollbarY(true),
}

// NotesListProps configures NotesList.
type NotesListProps struct {
	Styles Styles
	Notes  []string
}

// NotesList shows one row per panel note.
var NotesList = kitex.FC("NotesList", func(p NotesListProps) kitex.Node {
	s := p.Styles
	l := notesListStyle

	return gfx.View(gfx.ViewProps{ID: "panel-notes", Style: l.List},
		kitex.Map(p.Notes, func(note string, i int) kitex.Node {
			return gfx.View(gfx.ViewProps{
				Key:   fmt.Sprintf("note-%d", i),
				Style: s.PanelNoteRow,
			},
				gfx.Text.Style(s.Mono,
					kitex.Text(note),
				),
			)
		}),
	)
})

// PanelFooterProps configures a PanelFooter.
type PanelFooterProps struct {
	Styles     Styles
	Pinned     bool
	TrayOnly   bool
	OnPin      func()
	OnShowMain func()
	OnQuit     func()
}

// PanelFooter holds the pin, show-main and quit buttons.
var PanelFooter = kitex.FC("PanelFooter", func(p PanelFooterProps) kitex.Node {
	s := p.Styles

	pinLabel := "Pin"
	pinStyle := s.Quiet
	if p.Pinned {
		pinLabel = "Unpin"
		pinStyle = s.ChipActive
	}

	return gfx.View.Style(s.PanelFooter,
		gfx.View.Style(s.Row,
			gfx.Button(gfx.ButtonProps{
				ID:      "panel-pin",
				Style:   pinStyle,
				OnPress: p.OnPin,
			},
				kitex.Text(pinLabel),
			),
			kitex.If(!p.TrayOnly, func() kitex.Node {
				return gfx.Button(gfx.ButtonProps{
					ID:      "panel-show-main",
					Style:   s.Primary,
					OnPress: p.OnShowMain,
				},
					kitex.Text("Show Main"),
				)
			}),
		),
		gfx.Button(gfx.ButtonProps{
			ID:      "panel-quit",
			Style:   s.Quiet,
			OnPress: p.OnQuit,
		},
			kitex.Text("Quit"),
		),
	)
})

var badgeChoices = []choice[trayBadgeState]{
	{"panel-badge-" + badgeIdle.String(), badgeIdle.Label(), badgeIdle},
	{"panel-badge-" + badgeActive.String(), badgeActive.Label(), badgeActive},
	{"panel-badge-" + badgeAlert.String(), badgeAlert.Label(), badgeAlert},
}
