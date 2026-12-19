package gfx

import (
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

// backdropWindow answers SetBackdrop on its backend's PollEvents thread with
// the answer the test chose, as a backend that negotiated the GPU would.
type backdropWindow struct {
	*runFakeWindow
	caps    backend.Caps
	answer  bool
	natives []theme.Backdrop
}

var _ backend.Window = (*backdropWindow)(nil)

func (w *backdropWindow) Capabilities() backend.Caps { return w.caps }

func (w *backdropWindow) SetBackdrop(b theme.Backdrop, done func(bool)) {
	w.enqueue(func() {
		w.natives = append(w.natives, b)
		done(w.answer)
	})
}

func TestBusyRendererBackdrop(t *testing.T) {
	for _, tc := range []struct {
		name   string
		answer bool
		loss   bool
	}{
		{"active", true, false},
		{"refused", false, false},
		{"capability lost later", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := newRunFakeApp()
			w := &backdropWindow{
				runFakeWindow: &runFakeWindow{id: backend.NewWindowID(), backend: app},
				caps:          backend.CapBackdrop,
				answer:        tc.answer,
			}
			e := runtime.New(runtime.Options{Width: 20, Height: 20, ScaleFactor: 1,
				Backdrop: theme.BackdropTransparent})
			defer e.Close()
			e.SetCaps(w.Capabilities())
			readWindowTheme(w).bind(e, func(fn func()) { fn() })
			e.SetBackdrop(theme.BackdropWindow)
			if len(w.natives) != 0 || app.calls.Empty() || !e.BackdropActive() {
				t.Fatalf("native=%v before the app thread ran", w.natives)
			}
			app.calls.Drain()
			if len(w.natives) != 1 || w.natives[0] != theme.BackdropWindow ||
				!e.BackdropActive() {
				t.Fatalf("native=%v engine=%v before the host loop ran",
					w.natives, e.BackdropActive())
			}
			e.Flush()
			if e.BackdropActive() != tc.answer || !e.Caps().Has(backend.CapBackdrop) {
				t.Fatalf("engine=%v caps=%v, want %v", e.BackdropActive(), e.Caps(), tc.answer)
			}
			if !tc.loss {
				return
			}
			w.caps = 0
			change := &backend.RawCapsChangeEvent{Caps: w.caps}
			if !runtime.DispatchWindow(e, change).CapsChanged {
				t.Fatal("expected a capability change")
			}
			if e.BackdropActive() || e.Caps().Has(backend.CapBackdrop) ||
				e.EffectiveBackdrop() != theme.BackdropOpaque {
				t.Errorf("engine=%v caps=%v after the loss", e.BackdropActive(), e.Caps())
			}
		})
	}
}
