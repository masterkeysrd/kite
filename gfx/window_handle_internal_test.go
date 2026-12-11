package gfx

import (
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
)

// controlsTestWindow implements the minimal backend.Window surface plus
// [backend.Dragger] so window-control wiring can be exercised.
type controlsTestWindow struct {
	closed      atomic.Bool
	closedCalls int
	wakeCh      chan struct{}
}

var (
	_ backend.Window   = (*controlsTestWindow)(nil)
	_ backend.Dragger  = (*controlsTestWindow)(nil)
	_ backend.Reporter = (*controlsTestWindow)(nil)
)

func (w *controlsTestWindow) ID() backend.WindowID { return 1 }
func (w *controlsTestWindow) Theme() theme.Theme   { return theme.Theme{} }
func (w *controlsTestWindow) Display() (backend.DisplayInfo, bool) {
	return backend.DisplayInfo{}, false
}
func (w *controlsTestWindow) HasOverlayControls() bool { return false }

func newControlsTestWindow() *controlsTestWindow {
	return &controlsTestWindow{wakeCh: make(chan struct{}, 16)}
}

func (w *controlsTestWindow) Size() (float32, float32, float32) {
	return 400, 300, 1
}
func (w *controlsTestWindow) SetTitle(string)             {}
func (w *controlsTestWindow) BeginFrame() backend.Surface { return nil }
func (w *controlsTestWindow) EndFrame() error             { return nil }
func (w *controlsTestWindow) SetCursor(backend.Cursor)    {}
func (w *controlsTestWindow) ColorScheme() event.ColorScheme {
	return event.ColorSchemeLight
}
func (w *controlsTestWindow) Run(backend.Handler) error { return nil }
func (w *controlsTestWindow) Wake() {
	select {
	case w.wakeCh <- struct{}{}:
	default:
	}
}
func (w *controlsTestWindow) Close() {
	w.closed.Store(true)
	w.closedCalls++
	w.Wake()
}
func (w *controlsTestWindow) Show()                          {}
func (w *controlsTestWindow) Hide()                          {}
func (w *controlsTestWindow) Visible() bool                  { return true }
func (w *controlsTestWindow) SetSize(float32, float32)       {}
func (w *controlsTestWindow) StartDrag()                     {}
func (w *controlsTestWindow) StartResize(backend.ResizeEdge) {}
func (w *controlsTestWindow) ControlsOnLeft() bool           { return false }
func (w *controlsTestWindow) SafeInset() geom.Edges          { return geom.Edges{} }

// TestWireWindowControlsTargetsHonorsCloseRequest verifies the caption close
// button path routes through the window's close-request handler: when the
// handler returns false (e.g. CloseHide) the window is never closed, and
// when it returns true the window closes.
func TestWireWindowControlsTargetsHonorsCloseRequest(t *testing.T) {
	for _, tc := range []struct {
		name         string
		closeReq     func() bool
		wantClosed   bool
		wantReqCalls int
	}{
		{name: "close request denied hides instead", closeReq: func() bool { return false }, wantClosed: false, wantReqCalls: 1},
		{name: "close request granted closes", closeReq: func() bool { return true }, wantClosed: true, wantReqCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reqCalls := 0
			onCloseReq := func() bool {
				reqCalls++
				return tc.closeReq()
			}

			win := newControlsTestWindow()
			eng := engine.New(engine.Options{Width: 200, Height: 100, ScaleFactor: 1})
			wireWindowControlsTargets(win, eng, onCloseReq, func() {})

			engine.CloseWindow(eng)

			if reqCalls != tc.wantReqCalls {
				t.Fatalf("close-request calls = %d, want %d", reqCalls, tc.wantReqCalls)
			}
			if got := win.closedCalls > 0; got != tc.wantClosed {
				t.Fatalf("window closed = %v, want %v", got, tc.wantClosed)
			}

			clearWindowControlsTargets(eng)
			engine.CloseWindow(eng)
			if reqCalls != tc.wantReqCalls {
				t.Fatalf("close-request called again after teardown: %d calls", reqCalls)
			}
			eng.Close()
		})
	}
}

// TestWireWindowControlsTargetsNilCloseRequestAlwaysCloses verifies windows
// without a close-request handler close unconditionally.
func TestWireWindowControlsTargetsNilCloseRequestAlwaysCloses(t *testing.T) {
	win := newControlsTestWindow()
	eng := engine.New(engine.Options{Width: 200, Height: 100, ScaleFactor: 1})
	wireWindowControlsTargets(win, eng, nil, func() {})

	engine.CloseWindow(eng)
	if win.closedCalls != 1 {
		t.Fatalf("closedCalls = %d, want 1", win.closedCalls)
	}

	clearWindowControlsTargets(eng)
	eng.Close()
}
