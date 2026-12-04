//go:build darwin

package cocoa

import (
	"runtime"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/masterkeysrd/kite/desktop/style"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
)

func TestSetCursorNativeUpdates(t *testing.T) {
	var first, second Window
	for _, step := range []struct {
		window *Window
		shape  style.CursorShape
		calls  int
	}{
		{&first, style.CursorDefault, 1},
		{&first, style.CursorDefault, 0},
		{&first, style.CursorPointer, 1},
		{&first, style.CursorPointer, 0},
		{&first, style.CursorText, 1},
		{&first, style.CursorDefault, 1},
		{&second, style.CursorDefault, 1},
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

func TestCachedNativeObjects(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	if err := appkit.EnsureInitialized(); err != nil {
		t.Fatal(err)
	}
	cursorClass := objc.ID(objc.GetClass("NSCursor"))
	if cursorClass == 0 {
		t.Fatal("AppKit did not load NSCursor")
	}
	for selector, get := range map[string]func() appkit.Cursor{
		"arrowCursor":               appkit.ArrowCursor,
		"pointingHandCursor":        appkit.PointingHandCursor,
		"IBeamCursor":               appkit.IBeamCursor,
		"operationNotAllowedCursor": appkit.OperationNotAllowedCursor,
		"openHandCursor":            appkit.OpenHandCursor,
		"resizeLeftRightCursor":     appkit.ResizeLeftRightCursor,
		"resizeUpDownCursor":        appkit.ResizeUpDownCursor,
	} {
		available := foundation.Send0(cursorClass, objc.RegisterName(selector)) != 0
		cursor := get()
		if (cursor != (appkit.Cursor{})) != available || cursor != get() {
			t.Errorf("cached %s does not match native availability or is unstable", selector)
		}
	}
	if pass := mtl.NewRenderPassDescriptor(); pass == (mtl.RenderPassDescriptor{}) {
		t.Error("could not create a render pass descriptor before device creation")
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
