package engine

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func TestDispatchClipboardWithoutProvider(t *testing.T) {
	for _, tc := range []struct {
		name string
		typ  event.EventType
		clip event.ClipboardType
		text string
		want int
	}{
		{name: "copy", typ: event.EventCopy, clip: event.ClipboardCopy, want: 1},
		{name: "cut", typ: event.EventCut, clip: event.ClipboardCut, want: 1},
		{name: "empty paste", typ: event.EventPaste, clip: event.ClipboardPaste},
		{
			name: "inline paste",
			typ:  event.EventPaste,
			clip: event.ClipboardPaste,
			text: "hi",
			want: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := internaldom.NewDocument()
			ev := event.NewClipboardEvent(tc.typ, tc.clip)
			if tc.text != "" {
				ev.SetText(tc.text)
			}
			calls := 0
			doc.AddEventListener(tc.typ, func(e event.Event) {
				calls++
				if e.Target() != doc.ActiveElement() {
					t.Errorf("clipboard target = %T, want active element", e.Target())
				}
				clip, ok := e.(*event.ClipboardEvent)
				if !ok || string(clip.Item[event.MimeTextPlain]) != tc.text {
					t.Fatalf("unexpected clipboard event: %v", e)
				}
				clip.PreventDefault()
				clip.SetText("handled")
			})

			DispatchClipboard(doc, nil, nil, doc, ev)
			if calls != tc.want {
				t.Fatalf("deliveries = %d, want %d", calls, tc.want)
			}
		})
	}
}
