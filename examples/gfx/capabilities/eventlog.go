package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

// EventLogStyle holds the styles of the event log rail.
type EventLogStyle struct {
	Rail, Card, List, Entry, Tag, Text style.Style
}

var eventLogStyle = EventLogStyle{
	Rail: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Flex(0, 0, style.Px(250)).
		MinHeight(style.Px(0)).
		Padding(0, 20, 20, 0),
	Card: style.S().
		Flex(1, 1, style.Px(0)).
		MinHeight(style.Px(0)),
	List: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(8).
		Flex(1, 1, style.Px(0)).
		MinHeight(style.Px(0)).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden).
		ScrollbarY(true),
	Entry: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(1),
	Tag: style.S().
		FontSize(10).
		FontWeight(style.FontWeightBold).
		Color(demoutil.Accent).
		Media(darkQ, style.S().Color(demoutil.Sky)),
	Text: mutedText.
		FontFamily("monospace").
		FontSize(11),
}

// EventLogProps configures EventLog.
type EventLogProps struct {
	Store  *capabilitiesStore
	Events []string
}

// EventLog is the side rail listing recorded events, newest first.
var EventLog = kitex.FC("EventLog", func(p EventLogProps) kitex.Node {
	s := eventLogStyle

	events := slices.Clone(p.Events)
	slices.Reverse(events)

	clearLog := func() {
		p.Store.clearLog()
	}

	return ui.Box.Style(s.Rail,
		Card.Props(CardProps{
			ID:    "card-log",
			Title: "Event log",
			Style: s.Card,
			Tag: Action.Props(ActionProps{
				ID:      "btn-clear-log",
				Label:   "Clear",
				Kind:    actionChip,
				OnPress: clearLog,
			}),
		},
			ui.Box(ui.BoxProps{
				ID:              "event-log",
				Style:           s.List,
				Role:            "log",
				AccessibleLabel: "Event log",
			},
				kitex.IfElseFn(len(events) == 0,
					func() kitex.Node {
						return Note.Props(NoteProps{Text: "No events recorded."})
					},
					func() kitex.Node {
						return kitex.Map(events, func(ev string, i int) kitex.Node {
							return EventEntry.Props(EventEntryProps{
								Key:  fmt.Sprintf("event-%d", len(events)-i),
								Text: ev,
							})
						})
					},
				),
			),
		),
	)
})

// EventEntryProps configures an EventEntry.
type EventEntryProps struct {
	Key  string
	Text string
}

// EventEntry is one log line tagged with the surface that produced it.
var EventEntry = kitex.FC("EventEntry", func(p EventEntryProps) kitex.Node {
	s := eventLogStyle

	return ui.Box.Style(s.Entry,
		ui.Box.Style(s.Tag,
			kitex.Text(sourceOf(p.Text)),
		),
		ui.Box.Style(s.Text,
			kitex.Text(p.Text),
		),
	)
})

// sourceOf names the surface that produced a log message from its prefix.
func sourceOf(msg string) string {
	prefix, _, _ := strings.Cut(msg, ":")

	switch prefix {
	case "MenuBar", "ContextMenu", "AppMenu":
		return "menu"
	case "TrayPanel", "Tray Panel":
		return "panel"
	case "Tray", "TrayMenu":
		return "tray"
	case "MainWindow", "TitleBar", "Theme", "DevTools":
		return "window"
	case "Clipboard":
		return "clipboard"
	case "Launcher":
		return "open"
	default:
		return "app"
	}
}
