package element_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
)

func TestCloneNode(t *testing.T) {
	field := element.TextInput("hi")
	box := element.Box(field).Style(style.S().Width(style.Px(7))).Hidden(true)
	box.OnPress(func() { t.Error("copied an event listener") })
	copyBox, ok := box.CloneNode(true).(*element.BoxElement)
	if !ok || copyBox == box || !copyBox.IsHidden() || !copyBox.RawStyle().Equal(box.RawStyle()) {
		t.Fatal("box clone lost type or author state")
	}
	copyBox.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	copyField, ok := copyBox.FirstChild().(*element.TextInputElement)
	if !ok || copyField == field || copyField.Parent() != copyBox {
		t.Fatal("wrong control identity")
	}
	root := internaldom.UARoot(copyField)
	if root == nil || root == internaldom.UARoot(field) || copyField.QuerySelector("*") != nil {
		t.Fatal("expected a private, independent control tree")
	}
}

func TestConcurrentDetachedDispatch(t *testing.T) {
	for _, typ := range []event.EventType{event.EventChange, event.EventInput} {
		t.Run(string(typ), func(t *testing.T) {
			t.Parallel()
			calls := 0
			box := element.Box().OnEvent(typ, func(event.Event) { calls++ })
			const runs = 100
			for range runs {
				box.DispatchEvent(event.New(typ, event.Init{Bubbles: true}))
			}
			if calls != runs {
				t.Errorf("calls = %d, want %d", calls, runs)
			}
		})
	}
}

func BenchmarkDispatchEventDepth10(b *testing.B) {
	doc := internaldom.NewDocument()
	leaf := element.NewBox(doc)
	root := leaf
	for range 9 {
		parent := element.NewBox(doc)
		parent.AppendChild(root)
		root = parent
	}
	doc.Body().AppendChild(root)
	e := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
	leaf.DispatchEvent(e)
	b.ReportAllocs()

	for b.Loop() {
		leaf.DispatchEvent(e)
	}
}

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

func TestDispatchEventPath(t *testing.T) {
	for _, tc := range []struct {
		name string
		want []string
	}{
		{name: "plain", want: []string{"leaf", "host", "body", "document"}},
		{name: "private", want: []string{"leaf", "root", "host", "body", "document"}},
		{name: "overlay", want: []string{"leaf", "overlay", "host", "body", "document"}},
		{name: "detached", want: []string{"leaf"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := internaldom.NewDocument()
			host, leaf := element.NewBox(doc), element.NewBox(doc)
			doc.Body().AppendChild(host)
			var got []string
			watch := func(node event.EventTarget, name string) {
				node.AddEventListener(event.EventChange, func(e event.Event) {
					got = append(got, name)
					if tc.name == "private" && name == "host" && e.Target() != host {
						t.Error("private target exposed to host")
					}
				})
			}
			watch(doc, "document")
			watch(doc.Body(), "body")
			watch(host, "host")
			watch(leaf, "leaf")
			switch tc.name {
			case "plain":
				host.AppendChild(leaf)
			case "private":
				root := element.NewBox(doc)
				root.AppendChild(leaf)
				internaldom.AttachUARoot(host, root)
				watch(root, "root")
				if host.FirstChild() != nil || len(slices.Collect(host.ChildNodes())) != 0 {
					t.Fatal("private children exposed")
				}
			case "overlay":
				overlay := element.NewOverlay(doc, leaf).WithAnchor(host)
				watch(overlay, "overlay")
			}

			init := event.Init{Bubbles: true, Composed: true}
			leaf.DispatchEvent(event.New(event.EventChange, init))
			if !slices.Equal(got, tc.want) {
				t.Errorf("path = %v, want %v", got, tc.want)
			}
		})
	}
}

type unexpectedListener struct{ t *testing.T }

func (unexpectedListener) AssertInTask() {}

func (unexpectedListener) Invoke(fn func()) { fn() }

func (s unexpectedListener) InvokeListener(fn event.Listener, ev event.Event) {
	s.t.Errorf("nil registration invoked a listener for %s", ev.Type())
	fn(ev)
}

