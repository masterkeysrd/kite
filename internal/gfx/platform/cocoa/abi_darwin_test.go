//go:build darwin

package cocoa

import (
	"runtime"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func TestSetCursorNativeUpdates(t *testing.T) {
	var first, second Window
	for _, step := range []struct {
		window *Window
		shape  backend.Cursor
		calls  int
	}{
		{&first, backend.CursorDefault, 1},
		{&first, backend.CursorDefault, 0},
		{&first, backend.CursorPointer, 1},
		{&first, backend.CursorPointer, 0},
		{&first, backend.CursorText, 1},
		{&first, backend.CursorDefault, 1},
		{&second, backend.CursorDefault, 1},
	} {
		calls := 0
		step.window.setCursor(step.shape, func() {
			calls++
			if got := step.window.cursor; got != step.shape {
				t.Errorf("cursor during native update = %v, want %v", got, step.shape)
			}
		})
		if calls != step.calls {
			t.Errorf("native updates for shape %v = %d, want %d", step.shape, calls, step.calls)
		}
	}
}

func TestNativeBindingsWithoutWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := initialize(); err != nil {
		t.Fatal(err)
	}
	defer foundation.NewAutoreleasePool().Drain()
	if appkit.DefaultRunLoopMode() == 0 || viewClass == 0 {
		t.Fatal("missing AppKit run loop mode or view class")
	}
	frame := foundation.Rect{Size: foundation.Size{Width: 123.5, Height: 67.25}}
	view := appkit.NewView(viewClass, frame)
	defer view.Release()
	point := foundation.Point{X: 3.5, Y: 7.25}
	bounds := view.Bounds()
	converted := view.ConvertPointFromWindow(point)
	if bounds != frame || converted != point {
		t.Errorf("view bounds = %+v, converted point = %+v; want %+v, %+v", bounds, converted, frame, point)
	}
	want := foundation.Point{X: -1.5, Y: 2}
	nativeEvent := appkit.NewApplicationDefinedEvent(want)
	if got := nativeEvent.LocationInWindow(); got != want {
		t.Errorf("NSEvent location = %+v, want %+v", got, want)
	}
}

