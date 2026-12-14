package interest_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/event/interest"
)

func TestCloseInterest(t *testing.T) {
	for _, name := range []string{"subscription", "once", "once at target"} {
		t.Run(name, func(t *testing.T) {
			doc := dom.NewDocument()
			listens := interest.Watch(&doc.Target)
			fn := func(event.Event) {}
			doc.AddEventListener(event.EventClose, fn)
			if listens() {
				t.Fatal("unrelated listener published")
			}
			first := doc.AddEventListener(event.EventCloseRequest, fn)
			if !listens() {
				t.Fatal("new listener not published")
			}
			sub := doc.AddEventListener(event.EventCloseRequest, fn, event.Once())
			first.Cancel()
			first.Cancel()
			if !listens() {
				t.Fatal("remaining listener lost")
			}
			ev := event.NewCloseRequestEvent(event.CloseReasonQuit)
			switch name {
			case "subscription":
				sub.Cancel()
			case "once":
				doc.DispatchTo(ev)
			case "once at target":
				doc.DispatchToTarget(ev)
			}
			if listens() {
				t.Error("removed listener still published")
			}
		})
	}
}
