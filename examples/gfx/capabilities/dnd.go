package main

import (
	"encoding/hex"
	"fmt"
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

const (
	zoneBacklog   = "backlog"
	zoneDone      = "done"
	textPlainMIME = "text/plain"
	textHTMLMIME  = "text/html"
	uriListMIME   = "text/uri-list"

	// filesType is the DataTransfer type an external file drag reports.
	filesType = "Files"

	// padHeight is the height of the pointer capture pad in logical pixels.
	padHeight = 120

	// outboundGhostOffset positions the custom drag image slightly under the pointer.
	outboundGhostOffset = 12

	// filePreviewBytes is how many leading bytes of a dropped file the
	// workbench previews, enough to recognise it without flooding the well.
	filePreviewBytes = 32

	dndNoPointer  = "Pointer: none yet"
	dndNoDrag     = "Drag a card to the other bucket. Escape cancels the drag."
	dndNoOutbound = "Drag a chip outside this window into Notes, TextEdit, or a browser."
	dndNoFiles    = "Drop files from your desktop onto the zone."
)

// DnDStyle holds the styles of the Pointer & DnD cards.
type DnDStyle struct {
	Pad, PadCaptured, PadHint, Columns, Zone, ZoneActive style.Style
	Item, OutboundRow, GhostBadge                        style.Style
	DropZone, DropZoneActive, FileRow                    style.Style
}

var dndStyle = newDnDStyle()

func newDnDStyle() DnDStyle {
	pad := wellSurface.
		Height(style.Px(padHeight)).
		Padding(10).
		Cursor(style.CursorGrab).
		UserSelect(style.UserSelectNone)

	zone := wellSurface.
		MinWidth(style.Px(0)).
		MinHeight(style.Px(110)).
		Padding(8).
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(6)

	dropZone := wellSurface.
		MinWidth(style.Px(0)).
		Height(style.Px(padHeight)).
		Padding(10)

	return DnDStyle{
		Pad: pad,
		PadCaptured: pad.
			Background(demoutil.AccentSoft).
			Border(style.BorderRounded(1, demoutil.Accent, 8)).
			Media(darkQ, style.S().
				Background(demoutil.SkySoft).
				Border(style.BorderRounded(1, demoutil.Sky, 8))),
		PadHint: mutedText,
		Columns: style.S().
			Display(style.DisplayGrid).
			GridTemplateColumns(style.Fr(1), style.Fr(1)).
			GridGap(8),
		Zone: zone,
		ZoneActive: zone.
			Background(demoutil.AccentSoft).
			Border(style.BorderRounded(1, demoutil.Accent, 8)).
			Media(darkQ, style.S().
				Background(demoutil.SkySoft).
				Border(style.BorderRounded(1, demoutil.Sky, 8))),
		Item: style.S().
			Padding(6, 10).
			FontSize(12).
			Cursor(style.CursorGrab).
			Background(demoutil.SurfaceBg).
			Border(style.BorderRounded(1, demoutil.Line, 6)).
			Media(darkQ, style.S().
				Background(demoutil.DarkSurfaceBg).
				Border(style.BorderRounded(1, demoutil.DarkLine, 6))),
		OutboundRow: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			FlexWrap(style.FlexWrapOn).
			ColumnGap(8).
			RowGap(8).
			AlignItems(style.AlignCenter),
		GhostBadge: style.S().
			Padding(4, 10).
			FontSize(11).
			Background(demoutil.AccentSoft).
			Border(style.BorderRounded(1, demoutil.Accent, 999)).
			Media(darkQ, style.S().
				Background(demoutil.SkySoft).
				Border(style.BorderRounded(1, demoutil.Sky, 999))),
		DropZone: dropZone,
		DropZoneActive: dropZone.
			Background(demoutil.AccentSoft).
			Border(style.BorderRounded(1, demoutil.Accent, 8)).
			Media(darkQ, style.S().
				Background(demoutil.SkySoft).
				Border(style.BorderRounded(1, demoutil.Sky, 8))),
		FileRow: formStyle.Output,
	}
}

// DnDTabProps configures DnDTab.
type DnDTabProps struct {
	Store *capabilitiesStore
}

// DnDTab is the Pointer & DnD workbench: pointer capture, in-app drag and
// drop, outbound OS drags, and external file drops.
var DnDTab = kitex.FC("DnDTab", func(p DnDTabProps) kitex.Node {
	return kitex.Fragment(
		PointerPadCard.Props(PointerPadCardProps(p)),
		BucketsCard.Props(BucketsCardProps(p)),
		OutboundDragCard.Props(OutboundDragCardProps(p)),
		FileDropCard.Props(FileDropCardProps(p)),
	)
})

// padReading is what the capture pad last saw of the pointer.
type padReading struct {
	Seen      bool
	Captured  bool
	PointerID int32
	Type      event.PointerType
	X, Y      float32
	Pressure  float32
}

// PointerPadCardProps configures PointerPadCard.
type PointerPadCardProps struct {
	Store *capabilitiesStore
}

// PointerPadCard captures the pointer on press so the pad keeps receiving
// its events while the pointer moves outside it.
var PointerPadCard = kitex.FC("PointerPadCard", func(p PointerPadCardProps) kitex.Node {
	s := dndStyle

	padRef := kitex.UseRef[dom.Element](nil)
	reading, setReading := kitex.UseState(padReading{})

	look := s.Pad
	if reading().Captured {
		look = s.PadCaptured
	}

	pressDown := func(ev *event.PointerEvent) {
		ev.PreventDefault()
		if pad := padRef.Current; pad != nil {
			_ = pad.SetPointerCapture(ev.PointerID)
		}

		setReading(reading().observe(ev))
	}

	gotCapture := func(ev *event.PointerEvent) {
		setReading(reading().observe(ev).withCapture(true))
		logDnD(p.Store, fmt.Sprintf("pad captured pointer #%d", ev.PointerID))
	}

	moveOver := func(ev *event.PointerEvent) {
		setReading(reading().observe(ev))
	}

	pressUp := func(ev *event.PointerEvent) {
		setReading(reading().observe(ev))
	}

	lostCapture := func(ev *event.PointerEvent) {
		setReading(reading().observe(ev).withCapture(false))
		logDnD(p.Store, fmt.Sprintf("pad released pointer #%d", ev.PointerID))
	}

	return Card.Props(CardProps{
		ID:    "card-dnd-pointer",
		Title: "Pointer capture",
		Tag:   Pill.Props(PillProps{Text: "Pointer Events", Muted: true}),
	},
		ui.Box(ui.BoxProps{
			ID:                   "dnd-pad",
			Style:                look,
			Ref:                  padRef,
			OnPointerDown:        pressDown,
			OnGotPointerCapture:  gotCapture,
			OnPointerMove:        moveOver,
			OnPointerUp:          pressUp,
			OnLostPointerCapture: lostCapture,
		},
			ui.Box.Style(s.PadHint,
				kitex.Text("Press and drag here. The pad keeps the pointer outside its bounds."),
			),
		),
		Readout.Props(ReadoutProps{ID: "dnd-pad-state", Text: reading().stateText()}),
		Readout.Props(ReadoutProps{ID: "dnd-pad-pointer", Text: reading().pointerText()}),
		Readout.Props(ReadoutProps{ID: "dnd-pad-position", Text: reading().positionText()}),
		Readout.Props(ReadoutProps{ID: "dnd-pad-pressure", Text: reading().pressureText()}),
	)
})

// dndCard is one draggable task card.
type dndCard struct {
	ID    string
	Title string
}

// dndBoard is the two buckets plus the outcome of the last drag.
type dndBoard struct {
	Backlog  []dndCard
	Done     []dndCard
	Hover    string
	Outcome  string
	Canceled bool
}

// BucketsCardProps configures BucketsCard.
type BucketsCardProps struct {
	Store *capabilitiesStore
}

// BucketsCard moves cards between the Backlog and Done buckets with the
// HTML drag-and-drop events.
var BucketsCard = kitex.FC("BucketsCard", func(p BucketsCardProps) kitex.Node {
	s := dndStyle

	board, setBoard := kitex.UseState(newDnDBoard())

	startDrag := func(card dndCard) {
		logDnD(p.Store, "drag started: "+card.Title)
	}

	endDrag := func(card dndCard, effect datatransfer.DropEffect) {
		next := board()
		next.Hover = ""

		if effect == datatransfer.DropEffectNone {
			zone := next.zoneOf(card.ID)
			next.Outcome = fmt.Sprintf("Canceled: %s stayed in %s.", card.Title, zone)
			next.Canceled = true
			logDnD(p.Store, "drag canceled: "+card.Title)
		}

		setBoard(next)
	}

	enterZone := func(zone string) {
		next := board()
		next.Hover = zone
		setBoard(next)
	}

	leaveZone := func(zone string) {
		next := board()
		if next.Hover != zone {
			return
		}

		next.Hover = ""
		setBoard(next)
	}

	dropOn := func(zone, id string) {
		next, card, moved := board().move(id, zone)
		next.Hover = ""

		if moved {
			next.Outcome = fmt.Sprintf("Moved %s to %s.", card.Title, zoneLabel(zone))
			next.Canceled = false
			logDnD(p.Store, fmt.Sprintf("dropped %s into %s", card.Title, zoneLabel(zone)))
		}

		setBoard(next)
	}

	current := board()

	return Card.Props(CardProps{
		ID:    "card-dnd-buckets",
		Title: "Drag and drop",
		Tag:   Pill.Props(PillProps{Text: "In-app", Muted: true}),
	},
		ui.Box.Style(s.Columns,
			BucketZone.Props(BucketZoneProps{
				Zone:    zoneBacklog,
				Cards:   current.Backlog,
				Active:  current.Hover == zoneBacklog,
				OnEnter: enterZone,
				OnLeave: leaveZone,
				OnDrop:  dropOn,
				OnStart: startDrag,
				OnEnd:   endDrag,
			}),
			BucketZone.Props(BucketZoneProps{
				Zone:    zoneDone,
				Cards:   current.Done,
				Active:  current.Hover == zoneDone,
				OnEnter: enterZone,
				OnLeave: leaveZone,
				OnDrop:  dropOn,
				OnStart: startDrag,
				OnEnd:   endDrag,
			}),
		),
		Banner.Props(BannerProps{
			ID:     "dnd-outcome",
			Text:   current.Outcome,
			Failed: current.Canceled,
		}),
	)
})

// BucketZoneProps configures a BucketZone.
type BucketZoneProps struct {
	Zone    string
	Cards   []dndCard
	Active  bool
	OnEnter func(zone string)
	OnLeave func(zone string)
	OnDrop  func(zone, id string)
	OnStart func(card dndCard)
	OnEnd   func(card dndCard, effect datatransfer.DropEffect)
}

// BucketZone is a labelled drop zone that accepts task cards.
var BucketZone = kitex.FC("BucketZone", func(p BucketZoneProps) kitex.Node {
	s := dndStyle
	form := formStyle

	zoneRef := kitex.UseRef[dom.Element](nil)

	id := "dnd-zone-" + p.Zone
	title := fmt.Sprintf("%s (%d)", zoneLabel(p.Zone), len(p.Cards))
	look := s.Zone
	if p.Active {
		look = s.ZoneActive
	}

	dragEnter := func(ev *event.DragEvent) {
		if carriesCard(ev) {
			p.OnEnter(p.Zone)
		}
	}

	dragLeave := func(ev *event.DragEvent) {
		if !stillInside(zoneRef.Current, ev) {
			p.OnLeave(p.Zone)
		}
	}

	dragOver := func(ev *event.DragEvent) {
		if !carriesCard(ev) {
			return
		}

		ev.PreventDefault()
		ev.DataTransfer().SetDropEffect(datatransfer.DropEffectMove)
	}

	drop := func(ev *event.DragEvent) {
		ev.PreventDefault()
		p.OnDrop(p.Zone, ev.DataTransfer().GetData(textPlainMIME))
	}

	return ui.Box.Style(form.Column,
		ui.Box.Style(form.Label,
			kitex.Text(title),
		),
		ui.Box(ui.BoxProps{
			ID:          id,
			Style:       look,
			Ref:         zoneRef,
			OnDragEnter: dragEnter,
			OnDragLeave: dragLeave,
			OnDragOver:  dragOver,
			OnDrop:      drop,
		},
			kitex.Map(p.Cards, func(card dndCard, _ int) kitex.Node {
				return DragItem.Props(DragItemProps{
					Key:     card.ID,
					Card:    card,
					OnStart: p.OnStart,
					OnEnd:   p.OnEnd,
				})
			}),
		),
	)
})

// DragItemProps configures a DragItem.
type DragItemProps struct {
	Key     string
	Card    dndCard
	OnStart func(card dndCard)
	OnEnd   func(card dndCard, effect datatransfer.DropEffect)
}

// DragItem is a draggable task card that carries its ID as text/plain.
var DragItem = kitex.FC("DragItem", func(p DragItemProps) kitex.Node {
	s := dndStyle

	id := "dnd-card-" + p.Card.ID

	startDrag := func(ev *event.DragEvent) {
		ev.DataTransfer().SetData(textPlainMIME, p.Card.ID)
		ev.DataTransfer().SetEffectAllowed(datatransfer.EffectAllowedMove)
		p.OnStart(p.Card)
	}

	endDrag := func(ev *event.DragEvent) {
		p.OnEnd(p.Card, ev.DataTransfer().DropEffect())
	}

	return ui.Box(ui.BoxProps{
		ID:          id,
		Style:       s.Item,
		Draggable:   true,
		OnDragStart: startDrag,
		OnDragEnd:   endDrag,
	},
		kitex.Text(p.Card.Title),
	)
})

// outboundItem describes one payload chip that can be dragged out to the OS.
type outboundItem struct {
	ID      string
	Label   string
	Allowed datatransfer.EffectAllowed
	Plain   string
	HTML    string
	URI     string
}

var outboundItems = []outboundItem{
	{
		ID:      "text",
		Label:   "Text & HTML",
		Allowed: datatransfer.EffectAllowedCopyMove,
		Plain:   "Hello from Kite! Dragged across apps.",
		HTML:    "<p><strong>Hello from Kite!</strong> Dragged across apps.</p>",
	},
	{
		ID:      "link",
		Label:   "URL",
		Allowed: datatransfer.EffectAllowedCopyLink,
		Plain:   "https://github.com/masterkeysrd/kite",
		URI:     "https://github.com/masterkeysrd/kite",
	},
}

// outboundState records the status banner of OutboundDragCard.
type outboundState struct {
	Status   string
	Canceled bool
}

// OutboundDragCardProps configures OutboundDragCard.
type OutboundDragCardProps struct {
	Store *capabilitiesStore
}

// OutboundDragCard starts drags that hand off to the operating system when the
// pointer leaves the window, with a custom SetDragImage preview badge.
var OutboundDragCard = kitex.FC("OutboundDragCard", func(p OutboundDragCardProps) kitex.Node {
	s := dndStyle

	ghostRef := kitex.UseRef[dom.Element](nil)
	state, setState := kitex.UseState(outboundState{Status: dndNoOutbound})

	startOutbound := func(item outboundItem, ev *event.DragEvent) {
		dt := ev.DataTransfer()
		if item.Plain != "" {
			dt.SetData(textPlainMIME, item.Plain)
		}
		if item.HTML != "" {
			dt.SetData(textHTMLMIME, item.HTML)
		}
		if item.URI != "" {
			dt.SetData(uriListMIME, item.URI)
		}
		dt.SetEffectAllowed(item.Allowed)

		if ghost := ghostRef.Current; ghost != nil {
			dt.SetDragImage(ghost, outboundGhostOffset, outboundGhostOffset)
		}

		setState(outboundState{
			Status: fmt.Sprintf("Dragging %s — release over another app.", item.Label),
		})
		logDnD(p.Store, "outbound drag started: "+item.Label)
	}

	endOutbound := func(item outboundItem, effect datatransfer.DropEffect) {
		if effect == datatransfer.DropEffectNone {
			setState(outboundState{
				Status:   fmt.Sprintf("Canceled: %s was not dropped.", item.Label),
				Canceled: true,
			})
			logDnD(p.Store, "outbound drag canceled: "+item.Label)

			return
		}

		setState(outboundState{
			Status: fmt.Sprintf("OS accepted %s (%s).", item.Label, effect),
		})
		logDnD(p.Store, fmt.Sprintf("outbound drag %s finished (%s)", item.Label, effect))
	}

	current := state()

	return Card.Props(CardProps{
		ID:    "card-dnd-outbound",
		Title: "Outbound OS drag",
		Tag:   Pill.Props(PillProps{Text: "Cross-app + SetDragImage", Muted: true}),
	},
		ui.Box.Style(s.OutboundRow,
			kitex.Map(outboundItems, func(item outboundItem, _ int) kitex.Node {
				return OutboundChip.Props(OutboundChipProps{
					Key:     item.ID,
					Item:    item,
					OnStart: startOutbound,
					OnEnd:   endOutbound,
				})
			}),
			ui.Box(ui.BoxProps{
				ID:    "dnd-outbound-ghost",
				Style: s.GhostBadge,
				Ref:   ghostRef,
			},
				kitex.Text("Kite Drag Preview"),
			),
		),
		Banner.Props(BannerProps{
			ID:     "dnd-outbound-outcome",
			Text:   current.Status,
			Failed: current.Canceled,
		}),
	)
})

// OutboundChipProps configures an OutboundChip.
type OutboundChipProps struct {
	Key     string
	Item    outboundItem
	OnStart func(item outboundItem, ev *event.DragEvent)
	OnEnd   func(item outboundItem, effect datatransfer.DropEffect)
}

// OutboundChip is a draggable payload chip exported to external applications.
var OutboundChip = kitex.FC("OutboundChip", func(p OutboundChipProps) kitex.Node {
	s := dndStyle

	id := "dnd-outbound-" + p.Item.ID

	startDrag := func(ev *event.DragEvent) {
		p.OnStart(p.Item, ev)
	}

	endDrag := func(ev *event.DragEvent) {
		p.OnEnd(p.Item, ev.DataTransfer().DropEffect())
	}

	return ui.Box(ui.BoxProps{
		ID:          id,
		Style:       s.Item,
		Draggable:   true,
		OnDragStart: startDrag,
		OnDragEnd:   endDrag,
	},
		kitex.Text("Drag "+p.Item.Label),
	)
})

// fileView describes one dropped file.
type fileView struct {
	Name    string
	Type    string
	Size    int64
	Preview string
}

// fileDropState is what the external drop zone shows.
type fileDropState struct {
	Hover  bool
	Files  []fileView
	Status string
}

// FileDropCardProps configures FileDropCard.
type FileDropCardProps struct {
	Store *capabilitiesStore
}

// FileDropCard accepts files dragged in from the operating system.
var FileDropCard = kitex.FC("FileDropCard", func(p FileDropCardProps) kitex.Node {
	s := dndStyle

	zoneRef := kitex.UseRef[dom.Element](nil)
	view, setView := kitex.UseState(fileDropState{Status: dndNoFiles})

	look := s.DropZone
	if view().Hover {
		look = s.DropZoneActive
	}

	dragEnter := func(ev *event.DragEvent) {
		if !carriesFiles(ev) {
			return
		}

		next := view()
		next.Hover = true
		setView(next)
	}

	dragLeave := func(ev *event.DragEvent) {
		if stillInside(zoneRef.Current, ev) {
			return
		}

		next := view()
		next.Hover = false
		setView(next)
	}

	dragOver := func(ev *event.DragEvent) {
		if !carriesFiles(ev) {
			return
		}

		ev.PreventDefault()
		ev.DataTransfer().SetDropEffect(datatransfer.DropEffectCopy)
	}

	drop := func(ev *event.DragEvent) {
		ev.PreventDefault()

		files := describeFiles(ev.DataTransfer().Files())
		setView(fileDropState{
			Files:  files,
			Status: fmt.Sprintf("Dropped %d file(s).", len(files)),
		})
		logDnD(p.Store, fmt.Sprintf("dropped %d file(s) from the desktop", len(files)))
	}

	return Card.Props(CardProps{
		ID:    "card-dnd-files",
		Title: "External file drop",
		Tag:   Pill.Props(PillProps{Text: "OS files", Muted: true}),
	},
		ui.Box(ui.BoxProps{
			ID:          "dnd-file-zone",
			Style:       look,
			Ref:         zoneRef,
			OnDragEnter: dragEnter,
			OnDragLeave: dragLeave,
			OnDragOver:  dragOver,
			OnDrop:      drop,
		},
			ui.Box.Style(s.PadHint,
				kitex.Text("Drop files here."),
			),
		),
		Banner.Props(BannerProps{ID: "dnd-file-status", Text: view().Status}),
		ui.Box(ui.BoxProps{ID: "dnd-file-list"},
			kitex.Map(view().Files, func(file fileView, i int) kitex.Node {
				return FileRow.Props(FileRowProps{
					Key:  fmt.Sprintf("%d-%s", i, file.Name),
					Info: file,
				})
			}),
		),
	)
})

// FileRowProps configures a FileRow.
type FileRowProps struct {
	Key  string
	Info fileView
}

// FileRow shows the name, type, size and preview of a dropped file.
var FileRow = kitex.FC("FileRow", func(p FileRowProps) kitex.Node {
	s := dndStyle

	return ui.Box.Style(s.FileRow,
		kitex.Text(p.Info.summary()),
	)
})

// observe records the pointer an event reported.
func (r padReading) observe(ev *event.PointerEvent) padReading {
	r.Seen = true
	r.PointerID = ev.PointerID
	r.Type = ev.PointerType
	r.X = ev.Client.X
	r.Y = ev.Client.Y
	r.Pressure = ev.Pressure

	return r
}

// withCapture sets whether the pad holds the pointer.
func (r padReading) withCapture(captured bool) padReading {
	r.Captured = captured

	return r
}

func (r padReading) stateText() string {
	if r.Captured {
		return "State: Captured"
	}

	return "State: Idle"
}

func (r padReading) pointerText() string {
	if !r.Seen {
		return dndNoPointer
	}

	return fmt.Sprintf("Pointer: #%d (%s)", r.PointerID, r.Type)
}

func (r padReading) positionText() string {
	return fmt.Sprintf("Position: (%.0f, %.0f)", r.X, r.Y)
}

func (r padReading) pressureText() string {
	return fmt.Sprintf("Pressure: %.2f", r.Pressure)
}

// newDnDBoard returns the starter board: three cards in the Backlog.
func newDnDBoard() dndBoard {
	return dndBoard{
		Backlog: []dndCard{
			{ID: "spec", Title: "Write the spec"},
			{ID: "build", Title: "Build the feature"},
			{ID: "ship", Title: "Ship the release"},
		},
		Outcome: dndNoDrag,
	}
}

// zoneOf names the bucket that holds the card.
func (b dndBoard) zoneOf(id string) string {
	if slices.ContainsFunc(b.Done, func(c dndCard) bool { return c.ID == id }) {
		return zoneLabel(zoneDone)
	}

	return zoneLabel(zoneBacklog)
}

// move returns a board with the card in zone. It reports false when the
// card is unknown or already there.
func (b dndBoard) move(id, zone string) (dndBoard, dndCard, bool) {
	from, to := &b.Backlog, &b.Done
	if zone == zoneBacklog {
		from, to = &b.Done, &b.Backlog
	}

	idx := slices.IndexFunc(*from, func(c dndCard) bool { return c.ID == id })
	if idx < 0 {
		return b, dndCard{}, false
	}

	card := (*from)[idx]
	*from = slices.Delete(slices.Clone(*from), idx, idx+1)
	*to = append(slices.Clone(*to), card)

	return b, card, true
}

func zoneLabel(zone string) string {
	if zone == zoneDone {
		return "Done"
	}

	return "Backlog"
}

// carriesCard reports whether the drag holds an in-app task card.
func carriesCard(ev *event.DragEvent) bool {
	return slices.Contains(ev.DataTransfer().Types(), textPlainMIME)
}

// carriesFiles reports whether the drag holds files from outside the app.
func carriesFiles(ev *event.DragEvent) bool {
	return slices.Contains(ev.DataTransfer().Types(), filesType)
}

// stillInside reports whether a dragleave moved to the zone or one of its
// descendants, which is not a real exit.
func stillInside(zone dom.Element, ev *event.DragEvent) bool {
	related, ok := ev.RelatedTarget.(dom.Node)
	if zone == nil || !ok {
		return false
	}

	return related == dom.Node(zone) || zone.Contains(related)
}

// describeFiles summarizes dropped files for display.
func describeFiles(files []*blob.File) []fileView {
	views := make([]fileView, 0, len(files))
	for _, file := range files {
		views = append(views, describeFile(file))
	}

	return views
}

// describeFile reads the name, type, size and a short preview of file.
func describeFile(file *blob.File) fileView {
	view := fileView{Name: file.Name(), Type: file.Type(), Size: file.Size()}
	if view.Type == "" {
		view.Type = "unknown type"
	}

	head, err := file.Slice(0, filePreviewBytes, "").Bytes()
	if err != nil {
		view.Preview = "unreadable: " + err.Error()

		return view
	}

	view.Preview = previewOf(head, file.Size())

	return view
}

// summary lays the file out over three lines.
func (v fileView) summary() string {
	return fmt.Sprintf("%s\n%s • %d bytes\n%s", v.Name, v.Type, v.Size, v.Preview)
}

// previewOf shows data as UTF-8 text when it is text, and as hex otherwise.
func previewOf(data []byte, total int64) string {
	if len(data) == 0 {
		return "(empty)"
	}

	suffix := ""
	if int64(len(data)) < total {
		suffix = "…"
	}

	text := data
	for trim := 0; trim < utf8.UTFMax && !utf8.Valid(text) && len(text) > 0; trim++ {
		text = text[:len(text)-1]
	}

	if len(text) > 0 && utf8.Valid(text) && isPrintable(string(text)) {
		return string(text) + suffix
	}

	return hex.EncodeToString(data) + suffix
}

// isPrintable reports whether text holds no control characters besides
// line breaks and tabs.
func isPrintable(text string) bool {
	for _, r := range text {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return false
		}
	}

	return true
}

// logDnD writes a Pointer & DnD line to the event log when a store is set.
func logDnD(store *capabilitiesStore, line string) {
	if store != nil {
		store.log("DnD: " + line)
	}
}
