package element_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
	"github.com/masterkeysrd/kite/internal/render"
	tuicore "github.com/masterkeysrd/kite/internal/term"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestCloneNode(t *testing.T) {
	field := element.Input("hi")
	box := element.Box(field).Style(style.S().Width(style.Cells(7))).Hidden(true)
	box.OnPress(func() { t.Error("copied an event listener") })
	copyBox, ok := box.CloneNode(true).(*element.BoxElement)
	if !ok || copyBox == box || !copyBox.IsHidden() || !copyBox.RawStyle().Equal(box.RawStyle()) {
		t.Fatal("box clone lost type or author state")
	}
	copyBox.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	copyField, ok := copyBox.FirstChild().(*element.InputElement)
	if !ok || copyField == field || copyField.Parent() != copyBox {
		t.Fatal("wrong control identity")
	}
	root := internaldom.UARoot(copyField)
	if root == nil || root == internaldom.UARoot(field) || copyField.QuerySelector("*") != nil {
		t.Fatal("expected a private, independent control tree")
	}
}

func TestCloneNodeReplacedElement(t *testing.T) {
	canvas := element.Canvas(3, 2, element.CanvasBlock)
	clone, ok := canvas.CloneNode(false).(*element.CanvasElement)
	if !ok || clone == canvas {
		t.Fatal("expected a new canvas")
	}
	content := internaldom.ReplacedContent(clone)
	if content == nil || content.Content == internaldom.ReplacedContent(canvas).Content {
		t.Fatal("canvas clone needs independent bitmap storage")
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
		{"style", func() { button.SetStyle(style.S().Width(style.Cells(7))) }},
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

func TestDeclarativeAPI(t *testing.T) {
	// Test case 1: Box("Hello", Span("World"))
	box := element.Box("Hello", element.Span("World"))

	if box.NodeName() != "box" {
		t.Errorf("expected box, got %s", box.NodeName())
	}

	// First child should be text "Hello"
	child1 := box.FirstChild()
	if child1 == nil || child1.NodeName() != "#text" || child1.TextContent() != "Hello" {
		t.Errorf("expected first child to be text 'Hello', got %v", child1)
	}

	// Second child should be span "World"
	child2 := child1.NextSibling()
	if child2 == nil || child2.NodeName() != "span" {
		t.Errorf("expected second child to be span, got %v", child2)
	}
	if child2.TextContent() != "World" {
		t.Errorf("expected span text to be 'World', got %q", child2.TextContent())
	}

	// Test case 2: Flattening slices
	box2 := element.Box([]any{"a", "b"})
	if box2.FirstChild().TextContent() != "a" {
		t.Errorf("expected 'a'")
	}
	if box2.FirstChild().NextSibling().TextContent() != "b" {
		t.Errorf("expected 'b'")
	}
}

func TestInlineTreeConstruction(t *testing.T) {
	be := headless.New(80, 24)
	eng := term.New(be)

	// Using declarative API
	box := element.Box(
		element.Span(
			element.Text("Hello"),
		),
	)
	eng.Mount(box)

	// Trigger sync phase
	eng.Frame()

	// Verify Render Objects are created
	boxRO := eng.RenderObject(box)
	if boxRO == nil {
		t.Fatal("Box render object not created")
	}

	span := box.FirstChild()
	spanRO := eng.RenderObject(span)
	if spanRO == nil {
		t.Fatal("Span render object not created")
	}

	text := span.FirstChild()
	textRO := eng.RenderObject(text)
	if textRO == nil {
		t.Fatal("Text render object not created")
	}

	// Verify Render Tree Structure
	if spanRO.Parent() != boxRO {
		t.Errorf("Span RO parent should be Box RO")
	}
	if textRO.Parent() != spanRO {
		t.Errorf("Text RO parent should be Span RO")
	}
}

func TestMixedTreeConstruction(t *testing.T) {
	be := headless.New(80, 24)
	eng := term.New(be)

	box := element.Box(
		element.Span(),
		element.Box(),
	)
	eng.Mount(box)

	eng.Frame()

	boxRO := eng.RenderObject(box)
	span := box.FirstChild()
	spanRO := eng.RenderObject(span)
	nestedBox := span.NextSibling()
	nestedBoxRO := eng.RenderObject(nestedBox)

	if boxRO.FirstChild() != spanRO {
		t.Errorf("expected Span RO as first child")
	}
	if spanRO.NextSibling() != nestedBoxRO {
		t.Errorf("expected nested Box RO as next sibling of Span RO")
	}
}

func TestElementInterface_SetStyleAndSetHidden(t *testing.T) {
	box := element.Box("hello")
	var el element.Element = box

	s := style.S().Padding(2).Background(style.Hex("#123456"))
	el.SetStyle(s)
	if !el.RawStyle().Equal(s) {
		t.Fatalf("RawStyle mismatch after SetStyle")
	}
	if !box.IsDirtyStyle() {
		t.Fatal("SetStyle must mark style dirty")
	}

	el.SetHidden(true)
	if !el.IsHidden() {
		t.Fatal("IsHidden should be true after SetHidden(true)")
	}
	el.SetHidden(false)
	if el.IsHidden() {
		t.Fatal("IsHidden should be false after SetHidden(false)")
	}
}

func TestElementLifecycle(t *testing.T) {
	root := term.NewDocument()
	box := element.Box()
	var calls []string
	record := func(name string) {
		if !box.IsConnected() {
			t.Errorf("%s ran while disconnected", name)
		}
		calls = append(calls, name)
	}
	box.OnConnect(nil).OnDisconnect(nil)
	box.OnConnect(func() {
		record("connect 1")
		box.OnConnect(func() { record("late connect") })
	}).OnConnect(func() { record("connect 2") })
	box.OnDisconnect(func() {
		record("disconnect 1")
		box.OnDisconnect(func() { record("late disconnect") })
	}).OnDisconnect(func() { record("disconnect 2") })

	root.AppendChild(box)
	root.RemoveChild(box)
	if box.IsConnected() {
		t.Fatal("box still connected after removal")
	}
	root.AppendChild(box)
	root.RemoveChild(box)
	want := []string{
		"connect 1", "connect 2", "disconnect 1", "disconnect 2",
		"connect 1", "connect 2", "late connect", "disconnect 1", "disconnect 2", "late disconnect",
	}
	if !slices.Equal(calls, want) {
		t.Fatalf("callbacks = %v, want %v", calls, want)
	}
}

func TestLifecycleChildMutations(t *testing.T) {
	t.Run("append during connect", func(t *testing.T) {
		connects := 0
		child := element.Box().OnConnect(func() { connects++ })
		parent := element.Box()
		parent.OnConnect(func() { parent.AppendChild(child) })
		term.NewDocument().AppendChild(parent)
		if connects != 1 || !child.IsConnected() {
			t.Fatalf("connects = %d, connected = %t; want 1, true", connects, child.IsConnected())
		}
	})

	t.Run("remove during connect", func(t *testing.T) {
		disconnects := 0
		child := element.Box().OnDisconnect(func() { disconnects++ })
		parent := element.Box(child)
		parent.OnConnect(func() { parent.RemoveChild(child) })
		term.NewDocument().AppendChild(parent)
		if disconnects != 0 || child.IsConnected() {
			t.Fatalf("disconnects = %d, connected = %t; want 0, false", disconnects, child.IsConnected())
		}
	})

	t.Run("disconnect self during connect", func(t *testing.T) {
		body := term.NewDocument()
		child := element.Box().OnConnect(func() { t.Error("child connected under detached parent") })
		parent := element.Box(child)
		parent.OnConnect(func() { body.RemoveChild(parent) })
		body.AppendChild(parent)
		if child.IsConnected() {
			t.Fatal("child remains connected under detached parent")
		}
	})

	t.Run("remove during disconnect", func(t *testing.T) {
		disconnects := 0
		child := element.Box()
		child.OnDisconnect(func() {
			disconnects++
			if !child.IsConnected() {
				t.Error("child already disconnected during callback")
			}
		})
		parent := element.Box(child)
		parent.OnDisconnect(func() { parent.RemoveChild(child) })
		body := term.NewDocument()
		body.AppendChild(parent)
		body.RemoveChild(parent)
		if disconnects != 1 || child.IsConnected() {
			t.Fatalf("disconnects = %d, connected = %t; want 1, false", disconnects, child.IsConnected())
		}
	})

	t.Run("append during disconnect", func(t *testing.T) {
		doc := term.NewDocument()
		parent := element.Box()
		child := element.Overlay(parent).WithID("late-overlay")
		parent.OnDisconnect(func() {
			parent.AppendChild(child)
			if !child.IsConnected() || doc.GetElementByID(child.ID()) != child {
				t.Fatal("new child was not attached during callback")
			}
		})
		doc.AppendChild(parent)
		doc.RemoveChild(parent)
		if child.IsConnected() || doc.GetElementByID(child.ID()) != nil || slices.Contains(slices.Collect(doc.Overlays()), dom.Element(child)) {
			t.Fatal("new child remains connected or registered after detach")
		}
	})
}

func TestTopLayerLifecycle(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()
	doc := env.Document()
	anchor := element.Box()
	doc.AppendChild(anchor)
	rootScope := doc.ActiveScope()
	dialog := element.Dialog()
	overlay := element.Overlay(anchor)
	for _, el := range []dom.Element{dialog, overlay} {
		t.Run(el.NodeName(), func(t *testing.T) {
			var calls []string
			check := func(phase string) {
				calls = append(calls, phase)
				if scope := doc.ActiveScope(); el == dialog && (scope == nil || scope.Root != dialog) {
					t.Errorf("%s: dialog does not own the active focus scope", phase)
				}
				if !el.IsConnected() || !slices.Contains(slices.Collect(doc.Overlays()), el) {
					t.Errorf("%s: element not connected and registered", phase)
				}
			}
			connect := func() { check("connect") }
			disconnect := func() { check("disconnect") }
			switch el := el.(type) {
			case *element.DialogElement:
				el.OnConnect(connect).OnDisconnect(disconnect)
			case *element.OverlayElement:
				el.OnConnect(connect).OnDisconnect(disconnect)
			}
			doc.Body().AppendChild(el)
			doc.Body().RemoveChild(el)
			if el == dialog && doc.ActiveScope() != rootScope {
				t.Error("root focus scope not restored after dialog removal")
			}
			if !slices.Equal(calls, []string{"connect", "disconnect"}) {
				t.Fatalf("callbacks = %v", calls)
			}
			if slices.Contains(slices.Collect(doc.Overlays()), el) {
				t.Fatal("element still registered after removal")
			}
		})
	}
}

func TestOnConnectStartsEntranceAnimation(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	panel := element.Box()
	from := style.S().Width(style.Cells(4))
	to := style.S().Width(style.Cells(20))
	panel.OnConnect(func() {
		panel.Animate(animation.FromTo(from, to), animation.KeyframeOptions{
			EffectTiming: animation.EffectTiming{
				Duration: time.Hour,
				Fill:     animation.FillBackwards,
			},
		})
	})
	env.Mount(panel)
	env.Flush()
	if got := panel.RawStyle().WidthOpt().Value(); got != style.Cells(4) {
		t.Fatalf("entrance animation width = %v, want 4 cells", got)
	}
}

func TestCheckboxDocumentEvents(t *testing.T) {
	for _, tc := range []struct {
		name   string
		button event.MouseButton
		menus  int
	}{
		{"right", event.ButtonRight, 1},
		{"middle", event.ButtonMiddle, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
			cb := element.Checkbox(false)
			env.Mount(cb)
			env.Flush()
			menus, aux := 0, 0
			cb.AddEventListener(event.EventContextMenu, func(event.Event) { menus++ })
			cb.AddEventListener(event.EventAuxClick, func(event.Event) { aux++ })
			env.MouseDown(0, 0, tc.button)
			env.Flush()
			if menus != tc.menus {
				t.Errorf("menus on press = %d, want %d", menus, tc.menus)
			}
			env.MouseUp(0, 0, tc.button)
			env.Flush()
			if cb.Checked() || aux != 1 || menus != tc.menus {
				t.Errorf("checked=%t aux=%d menus=%d", cb.Checked(), aux, menus)
			}
			cb.Focus()
			env.Press("f10", key.ModShift)
			env.Flush()
			if menus != tc.menus+1 {
				t.Error("Shift+F10 did not request a menu")
			}
		})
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

func TestElementTypedEventHelpers(t *testing.T) {
	doc := internaldom.NewDocument()
	box := element.NewBox(doc)

	var (
		clicked    int
		pressed    int
		mouseDown  int
		mouseUp    int
		mouseMove  int
		mouseEnter int
		mouseLeave int
		keyDown    int
		keyUp      int
		letterA    int
		keyCombo   int
		focused    int
		blurred    int
		wheeled    int
	)

	// Nil handlers must be safely ignored.
	box.OnClick(nil).
		OnPress(nil).
		OnMouseDown(nil).
		OnMouseUp(nil).
		OnMouseMove(nil).
		OnMouseEnter(nil).
		OnMouseLeave(nil).
		OnKeyDown(nil).
		OnKeyUp(nil).
		OnKey("a", nil).
		OnKey("ctrl+s", nil).
		OnFocus(nil).
		OnBlur(nil).
		OnWheelEvent(nil)

	host := domtest.NewStandaloneHost(doc, nil, unexpectedListener{t: t})
	internaldom.BindHost(doc, host)
	for _, ev := range typedEvents() {
		box.DispatchEvent(ev)
	}
	box.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: 'a', Text: "a"}))
	box.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: 's', Mod: key.ModCtrl}))
	host.Scope = nil

	box.OnClick(func(e *event.MouseEvent) { clicked++ }).
		OnPress(func() { pressed++ }).
		OnMouseDown(func(e *event.MouseEvent) { mouseDown++ }).
		OnMouseUp(func(e *event.MouseEvent) { mouseUp++ }).
		OnMouseMove(func(e *event.MouseEvent) { mouseMove++ }).
		OnMouseEnter(func(e *event.MouseEvent) { mouseEnter++ }).
		OnMouseLeave(func(e *event.MouseEvent) { mouseLeave++ }).
		OnKeyDown(func(e *event.KeyEvent) { keyDown++ }).
		OnKeyUp(func(e *event.KeyEvent) { keyUp++ }).
		OnKey("a", func(e *event.KeyEvent) { letterA++ }).
		OnKey("ctrl+s", func(e *event.KeyEvent) { keyCombo++ }).
		OnFocus(func(e *event.FocusEvent) { focused++ }).
		OnBlur(func(e *event.FocusEvent) { blurred++ }).
		OnWheelEvent(func(e *event.WheelEvent) { wheeled++ })

	box.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	box.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonRight, 0))
	box.DispatchEvent(event.NewMouseEvent(event.EventMouseDown, geom.Point{}, event.ButtonLeft, 0))
	box.DispatchEvent(event.NewMouseEvent(event.EventMouseUp, geom.Point{}, event.ButtonLeft, 0))
	box.DispatchEvent(event.NewMouseEvent(event.EventMouseMove, geom.Point{}, event.ButtonNone, 0))
	box.DispatchEvent(event.NewMouseEvent(event.EventMouseEnter, geom.Point{}, event.ButtonNone, 0))
	box.DispatchEvent(event.NewMouseEvent(event.EventMouseLeave, geom.Point{}, event.ButtonNone, 0))
	box.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: 'a', Text: "a"}))
	box.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: 's', Mod: key.ModCtrl}))
	box.DispatchEvent(event.NewKeyEvent(event.EventKeyUp, key.Key{Code: 'a'}))
	box.DispatchEvent(event.NewFocusEvent(event.EventFocus, nil))
	box.DispatchEvent(event.NewFocusEvent(event.EventBlur, nil))
	box.DispatchEvent(event.NewWheelEvent(geom.Point{}, 0, 1, 0))

	if clicked != 2 || pressed != 1 {
		t.Fatalf("click/press mismatch: clicked=%d pressed=%d", clicked, pressed)
	}
	if mouseDown != 1 || mouseUp != 1 || mouseMove != 1 || mouseEnter != 1 || mouseLeave != 1 {
		t.Fatalf("mouse mismatch: down=%d up=%d move=%d enter=%d leave=%d",
			mouseDown, mouseUp, mouseMove, mouseEnter, mouseLeave)
	}
	if keyDown != 2 || keyUp != 1 || letterA != 1 || keyCombo != 1 {
		t.Fatalf("key mismatch: down=%d up=%d press=%d combo=%d",
			keyDown, keyUp, letterA, keyCombo)
	}
	if focused != 1 || blurred != 1 || wheeled != 1 {
		t.Fatalf("focus/blur/wheel mismatch: focused=%d blurred=%d wheeled=%d",
			focused, blurred, wheeled)
	}

	// Button keyboard activation fires OnPress.
	btnPressed := 0
	btn := element.Button("OK").OnPress(func() { btnPressed++ })
	btn.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyEnter}))
	if btnPressed != 0 {
		t.Fatal("untrusted Enter activated the button")
	}
	internaldom.Fire(btn, event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyEnter}))
	if btnPressed != 1 {
		t.Fatalf("button Enter should fire OnPress, got %d", btnPressed)
	}
}

