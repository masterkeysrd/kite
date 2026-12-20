package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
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

func TestButton_Click_Mouse(t *testing.T) {
	btn := element.Button("Click Me")
	clicked := false
	btn.OnEvent(event.EventClick, func(e event.Event) {
		clicked = true
	})

	path := []event.EventTarget{btn}

	// MouseDown
	down := event.NewMouseEvent(event.EventMouseDown, geom.Point{X: 0, Y: 0}, event.ButtonLeft, 0)
	internaldom.Dispatch(nil, down, path)
	if clicked {
		t.Error("clicked fired prematurely on MouseDown")
	}

	// MouseUp
	up := event.NewMouseEvent(event.EventMouseUp, geom.Point{X: 0, Y: 0}, event.ButtonLeft, 0)
	internaldom.Dispatch(nil, up, path)

	// In Kite, EventClick is synthesized by the engine's Synthesizer.
	click := event.NewMouseEvent(event.EventClick, geom.Point{X: 0, Y: 0}, event.ButtonLeft, 0)
	internaldom.Dispatch(nil, click, path)

	if !clicked {
		t.Error("clicked did not fire")
	}
}

func TestButton_Click_Keyboard(t *testing.T) {
	tests := []struct {
		name string
		key  key.Key
	}{
		{"Space", key.Key{Code: ' ', Text: " "}},
		{"Enter", key.Key{Code: key.KeyEnter}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			btn := element.Button("Click Me")
			clicked := false
			btn.OnEvent(event.EventClick, func(e event.Event) {
				clicked = true
			})

			path := []event.EventTarget{btn}

			// KeyDown
			kd := event.NewKeyEvent(event.EventKeyDown, tt.key)
			internaldom.Dispatch(nil, kd, path)
			if !clicked {
				t.Errorf("clicked did not fire on KeyDown(%s)", tt.name)
			}
		})
	}
}

func TestButton_IsFocusable(t *testing.T) {
	btn := element.Button("Focus Me")
	if !btn.IsFocusable() {
		t.Error("Button should be focusable")
	}
}

func TestButton_ActiveStyle(t *testing.T) {
	btn := element.Button("Active")
	ds := btn.DefaultStyle()
	if ds.ReverseOpt().UnwrapOr(false) {
		t.Error("button should not be reversed by default")
	}

	path := []event.EventTarget{btn}

	// MouseDown
	down := event.NewMouseEvent(event.EventMouseDown, geom.Point{X: 0, Y: 0}, event.ButtonLeft, 0)
	internaldom.Dispatch(nil, down, path)

	ds = btn.DefaultStyle()
	if !ds.ReverseOpt().UnwrapOr(false) {
		t.Error("button should be reversed when active")
	}

	// MouseUp
	up := event.NewMouseEvent(event.EventMouseUp, geom.Point{X: 0, Y: 0}, event.ButtonLeft, 0)
	internaldom.Dispatch(nil, up, path)

	ds = btn.DefaultStyle()
	if ds.ReverseOpt().UnwrapOr(false) {
		t.Error("button should not be reversed after mouse up")
	}
}

func TestButton_Disabled_Click(t *testing.T) {
	btn := element.Button("Click Me").Disabled(true)
	clicked := false
	btn.OnEvent(event.EventClick, func(e event.Event) {
		clicked = true
	})

	path := []event.EventTarget{btn}

	// 1. Mouse Click attempt
	click := event.NewMouseEvent(event.EventClick, geom.Point{X: 0, Y: 0}, event.ButtonLeft, 0)
	internaldom.Dispatch(nil, click, path)
	if clicked {
		t.Error("clicked fired on disabled button for Mouse EventClick")
	}

	// 2. Keyboard Space attempt
	clicked = false
	kd := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: ' ', Text: " "})
	internaldom.Dispatch(nil, kd, path)
	if clicked {
		t.Error("clicked fired on disabled button for KeyDown Space")
	}
}

func TestButton_Disabled_Click_TestEnv(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	clicked := false
	btn := element.Button("Click Me").Disabled(true).OnEvent(event.EventClick, func(e event.Event) {
		clicked = true
	})

	env.Mount(btn)
	env.Flush()

	// Click at the button's position.
	env.Click(0, 0)
	env.Flush()

	if clicked {
		t.Error("clicked fired on disabled button inside termtest simulation")
	}
}

func TestButton_ClickDoesNotSelectText(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	btn := element.Button("Join Now")
	env.Mount(element.Box(btn))
	env.Flush()

	// Drag slightly across the button label as commonly happens during a click.
	env.DragAndDrop(2, 1, 5, 1)
	env.Flush()

	if got := env.Document().Selection().String(); got != "" {
		t.Fatalf("expected button click not to select text, got %q", got)
	}
	if env.Document().Selection().RangeCount() != 0 {
		t.Fatalf("expected empty selection after clicking button, got %d ranges", env.Document().Selection().RangeCount())
	}
}

func TestButton_DisabledClickDoesNotSelectText(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	btn := element.Button("Disabled").Disabled(true)
	env.Mount(element.Box(btn))
	env.Flush()

	env.DragAndDrop(2, 1, 6, 1)
	env.Flush()

	if got := env.Document().Selection().String(); got != "" {
		t.Fatalf("expected disabled button click not to select text, got %q", got)
	}
}

func TestButton_OffscreenMouseUpClearsActive(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	btn := element.Button("Press")
	env.Mount(element.Box(btn))
	env.Flush()

	env.MouseDown(2, 1, event.ButtonLeft)
	env.Flush()
	if !btn.DefaultStyle().ReverseOpt().UnwrapOr(false) {
		t.Fatal("expected button to be active after mousedown")
	}

	env.MouseUp(-1, -1, event.ButtonLeft)
	env.Flush()
	if btn.DefaultStyle().ReverseOpt().UnwrapOr(false) {
		t.Fatal("expected button active state to clear after offscreen mouseup")
	}
}
