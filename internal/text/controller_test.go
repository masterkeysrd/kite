package text

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

type testOwner struct{ internaldom.ElementStorage }

func (h *testOwner) DispatchEvent(ev event.Event) bool {
	internaldom.NewDispatcher().Dispatch(ev, []event.EventTarget{h})

	return !ev.DefaultPrevented()
}

func newTestEditor(value string) (*Controller, *testOwner, *internaldom.Document) {
	doc := internaldom.NewDocument()
	owner := &testOwner{}
	owner.ElementStorage = internaldom.NewElement(doc, "editor", owner)
	content := doc.CreateElement("content")

	editor := &Controller{}
	editor.Init(owner, content, NewBuffer(value), false, editor.UpdateSelectionRange)
	editor.WireTextControlEvents()

	return editor, owner, doc
}

func TestTypingReplacesShiftArrowSelection(t *testing.T) {
	editor, owner, _ := newTestEditor("a🌲")
	left := key.Key{Code: key.KeyLeft, Mod: key.ModShift}
	owner.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, left))
	if got := editor.SelectedText(); got != "🌲" {
		t.Fatalf("selected %q, want tree emoji", got)
	}
	owner.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: 'b', Text: "b"}))
	if got := editor.Buffer().Value(); got != "ab" {
		t.Errorf("buffer = %q, want ab", got)
	}
}

func TestClipboardEventsUseTheLocalSelection(t *testing.T) {
	editor, owner, _ := newTestEditor("blue sky")
	editor.SetSelectionRange(0, 4)
	copied := event.NewClipboardEvent(event.EventCopy, event.ClipboardCopy)
	owner.DispatchEvent(copied)
	if copied.Text() != "blue" || editor.Buffer().Value() != "blue sky" {
		t.Fatal("copy must preserve the selected text and buffer")
	}
	cut := event.NewClipboardEvent(event.EventCut, event.ClipboardCut)
	owner.DispatchEvent(cut)
	if cut.Text() != "blue" || editor.Buffer().Value() != " sky" {
		t.Fatal("cut must transfer and remove the selected text")
	}
	pasted := event.NewClipboardEvent(event.EventPaste, event.ClipboardPaste)
	pasted.SetText("night")
	editor.HandleDefaultAction(pasted)
	if got := editor.Buffer().Value(); got != "night sky" {
		t.Errorf("after paste: got %q, want night sky", got)
	}
}

type singleLineLayout struct {
	CaretLayout
	padding float32
}

func (v singleLineLayout) ViewportSize() geom.Size {
	return geom.Size{Width: 4 + v.padding, Height: 1}
}

func (v singleLineLayout) GetScrolledAbsoluteBounds(dom.Node) (geom.Rect, geom.Rect, bool) {
	box := geom.Rect{Size: v.ViewportSize()}
	return box, box, true
}

func TestCaretLineAffinity(t *testing.T) {
	for _, tc := range []struct {
		value string
		end   bool
	}{
		{"ab", true},
		{"界b", true},
		{"a\nb", false},
	} {
		editor, owner, _ := newTestEditor(tc.value)
		editor.isMultiline = true
		owner.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyLeft}))
		offset := len(tc.value) - 1
		if PrefersLineEnd(editor, offset) != tc.end || PrefersLineEnd(editor, 0) {
			t.Errorf("wrong affinity after moving left in %q", tc.value)
		}
		editor.SetSelectionRange(offset, offset)
		if PrefersLineEnd(editor, offset) {
			t.Errorf("explicit selection in %q should use next row", tc.value)
		}
	}
}

func TestCaretScrollIntoPadding(t *testing.T) {
	for _, padding := range []float32{1, 2, 3} {
		editor, owner, doc := newTestEditor("abcdef")
		services := internaldom.NewStandaloneHost(doc, nil, nil)
		services.HostLoop.Layout = singleLineLayout{padding: padding}
		internaldom.BindHost(doc, services, &services.HostLoop)
		editor.RequestCaretScroll()
		editor.ScrollCursorIntoView()
		if x, y := owner.Scroll(); x != 3-padding || y != 0 {
			t.Errorf("padding %g: scroll (%g,%g), want (%g,0)", padding, x, y, 3-padding)
		}
	}
}

func (singleLineLayout) ContentRect(dom.Node) (geom.Rect, bool) {
	return geom.Rect{Size: geom.Size{Width: 4, Height: 1}}, true
}
func (v singleLineLayout) BoundingClientRect(n dom.Node) (geom.Rect, bool) {
	return v.ContentRect(n)
}
func (singleLineLayout) GetCaretPosition(_ dom.Node, offset int) (geom.Point, bool) {
	return geom.Point{X: float32(offset)}, true
}
func (singleLineLayout) MaxScroll(dom.Node) (float32, float32) { return 10, 0 }

func TestCaretScrollKeepsTheInsertionPointVisible(t *testing.T) {
	editor, owner, doc := newTestEditor("abcdef")
	services := internaldom.NewStandaloneHost(doc, nil, nil)
	services.HostLoop.Layout = singleLineLayout{}
	internaldom.BindHost(doc, services, &services.HostLoop)
	editor.RequestCaretScroll()
	editor.ScrollCursorIntoView()
	if x, y := owner.Scroll(); x != 3 || y != 0 {
		t.Errorf("scroll = (%v,%v), want (3,0)", x, y)
	}
}