func TestControlParity_InputTextAreaCheckboxOnChange(t *testing.T) {
	t.Run("InputElement", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
		defer env.Close()

		var changes []string
		inp := element.Input("init").WithID("inp").OnChange(func(val string) {
			changes = append(changes, val)
		})
		env.Mount(element.Box(inp))
		env.Flush()

		if inp.Text() != "init" {
			t.Fatalf("Text() = %q, want %q", inp.Text(), "init")
		}

		// Programmatic SetValue must NOT fire OnChange.
		inp.SetValue("prog")
		if inp.Text() != "prog" {
			t.Fatalf("Text() after SetValue = %q, want %q", inp.Text(), "prog")
		}
		if len(changes) != 0 {
			t.Fatalf("SetValue must not fire OnChange, got %v", changes)
		}

		// User typing must fire OnChange.
		env.Type("!")
		env.Flush()
		if inp.Text() != "prog!" {
			t.Fatalf("Text() after Type = %q, want %q", inp.Text(), "prog!")
		}
		if len(changes) != 1 || changes[0] != "prog!" {
			t.Fatalf("expected OnChange [\"prog!\"], got %v", changes)
		}
	})

	t.Run("TextAreaElement", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
		defer env.Close()

		var changes []string
		txa := element.TextArea("hi").WithID("txa").OnChange(func(val string) {
			changes = append(changes, val)
		})
		env.Mount(element.Box(txa))
		env.Flush()

		if txa.Text() != "hi" {
			t.Fatalf("Text() = %q, want %q", txa.Text(), "hi")
		}

		// Programmatic SetValue must NOT fire OnChange.
		txa.SetValue("line1")
		if len(changes) != 0 {
			t.Fatalf("SetValue must not fire OnChange, got %v", changes)
		}

		// User newline + typing fires OnChange.
		env.Press("enter")
		env.Type("b")
		env.Flush()
		if txa.Text() != "line1\nb" {
			t.Fatalf("Text() = %q, want %q", txa.Text(), "line1\nb")
		}
		if len(changes) != 2 || changes[1] != "line1\nb" {
			t.Fatalf("expected OnChange on newline & char, got %v", changes)
		}
	})

	t.Run("CheckboxElement", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
		defer env.Close()

		var changes []bool
		cb := element.Checkbox(false).WithID("cb").OnChange(func(checked bool) {
			changes = append(changes, checked)
		})
		env.Mount(element.Box(cb))
		env.Flush()

		// Programmatic SetChecked must NOT fire OnChange.
		cb.SetChecked(true)
		if !cb.Checked() {
			t.Fatal("expected Checked() == true")
		}
		if len(changes) != 0 {
			t.Fatalf("SetChecked must not fire OnChange, got %v", changes)
		}

		// User toggle (Space) fires OnChange.
		env.Press("space")
		env.Flush()
		if cb.Checked() {
			t.Fatal("expected Checked() == false after Space toggle")
		}
		if len(changes) != 1 || changes[0] != false {
			t.Fatalf("expected OnChange [false], got %v", changes)
		}
	})
}

