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

func eventJSON(e event.Event) []byte {
	target := "document"
	if el, ok := e.Target().(dom.Element); ok {
		target = el.ID()
		if target == "" {
			target = el.TagName()
		}
	}
	row := map[string]any{"type": e.Type(), "target": target}
	switch v := e.(type) {
	case *event.KeyEvent:
		row["key"], row["isComposing"] = v.Key, v.IsComposing
	case *event.CompositionEvent:
		row["data"], row["cursor"] = v.Data, v.Cursor
		row["clauses"], row["caretHidden"] = v.Clauses, v.CursorHidden
	case *event.InputEvent:
		row["input"] = v.Value
	}
	data, _ := json.Marshal(row)
	return data
}

func (s *DevToolsServer) events(w http.ResponseWriter, r *http.Request) {
	types := r.URL.Query().Get("types")
	if types == "" {
		types = "keydown,keyup,compositionstart,compositionupdate,compositionend,input,click"
	}
	names := map[event.EventType]struct{}{}
	for name := range strings.SplitSeq(types, ",") {
		name = strings.TrimSpace(name)
		if name == "" || len(name) > 128 || len(names) >= 64 {
			http.Error(w, "invalid event types", 400)
			return
		}
		names[event.EventType(name)] = struct{}{}
	}
	ctx := r.Context()
	ready := make(chan struct{})
	events := make(chan []byte, 64)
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
	defer func() {
		s.eng.PostMacro(func() {
			for _, sub := range subs {
				sub.Cancel()
			}
		})
	}()
	select {
	case <-ctx.Done():
		return
	case <-timer.C:
		http.Error(w, "not responding", http.StatusGatewayTimeout)
		return
	case <-ready:
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	control := http.NewResponseController(w)
	for control.Flush() == nil {
		select {
		case <-ctx.Done():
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
