//go:build darwin

package appkit

import (
	"testing"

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