func TestDisableable_SetDisabled_MarksStyleDirtyAndEvaluatesPseudo(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 60, Height: 20})
	defer env.Close()

	cBase := style.Hex("#111111")
	cDis := style.Hex("#999999")
	st := style.S().Background(cBase).Disabled(style.S().Background(cDis))

	btn := element.Button("B").Style(st)
	cb := element.Checkbox(false).Style(st)
	r := element.Radio("a").Style(st)
	rg := element.RadioGroup(r).Style(st)
	opt := element.Option("O", "o").Style(st)
	sel := element.Select(opt).Style(st)
	inp := element.Input("").Style(st)
	txa := element.TextArea("").Style(st)

	root := element.Box(btn, cb, rg, sel, inp, txa)
	env.Mount(root)
	env.Flush()

	controls := []struct {
		name string
		el   element.Element
		dis  interface {
			SetDisabled(bool)
			IsDisabled() bool
		}
	}{
		{"Button", btn, btn},
		{"Checkbox", cb, cb},
		{"Radio", r, r},
		{"RadioGroup", rg, rg},
		{"Select", sel, sel},
		{"Input", inp, inp},
		{"TextArea", txa, txa},
	}

	for _, c := range controls {
		if ro := env.RenderObject(c.el); tuicore.ComputedStyle(ro).Background != cBase {
			t.Fatalf("%s initial Background = %v, want %v", c.name, tuicore.ComputedStyle(ro).Background, cBase)
		}
		c.dis.SetDisabled(true)
	}
	opt.SetDisabled(true)
	if !opt.IsDisabled() {
		t.Fatal("OptionElement should be disabled")
	}

	env.Flush()
	for _, c := range controls {
		if ro := env.RenderObject(c.el); tuicore.ComputedStyle(ro).Background != cDis {
			t.Fatalf("%s disabled Background = %v, want %v", c.name, tuicore.ComputedStyle(ro).Background, cDis)
		}
		c.dis.SetDisabled(false)
	}

	env.Flush()
	for _, c := range controls {
		if ro := env.RenderObject(c.el); tuicore.ComputedStyle(ro).Background != cBase {
			t.Fatalf("%s re-enabled Background = %v, want %v", c.name, tuicore.ComputedStyle(ro).Background, cBase)
		}
	}
}

