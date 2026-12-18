package devtools

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
)

const (
	defaultEventTypes = "keydown,keyup,compositionstart,compositionupdate," +
		"compositionend,input,click"

	// Bound the listeners and event names retained for each inspection client.
	maxEventTypes     = 64
	maxEventNameBytes = 128

	// Absorb short bursts without making the document loop wait for an SSE reader.
	sseQueueSize = 64
)

// events streams snapshots from document capture listeners over SSE.
func (s *DevToolsServer) events(w http.ResponseWriter, r *http.Request) {
	names := eventNames(r.URL.Query().Get("types"))
	if names == nil {
		http.Error(w, "invalid event types", http.StatusBadRequest)

		return
	}

	ctx := r.Context()
	ready := make(chan struct{})
	events := make(chan []byte, sseQueueSize)
	var subs []event.Subscription

	listen := func(e event.Event) {
		select {
		case events <- eventJSON(e):
		default:
		}
	}

	deadline := time.Now().Add(inspectionTimeout)
	timer := time.NewTimer(inspectionTimeout)
	defer timer.Stop()

	s.eng.PostMacro(func() {
		if ctx.Err() != nil || time.Now().After(deadline) {
			return
		}

		doc := s.eng.Document()
		for name := range names {
			subs = append(subs, doc.AddEventListener(name, listen, event.Capture()))
		}
		close(ready)
	})
	defer s.eng.PostMacro(func() {
		for _, sub := range subs {
			sub.Cancel()
		}
	})

	select {
	case <-ctx.Done():
		return
	case <-timer.C:
		http.Error(w, "not responding", http.StatusGatewayTimeout)

		return
	case <-ready:
	}

	s.streamEvents(w, r, events)
}

// streamEvents keeps all network writes on the HTTP goroutine.
func (s *DevToolsServer) streamEvents(
	w http.ResponseWriter,
	r *http.Request,
	events <-chan []byte,
) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")

	control := http.NewResponseController(w)
	for control.Flush() == nil {
		select {
		case <-r.Context().Done():
			return
		case <-s.removed:
			return
		case data := <-events:
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return
			}
		}
	}
}

// eventNames returns nil for an invalid SSE event filter.
func eventNames(types string) map[event.EventType]struct{} {
	if types == "" {
		types = defaultEventTypes
	}

	names := map[event.EventType]struct{}{}
	for name := range strings.SplitSeq(types, ",") {
		name = strings.TrimSpace(name)
		if name == "" || len(name) > maxEventNameBytes || len(names) >= maxEventTypes {
			return nil
		}
		names[event.EventType(name)] = struct{}{}
	}

	return names
}

func eventJSON(e event.Event) []byte {
	data, _ := json.Marshal(eventFields(e))

	return data
}

// eventFields snapshots the event payload shared by SSE and KDP.
func eventFields(e event.Event) map[string]any {
	target := "document"
	if el, ok := e.Target().(dom.Element); ok {
		target = el.ID()
		if target == "" {
			target = el.TagName()
		}
	}

	row := map[string]any{"type": e.Type(), "target": target}

	switch value := e.(type) {
	case *event.KeyEvent:
		row["key"] = value.Key
		row["isComposing"] = value.IsComposing
	case *event.CompositionEvent:
		row["data"] = value.Data
		row["cursor"] = value.Cursor
		row["clauses"] = value.Clauses
		row["caretHidden"] = value.CursorHidden
	case *event.InputEvent:
		row["input"] = value.Value
	}

	return row
}
