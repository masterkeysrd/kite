package main

import (
	"fmt"
	"runtime"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

func buildTrayMenu(
	store *capabilitiesStore,
	snap capabilitiesSnapshot,
	actions hostActions,
	trayOnly bool,
) menu.Menu {
	m := menuCtx{store: store, snap: snap, actions: actions, source: "TrayMenu"}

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
		m.togglePanel(menu.Item{
			ID:    "tray-toggle-panel",
			Label: "Toggle Tray Panel",
			Icon:  menu.TemplateIcon(actionIcons["panel"]),
		}),
		menu.Separator(),
		m.badge("tray-badge-idle", "Badge: Idle", badgeIdle),
		m.badge("tray-badge-active", "Badge: Active", badgeActive),
		m.badge("tray-badge-alert", "Badge: Alert", badgeAlert),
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

// TrayCardStyle holds the styles of TrayCard.
type TrayCardStyle struct {
	Preview, Image style.Style
}

var trayCardStyle = TrayCardStyle{
	Preview: wellSurface.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		ColumnGap(10).
		Padding(8, 10),
	Image: style.S().
		Width(style.Px(22)).
		Height(style.Px(22)),
}

// TrayCardProps configures TrayCard.
type TrayCardProps struct {
	Store   *capabilitiesStore
	Snap    capabilitiesSnapshot
	Actions hostActions
	Tray    tray.Tray
}

// TrayCard previews the tray icon and drives its icon, title, tooltip and badge.
var TrayCard = kitex.FC("TrayCard", func(p TrayCardProps) kitex.Node {
	s := trayCardStyle
	dark := ui.UseTheme().Scheme == gfx.ColorSchemeDark

	mode := "Template: true"
	if !p.Snap.TrayIcon().Template {
		mode = "Template: false"
	}

	sync := func() {
		syncTrayWithHost(p.Store.snapshot(), p.Actions, p.Tray)
	}

	cycleIcon := func() {
		p.Store.cycleIcon("MainWindow")
		sync()
	}

	cycleTitle := func() {
		p.Store.cycleTitle("MainWindow")
		sync()
	}

	cycleTooltip := func() {
		p.Store.cycleTooltip("MainWindow")
		sync()
	}

	setBadge := func(b trayBadgeState) {
		p.Store.setBadge(b, "MainWindow")
		sync()
	}

	return Card.Props(CardProps{
		ID:    "card-tray",
		Title: "Tray icon",
		Tag:   Pill.Props(PillProps{ID: "tray-badge-pill", Text: p.Snap.Badge.Label()}),
	},
		ui.Box.Style(s.Preview,
			ui.Image(ui.ImageProps{
				ID:     "tray-preview-img",
				Source: previewTrayIconFor(p.Snap.Badge, dark),
				Style:  s.Image,
			}),
			ui.Box(ui.BoxProps{},
				Readout.Props(ReadoutProps{
					ID:   "tray-title-readout",
					Text: "Title: " + p.Snap.TrayTitle() + " (" + mode + ")",
				}),
				Note.Props(NoteProps{ID: "tray-tooltip-readout", Text: p.Snap.TrayTooltip()}),
			),
		),
		ButtonRow(
			Action.Props(ActionProps{
				ID:      "btn-cycle-icon",
				Label:   "Cycle icon",
				Kind:    actionPrimary,
				OnPress: cycleIcon,
			}),
			Action.Props(ActionProps{
				ID:      "btn-cycle-title",
				Label:   "Cycle title",
				OnPress: cycleTitle,
			}),
			Action.Props(ActionProps{
				ID:      "btn-cycle-tooltip",
				Label:   "Update tooltip",
				OnPress: cycleTooltip,
			}),
		),
		ChipRow.Props(ChipRowProps{
			Label: "Badge:",
			Chips: chipsOf(trayBadgeChoices, p.Snap.Badge, setBadge),
		}),
		Note.Props(NoteProps{
			ID:   "tray-badge-also-in",
			Text: "Also in: tray icon • tray panel • Actions ▸ Tray Badge menu • event log",
		}),
	)
})

// TrayPanelCardProps configures TrayPanelCard.
type TrayPanelCardProps struct {
	Store   *capabilitiesStore
	Snap    capabilitiesSnapshot
	Actions hostActions
}

// TrayPanelCard controls the floating tray panel and owns its backdrop.
var TrayPanelCard = kitex.FC("TrayPanelCard", func(p TrayPanelCardProps) kitex.Node {
	pinLabel := "Pin panel"
	pinKind := actionQuiet
	if p.Snap.Pinned {
		pinLabel = "Unpin panel"
		pinKind = actionOn
	}
	visibility := "Hidden"
	if p.Snap.PanelVisible {
		visibility = "Visible"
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

	setBackdrop := func(b gfx.Backdrop) {
		if p.Actions.SetPanelBackdrop != nil {
			p.Actions.SetPanelBackdrop(b)
		}
		p.Store.update(func(st *capabilitiesSnapshot) {
			st.PanelBackdrop = b
			msg := fmt.Sprintf("TrayPanel: backdrop -> %s", b)
			st.LastMenuEvent = msg
			p.Store.appendLogLocked(st, msg)
		})
	}

	return Card.Props(CardProps{
		ID:    "card-panel",
		Title: "Tray panel",
		Tag: Pill.Props(PillProps{
			ID:    "main-panel-status",
			Text:  fmt.Sprintf("%s • Opens: %d", visibility, p.Snap.PanelOpens),
			Muted: true,
		}),
	},
		ButtonRow(
			Action.Props(ActionProps{
				ID:      "btn-toggle-panel",
				Label:   "Toggle panel",
				Kind:    actionPrimary,
				OnPress: togglePanel,
			}),
			Action.Props(ActionProps{
				ID:      "btn-toggle-pin",
				Label:   pinLabel,
				Kind:    pinKind,
				OnPress: togglePin,
			}),
		),
		ChipRow.Props(ChipRowProps{
			Label: "Backdrop:",
			Chips: chipsOf(panelBackdropChoices, p.Snap.PanelBackdrop, setBackdrop),
		}),
		Note.Props(NoteProps{
			Text: "Auto-height, Escape and blur hide it. Run with --tray-only for accessory mode.",
		}),
	)
})

// PanelStyle holds the styles of the floating tray panel.
type PanelStyle struct {
	Root, Card, Header, Inline, Row, NoteRow, Footer, Divider, Image style.Style
}

var panelStyle = newPanelStyle()

func newPanelStyle() PanelStyle {
	border := func(c style.Color) style.Border {
		if runtime.GOOS == "windows" {
			return style.Border{
				Widths: style.Edges{Top: 1, Right: 1, Bottom: 1, Left: 1},
				Color:  c,
			}
		}

		return style.BorderRounded(1, c, 10)
	}

	// The OS compositor draws the rounded silhouette on macOS and Windows 11.
	lightGlassBorder := style.BorderRounded(1, demoutil.LightGlassBorder, 10)
	darkGlassBorder := style.BorderRounded(1, demoutil.DarkGlassBorder, 10)
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		lightGlassBorder = style.BorderRounded(0, style.Transparent, 0)
		darkGlassBorder = lightGlassBorder
	}

	panelQ := style.Q().Backdrop()
	darkPanelQ := style.Q().Dark().Backdrop()

	row := func(light, dark, glass, darkGlass style.Color, radius float32) style.Style {
		return style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyBetween).
			Background(light).
			Border(style.BorderRounded(1, demoutil.Line, radius)).
			Media(darkQ, style.S().
				Background(dark).
				Border(style.BorderRounded(1, demoutil.DarkLine, radius))).
			Media(panelQ, style.S().
				Background(glass).
				Border(style.BorderRounded(1, style.RGBA(15, 23, 42, 22), radius))).
			Media(darkPanelQ, style.S().
				Background(darkGlass).
				Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 28), radius)))
	}

	between := style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyBetween).
		ColumnGap(8)

	return PanelStyle{
		Root: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(10).
			Width(style.Pct(100)).
			Padding(14).
			Background(demoutil.SurfaceBg).
			Color(demoutil.Ink).
			Border(border(demoutil.Line)).
			Media(darkQ, style.S().
				Background(demoutil.DarkSurfaceBg).
				Color(demoutil.DarkInk).
				Border(border(demoutil.DarkLine))).
			Media(panelQ, style.S().
				Background(style.RGBA(255, 255, 255, 115)).
				Border(lightGlassBorder)).
			Media(darkPanelQ, style.S().
				Background(style.RGBA(22, 26, 36, 28)).
				Border(darkGlassBorder)),
		Card: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(10).
			Width(style.Pct(100)),
		Header: between,
		Inline: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			ColumnGap(8),
		Row: row(
			demoutil.SubtleBg, demoutil.DarkSubtleBg,
			style.RGBA(255, 255, 255, 86), style.RGBA(255, 255, 255, 20), 8,
		).Padding(6, 8),
		NoteRow: row(
			demoutil.AccentSoft, demoutil.SkySoft,
			style.RGBA(255, 255, 255, 72), style.RGBA(255, 255, 255, 16), 7,
		).Padding(7, 10),
		Footer: between.ColumnGap(6),
		Divider: style.S().
			Height(style.Px(1)).
			Width(style.Pct(100)).
			Background(style.RGBA(15, 23, 42, 16)).
			Media(darkQ, style.S().Background(demoutil.DarkDivider)),
		Image: trayCardStyle.Image,
	}
}

