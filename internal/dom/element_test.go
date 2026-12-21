package dom

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

func TestAttributeNamesAndToggle(t *testing.T) {
	el := NewDocument().CreateElement("p")
	if el.HasAttributes() || el.ToggleAttribute("disabled", false) {
		t.Fatal("unexpected initial attributes")
	}
	el.SetAttribute("title", "old")
	el.SetID("note")
	if !el.ToggleAttribute("class") || !el.ToggleAttribute("title", true) {
		t.Fatal("attributes not present")
	}
	if value, _ := el.Attribute("title"); value != "old" {
		t.Fatal("force changed a retained value")
	}
	names := el.GetAttributeNames()
	if len(names) != 3 || names[0] != "title" || names[1] != "id" || names[2] != "class" {
		t.Fatalf("names: %v", names)
	}
	names[0] = "changed"
	clone := el.CloneNode(false)
	if !el.IsEqualNode(clone) || el.ToggleAttribute("class") || el.IsEqualNode(clone) {
		t.Fatal("attribute snapshots or equality failed")
	}
}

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
	rects    map[dom.Node]geom.Rect
	viewport geom.Size
}

func (m *mockLayout) BoundingClientRect(n dom.Node) (geom.Rect, bool) {
	r, ok := m.rects[n]
	return r, ok
}
func (m *mockLayout) ContentRect(n dom.Node) (geom.Rect, bool) {
	return m.BoundingClientRect(n)
}
func (m *mockLayout) ClientRects(n dom.Node) []geom.Rect {
	rect, ok := m.rects[n]
	if !ok {
		return nil
	}

	return []geom.Rect{rect}
}
func (m *mockLayout) RangeClientRects(dom.Range) []geom.Rect { return nil }
func (m *mockLayout) RangeBoundingClientRect(dom.Range) (geom.Rect, bool) {
	return geom.Rect{}, false
}
func (m *mockLayout) ClientBox(dom.Element) (top, left, width, height float32) {
	return 0, 0, 0, 0
}
func (m *mockLayout) ScrollSize(dom.Element) (width, height float32) { return 0, 0 }
func (m *mockLayout) MaxScroll(n dom.Node) (x, y float32)            { return 0, 0 }
func (m *mockLayout) ViewportSize() geom.Size                        { return m.viewport }
func (m *mockLayout) ElementFromPoint(x, y float32) dom.Element      { return nil }
func (m *mockLayout) ElementsFromPoint(x, y float32) []dom.Element   { return nil }
func (m *mockLayout) CaretPositionFromPoint(x, y float32) (dom.CaretPosition, bool) {
	return dom.CaretPosition{}, false
}
func (m *mockLayout) ScrollIntoView(dom.Element, dom.ScrollIntoViewOptions) {}

var _ Geometry = (*mockLayout)(nil)