func TestNSTextInputClientABI(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := initialize(); err != nil {
		t.Fatal(err)
	}
	defer foundation.NewAutoreleasePool().Drain()

	frame := foundation.Rect{Size: foundation.Size{Width: 400, Height: 300}}
	view := appkit.NewView(viewClass, frame)
	defer view.Release()

	events := &testInbox{}
	w := &Window{view: view, in: events}
	windows[view.ID()] = w
	defer delete(windows, view.ID())

	// Bind ObjC msgSend helpers matching NSTextInputClient signatures.
	var (
		msgMarkedRange   func(objc.ID, objc.SEL) appkit.Range
		msgSelectedRange func(objc.ID, objc.SEL) appkit.Range
		msgSetMarkedText func(objc.ID, objc.SEL, objc.ID, appkit.Range, appkit.Range)
		msgInsertText    func(objc.ID, objc.SEL, objc.ID, appkit.Range)
		msgFirstRect     func(objc.ID, objc.SEL, appkit.Range, *appkit.Range) foundation.Rect
		msgCharIdx       func(objc.ID, objc.SEL, foundation.Point) uint64
	)
	foundation.RegisterMsgSend(&msgMarkedRange)
	foundation.RegisterMsgSend(&msgSelectedRange)
	foundation.RegisterMsgSend(&msgSetMarkedText)
	foundation.RegisterMsgSend(&msgInsertText)
	foundation.RegisterMsgSendStret(&msgFirstRect)
	foundation.RegisterMsgSend(&msgCharIdx)

	if foundation.SendBool(view.ID(), selHasMarkedText) {
		t.Fatal("expected hasMarkedText == false initially")
	}
	if rng := msgMarkedRange(view.ID(), selMarkedRange); rng != (appkit.Range{Location: appkit.NotFound, Length: 0}) {
		t.Fatalf("initial markedRange = %+v, want {NotFound, 0}", rng)
	}
	if rng := msgSelectedRange(view.ID(), selSelectedRange); rng != (appkit.Range{Location: 0, Length: 0}) {
		t.Fatalf("initial selectedRange = %+v, want {0, 0}", rng)
	}

	// Set marked text via ObjC message send.
	marked := foundation.NewString("nihon")
	msgSetMarkedText(view.ID(), selSetMarkedTextSelectedRangeReplacementRange, marked.ID(),
		appkit.Range{Location: 5, Length: 0}, appkit.Range{Location: appkit.NotFound, Length: 0})
	if !foundation.SendBool(view.ID(), selHasMarkedText) {
		t.Fatal("expected hasMarkedText == true after setMarkedText")
	}
	if rng := msgMarkedRange(view.ID(), selMarkedRange); rng != (appkit.Range{Location: 0, Length: 5}) {
		t.Fatalf("markedRange = %+v, want {0, 5}", rng)
	}
	if rng := msgSelectedRange(view.ID(), selSelectedRange); rng != (appkit.Range{Location: 5, Length: 0}) {
		t.Fatalf("selectedRange = %+v, want {5, 0}", rng)
	}

	// Verify firstRectForCharacterRange:actualRange: struct return and coordinate flip.
	w.SetIMECaretRect(backend.IMECaret{Active: true, Rect: geom.Rect{
		Origin: geom.Point{X: 40, Y: 50},
		Size:   geom.Size{Width: 2, Height: 20},
	}})
	var actual appkit.Range
	gotRect := msgFirstRect(view.ID(), selFirstRectForCharacterRangeActualRange, appkit.Range{Location: 0, Length: 5}, &actual)
	wantRect := foundation.Rect{
		Origin: foundation.Point{X: 40, Y: 230}, // 300 - 50 - 20
		Size:   foundation.Size{Width: 2, Height: 20},
	}
	if gotRect != wantRect {
		t.Fatalf("firstRectForCharacterRange = %+v, want %+v", gotRect, wantRect)
	}
	if actual != (appkit.Range{Location: 0, Length: 5}) {
		t.Fatalf("actualRange = %+v, want {0, 5}", actual)
	}

	// Commit IME text via insertText:replacementRange:.
	committed := foundation.NewString("日本")
	msgInsertText(view.ID(), selInsertTextReplacementRange, committed.ID(), appkit.Range{Location: appkit.NotFound, Length: 0})
	if foundation.SendBool(view.ID(), selHasMarkedText) {
		t.Fatal("expected hasMarkedText == false after insertText")
	}
	received := events.take()
	want := []backend.RawCompositionEvent{
		{Phase: backend.CompositionStart},
		{Phase: backend.CompositionUpdate, Preedit: "nihon", Cursor: 5},
		{Phase: backend.CompositionEnd, Commit: "日本"},
	}
	if len(received) != len(want) {
		t.Fatalf("received %d events, want %d", len(received), len(want))
	}
	for i, expected := range want {
		got, ok := received[i].(*backend.RawCompositionEvent)
		if !ok || got.Phase != expected.Phase || got.Commit != expected.Commit ||
			got.Preedit != expected.Preedit || got.Cursor != expected.Cursor {
			t.Errorf("event %d = %#v, want %+v", i, received[i], expected)
		}
	}

	if arr := foundation.Send0(view.ID(), selValidAttributesForMarkedText); arr == 0 {
		t.Fatal("validAttributesForMarkedText returned nil")
	}
	if idx := msgCharIdx(view.ID(), selCharacterIndexForPoint, foundation.Point{X: 10, Y: 20}); idx != 0 {
		t.Fatalf("characterIndexForPoint = %d, want 0", idx)
	}
}

func BenchmarkViewGeometry(b *testing.B) {
	defer foundation.LockThreadWithPool()()
	if err := initialize(); err != nil {
		b.Fatal(err)
	}
	frame := foundation.Rect{Size: foundation.Size{Width: 123.5, Height: 67.25}}
	view := appkit.NewView(viewClass, frame)
	defer view.Release()
	point := foundation.Point{X: 3.5, Y: 7.25}
	b.ReportAllocs()
	for b.Loop() {
		view.Bounds()
		view.ConvertPointFromWindow(point)
	}
}