func TestElementSetText(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 4})
	defer env.Close()

	box := element.Box("initial")
	env.Mount(box)
	env.Flush()

	firstText := box.FirstChild()
	if got := box.SetText("updated"); got != box {
		t.Fatal("SetText did not return receiver")
	}
	if box.FirstChild() != firstText {
		t.Fatal("expected sole text child to be updated in place")
	}
	env.Flush()
	if got := strings.TrimSpace(env.DumpText()); got != "updated" {
		t.Fatalf("after in-place SetText got %q, want %q", got, "updated")
	}

	box.AppendChild(element.Span("extra"))
	box.SetText("replaced")
	if box.FirstChild() == nil || box.FirstChild() != box.LastChild() {
		t.Fatal("expected mixed children to be replaced by a single text node")
	}
	env.Flush()
	if got := strings.TrimSpace(env.DumpText()); got != "replaced" {
		t.Fatalf("after mixed-child SetText got %q, want %q", got, "replaced")
	}

	if got := box.SetTextf("count: %d", 42); got != box {
		t.Fatal("SetTextf did not return receiver")
	}
	env.Flush()
	if got := strings.TrimSpace(env.DumpText()); got != "count: 42" {
		t.Fatalf("after SetTextf got %q, want %q", got, "count: 42")
	}
}

