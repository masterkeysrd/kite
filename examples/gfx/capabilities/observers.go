package main

import (
	"fmt"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

const (
	// observerBoxHeight is the height of the live boxes the cards observe.
	observerBoxHeight = 60

	// scrollerHeight is the viewport height of the intersection scroller.
	scrollerHeight = 110

	// scrollerFiller pushes the sentinel out of the scroller's viewport.
	scrollerFiller = 220

	// sentinelHeight is the height of the observed sentinel row.
	sentinelHeight = 30

	// resizeNarrow and resizeWide are the toggled widths of the resize box.
	resizeNarrow = 160
	resizeWide   = 280

	// resizeShort and resizeTall are the toggled heights of the resize box.
	resizeShort = 50
	resizeTall  = 90

	// intersectionMid is the middle threshold the sentinel reports.
	intersectionMid = 0.5

	observersNoRecord = "Last record: none yet"
	observersNoHit    = "Move or click inside the probe."
)

// ObserversStyle holds the styles of the Observers cards.
type ObserversStyle struct {
	Live, Scroller, Filler, Sentinel, Probe, Hit style.Style
}

var observersStyle = newObserversStyle()

func newObserversStyle() ObserversStyle {
	live := wellSurface.
		Padding(8).
		Border(style.BorderRounded(2, demoutil.Accent, 8)).
		FontSize(12)

	return ObserversStyle{
		Live: live,
		Scroller: wellSurface.
			Height(style.Px(scrollerHeight)).
			OverflowY(style.OverflowScroll).
			OverflowX(style.OverflowHidden),
		Filler: style.S().
			Height(style.Px(scrollerFiller)).
			FontSize(11).
			Color(demoutil.Muted),
		Sentinel: style.S().
			Height(style.Px(sentinelHeight)).
			Padding(6).
			Background(demoutil.AccentSoft).
			Border(style.BorderRounded(1, demoutil.Accent, 6)).
			Media(darkQ, style.S().Background(demoutil.SkySoft)),
		Probe: wellSurface.
			Height(style.Px(observerBoxHeight)).
			Padding(10).
			Cursor(style.CursorPointer),
		Hit: mutedText,
	}
}

// ObserversTabProps configures ObserversTab.
type ObserversTabProps struct {
	Store *capabilitiesStore
}

// ObserversTab is the Observers & View workbench: mutation, resize and
// intersection observers plus the CSSOM View geometry queries.
var ObserversTab = kitex.FC("ObserversTab", func(p ObserversTabProps) kitex.Node {
	return kitex.Fragment(
		MutationCard.Props(MutationCardProps(p)),
		ResizeCard.Props(ResizeCardProps(p)),
		IntersectionCard.Props(IntersectionCardProps(p)),
		GeometryCard.Props(GeometryCardProps(p)),
	)
})

// mutationReading is what the mutation observer has seen so far.
type mutationReading struct {
	Count int
	Last  string
}

func (m mutationReading) countText() string {
	return fmt.Sprintf("Mutations: %d", m.Count)
}

func (m mutationReading) lastText() string {
	if m.Last == "" {
		return observersNoRecord
	}

	return "Last record: " + m.Last
}

// describeMutation summarises one record for the readout.
func describeMutation(rec dom.MutationRecord) string {
	switch rec.Type {
	case dom.MutationChildList:
		return fmt.Sprintf(
			"childList +%d -%d",
			len(rec.AddedNodes), len(rec.RemovedNodes),
		)
	case dom.MutationAttributes:
		if rec.HasOldValue {
			return fmt.Sprintf("attributes %s (was %q)", rec.AttributeName, rec.OldValue)
		}

		return fmt.Sprintf("attributes %s (newly set)", rec.AttributeName)
	default:
		return string(rec.Type)
	}
}

// MutationCardProps configures MutationCard.
type MutationCardProps struct {
	Store *capabilitiesStore
}

// MutationCard edits a live box while a MutationObserver counts the changes.
var MutationCard = kitex.FC("MutationCard", func(p MutationCardProps) kitex.Node {
	s := observersStyle

	targetRef := kitex.UseRef[dom.Element](nil)
	reading, setReading := kitex.UseState(mutationReading{})

	kitex.UseLayoutEffectCleanup(func() func() {
		target := targetRef.Current
		if target == nil {
			return nil
		}

		observer := target.OwnerDocument().Host().NewMutationObserver(
			func(records []dom.MutationRecord, _ dom.MutationObserver) {
				next := reading()
				next.Count += len(records)
				next.Last = describeMutation(records[len(records)-1])
				setReading(next)
			},
		)

		init := dom.MutationObserverInit{
			ChildList:         true,
			Attributes:        true,
			AttributeOldValue: true,
		}
		if err := observer.Observe(target, init); err != nil {
			logObservers(p.Store, "mutation observe failed: "+err.Error())
		}

		return observer.Disconnect
	})

	addChild := func() {
		target := targetRef.Current
		if target == nil {
			return
		}

		doc := target.OwnerDocument()
		chip := doc.CreateElement("span")
		chip.AppendChild(doc.CreateTextNode("• "))
		target.AppendChild(chip)
		logObservers(p.Store, "mutation: child added")
	}

	removeChild := func() {
		target := targetRef.Current
		if target == nil || target.LastChild() == nil {
			return
		}

		target.RemoveChild(target.LastChild())
		logObservers(p.Store, "mutation: child removed")
	}

	toggleAttribute := func() {
		target := targetRef.Current
		if target == nil {
			return
		}

		target.ToggleAttribute("data-flag")
		logObservers(p.Store, "mutation: attribute toggled")
	}

	return Card.Props(CardProps{
		ID:    "card-observers-mutation",
		Title: "MutationObserver",
		Tag:   Pill.Props(PillProps{Text: "DOM", Muted: true}),
	},
		ui.Box(ui.BoxProps{ID: "mutation-target", Style: s.Live, Ref: targetRef}),
		ButtonRow.Props(kitex.NoProps{},
			Action.Props(ActionProps{
				ID:      "mutation-add",
				Label:   "Add child",
				Kind:    actionPrimary,
				OnPress: addChild,
			}),
			Action.Props(ActionProps{
				ID:      "mutation-remove",
				Label:   "Remove child",
				OnPress: removeChild,
			}),
			Action.Props(ActionProps{
				ID:      "mutation-toggle",
				Label:   "Toggle attribute",
				OnPress: toggleAttribute,
			}),
		),
		Readout.Props(ReadoutProps{ID: "mutation-count", Text: reading().countText()}),
		Readout.Props(ReadoutProps{ID: "mutation-last", Text: reading().lastText()}),
	)
})

// sizeText formats one observed box size.
func sizeText(label string, sizes []dom.ResizeObserverSize) string {
	if len(sizes) == 0 {
		return label + ": not reported yet"
	}

	return fmt.Sprintf("%s: %.0f × %.0f", label, sizes[0].InlineSize, sizes[0].BlockSize)
}

// ResizeCardProps configures ResizeCard.
type ResizeCardProps struct {
	Store *capabilitiesStore
}

// ResizeCard toggles a box's size while ResizeObservers report its content
// and border boxes.
var ResizeCard = kitex.FC("ResizeCard", func(p ResizeCardProps) kitex.Node {
	s := observersStyle

	targetRef := kitex.UseRef[dom.Element](nil)
	wide, setWide := kitex.UseState(false)
	tall, setTall := kitex.UseState(false)
	content, setContent := kitex.UseState([]dom.ResizeObserverSize(nil))
	border, setBorder := kitex.UseState([]dom.ResizeObserverSize(nil))

	kitex.UseLayoutEffectCleanup(func() func() {
		target := targetRef.Current
		if target == nil {
			return nil
		}

		host := target.OwnerDocument().Host()
		contentObserver := host.NewResizeObserver(
			func(entries []dom.ResizeObserverEntry, _ dom.ResizeObserver) {
				setContent(entries[len(entries)-1].ContentBoxSize)
			},
		)
		borderObserver := host.NewResizeObserver(
			func(entries []dom.ResizeObserverEntry, _ dom.ResizeObserver) {
				setBorder(entries[len(entries)-1].BorderBoxSize)
			},
		)

		contentObserver.Observe(target, dom.ResizeObserverOptions{})
		borderObserver.Observe(
			target,
			dom.ResizeObserverOptions{Box: dom.ResizeObserverBorderBox},
		)

		return func() {
			contentObserver.Disconnect()
			borderObserver.Disconnect()
		}
	})

	width, height := float32(resizeNarrow), float32(resizeShort)
	if wide() {
		width = resizeWide
	}

	if tall() {
		height = resizeTall
	}

	toggleWidth := func() {
		setWide(!wide())
		logObservers(p.Store, "resize: width toggled")
	}

	toggleHeight := func() {
		setTall(!tall())
		logObservers(p.Store, "resize: height toggled")
	}

	return Card.Props(CardProps{
		ID:    "card-observers-resize",
		Title: "ResizeObserver",
		Tag:   Pill.Props(PillProps{Text: "Layout", Muted: true}),
	},
		ui.Box(ui.BoxProps{
			ID:    "resize-target",
			Style: s.Live.Width(style.Px(width)).Height(style.Px(height)),
			Ref:   targetRef,
		},
			kitex.Text("Resize me"),
		),
		ButtonRow.Props(kitex.NoProps{},
			Action.Props(ActionProps{
				ID:      "resize-width",
				Label:   "Toggle width",
				Kind:    actionPrimary,
				OnPress: toggleWidth,
			}),
			Action.Props(ActionProps{
				ID:      "resize-height",
				Label:   "Toggle height",
				OnPress: toggleHeight,
			}),
		),
		Readout.Props(ReadoutProps{
			ID:   "resize-content",
			Text: sizeText("ContentBoxSize", content()),
		}),
		Readout.Props(ReadoutProps{
			ID:   "resize-border",
			Text: sizeText("BorderBoxSize", border()),
		}),
	)
})

// intersectionReading is the sentinel's last intersection snapshot.
type intersectionReading struct {
	Seen   bool
	Inside bool
	Ratio  float32
}

func (r intersectionReading) text() string {
	if !r.Seen {
		return "Sentinel: not observed yet"
	}

	return fmt.Sprintf("IsIntersecting: %t • ratio %.2f", r.Inside, r.Ratio)
}

// IntersectionCardProps configures IntersectionCard.
type IntersectionCardProps struct {
	Store *capabilitiesStore
}

// IntersectionCard scrolls a sentinel into view of a scroller while an
// IntersectionObserver reports how much of it is visible.
var IntersectionCard = kitex.FC("IntersectionCard", func(p IntersectionCardProps) kitex.Node {
	s := observersStyle

	scrollerRef := kitex.UseRef[dom.Element](nil)
	sentinelRef := kitex.UseRef[dom.Element](nil)
	reading, setReading := kitex.UseState(intersectionReading{})

	kitex.UseLayoutEffectCleanup(func() func() {
		scroller, sentinel := scrollerRef.Current, sentinelRef.Current
		if scroller == nil || sentinel == nil {
			return nil
		}

		observer, err := scroller.OwnerDocument().Host().NewIntersectionObserver(
			func(entries []dom.IntersectionObserverEntry, _ dom.IntersectionObserver) {
				last := entries[len(entries)-1]
				setReading(intersectionReading{
					Seen:   true,
					Inside: last.IsIntersecting,
					Ratio:  last.IntersectionRatio,
				})
			},
			dom.IntersectionObserverInit{
				Root:       scroller,
				Thresholds: []float32{0, intersectionMid, 1},
			},
		)
		if err != nil {
			logObservers(p.Store, "intersection observer failed: "+err.Error())

			return nil
		}

		observer.Observe(sentinel)

		return observer.Disconnect
	})

	revealSentinel := func() {
		if sentinel := sentinelRef.Current; sentinel != nil {
			sentinel.ScrollIntoView(dom.ScrollIntoViewOptions{Block: dom.ScrollLogicalCenter})
			logObservers(p.Store, "intersection: sentinel scrolled into view")
		}
	}

	scrollToTop := func() {
		if scroller := scrollerRef.Current; scroller != nil {
			scroller.ScrollTo(0, 0)
		}
	}

	return Card.Props(CardProps{
		ID:    "card-observers-intersection",
		Title: "IntersectionObserver & ScrollIntoView",
		Tag:   Pill.Props(PillProps{Text: "Scroll", Muted: true}),
	},
		ui.Box(ui.BoxProps{ID: "ix-scroller", Style: s.Scroller, Ref: scrollerRef},
			ui.Box.Style(s.Filler,
				kitex.Text("Scroll down to find the sentinel"),
			),
			ui.Box(ui.BoxProps{ID: "ix-sentinel", Style: s.Sentinel, Ref: sentinelRef},
				kitex.Text("Sentinel"),
			),
			ui.Box.Style(s.Filler),
		),
		ButtonRow.Props(kitex.NoProps{},
			Action.Props(ActionProps{
				ID:      "ix-reveal",
				Label:   "Scroll sentinel into view",
				Kind:    actionPrimary,
				OnPress: revealSentinel,
			}),
			Action.Props(ActionProps{
				ID:      "ix-top",
				Label:   "Back to top",
				OnPress: scrollToTop,
			}),
		),
		Readout.Props(ReadoutProps{ID: "ix-state", Text: reading().text()}),
	)
})

// GeometryCardProps configures GeometryCard.
type GeometryCardProps struct {
	Store *capabilitiesStore
}

// GeometryCard reads ElementFromPoint and GetBoundingClientRect under the
// pointer.
var GeometryCard = kitex.FC("GeometryCard", func(p GeometryCardProps) kitex.Node {
	s := observersStyle

	probeRef := kitex.UseRef[dom.Element](nil)
	hit, setHit := kitex.UseState(observersNoHit)
	rect, setRect := kitex.UseState("")

	sample := func(x, y float32) {
		probe := probeRef.Current
		if probe == nil {
			return
		}

		found := probe.OwnerDocument().ElementFromPoint(x, y)
		if found == nil {
			setHit("ElementFromPoint: nothing")
			setRect("")

			return
		}

		setHit(fmt.Sprintf(
			"ElementFromPoint(%.0f, %.0f): <%s> #%s",
			x, y, found.TagName(), found.ID(),
		))

		bounds, ok := found.GetBoundingClientRect()
		if !ok {
			setRect("GetBoundingClientRect: unrendered")

			return
		}

		setRect(fmt.Sprintf(
			"GetBoundingClientRect: (%.0f, %.0f) %.0f × %.0f",
			bounds.Origin.X, bounds.Origin.Y, bounds.Size.Width, bounds.Size.Height,
		))
	}

	moveOver := func(ev *event.PointerEvent) {
		sample(ev.Client.X, ev.Client.Y)
	}

	pressed := func(ev *event.MouseEvent) {
		sample(ev.Client.X, ev.Client.Y)
		logObservers(p.Store, "geometry: probe clicked")
	}

	return Card.Props(CardProps{
		ID:    "card-observers-geometry",
		Title: "CSSOM View geometry",
		Tag:   Pill.Props(PillProps{Text: "Geometry", Muted: true}),
	},
		ui.Box(ui.BoxProps{
			ID:            "geo-probe",
			Style:         s.Probe,
			Ref:           probeRef,
			OnPointerMove: moveOver,
			OnClick:       pressed,
		},
			ui.Box.Style(s.Hit,
				kitex.Text("Move or click here to query the element under the pointer."),
			),
		),
		Readout.Props(ReadoutProps{ID: "geo-hit", Text: hit()}),
		Readout.Props(ReadoutProps{ID: "geo-rect", Text: rect()}),
	)
})

func logObservers(store *capabilitiesStore, line string) {
	if store != nil {
		store.log("Observers: " + line)
	}
}
