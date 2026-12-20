package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/element"
)

func TestButtonAndControlActivation(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
	}{
		{name: "allowed", want: true},
		{name: "capture"},
		{name: "bubble"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			span := element.Span("Save")
			button := element.Button(span)
			check := element.Checkbox(false)
			caption := element.Span("Check")
			label := element.Label(caption, check)
			radio := element.Radio("choice")
			group := element.RadioGroup(radio)
			root := element.Box(button, label, group)

			order := ""
			button.OnPress(func() { order += "p" })
			button.OnClick(func(*event.MouseEvent) { order += "c" })
			cancel := func(e event.Event) { e.PreventDefault() }
			switch tc.name {
			case "capture":
				root.AddEventListener(event.EventClick, cancel, event.Capture())
			case "bubble":
				root.AddEventListener(event.EventClick, cancel)
			}

			click := func(target event.EventTarget) {
				ev := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
				target.DispatchEvent(ev)
			}
			click(span.FirstChild())
			click(check)
			click(radio)
			wantOrder := "c"
			if tc.want {
				wantOrder = "cp"
			}
			selected := group.Value() == "choice"
			if order != wantOrder || check.Checked() != tc.want || selected != tc.want {
				t.Fatalf("order=%q checked=%v radio=%q", order, check.Checked(), group.Value())
			}

			click(caption)
			if check.Checked() {
				t.Fatal("label forwarding left checkbox checked")
			}
		})
	}
}