func TestElementConstructorAcceptsStyles(t *testing.T) {
	base := style.S().
		Width(style.Cells(20)).
		Foreground(style.RGB(200, 200, 200))

	active := style.S().
		Foreground(style.RGB(0, 255, 180)).
		Bold(true)

	box := element.Box(base, active, "hello")
	raw := box.RawStyle()
	if got := raw.WidthOpt().Value(); got != style.Cells(20) {
		t.Fatalf("width = %v, want 20 cells", got)
	}
	if got := raw.ForegroundOpt().Value(); got != style.RGB(0, 255, 180) {
		t.Fatalf("foreground = %v, want override color", got)
	}
	if !raw.BoldOpt().Value() {
		t.Fatal("expected Bold(true) from merged style")
	}
	if box.FirstChild() == nil || box.FirstChild() != box.LastChild() {
		t.Fatal("expected style args not to create extra DOM children")
	}

	sel := element.Select(base, element.Option("Go", "go"))
	if got := sel.RawStyle().WidthOpt().Value(); got != style.Cells(20) {
		t.Fatalf("select width = %v, want 20 cells", got)
	}
}

func TestElementRef(t *testing.T) {
	var (
		box *element.BoxElement
		btn *element.ButtonElement
	)

	root := element.Box(
		element.Box("hello").Ref(&box),
		element.Button("click").Ref(&btn),
	)

	if box == nil || btn == nil {
		t.Fatalf("expected refs to be populated: box=%v btn=%v", box, btn)
	}
	if root.FirstChild() != box || root.LastChild() != btn {
		t.Fatal("expected Ref to preserve returned element in parent tree")
	}

	// Nil destination must be a safe no-op.
	if got := box.Ref(nil); got != box {
		t.Fatal("Ref(nil) did not return receiver")
	}
}