// TrayPanelProps configures TrayPanelView.
type TrayPanelProps struct {
	Tray     *gfx.TrayHandle
	Store    *capabilitiesStore
	Actions  hostActions
	TrayOnly bool
}

// TrayPanelView is the content of the floating tray panel.
var TrayPanelView = kitex.FC("TrayPanelView", func(p TrayPanelProps) kitex.Node {
	s := panelStyle

	store := p.Store
	if store == nil {
		store = kitex.UseMemo(newCapabilitiesStore)
	}
	snap := useCapabilitiesStore(store)

	visible := ui.UseWindowState(selectVisible)
	kitex.UseEffect(func() {
		store.setPanelVisible(visible)
	}, visible)

	// Declaratively bind tray metadata and context menu from the panel.
	ui.UseTrayIcon(p.Tray, snap.TrayIcon())
	ui.UseTrayTitle(p.Tray, snap.TrayTitle())
	ui.UseTrayTooltip(p.Tray, snap.TrayTooltip())
	ui.UseTrayMenu(p.Tray, buildTrayMenu(store, snap, p.Actions, p.TrayOnly))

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

	return ui.Box(ui.BoxProps{ID: "panel-root", Style: s.Root},
		ui.Box.Style(s.Card,
			PanelHeader.Props(PanelHeaderProps{
				Badge:   snap.Badge,
				Visible: visible,
				Opens:   snap.PanelOpens,
				OnClose: closePanel,
			}),
			BadgeRow.Props(BadgeRowProps{Current: snap.Badge, OnPick: setBadge}),
			NotesControls.Props(NotesControlsProps{
				Count:    len(snap.PanelNotes),
				OnAdd:    addRow,
				OnRemove: removeRow,
			}),
			NotesList.Props(NotesListProps{Notes: snap.PanelNotes}),
			ui.Box.Style(s.Divider),
			PanelFooter.Props(PanelFooterProps{
				Pinned:     snap.Pinned,
				TrayOnly:   p.TrayOnly,
				OnPin:      togglePin,
				OnShowMain: showMain,
				OnQuit:     quit,
			}),
		),
	)
})

