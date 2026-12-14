//go:build darwin

package appkit

import (
	"os"
	"os/exec"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func BenchmarkEventModifierFlags(b *testing.B) {
	defer foundation.LockThreadWithPool()()
	if err := EnsureInitialized(); err != nil {
		b.Fatal(err)
	}
	ev := NewApplicationDefinedEvent(foundation.Point{X: 12.5, Y: 34.25})
	if ev.IsNil() {
		b.Fatal("NewApplicationDefinedEvent returned nil")
	}
	var sink ModifierFlags
	b.ReportAllocs()
	for b.Loop() {
		sink = ev.ModifierFlags()
	}
	_ = sink
}

func BenchmarkEventLocationInWindow(b *testing.B) {
	defer foundation.LockThreadWithPool()()
	if err := EnsureInitialized(); err != nil {
		b.Fatal(err)
	}
	ev := NewApplicationDefinedEvent(foundation.Point{X: 12.5, Y: 34.25})
	if ev.IsNil() {
		b.Fatal("NewApplicationDefinedEvent returned nil")
	}
	var sink foundation.Point
	b.ReportAllocs()
	for b.Loop() {
		sink = ev.LocationInWindow()
	}
	_ = sink
}

func BenchmarkNewApplicationDefinedEvent(b *testing.B) {
	defer foundation.LockThreadWithPool()()
	if err := EnsureInitialized(); err != nil {
		b.Fatal(err)
	}
	pt := foundation.Point{X: 12.5, Y: 34.25}
	b.ReportAllocs()
	for b.Loop() {
		pool := foundation.NewAutoreleasePool()
		ev := NewApplicationDefinedEvent(pt)
		pool.Drain()
		_ = ev
	}
}

func BenchmarkViewBounds(b *testing.B) {
	defer foundation.LockThreadWithPool()()
	if err := EnsureInitialized(); err != nil {
		b.Fatal(err)
	}
	view := NewView(objc.GetClass("NSView"), foundation.Rect{Size: foundation.Size{Width: 640, Height: 480}})
	if view.IsNil() {
		b.Fatal("NewView returned nil")
	}
	defer view.Release()
	var sink foundation.Rect
	b.ReportAllocs()
	for b.Loop() {
		sink = view.Bounds()
	}
	_ = sink
}

func BenchmarkViewConvertPointFromWindow(b *testing.B) {
	defer foundation.LockThreadWithPool()()
	if err := EnsureInitialized(); err != nil {
		b.Fatal(err)
	}
	view := NewView(objc.GetClass("NSView"), foundation.Rect{Size: foundation.Size{Width: 640, Height: 480}})
	if view.IsNil() {
		b.Fatal("NewView returned nil")
	}
	defer view.Release()
	pt := foundation.Point{X: 123.5, Y: 45.25}
	var sink foundation.Point
	b.ReportAllocs()
	for b.Loop() {
		sink = view.ConvertPointFromWindow(pt)
	}
	_ = sink
}

func BenchmarkViewConvertRectToWindow(b *testing.B) {
	defer foundation.LockThreadWithPool()()
	if err := EnsureInitialized(); err != nil {
		b.Fatal(err)
	}
	view := NewView(objc.GetClass("NSView"), foundation.Rect{Size: foundation.Size{Width: 640, Height: 480}})
	if view.IsNil() {
		b.Fatal("NewView returned nil")
	}
	defer view.Release()
	r := foundation.Rect{Origin: foundation.Point{X: 10, Y: 20}, Size: foundation.Size{Width: 100, Height: 24}}
	var sink foundation.Rect
	b.ReportAllocs()
	for b.Loop() {
		sink = view.ConvertRectToWindow(r)
	}
	_ = sink
}

func BenchmarkExtractTextNSString(b *testing.B) {
	defer foundation.LockThreadWithPool()()
	if err := EnsureInitialized(); err != nil {
		b.Fatal(err)
	}
	s := foundation.NewString("こんにちは世界 🚀")
	var sink string
	b.ReportAllocs()
	for b.Loop() {
		sink, _ = ExtractText(s.ID())
	}
	_ = sink
}

func TestCachedCursors(t *testing.T) {
	const isolated = "before-shared-application"
	if os.Args[len(os.Args)-1] != isolated {
		binary, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), binary, "-test.run=^TestCachedCursors$", isolated)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("isolated cursor check: %v\n%s", err, output)
		}
		return
	}
	defer foundation.LockThreadWithPool()()
	if err := EnsureInitialized(); err != nil {
		t.Fatal(err)
	}
	cursorClass := objc.ID(objc.GetClass("NSCursor"))
	if cursorClass == 0 {
		t.Fatal("AppKit did not load NSCursor")
	}
	for selector, get := range map[string]func() Cursor{
		"arrowCursor":               ArrowCursor,
		"pointingHandCursor":        PointingHandCursor,
		"IBeamCursor":               IBeamCursor,
		"operationNotAllowedCursor": OperationNotAllowedCursor,
		"openHandCursor":            OpenHandCursor,
		"resizeLeftRightCursor":     ResizeLeftRightCursor,
		"resizeUpDownCursor":        ResizeUpDownCursor,
	} {
		available := foundation.Send0(cursorClass, objc.RegisterName(selector)) != 0
		cursor := get()
		if (cursor != (Cursor{})) != available || cursor != get() {
			t.Errorf("cached %s does not match native availability or is unstable", selector)
		}
	}
}

func TestWindowNonActivatingFlag(t *testing.T) {
	w := Window{id: objc.ID(0x1234)}
	if IsNonActivating(w) {
		t.Fatal("expected default IsNonActivating to be false")
	}
	SetNonActivating(w, true)
	if !IsNonActivating(w) {
		t.Fatal("expected IsNonActivating to be true after SetNonActivating(true)")
	}
	SetNonActivating(w, false)
	if IsNonActivating(w) {
		t.Fatal("expected IsNonActivating to be false after SetNonActivating(false)")
	}
	if IsNonActivating(Window{}) {
		t.Fatal("expected zero Window IsNonActivating to be false")
	}
}

func TestRunLoopModesAreFoundationConstants(t *testing.T) {
	if err := EnsureInitialized(); err != nil {
		t.Fatal(err)
	}
	handle, err := purego.Dlopen(
		"/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
		purego.RTLD_NOW|purego.RTLD_GLOBAL,
	)
	if err != nil {
		t.Fatal(err)
	}
	var lookup func(uintptr, string) *objc.ID
	purego.RegisterLibFunc(&lookup, purego.RTLD_DEFAULT, "dlsym")
	for _, tc := range []struct {
		name   string
		symbol string
		got    objc.ID
	}{
		{"default", "kCFRunLoopDefaultMode", DefaultRunLoopMode()},
		{"common", "kCFRunLoopCommonModes", CommonRunLoopModes()},
	} {
		sym := lookup(handle, tc.symbol)
		if sym == nil {
			t.Fatalf("%s not found", tc.symbol)
		}
		if want := *sym; tc.got != want {
			t.Errorf("%s mode = %#x, want the %s object %#x", tc.name, tc.got, tc.symbol, want)
		}
	}
}
