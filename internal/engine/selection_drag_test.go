package engine

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/mouse"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
)

// userSelectLayout is an InputLayout whose pointer position and per-element
// user-select values are scripted by the test.
type userSelectLayout struct {
	InputLayout
	node   dom.Node
	offset int
	values map[dom.Node]layout.UserSelect
	root   dom.Node
}

var _ InputLayout = (*userSelectLayout)(nil)

func (l *userSelectLayout) NodeAtPoint(float32, float32) (dom.Node, int) {
	return l.node, l.offset
}

func (l *userSelectLayout) EffectiveUserSelect(n dom.Node) layout.UserSelect {
	if n != nil && n.Kind() == dom.KindText {
		n = n.Parent()
	}
	for cur := n; cur != nil; cur = cur.Parent() {
		if value := l.values[cur]; value != layout.UserSelectAuto {
			return value
		}
	}

	return layout.UserSelectAuto
}

func (l *userSelectLayout) UserSelectAllRoot(dom.Node) dom.Node { return l.root }

type dragFixture struct {
	doc                   dom.Document
	drag                  SelectionDrag
	layout                *userSelectLayout
	plain, locked, chosen dom.Element
	plainText, lockedText dom.TextNode
	chosenText            dom.TextNode
}

func newDragFixture() *dragFixture {
	doc := internaldom.NewDocument()
	f := &dragFixture{doc: doc}
	f.plain, f.locked, f.chosen = doc.CreateElement("plain"), doc.CreateElement("locked"),
		doc.CreateElement("chosen")
	f.plainText = doc.CreateTextNode("plain text")
	f.lockedText = doc.CreateTextNode("locked text")
	f.chosenText = doc.CreateTextNode("chosen text")
	f.plain.AppendChild(f.plainText)
	f.locked.AppendChild(f.lockedText)
	f.chosen.AppendChild(f.chosenText)
	doc.Body().AppendChild(f.plain)
	doc.Body().AppendChild(f.locked)
	doc.Body().AppendChild(f.chosen)
	f.layout = &userSelectLayout{
		values: map[dom.Node]layout.UserSelect{
			f.locked: layout.UserSelectNone,
			f.chosen: layout.UserSelectAll,
		},
		root: f.chosen,
	}

	return f
}

func (f *dragFixture) mouse(typ event.EventType, hit dom.Node, at dom.Node, offset int) {
	f.layout.node, f.layout.offset = at, offset
	button := mouse.ButtonLeft
	if typ == event.EventMouseMove {
		button = mouse.ButtonNone
	}
	ev := event.NewMouseEvent(typ, geom.Point{}, button, 0)
	if typ != event.EventMouseUp {
		ev.Buttons = event.ButtonsPrimary
	}
	f.drag.Handle(f.doc, f.layout, hit, ev)
}

func TestSelectionDragExtendsOnButtonNoneMoveWhilePrimaryHeld(t *testing.T) {
	f := newDragFixture()
	f.mouse(event.EventMouseDown, f.plainText, f.plainText, 0)

	move := event.NewMouseEvent(event.EventMouseMove, geom.Point{}, mouse.ButtonNone, 0)
	move.Buttons = event.ButtonsPrimary
	f.layout.node, f.layout.offset = f.plainText, 5
	f.drag.Handle(f.doc, f.layout, f.plainText, move)

	if got := f.doc.Selection().String(); got != "plain" {
		t.Fatalf("selection after ButtonNone drag move = %q, want %q", got, "plain")
	}

	hover := event.NewMouseEvent(event.EventMouseMove, geom.Point{}, mouse.ButtonNone, 0)
	f.layout.node, f.layout.offset = f.plainText, 10
	f.drag.Handle(f.doc, f.layout, f.plainText, hover)

	if got := f.doc.Selection().String(); got != "plain" {
		t.Fatalf("selection after button release = %q, want %q", got, "plain")
	}
}

func TestSelectionDragUserSelectNoneBlocksPress(t *testing.T) {
	f := newDragFixture()
	if err := f.doc.Selection().Collapse(f.plainText, 2); err != nil {
		t.Fatal(err)
	}

	f.mouse(event.EventMouseDown, f.lockedText, f.lockedText, 3)

	if f.doc.Selection().RangeCount() != 0 {
		t.Error("pressing unselectable content must clear the selection")
	}
	if f.drag.anchor != nil {
		t.Error("pressing unselectable content must not start a drag")
	}

	f.mouse(event.EventMouseMove, f.plainText, f.plainText, 4)

	if f.doc.Selection().RangeCount() != 0 {
		t.Error("moving after a blocked press must not create a selection")
	}
}

func TestSelectionDragUserSelectAllSelectsElement(t *testing.T) {
	f := newDragFixture()

	f.mouse(event.EventMouseDown, f.chosenText, f.chosenText, 3)

	sel := f.doc.Selection()
	if got := sel.String(); sel.RangeCount() != 1 || got != "chosen text" {
		t.Errorf("selection = %q (%d ranges), want the whole element", got, sel.RangeCount())
	}
	if sel.AnchorNode() != f.chosen {
		t.Errorf("anchor = %v, want the user-select: all element", sel.AnchorNode())
	}
	if f.drag.anchor != nil {
		t.Error("user-select: all must not start a drag")
	}
}

func TestSelectionDragUserSelectAllWithoutRootFallsBack(t *testing.T) {
	f := newDragFixture()
	f.layout.root = nil

	f.mouse(event.EventMouseDown, f.chosenText, f.chosenText, 3)

	if f.drag.anchor == nil {
		t.Error("without a resolvable root the press behaves as a normal drag start")
	}
}

func TestSelectionDragExtendIgnoresUnselectableContent(t *testing.T) {
	f := newDragFixture()

	f.mouse(event.EventMouseDown, f.plainText, f.plainText, 1)
	f.mouse(event.EventMouseMove, f.lockedText, f.lockedText, 4)

	sel := f.doc.Selection()
	if !sel.IsCollapsed() || sel.FocusNode() != f.plainText {
		t.Error("moving over unselectable content must not extend the selection")
	}

	f.layout.values = nil
	f.mouse(event.EventMouseMove, f.plainText, f.plainText, 5)

	if sel.IsCollapsed() || sel.FocusOffset() != 5 {
		t.Errorf("moving over selectable content must extend, focus = %d", sel.FocusOffset())
	}
}

func BenchmarkSelectionDragHandle(b *testing.B) {
	f := newDragFixture()
	f.layout.values = nil

	b.ReportAllocs()
	for b.Loop() {
		f.mouse(event.EventMouseDown, f.plainText, f.plainText, 1)
		f.mouse(event.EventMouseMove, f.plainText, f.plainText, 5)
		f.mouse(event.EventMouseUp, f.plainText, f.plainText, 5)
	}
}
