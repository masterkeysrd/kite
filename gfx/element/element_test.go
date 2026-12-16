package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func TestWidgetPhaseGuard(t *testing.T) {
	if !internaldom.CheckPhases {
		t.Skip("requires kitestrict")
	}
	doc := internaldom.NewDocument()
	button := element.Button("save")
	doc.Body().AppendChild(button)
	for _, tc := range []struct {
		name  string
		write func()
	}{
		{"style", func() { button.SetStyle(style.S().Width(style.Px(7))) }},
		{"disabled", func() { button.SetDisabled(true) }},
		{"hidden", func() { button.SetHidden(true) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer internaldom.EnterPhase(doc, internaldom.Style)()
			defer func() {
				if got := recover(); got != "kite: DOM mutation during Style" {
					t.Errorf("panic = %v", got)
				}
				changed := !button.RawStyle().Equal(style.S())
				if button.IsHidden() || button.IsDisabled() || changed {
					t.Error("rejected write changed button state")
				}
			}()
			tc.write()
		})
	}
}

func TestElementRefSetTextAndHandlers(t *testing.T) {
	var (
		status *element.BoxElement
		btn    *element.ButtonElement
		input  *element.TextInputElement
	)

	root := element.Box(
		element.Box("Initial").Ref(&status),
		element.Button("Save").Ref(&btn),
		element.TextInput("").Ref(&input),
	)
	if root == nil || status == nil || btn == nil || input == nil {
		t.Fatal("expected Ref to capture concrete element pointers")
	}

	if got := root.TagName(); got != "box" {
		t.Errorf("Box tag = %q, want box", got)
	}

	// Nil dst must not panic.
	status.Ref(nil)

	// SetText updates sole text node in place; SetTextf formats cleanly.
	firstText := status.FirstChild()
	status.SetText("Updated")
	if status.TextContent() != "Updated" {
		t.Fatalf("TextContent = %q, want Updated", status.TextContent())
	}
	if status.FirstChild() != firstText {
		t.Fatal("expected SetText to reuse sole text child")
	}
	status.SetTextf("Count: %d", 3)
	if status.TextContent() != "Count: 3" {
		t.Fatalf("TextContent = %q, want Count: 3", status.TextContent())
	}

	// OnPress fires for left-click and keyboard activation (ButtonNone), skips right-click.
	presses := 0
	btn.OnPress(func() { presses++ })
	btn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	btn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonNone, 0))
	btn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonRight, 0))
	if presses != 2 {
		t.Fatalf("presses = %d, want 2", presses)
	}

	// OnKey filters keydown by MatchString.
	var matched []string
	input.OnKey("enter", func(*event.KeyEvent) { matched = append(matched, "enter") })
	input.OnKey("esc", func(*event.KeyEvent) { matched = append(matched, "esc") })
	input.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyEnter}))
	input.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyTab}))
	input.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyEscape}))
	if len(matched) != 2 || matched[0] != "enter" || matched[1] != "esc" {
		t.Fatalf("matched keys = %v, want [enter esc]", matched)
	}
}
