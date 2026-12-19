package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

func TestSetIDConnectedWrapper(t *testing.T) {
	doc := NewDocument()
	el := new(struct{ *Element })
	el.Element = NewElement(doc, "wrapped", el)
	doc.AppendChild(el)
	for _, id := range []string{"first", "second", ""} {
		old := el.ID()
		el.SetID(id)
		if id != "" && doc.GetElementByID(id) != el {
			t.Errorf("ID %q did not resolve to the wrapper", id)
		}
		if old != "" && doc.GetElementByID(old) != nil {
			t.Errorf("obsolete ID %q still registered", old)
		}
	}
}

type mockLayout struct {
	rects map[dom.Node]geom.Rect
}

func (m *mockLayout) GetBoundingClientRect(n dom.Node) (geom.Rect, bool) {
	r, ok := m.rects[n]
	return r, ok
}
func (m *mockLayout) IsRendered(n dom.Node) bool {
	_, ok := m.rects[n]
	return ok
}
func (m *mockLayout) GetContentRect(n dom.Node) (geom.Rect, bool) {
	return m.GetBoundingClientRect(n)
}
func (m *mockLayout) NodeAtPoint(x, y float32) (dom.Node, int)       { return nil, 0 }
func (m *mockLayout) ByteOffsetAtPoint(n dom.Node, x, y float32) int { return 0 }
func (m *mockLayout) GetCaretPosition(n dom.Node, offset int) (geom.Point, bool) {
	return geom.Point{}, false
}
func (m *mockLayout) MoveCursorVertically(_ dom.Node, offset, _ int, _ geom.Point) int {
	return offset
}
func (m *mockLayout) ScrollbarSize(dom.Node) geom.Size       { return geom.Size{} }
func (m *mockLayout) GetSize(n dom.Node) (geom.Size, bool)   { return geom.Size{}, false }
func (m *mockLayout) GetMaxScroll(n dom.Node) (x, y float32) { return 0, 0 }
func (m *mockLayout) ViewportSize() geom.Size                { return geom.Size{} }
func (m *mockLayout) LayoutVersion() uint64                  { return 0 }

func TestLayoutOf(t *testing.T) {
	bare := NewDocument()
	withoutLayout := NewDocument()
	fixture := NewStandaloneHost(withoutLayout, nil, nil)
	BindHost(withoutLayout, fixture, &fixture.HostLoop)

	doc := NewDocument()
	host := NewStandaloneHost(doc, nil, nil)
	host.HostLoop.Layout = &mockLayout{}
	BindHost(doc, host, &host.HostLoop)

	unbound := NewDocument()
	previous := NewStandaloneHost(unbound, nil, nil)
	previous.HostLoop.Layout = &mockLayout{}
	BindHost(unbound, previous, &previous.HostLoop)
	ResetHostForTest(unbound)

	for _, tc := range []struct {
		name string
		node dom.Node
		want dom.Layout
	}{
		{name: "nil"},
		{name: "unhosted", node: bare.Body()},
		{name: "no provider", node: withoutLayout},
		{name: "document", node: doc, want: host.Layout()},
		{name: "element", node: doc.Body(), want: host.Layout()},
		{name: "unbound", node: unbound.Body()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := dom.LayoutOf(tc.node); got != tc.want {
				t.Errorf("LayoutOf = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGetBoundingClientRect(t *testing.T) {
	doc := NewDocument()
	div := doc.CreateElement("div", nil)
	doc.AppendChild(div)

	expected := geom.Rect{
		Origin: geom.Point{X: 2, Y: 3},
		Size:   geom.Size{Width: 10, Height: 5},
	}

	host := NewStandaloneHost(doc, nil, nil)
	host.HostLoop.Layout = &mockLayout{rects: map[dom.Node]geom.Rect{div: expected}}
	BindHost(doc, host, &host.HostLoop)

	rect, ok := div.GetBoundingClientRect()
	if !ok {
		t.Fatal("GetBoundingClientRect returned !ok")
	}

	if rect != expected {
		t.Errorf("got %+v, want %+v", rect, expected)
	}
}

// --- SetID before/after attach ----------------------------------------------

func TestElement_SetID_BeforeAttach_RegistersOnAttach(t *testing.T) {
	doc := NewDocument()
	el := newElement("div", doc, nil)
	el.SetID("hero") // disconnected → registry untouched

	if doc.GetElementByID("hero") != nil {
		t.Error("registry must be empty before attach")
	}
	doc.AppendChild(el)
	if got := doc.GetElementByID("hero"); got != el {
		t.Errorf("GetElementByID after attach = %v, want %v", got, el)
	}
}

func TestElement_SetID_AfterDetach_NoOpOnRegistry(t *testing.T) {
	doc := NewDocument()
	el := newElement("div", doc, nil)
	el.SetID("target")
	doc.AppendChild(el)
	doc.RemoveChild(el)

	// Changing ID on a disconnected node must not touch the registry.
	el.SetID("other")
	if doc.GetElementByID("other") != nil {
		t.Error("SetID on disconnected node must not register in the ID map")
	}
	if doc.GetElementByID("target") != nil {
		t.Error("old ID must have been removed when the node was detached")
	}
}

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
		t.Errorf(
			"ScrollTo(9999, 9999) did not clamp to layout bounds: got (%v, %v), want (50, 100)",
			x,
			y,
		)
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
