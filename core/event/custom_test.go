package event_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

type progressEvent struct {
	event.BaseEvent
	percent int
}

var _ event.Event = (*progressEvent)(nil)

func TestCustomPropagation(t *testing.T) {
	init := event.Init{Bubbles: true}
	all := []dom.EventPhase{dom.PhaseCapture, dom.PhaseTarget, dom.PhaseBubble}
	for _, tc := range []struct {
		name string
		ev   event.Event
		want []dom.EventPhase
	}{
		{name: "plain", ev: event.New("progress", init), want: all},
		{name: "detail", ev: event.NewCustom("progress", 42, init), want: all},
		{
			name: "embedded",
			ev:   &progressEvent{BaseEvent: *event.New("progress", init), percent: 42},
			want: all,
		},
		{name: "local", ev: event.New("progress", event.Init{}), want: all[:2]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := internaldom.NewDocument()
			child := doc.CreateElement("child")
			doc.AppendChild(child)
			var got []dom.EventPhase
			record := func(e event.Event) {
				got = append(got, e.Phase())
				if e != tc.ev || e.Target() != child {
					t.Errorf("wrong event or target at %v", e.Phase())
				}
				switch ev := e.(type) {
				case *event.CustomEvent:
					if ev.Detail != 42 {
						t.Errorf("detail = %v", ev.Detail)
					}
				case *progressEvent:
					if ev.percent != 42 {
						t.Errorf("percent = %v", ev.percent)
					}
				}
			}
			doc.AddEventListener("progress", record, event.Capture())
			child.AddEventListener("progress", record)
			doc.AddEventListener("progress", record)
			if !child.DispatchEvent(tc.ev) || !slices.Equal(got, tc.want) {
				t.Errorf("phases = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDocumentScroll(t *testing.T) {
	doc := internaldom.NewDocument()
	e := event.NewScrollEvent(1, 1, 1, 1)
	if e.Bubbles() || e.Cancelable() || e.Composed() {
		t.Fatal("wrong initial scroll flags")
	}
	doc.DispatchEvent(e)
	if !e.Bubbles() {
		t.Error("document scroll must bubble")
	}
	doc.CreateElement("child").DispatchEvent(e)
	if e.Bubbles() {
		t.Error("element scroll must not bubble")
	}
}

func TestClosedSubtreeTarget(t *testing.T) {
	doc := internaldom.NewDocument()
	host := doc.CreateElement("input")
	doc.AppendChild(host)
	inner := doc.CreateElement("inner")
	internaldom.AttachUARoot(host, inner)

	var got []dom.EventPhase
	record := func(e event.Event) {
		got = append(got, e.Phase())
		if !slices.Equal(e.ComposedPath(), []dom.EventTarget{host, doc}) {
			t.Error("private path leaked outside the control")
		}
		if e.Target() != host {
			t.Errorf("wrong visible target in phase %v", e.Phase())
		}
	}
	doc.AddEventListener("probe", record, event.Capture())
	doc.AddEventListener("probe", record)
	inner.AddEventListener("probe", func(e event.Event) {
		want := []dom.EventTarget{inner}
		if e.Composed() {
			want = append(want, host, doc)
		}
		if !slices.Equal(e.ComposedPath(), want) {
			t.Error("wrong path inside the control")
		}
	})
	inner.DispatchEvent(event.New("probe", event.Init{Bubbles: true}))
	if len(got) != 0 {
		t.Fatal("non-composed event escaped private subtree")
	}
	inner.DispatchEvent(event.New("probe", event.Init{Bubbles: true, Composed: true}))
	if !slices.Equal(got, []dom.EventPhase{dom.PhaseCapture, dom.PhaseBubble}) {
		t.Errorf("phases = %v", got)
	}
}