// PanelHeaderProps configures a PanelHeader.
type PanelHeaderProps struct {
	Badge   trayBadgeState
	Visible bool
	Opens   int
	OnClose func()
}

// PanelHeader shows the tray icon, the visibility state and a close button.
var PanelHeader = kitex.FC("PanelHeader", func(p PanelHeaderProps) kitex.Node {
	s := panelStyle
	dark := ui.UseTheme().Scheme == gfx.ColorSchemeDark

	visSummary := "Paused while hidden"
	if p.Visible {
		visSummary = "Active (visible)"
	}

	return ui.Box.Style(s.Header,
		ui.Box.Style(s.Inline,
			ui.Image(ui.ImageProps{
				Source: previewTrayIconFor(p.Badge, dark),
				Style:  s.Image,
			}),
			ui.Box(ui.BoxProps{},
				ui.Box.Style(cardStyle.Title,
					kitex.Text("Tray panel"),
				),
				Note.Props(NoteProps{ID: "panel-vis-state", Text: visSummary}),
			),
		),
		ui.Box.Style(s.Inline,
			Pill.Props(PillProps{ID: "panel-open-count", Text: fmt.Sprintf("Opens: %d", p.Opens)}),
			Action.Props(ActionProps{
				ID:      "panel-close",
				Label:   "Close",
				Kind:    actionChip,
				OnPress: p.OnClose,
			}),
		),
	)
})

// BadgeRowProps configures a BadgeRow.
type BadgeRowProps struct {
	Current trayBadgeState
	OnPick  func(trayBadgeState)
}

