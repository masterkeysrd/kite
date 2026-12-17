package headless_test

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	"github.com/masterkeysrd/kite/gfx/element"
)

func TestCompositionCaret(t *testing.T) {
	for _, caps := range []backend.Caps{0, backend.CapIME} {
		t.Run(caps.String(), func(t *testing.T) {
			d, win := startWindow(t, headless.DriverConfig{})
			windows := d.Windows()
			if len(windows) != 1 {
				t.Fatalf("got %d windows", len(windows))
			}
			w := windows[0]
			w.SetCaps(caps)
			win.Post(func() {
				field := element.TextInput("")
				win.Body().AppendChild(field)
				field.Focus()
			})
			if err := d.Settle(); err != nil {
				t.Fatal(err)
			}
			start := w.IMECaret()
			d.Composition(w, backend.RawCompositionEvent{Phase: backend.CompositionStart})
			d.Composition(w, backend.RawCompositionEvent{
				Phase: backend.CompositionUpdate, Preedit: "abc", Cursor: 2,
			})
			if err := d.Settle(); err != nil {
				t.Fatal(err)
			}
			got := w.IMECaret()
			if got.Active != caps.Has(backend.CapIME) || got.Active != start.Active ||
				(got.Active && got.Rect.Origin.X <= start.Rect.Origin.X) {
				t.Errorf("caps %v: caret %+v -> %+v", caps, start, got)
			}
		})
	}
}
