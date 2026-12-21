package main

import (
	"fmt"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

// OverviewProps configures Overview.
type OverviewProps struct {
	Store           *capabilitiesStore
	Snap            capabilitiesSnapshot
	Actions         hostActions
	Tray            tray.Tray
	ShowContextMenu func(x, y float32)
	OnSelect        func(string)
}

// Overview is the "All" tab: one compact card per capability that links to
// the tab with its full controls.
var Overview = kitex.FC("Overview", func(p OverviewProps) kitex.Node {
	backdrop := ui.UseWindowState(selectBackdrop)
	winOpacity := ui.UseWindowState(selectOpacity)

	titleBar := "native"
	if p.Snap.CustomTitleBar {
		titleBar = "custom"
	}
	panel := "hidden"
	if p.Snap.PanelVisible {
		panel = "visible"
	}

	openSample := func() {
		if p.Actions.ShowCustomTitleBarWindow != nil {
			p.Actions.ShowCustomTitleBarWindow()
			p.Store.log("TitleBar: revealed the sample custom-titlebar window")
		}
	}

	cycleIcon := func() {
		p.Store.cycleIcon("MainWindow")
		syncTrayWithHost(p.Store.snapshot(), p.Actions, p.Tray)
	}

	return kitex.Fragment(
		OverviewCard.Props(OverviewCardProps{
			ID:    "overview-window",
			Title: "Window",
			Tab:   tabWindow,
			Summary: fmt.Sprintf("%s • opacity %.0f%% • %s title bar",
				backdropDisplayLabel(backdrop), winOpacity*100, titleBar),
			OnSelect: p.OnSelect,
		},
			Action.Props(ActionProps{
				ID:      "overview-open-sample",
				Label:   "Open sample window",
				Kind:    actionPrimary,
				OnPress: openSample,
			}),
		),
		OverviewCard.Props(OverviewCardProps{
			ID:    "overview-menus",
			Title: "Menus",
			Tab:   tabMenus,
			Summary: fmt.Sprintf("App menu: %s • context menu: %s",
				labelFor(appMenuChoices, p.Snap.AppMenuPref),
				labelFor(contextMenuChoices, p.Snap.ContextMenuPref)),
			OnSelect: p.OnSelect,
		},
			ContextMenuButton.Props(ContextMenuButtonProps{
				ID:    "overview-context-menu",
				Label: "Show context menu",
				Kind:  actionPrimary,
				Show:  p.ShowContextMenu,
			}),
			ContextMenuButton.Props(ContextMenuButtonProps{
				ID:        "overview-popup",
				Label:     "Popup help",
				ShowPopup: p.Actions.ShowPopup,
			}),
		),
		OverviewCard.Props(OverviewCardProps{
			ID:    "overview-tray",
			Title: "Tray",
			Tab:   tabTray,
			Summary: fmt.Sprintf("Badge: %s • panel %s • opened %d times",
				p.Snap.Badge.Label(), panel, p.Snap.PanelOpens),
			OnSelect: p.OnSelect,
		},
			Action.Props(ActionProps{
				ID:      "overview-cycle-icon",
				Label:   "Cycle icon",
				Kind:    actionPrimary,
				OnPress: cycleIcon,
			}),
		),
		OverviewCard.Props(OverviewCardProps{
			ID:       "overview-clipboard",
			Title:    "Clipboard",
			Tab:      tabClipboard,
			Summary:  "Copy and paste text, list formats, read and write MIME payloads.",
			OnSelect: p.OnSelect,
		}),
		OverviewCard.Props(OverviewCardProps{
			ID:       "overview-dnd",
			Title:    "Pointer & DnD",
			Tab:      tabDnD,
			Summary:  "Capture the pointer, drag cards between buckets, drop files.",
			OnSelect: p.OnSelect,
		}),
		OverviewCard.Props(OverviewCardProps{
			ID:       "overview-open",
			Title:    "Open",
			Tab:      tabOpen,
			Summary:  "Open URLs and files, or reveal them in the file manager.",
			OnSelect: p.OnSelect,
		}),
	)
})

// OverviewCardProps configures an OverviewCard.
type OverviewCardProps struct {
	ID       string
	Title    string
	Summary  string
	Tab      sectionTab
	OnSelect func(string)
}

// OverviewCard summarizes one capability; its children are the quick action.
var OverviewCard = kitex.FCC("OverviewCard", func(
	p OverviewCardProps,
	quick ...kitex.Node,
) kitex.Node {
	showDetails := func() {
		p.OnSelect(string(p.Tab))
	}

	return Card.Props(CardProps{ID: p.ID, Title: p.Title},
		Note.Props(NoteProps{ID: p.ID + "-summary", Text: p.Summary}),
		ButtonRow(
			kitex.Fragment(quick...),
			Action.Props(ActionProps{
				ID:      "details-" + string(p.Tab),
				Label:   "Details →",
				OnPress: showDetails,
			}),
		),
	)
})

func labelFor[T comparable](choices []choice[T], v T) string {
	for _, c := range choices {
		if c.Value == v {
			return c.Label
		}
	}

	return fmt.Sprint(v)
}
