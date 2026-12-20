package devtools

import (
	"encoding/json"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools/kdp"
)

const (
	maxEventTypes     = 64
	maxEventNameBytes = 128
)

// EventsEnable validates every name before replacing the filter.
func (call *rpcCall) EventsEnable(
	params kdp.EventsEnableParams,
	done func(kdp.EventsEnableResult),
) {
	if len(params.Types) == 0 || len(params.Types) > maxEventTypes {
		call.invalid()

		return
	}

	names := map[event.EventType]struct{}{}
	for _, name := range params.Types {
		if strings.TrimSpace(name) == "" || len(name) > maxEventNameBytes {
			call.invalid()

			return
		}
		names[event.EventType(name)] = struct{}{}
	}

	call.unsubscribe()
	doc := call.eng.Document()
	for name := range names {
		sub := doc.AddEventListener(name, call.rpcSession.notify, event.Capture())
		call.subs = append(call.subs, sub)
	}

	done(kdp.EventsEnableResult{})
}

// EventsDisable removes this connection's listeners on the document loop.
func (call *rpcCall) EventsDisable(_ kdp.EventsDisableParams, done func(kdp.EventsDisableResult)) {
	call.unsubscribe()
	done(kdp.EventsDisableResult{})
}

func (session *rpcSession) unsubscribe() {
	for _, sub := range session.subs {
		sub.Cancel()
	}
	session.subs = nil
}

// notify numbers events in capture order before queuing them.
func (session *rpcSession) notify(e event.Event) {
	session.seq++
	msg := kdp.EventsDispatched{Seq: session.seq, Type: string(e.Type()), Payload: eventFields(e)}
	if el, ok := e.Target().(dom.Element); ok {
		msg.Target = session.handle(el)
	}

	data, err := json.Marshal(map[string]any{"method": "Events.dispatched", "params": msg})
	if err == nil {
		session.conn.Send(data)
	}
}

func eventFields(e event.Event) map[string]any {
	row := map[string]any{}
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
		row["inputType"] = string(value.InputType)
		row["data"] = value.Data
		row["isComposing"] = value.IsComposing
	}

	return row
}