// BadgeRow picks the badge shown on the tray icon.
var BadgeRow = kitex.FC("BadgeRow", func(p BadgeRowProps) kitex.Node {
	s := panelStyle

	chips := chipsOf(badgeChoices, p.Current, p.OnPick)

	return ui.Box.Style(s.Row,
		Note.Props(NoteProps{Text: "Badge"}),
		ui.Box.Style(s.Inline,
			kitex.Map(chips, func(c chipSpec, _ int) kitex.Node {
				return ChipButton.Props(ChipButtonProps{Key: c.ID, Spec: c})
			}),
		),
	)
})

// NotesControlsProps configures NotesControls.
type NotesControlsProps struct {
	Count    int
	OnAdd    func()
	OnRemove func()
}

// NotesControls adds and removes the auto-height rows of the panel.
var NotesControls = kitex.FC("NotesControls", func(p NotesControlsProps) kitex.Node {
	s := panelStyle

	return ui.Box.Style(s.Row,
		Note.Props(NoteProps{Text: fmt.Sprintf("Auto-height rows (%d)", p.Count)}),
		ui.Box.Style(s.Inline,
			Action.Props(ActionProps{
				ID:      "panel-add-row",
				Label:   "+ Row",
				Kind:    actionChip,
				OnPress: p.OnAdd,
			}),
			Action.Props(ActionProps{
				ID:       "panel-remove-row",
				Label:    "- Row",
				Kind:     actionChip,
				Disabled: p.Count == 0,
				OnPress:  p.OnRemove,
			}),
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
	Notes []string
}

// NotesList shows one row per panel note.
var NotesList = kitex.FC("NotesList", func(p NotesListProps) kitex.Node {
	s := panelStyle
	l := notesListStyle

	return ui.Box(ui.BoxProps{ID: "panel-notes", Style: l.List},
		kitex.Map(p.Notes, func(note string, i int) kitex.Node {
			return ui.Box(ui.BoxProps{
				Key:   fmt.Sprintf("note-%d", i),
				Style: s.NoteRow,
			},
				ui.Text.Style(readoutStyle.Mono,
					kitex.Text(note),
				),
			)
		}),
	)
})

// PanelFooterProps configures a PanelFooter.
type PanelFooterProps struct {
	Pinned     bool
	TrayOnly   bool
	OnPin      func()
	OnShowMain func()
	OnQuit     func()
}

// PanelFooter holds the pin, show-main and quit buttons.
var PanelFooter = kitex.FC("PanelFooter", func(p PanelFooterProps) kitex.Node {
	s := panelStyle

	pinLabel := "Pin"
	pinKind := actionQuiet
	if p.Pinned {
		pinLabel = "Unpin"
		pinKind = actionOn
	}

	return ui.Box.Style(s.Footer,
		ui.Box.Style(s.Inline,
			Action.Props(ActionProps{
				ID:      "panel-pin",
				Label:   pinLabel,
				Kind:    pinKind,
				OnPress: p.OnPin,
			}),
			kitex.If(!p.TrayOnly, func() kitex.Node {
				return Action.Props(ActionProps{
					ID:      "panel-show-main",
					Label:   "Show Main",
					Kind:    actionPrimary,
					OnPress: p.OnShowMain,
				})
			}),
		),
		Action.Props(ActionProps{ID: "panel-quit", Label: "Quit", OnPress: p.OnQuit}),
	)
})

var badgeChoices = []choice[trayBadgeState]{
	{"panel-badge-" + badgeIdle.String(), badgeIdle.Label(), badgeIdle},
	{"panel-badge-" + badgeActive.String(), badgeActive.Label(), badgeActive},
	{"panel-badge-" + badgeAlert.String(), badgeAlert.Label(), badgeAlert},
}

var trayBadgeChoices = []choice[trayBadgeState]{
	{"btn-tray-badge-" + badgeIdle.String(), badgeIdle.Label(), badgeIdle},
	{"btn-tray-badge-" + badgeActive.String(), badgeActive.Label(), badgeActive},
	{"btn-tray-badge-" + badgeAlert.String(), badgeAlert.Label(), badgeAlert},
}

var panelBackdropChoices = []choice[gfx.Backdrop]{
	{"btn-panel-backdrop-" + gfx.BackdropOpaque.String(), "Opaque", gfx.BackdropOpaque},
	{"btn-panel-backdrop-" + gfx.BackdropPanel.String(), "Panel", gfx.BackdropPanel},
	{"btn-panel-backdrop-" + gfx.BackdropWindow.String(), "Window", gfx.BackdropWindow},
}
