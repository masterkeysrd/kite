package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/term/element"
)

func TestRadioGroup(t *testing.T) {
	r1 := element.Radio("1")
	r2 := element.Radio("2")
	rg := element.RadioGroup(r1, r2)

	if rg.Value() != "" {
		t.Errorf("expected empty value, got %q", rg.Value())
	}

	root1 := internaldom.UARoot(r1)
	root2 := internaldom.UARoot(r2)

	if root1.TextContent() != "( )" || root2.TextContent() != "( )" {
		t.Errorf("expected unchecked glyphs, got %q and %q", root1.TextContent(), root2.TextContent())
	}

	changed := false
	rg.OnEvent(event.EventChange, func(e event.Event) {
		changed = true
	})

	// Click r2
	click := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
	internaldom.Dispatch(nil, click, []event.EventTarget{rg, r2})

	if rg.Value() != "2" {
		t.Errorf("expected value 2, got %q", rg.Value())
	}
	if root1.TextContent() != "( )" || root2.TextContent() != "(•)" {
		t.Errorf("expected r2 checked, got %q and %q", root1.TextContent(), root2.TextContent())
	}
	if !changed {
		t.Error("expected EventChange on group")
	}

	// Click r1
	internaldom.Dispatch(nil, click, []event.EventTarget{rg, r1})
	if rg.Value() != "1" {
		t.Errorf("expected value 1, got %q", rg.Value())
	}
	if root1.TextContent() != "(•)" || root2.TextContent() != "( )" {
		t.Errorf("expected r1 checked, got %q and %q", root1.TextContent(), root2.TextContent())
	}
}

func TestRadioGroup_InitialValue(t *testing.T) {
	r1 := element.Radio("1")
	_ = element.RadioGroup(r1).SetValue("1")

	root1 := internaldom.UARoot(r1)
	if root1.TextContent() != "(•)" {
		t.Errorf("expected checked glyph, got %q", root1.TextContent())
	}
}

func TestRadioGroup_DynamicAddition(t *testing.T) {
	rg := element.RadioGroup().SetValue("1")
	r1 := element.Radio("1")
	rg.AddChild(r1)

	root1 := internaldom.UARoot(r1)
	if root1.TextContent() != "(•)" {
		t.Errorf("expected checked glyph, got %q", root1.TextContent())
	}
}

func TestRadioGroup_Nested(t *testing.T) {
	r1 := element.Radio("1")
	box := element.Box(r1)
	rg := element.RadioGroup(box)

	rg.SetValue("1")
	root1 := internaldom.UARoot(r1)
	if root1.TextContent() != "(•)" {
		t.Errorf("expected checked glyph, got %q", root1.TextContent())
	}

	r1.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if rg.Value() != "1" {
		t.Errorf("expected value 1, got %q", rg.Value())
	}
}

func TestRadioGroup_ArrowNavigation(t *testing.T) {
	r1 := element.Radio("1")
	r2 := element.Radio("2")
	r3 := element.Radio("3")
	rg := element.RadioGroup(r1, r2, r3)

	// Start with r1 selected
	rg.SetValue("1")
	if !r1.Checked() {
		t.Fatal("expected r1 to be checked")
	}

	// Press Right arrow on r1
	internaldom.Dispatch(
		nil,
		event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyRight}),
		[]event.EventTarget{rg, r1},
	)

	if rg.Value() != "2" {
		t.Errorf("expected right arrow to select r2, got value %q", rg.Value())
	}
	if !r2.Checked() {
		t.Error("expected r2 to be checked")
	}

	// Press Down arrow on r2
	internaldom.Dispatch(
		nil,
		event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyDown}),
		[]event.EventTarget{rg, r2},
	)

	if rg.Value() != "3" {
		t.Errorf("expected down arrow to select r3, got value %q", rg.Value())
	}
	if !r3.Checked() {
		t.Error("expected r3 to be checked")
	}

	// Press Down arrow on r3 (wraps to r1)
	internaldom.Dispatch(
		nil,
		event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyDown}),
		[]event.EventTarget{rg, r3},
	)

	if rg.Value() != "1" {
		t.Errorf("expected down arrow to wrap to r1, got value %q", rg.Value())
	}
	if !r1.Checked() {
		t.Error("expected r1 to be checked")
	}

	// Press Up arrow on r1 (wraps to r3)
	internaldom.Dispatch(
		nil,
		event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyUp}),
		[]event.EventTarget{rg, r1},
	)

	if rg.Value() != "3" {
		t.Errorf("expected up arrow to wrap to r3, got value %q", rg.Value())
	}
	if !r3.Checked() {
		t.Error("expected r3 to be checked")
	}
}

func TestRadioGroup_UserSelectionFiresInputBeforeChange(t *testing.T) {
	r1 := element.Radio("1")
	r2 := element.Radio("2")
	rg := element.RadioGroup(r1, r2)
	var order []event.EventType
	for _, typ := range []event.EventType{event.EventInput, event.EventChange} {
		rg.AddEventListener(typ, func(e event.Event) { order = append(order, e.Type()) })
	}

	click := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
	internaldom.Dispatch(nil, click, []event.EventTarget{rg, r2})

	want := []event.EventType{event.EventInput, event.EventChange}
	if len(order) != 2 || order[0] != want[0] || order[1] != want[1] {
		t.Fatalf("events = %v, want %v", order, want)
	}

	order = nil
	rg.SetValue("1")
	if len(order) != 1 || order[0] != event.EventChange {
		t.Errorf("SetValue events = %v, want only change", order)
	}
}
