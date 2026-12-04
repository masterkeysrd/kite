package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

type mockView struct {
	rects map[dom.Node]geom.Rect
}

func (m *mockView) GetBoundingClientRect(n dom.Node) (geom.Rect, bool) {
	r, ok := m.rects[n]
	return r, ok
}
func (m *mockView) IsRendered(n dom.Node) bool                     { _, ok := m.rects[n]; return ok }
func (m *mockView) GetContentRect(n dom.Node) (geom.Rect, bool)    { return m.GetBoundingClientRect(n) }
func (m *mockView) NodeAtPoint(x, y float32) (dom.Node, int)       { return nil, 0 }
func (m *mockView) ByteOffsetAtPoint(n dom.Node, x, y float32) int { return 0 }
func (m *mockView) GetCaretPosition(n dom.Node, offset int) (geom.Point, bool) {
	return geom.Point{}, false
}
func (m *mockView) MoveCursorVertically(n dom.Node, offset int, delta int, x, y float32) int {
	return offset
}
func (m *mockView) ScrollbarSize(dom.Node) geom.Size       { return geom.Size{} }
func (m *mockView) GetSize(n dom.Node) (geom.Size, bool)   { return geom.Size{}, false }
func (m *mockView) GetMaxScroll(n dom.Node) (x, y float32) { return 0, 0 }
func (m *mockView) ViewportSize() geom.Size                { return geom.Size{} }
func (m *mockView) LayoutVersion() uint64                  { return 0 }

func TestGetBoundingClientRect(t *testing.T) {
	doc := NewDocument()
	div := doc.CreateElement("div", nil)
	doc.AppendChild(div)

	expected := geom.Rect{
		Origin: geom.Point{X: 2, Y: 3},
		Size:   geom.Size{Width: 10, Height: 5},
	}

	doc.SetDefaultView(&mockView{
		rects: map[dom.Node]geom.Rect{
			div: expected,
		},
	})

	rect, ok := div.GetBoundingClientRect()
	if !ok {
		t.Fatal("GetBoundingClientRect returned !ok")
	}

	if rect != expected {
		t.Errorf("got %+v, want %+v", rect, expected)
	}
}