// ---------------------------------------------------------------------------
// intrinsicElement — a test element that forces UA-mandated properties
// ---------------------------------------------------------------------------

// intrinsicElement mimics a replaced element (e.g. <input>) that UA-mandates
// Display:InlineBlock and OverflowX:Clip regardless of what the author sets.
type intrinsicElement struct {
	internaldom.ElementStorage
	rawStyle       style.Style
	intrinsicStyle style.Style
}

func newIntrinsicElement(doc dom.Document) *intrinsicElement {
	e := &intrinsicElement{
		intrinsicStyle: style.S().Display(style.DisplayInlineBlock).OverflowX(style.OverflowClip),
	}
	e.ElementStorage = internaldom.NewElement(doc, "test-input", e)

	return e
}

func (e *intrinsicElement) RawStyle() style.Style       { return e.rawStyle }
func (e *intrinsicElement) DefaultStyle() style.Style   { return style.S() }
func (e *intrinsicElement) IntrinsicStyle() style.Style { return e.intrinsicStyle }
func (e *intrinsicElement) IsDirtyStyle() bool          { return false }

var _ render.CustomObjectProvider = (*intrinsicElement)(nil)

// CreateRenderObject provides a render.Box that the engine will use for this node.
func (e *intrinsicElement) CreateRenderObject() render.Object {
	return render.NewBox(e, e)
}

