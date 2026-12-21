package gfx

import (
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

// SetAppMenu ignores native menus on this target.
func (*controlsTestWindow) SetAppMenu(menu.Menu) {}

// SetContentSize keeps the test viewport fixed.
func (*controlsTestWindow) SetContentSize(float32, float32) {}

// SetPinned ignores native pinning.
func (*controlsTestWindow) SetPinned(bool) {}

// ShowAnchored shows without native positioning.
func (w *controlsTestWindow) ShowAnchored(geom.Rect, bool) { w.Show() }

func (*controlsTestWindow) Capabilities() backend.Caps   { return backend.CapWindowControls }
func (*controlsTestWindow) SetCanvasColor(backend.Color) {}
func (*controlsTestWindow) ShowAtScreen(geom.Point)      {}
func (*controlsTestWindow) MapPoint(_ geom.Point, done func(geom.Point, bool)) {
	done(geom.Point{}, false)
}
func (*controlsTestWindow) PlaceChild(_ backend.ChildPlacement, done func(bool)) {
	done(false)
}
func (*controlsTestWindow) ShowContextMenu(_ menu.Menu, _ geom.Point, done func(bool)) {
	done(false)
}
func (*controlsTestWindow) ShowWindowMenu(_ geom.Point, done func(bool)) { done(false) }
func (*controlsTestWindow) SetTransparency(_ float32, done func(bool))   { done(false) }
func (*controlsTestWindow) SetTitleBarStyle(_ backend.TitleBarStyle, done func(bool)) {
	done(false)
}
func (*controlsTestWindow) SetBackdrop(_ theme.Backdrop, done func(bool)) { done(false) }
func (*controlsTestWindow) StartOutboundDrag(
	_ backend.OutboundDrag,
	done func(backend.DragEffect),
) {
	done(backend.DragEffectNone)
}
func (*controlsTestWindow) UpdateAccessibility(a11y.Tree)           {}
func (*controlsTestWindow) AnnounceAccessibility(a11y.Announcement) {}

// controlsTestWindow answers inline only in controls tests without a backend or app.
type controlsTestWindow struct {
	closed      atomic.Bool
	closedCalls int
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
	return &controlsTestWindow{}
}

func (w *controlsTestWindow) Size() (float32, float32, float32) {
	return 400, 300, 1
}
func (w *controlsTestWindow) SetTitle(string)             {}
func (w *controlsTestWindow) BeginFrame() backend.Surface { return nil }
func (*controlsTestWindow) EndFrame() (backend.FrameOutcome, error) {
	return backend.FrameDiscarded, nil
}
func (*controlsTestWindow) Maximize(done func(bool))              { done(false) }
func (*controlsTestWindow) Minimize(done func(bool))              { done(false) }
func (*controlsTestWindow) Restore(done func(bool))               { done(false) }
func (*controlsTestWindow) SetFullscreen(_ bool, done func(bool)) { done(false) }
func (*controlsTestWindow) SetIMECaretRect(backend.IMECaret)      {}
func (w *controlsTestWindow) SetCursor(backend.Cursor)            {}
func (w *controlsTestWindow) ColorScheme() theme.Scheme {
	return theme.SchemeLight
}
func (w *controlsTestWindow) Close() {
	w.closed.Store(true)
	w.closedCalls++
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
// handler returns false (e.g. CloseHide) the document is never closed, and
// when it returns true the document closes, which makes the window's host loop
// close the native window.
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
			eng := runtime.New(runtime.Options{Width: 200, Height: 100, ScaleFactor: 1})
			d := &windowEvents{win: win, eng: eng, onClose: onCloseReq, main: runInline}
			wireWindowControlsTargets(d, func() {})

			runtime.CloseWindow(eng)

			if reqCalls != tc.wantReqCalls {
				t.Fatalf("close-request calls = %d, want %d", reqCalls, tc.wantReqCalls)
			}
			if got := eng.IsClosed(); got != tc.wantClosed {
				t.Fatalf("document closed = %v, want %v", got, tc.wantClosed)
			}
			if win.closedCalls != 0 {
				t.Fatalf("the control closed the native window itself %d times", win.closedCalls)
			}

			clearWindowControlsTargets(eng)
			runtime.CloseWindow(eng)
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
	eng := runtime.New(runtime.Options{Width: 200, Height: 100, ScaleFactor: 1})
	wireWindowControlsTargets(&windowEvents{win: win, eng: eng, main: runInline}, func() {})

	runtime.CloseWindow(eng)
	if !eng.IsClosed() {
		t.Fatal("the document stayed open")
	}

	clearWindowControlsTargets(eng)
	eng.Close()
}
