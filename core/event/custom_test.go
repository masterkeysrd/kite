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
			child := doc.CreateElement("child", nil)
			doc.AppendChild(child)
			var got []dom.EventPhase
			record := func(e event.Event) {
				got = append(got, e.Phase())
				if e != tc.ev || e.Target() != child || e.OriginalTarget() != child {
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

func TestShadowOriginalTarget(t *testing.T) {
	doc := internaldom.NewDocument()
	host := doc.CreateElement("input", nil).(*internaldom.Element)
	doc.AppendChild(host)
	inner := doc.CreateElement("inner", nil).(*internaldom.Element)
	host.AttachUARoot(inner)

	var got []dom.EventPhase
	record := func(e event.Event) {
		got = append(got, e.Phase())
		if e.OriginalTarget() != inner || e.Target() != host {
			t.Errorf("wrong original or visible target in phase %v", e.Phase())
		}
	}
	doc.AddEventListener("probe", record, event.Capture())
	doc.AddEventListener("probe", record)
	inner.DispatchEvent(event.New("probe", event.Init{Bubbles: true}))
	if !slices.Equal(got, []dom.EventPhase{dom.PhaseCapture, dom.PhaseBubble}) {
		t.Errorf("phases = %v", got)
	}
}
