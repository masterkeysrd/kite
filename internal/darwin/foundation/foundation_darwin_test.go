//go:build darwin

package foundation

import (
	"testing"

	"github.com/ebitengine/purego/objc"
)

var (
	selValueWithPoint = objc.RegisterName("valueWithPoint:")
	selPointValue     = objc.RegisterName("pointValue")
	selValueWithSize  = objc.RegisterName("valueWithSize:")
	selSizeValue      = objc.RegisterName("sizeValue")
	selValueWithRect  = objc.RegisterName("valueWithRect:")
	selRectValue      = objc.RegisterName("rectValue")
	selCompare        = objc.RegisterName("compare:")
)

var (
	msgBoxPoint func(objc.ID, objc.SEL, Point) objc.ID
	msgBoxRect  func(objc.ID, objc.SEL, Rect) objc.ID
	msgBoxSize  func(objc.ID, objc.SEL, Size) objc.ID

	msgPoint func(objc.ID, objc.SEL) Point
	msgRect  func(objc.ID, objc.SEL) Rect
	msgSize  func(objc.ID, objc.SEL) Size
)

func init() {
	RegisterMsgSend(&msgBoxPoint)
	RegisterMsgSend(&msgBoxRect)
	RegisterMsgSend(&msgBoxSize)

	RegisterMsgSend(&msgPoint)
	RegisterMsgSendStret(&msgRect)
	RegisterMsgSend(&msgSize)
}

func TestAutoreleasePoolAndString(t *testing.T) {
	defer LockThreadWithPool()()
	for _, want := range []string{"", "Kite 🪁 — 日本語", "before\x00after"} {
		pool := NewAutoreleasePool()
		id := Retain(NewString(want).ID())
		pool.Drain()
		if id == 0 {
			t.Fatalf("could not create NSString for %q", want)
		}
		got := StringFromID(id).GoString()
		Release(id)
		if got != want {
			t.Errorf("GoString() = %q, want %q", got, want)
		}
	}
}

func msgSendHotPath() {
	pool := NewAutoreleasePool()
	IsMainThread()
	pool.Drain()
}

func TestMsgSendHotPathAllocations(t *testing.T) {
	defer LockThreadWithPool()()
	if n := testing.AllocsPerRun(1000, msgSendHotPath); n != 0 {
		t.Errorf("pool creation, isMainThread and drain allocated %g times; want 0", n)
	}
}

func BenchmarkMsgSendHotPath(b *testing.B) {
	defer LockThreadWithPool()()
	b.ReportAllocs()
	for b.Loop() {
		msgSendHotPath()
	}
}

func TestDistantDates(t *testing.T) {
	defer LockThreadWithPool()()
	past := DistantPast()
	future := DistantFuture()
	if past.ID() == 0 || future.ID() == 0 || int(Send1(past.ID(), selCompare, uintptr(future.ID()))) >= 0 {
		t.Fatal("expected distantPast to precede distantFuture")
	}
}

func TestGeometryABI(t *testing.T) {
	defer LockThreadWithPool()()
	valueClass := class("NSValue")
	point := Point{X: -1.5, Y: 7.25}
	boxedPoint := msgBoxPoint(valueClass, selValueWithPoint, point)
	if got := msgPoint(boxedPoint, selPointValue); got != point {
		t.Errorf("point round trip = %+v, want %+v", got, point)
	}
	size := Size{Width: 600.5, Height: 320.25}
	boxedSize := msgBoxSize(valueClass, selValueWithSize, size)
	if got := msgSize(boxedSize, selSizeValue); got != size {
		t.Errorf("size round trip = %+v, want %+v", got, size)
	}
	rect := Rect{Origin: point, Size: size}
	boxedRect := msgBoxRect(valueClass, selValueWithRect, rect)
	if got := msgRect(boxedRect, selRectValue); got != rect {
		t.Errorf("rect round trip = %+v, want %+v", got, rect)
	}
}