func TestElementListenerStore(t *testing.T) {
	for _, typ := range []event.EventType{event.EventChange, event.EventClick} {
		t.Run(string(typ), func(t *testing.T) {
			doc := internaldom.NewDocument()
			box := element.NewBox(doc)
			box.OnEvent(typ, nil).OnClick(nil).OnPress(nil).OnKey("enter", nil).
				OnMouseDown(nil).OnMouseUp(nil).OnMouseMove(nil).OnMouseEnter(nil).
				OnMouseLeave(nil).OnKeyDown(nil).OnKeyUp(nil).OnFocus(nil).OnBlur(nil).
				OnWheelEvent(nil).OnSelectionChange(nil)

			host := domtest.NewStandaloneHost(doc, nil, unexpectedListener{t: t})
			internaldom.BindHost(doc, host)
			box.DispatchEvent(event.New(typ, event.Init{Bubbles: true}))
			for _, ev := range typedEvents() {
				box.DispatchEvent(ev)
			}
			host.Scope = nil

			calls := 0
			box.OnEvent(typ, func(event.Event) { calls++ })
			for want := 1; want <= 2; want++ {
				box.DispatchEvent(event.New(typ, event.Init{Bubbles: true}))
				if calls != want {
					t.Fatalf("calls = %d, want %d", calls, want)
				}
			}
		})
	}
}

func typedEvents() []event.Event {
	mouse := func(typ event.EventType) event.Event {
		return event.NewMouseEvent(typ, geom.Point{}, event.ButtonLeft, 0)
	}

	return []event.Event{
		mouse(event.EventClick),
		mouse(event.EventMouseDown),
		mouse(event.EventMouseUp),
		mouse(event.EventMouseMove),
		mouse(event.EventMouseEnter),
		mouse(event.EventMouseLeave),
		event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyEnter}),
		event.NewKeyEvent(event.EventKeyUp, key.Key{Code: key.KeyEnter}),
		event.NewFocusEvent(event.EventFocus, nil),
		event.NewFocusEvent(event.EventBlur, nil),
		event.NewWheelEvent(geom.Point{}, 0, 1, 0),
		event.NewSelectionChange(0, 1),
	}
}

func TestTypedListenerRouting(t *testing.T) {
	for _, ev := range typedEvents() {
		t.Run(string(ev.Type()), func(t *testing.T) {
			box := element.Box()
			var got []event.EventType
			record := func(typ event.EventType) { got = append(got, typ) }
			box.OnClick(func(*event.MouseEvent) { record(event.EventClick) }).
				OnMouseDown(func(*event.MouseEvent) { record(event.EventMouseDown) }).
				OnMouseUp(func(*event.MouseEvent) { record(event.EventMouseUp) }).
				OnMouseMove(func(*event.MouseEvent) { record(event.EventMouseMove) }).
				OnMouseEnter(func(*event.MouseEvent) { record(event.EventMouseEnter) }).
				OnMouseLeave(func(*event.MouseEvent) { record(event.EventMouseLeave) }).
				OnKeyDown(func(*event.KeyEvent) { record(event.EventKeyDown) }).
				OnKeyUp(func(*event.KeyEvent) { record(event.EventKeyUp) }).
				OnFocus(func(*event.FocusEvent) { record(event.EventFocus) }).
				OnBlur(func(*event.FocusEvent) { record(event.EventBlur) }).
				OnWheelEvent(func(*event.WheelEvent) { record(event.EventWheel) }).
				OnSelectionChange(func(*event.SelectionChangeEvent) {
					record(event.EventSelectionChange)
				})

			box.DispatchEvent(event.New(ev.Type(), event.Init{Bubbles: true}))
			if len(got) != 0 {
				t.Fatalf("untyped event reached %v", got)
			}
			box.DispatchEvent(ev)
			if !slices.Equal(got, []event.EventType{ev.Type()}) {
				t.Errorf("handlers = %v, want only %s", got, ev.Type())
			}
		})
	}
}