func TestHostViewportSize(t *testing.T) {
	viewport := geom.Size{Width: 80, Height: 24}

	withLayout := NewDocument()
	BindHost(withLayout, &testHost{
		doc:      withLayout,
		geometry: &mockLayout{viewport: viewport},
	})

	withoutLayout := NewDocument()
	BindHost(withoutLayout, &testHost{doc: withoutLayout})

	for _, tc := range []struct {
		name string
		doc  dom.Document
		want geom.Size
	}{
		{name: "with geometry", doc: withLayout, want: viewport},
		{name: "without geometry", doc: withoutLayout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.doc.Host().ViewportSize(); got != tc.want {
				t.Errorf("ViewportSize = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGeometryForWithoutProvider(t *testing.T) {
	withoutLayout := NewDocument()
	BindHost(withoutLayout, &testHost{doc: withoutLayout})

	if got := GeometryFor(withoutLayout); got != nil {
		t.Errorf("GeometryFor without provider = %v, want nil", got)
	}
	if _, ok := withoutLayout.Body().GetBoundingClientRect(); ok {
		t.Error("GetBoundingClientRect without provider reported a rect")
	}
}

func TestGetBoundingClientRect(t *testing.T) {
	doc := NewDocument()
	div := doc.CreateElement("div")
	doc.AppendChild(div)

	expected := geom.Rect{
		Origin: geom.Point{X: 2, Y: 3},
		Size:   geom.Size{Width: 10, Height: 5},
	}

	host := &testHost{doc: doc}
	host.geometry = &mockLayout{rects: map[dom.Node]geom.Rect{div: expected}}
	BindHost(doc, host)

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
	el := doc.CreateElement("div")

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

func (m *mockScrollClampingLayout) MaxScroll(n dom.Node) (x, y float32) {
	return m.maxSX, m.maxSY
}

func TestElement_ScrollClamping(t *testing.T) {
	doc := NewDocument()
	el := doc.CreateElement("div")

	host := &testHost{doc: doc}
	host.geometry = &mockScrollClampingLayout{maxSX: 50, maxSY: 100}
	BindHost(doc, host)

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

func TestPointerCaptureErrors(t *testing.T) {
	doc := NewDocument()
	attached := doc.CreateElement("div")
	doc.Body().AppendChild(attached)
	detached := doc.CreateElement("div")

	for _, tc := range []struct {
		name string
		call func() error
		want error
	}{
		{
			name: "set unhosted",
			call: func() error { return attached.SetPointerCapture(1) },
			want: dom.NotFoundError,
		},
		{
			name: "set detached",
			call: func() error { return detached.SetPointerCapture(1) },
			want: dom.InvalidStateError,
		},
		{
			name: "release unhosted",
			call: func() error { return attached.ReleasePointerCapture(1) },
			want: dom.NotFoundError,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(); !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
		})
	}

	if attached.HasPointerCapture(1) {
		t.Error("unhosted element reports a capture")
	}
}

func TestPointerCaptureDelegatesToHost(t *testing.T) {
	doc := NewDocument()
	host := &testHost{doc: doc}
	BindHost(doc, host)

	el := doc.CreateElement("div")
	doc.Body().AppendChild(el)

	if err := el.SetPointerCapture(1); !errors.Is(err, dom.NotFoundError) {
		t.Errorf("set error = %v, want the host's NotFoundError", err)
	}
	if err := el.ReleasePointerCapture(1); !errors.Is(err, dom.NotFoundError) {
		t.Errorf("release error = %v, want the host's NotFoundError", err)
	}
}

func TestDetachReportsPointerCaptureLeaving(t *testing.T) {
	doc := NewDocument()
	host := &testHost{doc: doc, record: func(dom.Element) {}}
	BindHost(doc, host)

	parent := doc.CreateElement("div")
	child := doc.CreateElement("span")
	parent.AppendChild(child)
	doc.Body().AppendChild(parent)
	doc.Body().RemoveChild(parent)

	if len(host.captureOut) != 1 || host.captureOut[0] != dom.Node(parent) {
		t.Errorf("leaving = %v, want only the removed subtree root", host.captureOut)
	}

	parent.RemoveChild(child)

	if len(host.captureOut) != 1 {
		t.Errorf("removing from a disconnected tree reported leaving: %v", host.captureOut)
	}
}

func TestElementDraggable(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(dom.Element)
		want  bool
		attr  string
	}{
		{name: "default", setup: func(dom.Element) {}, want: false},
		{
			name:  "set true",
			setup: func(el dom.Element) { el.SetDraggable(true) },
			want:  true,
			attr:  "true",
		},
		{
			name:  "set false",
			setup: func(el dom.Element) { el.SetDraggable(false) },
			attr:  "false",
		},
		{
			name:  "attribute mixed case",
			setup: func(el dom.Element) { el.SetAttribute("draggable", "TRUE") },
			want:  true,
			attr:  "TRUE",
		},
		{
			name:  "attribute other value",
			setup: func(el dom.Element) { el.SetAttribute("draggable", "auto") },
			attr:  "auto",
		},
		{
			name: "attribute removed",
			setup: func(el dom.Element) {
				el.SetDraggable(true)
				el.RemoveAttribute("draggable")
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			el := NewDocument().CreateElement("div")
			tc.setup(el)

			if got := el.Draggable(); got != tc.want {
				t.Errorf("Draggable() = %v, want %v", got, tc.want)
			}
			if got, _ := el.Attribute("draggable"); got != tc.attr {
				t.Errorf("attribute = %q, want %q", got, tc.attr)
			}
		})
	}
}

func TestElementDraggableSurvivesCloneNode(t *testing.T) {
	el := NewDocument().CreateElement("div")
	el.SetDraggable(true)

	clone, ok := el.CloneNode(false).(dom.Element)
	if !ok {
		t.Fatal("clone is not an element")
	}
	if !clone.Draggable() {
		t.Error("clone lost the draggable attribute")
	}
}