// ---------------------------------------------------------------------------
// TestIntrinsicStyle_Integration_InlineBlockForced
// ---------------------------------------------------------------------------

// TestIntrinsicStyle_Integration_InlineBlockForced verifies that after the
// full engine style-resolution pass (Sync → Style → Layout), a node whose
// IntrinsicStyle() forces Display:InlineBlock ends up with
// Computed.Display == DisplayInlineBlock even when the author set
// RawStyle Display:Block.
func TestIntrinsicStyle_Integration_InlineBlockForced(t *testing.T) {
	b := headless.New(80, 5)
	eng := term.New(b)
	defer eng.Stop()

	doc := term.NewDocument()
	el := newIntrinsicElement(doc)

	// Author tries to override Display to Block.
	el.rawStyle = style.S().Display(style.DisplayBlock)

	// Mount via a wrapper box so the engine sees it.
	box := doc.CreateElement("box")
	box.AppendChild(el)
	eng.Mount(box)
	eng.Frame()

	ro := eng.RenderObject(el)
	if ro == nil {
		t.Fatal("render object not created for intrinsicElement")
	}

	cs := tuicore.ComputedStyle(ro)
	if cs == nil {
		t.Fatal("computed style is nil after engine frame")
	}

	if cs.Display != style.DisplayInlineBlock {
		t.Errorf("Display = %v, want DisplayInlineBlock (intrinsic must win over author Block)", cs.Display)
	}
	if cs.OverflowX != style.OverflowClip {
		t.Errorf("OverflowX = %v, want OverflowClip (intrinsic must win)", cs.OverflowX)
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
				overlay := element.NewOverlay(doc, host, leaf)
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
