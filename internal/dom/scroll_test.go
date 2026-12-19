package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
)

func TestElement_Scroll(t *testing.T) {
	doc := NewDocument()
	el := doc.CreateElement("div", nil)

	// Initial state
	x, y := el.Scroll()
	if x != 0 || y != 0 {
		t.Errorf("Initial scroll: got (%v, %v), want (0, 0)", x, y)
	}

	// ScrollTo
	el.ScrollTo(10, 20)
	x, y = el.Scroll()
	if x != 10 || y != 20 {
		t.Errorf("After ScrollTo(10, 20): got (%v, %v), want (10, 20)", x, y)
	}

	// ScrollBy
	el.ScrollBy(5, -5)
	x, y = el.Scroll()
	if x != 15 || y != 15 {
		t.Errorf("After ScrollBy(5, -5): got (%v, %v), want (15, 15)", x, y)
	}
}

func TestElement_ScrollEvent(t *testing.T) {
	doc := NewDocument()
	el := doc.CreateElement("div", nil)

	var received *event.ScrollEvent
	el.AddEventListener(event.EventScroll, func(e event.Event) {
		received = e.(*event.ScrollEvent)
	})

	el.ScrollTo(5, 10)

	if received == nil {
		t.Fatal("ScrollEvent not received")
	}
	if received.X != 5 || received.Y != 10 {
		t.Errorf("ScrollEvent offset: got (%v, %v), want (5, 10)", received.X, received.Y)
	}
	if received.DeltaX != 5 || received.DeltaY != 10 {
		t.Errorf("ScrollEvent delta: got (%v, %v), want (5, 10)", received.DeltaX, received.DeltaY)
	}

	el.ScrollBy(0.25, -0.5)
	if received.X != 5.25 || received.Y != 9.5 {
		t.Errorf("ScrollEvent offset after ScrollBy: got (%v, %v), want (5.25, 9.5)", received.X, received.Y)
	}
	if received.DeltaX != 0.25 || received.DeltaY != -0.5 {
		t.Errorf("ScrollEvent delta after ScrollBy: got (%v, %v), want (0.25, -0.5)", received.DeltaX, received.DeltaY)
	}
}

type mockScrollClampingLayout struct {
	mockLayout
	maxSX, maxSY float32
}

func (m *mockScrollClampingLayout) GetMaxScroll(n dom.Node) (x, y float32) {
	return m.maxSX, m.maxSY
}

func TestElement_ScrollClamping(t *testing.T) {
	doc := NewDocument()
	el := doc.CreateElement("div", nil)

	host := NewStandaloneHost(doc, nil, nil)
	host.HostLoop.Layout = &mockScrollClampingLayout{maxSX: 50, maxSY: 100}
	BindHost(doc, host, &host.HostLoop)

	// Programmatic ScrollTo exceeding boundaries
	el.ScrollTo(9999, 9999)
	x, y := el.Scroll()
	if x != 50 || y != 100 {
		t.Errorf("ScrollTo(9999, 9999) did not clamp to layout bounds: got (%v, %v), want (50, 100)",
			x, y)
	}

	// Programmatic ScrollTo below zero
	el.ScrollTo(-10, -20)
	x, y = el.Scroll()
	if x != 0 || y != 0 {
		t.Errorf("ScrollTo(-10, -20) did not clamp to zero: got (%v, %v), want (0, 0)", x, y)
	}

	// Programmatic ScrollBy exceeding bounds
	el.ScrollTo(40, 90)
	el.ScrollBy(20, 20)
	x, y = el.Scroll()
	if x != 50 || y != 100 {
		t.Errorf("ScrollBy(20, 20) did not clamp: got (%v, %v), want (50, 100)", x, y)
	}

	// Programmatic ScrollBy below zero
	el.ScrollBy(-60, -110)
	x, y = el.Scroll()
	if x != 0 || y != 0 {
		t.Errorf("ScrollBy(-60, -110) did not clamp: got (%v, %v), want (0, 0)", x, y)
	}
}
