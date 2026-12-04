package wasm

import (
	"syscall/js"
	"testing"

	"github.com/masterkeysrd/kite/ports/tui/backend"
	"github.com/masterkeysrd/kite/ports/tui/style"
)

func TestBrowserColorSchemeListener(t *testing.T) {
	query := js.Global().Get("EventTarget").New()
	query.Set("matches", true)
	b := &Backend{
		canvas:      js.Global().Get("EventTarget").New(),
		events:      make(chan backend.RawEvent, 4),
		schemeQuery: query,
		scheme:      browserScheme(query),
	}
	if got := b.Caps().ColorScheme; got != style.ColorSchemeDark {
		t.Fatalf("initial scheme: %v", got)
	}

	query.Set("matches", false)
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	defer b.Restore()
	assertEvent := func(want style.ColorScheme) {
		t.Helper()
		select {
		case raw := <-b.Events():
			if ev, ok := raw.(*backend.RawColorSchemeEvent); !ok || ev.Scheme != want || b.Caps().ColorScheme != want {
				t.Fatalf("got %+v and caps %v, want %s", raw, b.Caps(), want)
			}
		default:
			t.Fatalf("missing %s event", want)
		}
	}
	assertEvent(style.ColorSchemeLight)
	change := js.Global().Get("Event").New("change")
	change.Set("matches", true)
	query.Call("dispatchEvent", change)
	assertEvent(style.ColorSchemeDark)

	removed := false
	remove := query.Get("removeEventListener")
	spy := js.FuncOf(func(this js.Value, args []js.Value) any {
		removed = args[0].String() == "change" && args[1].Equal(b.schemeListener.Value)
		remove.Call("call", this, args[0], args[1])
		return nil
	})
	defer spy.Release()
	query.Set("removeEventListener", spy)
	b.Restore()
	if !removed || b.schemeListener != nil {
		t.Fatal("scheme listener not removed")
	}
}
