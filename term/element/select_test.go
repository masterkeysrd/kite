package element_test

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestSelect_OpenDropdown(t *testing.T) {
	doc := term.NewDocument()
	host := domtest.NewStandaloneHost(doc, nil, nil)
	host.Popovers = engine.NewPopoverManager(engine.PopoverConfig{})
	host.BindFocus()

	s := element.NewSelect(doc,
		element.Option("Option 1", "opt1"),
		element.Option("Option 2", "opt2"),
	)
	doc.AppendChild(s)

	if s.Value() != "" {
		t.Errorf("expected empty value, got %q", s.Value())
	}

	// Trigger open via UA button click
	uaRoot := internaldom.UARoot(s)
	if uaRoot == nil {
		t.Fatal("expected UA root")
	}
	btn, ok := uaRoot.FirstChild().(*element.ButtonElement)
	if !ok {
		t.Fatalf("expected UA root child to be ButtonElement, got %T", uaRoot.FirstChild())
	}

	btn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))

	// Verify overlay is added to document
	foundOverlay := false
	for range internaldom.TopLayer(doc) {
		foundOverlay = true
		break
	}
	if !foundOverlay {
		t.Error("expected overlay to be shown")
	}

	// Verify focus scope is pushed
	if scope := doc.ActiveScope(); scope == nil || scope.Root == nil {
		t.Error("expected active scope root to be set")
	}
}

func TestSelect_KeyboardSelection(t *testing.T) {
	doc := term.NewDocument()
	host := domtest.NewStandaloneHost(doc, nil, nil)
	host.Popovers = engine.NewPopoverManager(engine.PopoverConfig{})
	fm := host.BindFocus()

	s := element.NewSelect(doc,
		element.Option("Option 1", "opt1"),
		element.Option("Option 2", "opt2"),
	)
	doc.AppendChild(s)

	// Focus select and press down to open
	fm.SetFocus(s, focus.ReasonKeyboard)
	s.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyDown}))

	// NewSelect calls fm.PushScope which should have updated focus to autofocus
	current := doc.ActiveElement()
	if current == s {
		scope := doc.ActiveScope()
		if scope == nil || scope.Autofocus == nil {
			t.Fatal("expected active scope with autofocus")
		}
		fm.SetFocus(scope.Autofocus, focus.ReasonProgrammatic)
	}

	// Focus should be on the first button in the overlay
	current = doc.ActiveElement()
	if current == nil {
		t.Fatal("expected focused element")
	}

	t.Logf("Focused node type: %T", current)
	btn, ok := current.(*element.ButtonElement)
	if !ok {
		t.Fatalf("expected focused ButtonElement, got %T", current)
	}
	t.Logf("Button data: %v", btn.TextContent())

	// Press Enter on the focused button
	click := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
	btn.DispatchEvent(click)

	if s.Value() != "opt1" {
		t.Errorf("expected value opt1, got %q", s.Value())
	}
}

func TestSelect_PlaceholderOption(t *testing.T) {
	doc := term.NewDocument()
	s := element.NewSelect(doc,
		element.Option("Choose a language...", ""),
		element.Option("Go", "go"),
	)
	doc.AppendChild(s)

	uaRoot := internaldom.UARoot(s)
	if uaRoot == nil {
		t.Fatal("expected UA root")
	}
	btn, ok := uaRoot.FirstChild().(*element.ButtonElement)
	if !ok {
		t.Fatalf("expected UA root child to be ButtonElement, got %T", uaRoot.FirstChild())
	}

	// Because value is "", and we have an option with value "", the button text should match the option's text:
	if txt := btn.TextContent(); txt != "Choose a language...▼" {
		t.Errorf("expected button text to be 'Choose a language...▼', got %q", txt)
	}

	// If we set the value to "go", it should update to "Go▼"
	s.SetValue("go")
	if txt := btn.TextContent(); txt != "Go▼" {
		t.Errorf("expected button text to be 'Go▼', got %q", txt)
	}
}

func TestSelect_LayoutWidth(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	// Case 1: Select with explicit width.
	// The internal button should stretch to match this width.
	s1 := element.Select(
		element.Option("Option 1", "1"),
	).WithID("select-fixed").Style(style.S().Width(style.Cells(25)))

	env.Mount(s1)
	env.Flush()

	sel1 := env.GetNodeByID("select-fixed").(*element.SelectElement)
	ro1 := env.RenderObject(sel1)
	if ro1 == nil {
		t.Fatal("expected render object for select-fixed")
	}

	if w := ro1.Fragment().Size.Width; w != 25 {
		t.Errorf("expected select width 25, got %d", w)
	}

	// Internal button should be 21 (25 - 4 for border + padding).
	btn1 := findUAButton(sel1)
	if btn1 == nil {
		t.Fatal("could not find internal button for select-fixed")
	}
	if w := env.RenderObject(btn1).Fragment().Size.Width; w != 21 {
		t.Errorf("expected internal button width 21, got %d", w)
	}

	// Case 2: Select with Auto width (default).
	// It should shrink/grow to fit the internal button's content.
	s2 := element.Select(
		element.Option("A very long option name that should make it grow", "1"),
	).WithID("select-auto")

	env.Mount(s2)
	env.Flush()

	sel2 := env.GetNodeByID("select-auto").(*element.SelectElement)
	ro2 := env.RenderObject(sel2)

	w2 := ro2.Fragment().Size.Width
	t.Logf("Auto Select width: %d", w2)
	if w2 < 15 {
		t.Errorf("expected auto select width to be at least 15, got %d", w2)
	}

	btn2 := findUAButton(sel2)
	if btn2Width := env.RenderObject(btn2).Fragment().Size.Width; btn2Width != w2-4 {
		t.Errorf("expected internal button width %d to match host content width %d, got %d", w2-4, w2-4, btn2Width)
	}

	// Case 3: Narrow host.
	// The internal button should be constrained to the host width.
	s3 := element.Select().Style(style.S().Width(style.Cells(10)))
	env.Mount(s3)
	env.Flush()

	if w := env.RenderObject(s3).Fragment().Size.Width; w != 10 {
		t.Errorf("expected select width 10, got %d", w)
	}
	btn3 := findUAButton(s3)
	if w := env.RenderObject(btn3).Fragment().Size.Width; w != 6 {
		t.Errorf("expected internal button width 6, got %d", w)
	}
}

func TestSelect_LayoutHeight(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	// Select inside a tall flex container.
	// It should NOT stretch to fill the height unless explicitly told to.
	s := element.Select(
		element.Option("Option 1", "1"),
	).WithID("select")

	container := element.Box(s).Style(style.S().Display(style.DisplayFlex).AlignItems(style.AlignStretch).Height(style.Cells(20)))

	env.Mount(container)
	env.Flush()

	sel := env.GetNodeByID("select").(*element.SelectElement)
	ro := env.RenderObject(sel)

	if h := ro.Fragment().Size.Height; h > 5 {
		t.Errorf("expected select to maintain natural height, got %d", h)
	}

	btn := findUAButton(sel)
	if h := env.RenderObject(btn).Fragment().Size.Height; h > 5 {
		t.Errorf("expected internal button to maintain natural height, got %d", h)
	}
}

func TestSelect_KeyboardNavigation(t *testing.T) {
	t.Skip("Skipping until we implement proper focus management for select dropdowns")
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	s := element.Select(
		element.Option("Option 1", "opt1"),
		element.Option("Option 2", "opt2"),
		element.Option("Option 3", "opt3"),
	).WithID("select")

	env.Mount(s)
	env.Flush()

	// 1. Press Down on closed select -> opens and focuses Option 1
	doc := env.App.Document()
	s.Focus()
	env.Flush()

	env.SendKey(key.Key{Code: key.KeyDown})
	env.Flush()

	current := doc.ActiveElement()
	if current == nil {
		t.Fatal("expected focused element")
	}

	// The select element remains focused because the overlay is just a child of the document
	// but doc.ActiveElement() should return the focused node in the active scope.
	// Wait, if PushScope happened, the focus manager's current node should have changed.

	t.Logf("Focused node type: %T", current)

	btn1, ok := current.(*element.ButtonElement)
	if !ok {
		t.Fatalf("expected focused ButtonElement, got %T", current)
	}
	if btn1.TextContent() != " Option 1" {
		t.Errorf("expected focused Option 1, got %q", btn1.TextContent())
	}

	// 2. Press Down again -> focuses Option 2
	env.SendKey(key.Key{Code: key.KeyDown})
	env.Flush()
	current = doc.ActiveElement()
	if current.(*element.ButtonElement).TextContent() != " Option 2" {
		t.Errorf("expected focused Option 2, got %q", current.(*element.ButtonElement).TextContent())
	}

	// 3. Press Up -> focuses Option 1
	env.SendKey(key.Key{Code: key.KeyUp})
	env.Flush()
	current = doc.ActiveElement()
	if current.(*element.ButtonElement).TextContent() != " Option 1" {
		t.Errorf("expected focused Option 1, got %q", current.(*element.ButtonElement).TextContent())
	}

	// 4. Press Enter -> selects Option 1 and closes
	env.SendKey(key.Key{Code: key.KeyEnter})
	env.Flush()
	if s.Value() != "opt1" {
		t.Errorf("expected value opt1, got %q", s.Value())
	}
}

func TestSelectOptionRemoval(t *testing.T) {
	s := element.Select()
	first := element.Option("First", "a")
	second := element.Option("Second", "b")
	s.AppendChild(first)
	s.AppendChild(second)
	s.SetValue("a")
	button := findUAButton(s)
	if button == nil || !strings.Contains(button.TextContent(), "First") {
		t.Fatal("selected option missing from trigger")
	}
	if first.ReplaceWith() != first || s.FirstChild() != second || second.Parent() != s {
		t.Fatal("wrong option removed")
	}
	if strings.Contains(button.TextContent(), "First") {
		t.Error("select retained the removed option")
	}
	s.SetValue("b")
	if !strings.Contains(button.TextContent(), "Second") {
		t.Error("select lost the remaining option")
	}
}

func findUAButton(el element.Element) *element.ButtonElement {
	uaRoot := internaldom.UARoot(el)
	if uaRoot == nil {
		return nil
	}
	for child := range uaRoot.ChildNodes() {
		if b, ok := child.(*element.ButtonElement); ok {
			return b
		}
	}
	return nil
}

func TestSelect_UserChoiceFiresInputBeforeChange(t *testing.T) {
	doc := term.NewDocument()
	host := domtest.NewStandaloneHost(doc, nil, nil)
	host.Popovers = engine.NewPopoverManager(engine.PopoverConfig{})
	fm := host.BindFocus()
	s := element.NewSelect(doc,
		element.Option("Option 1", "opt1"),
		element.Option("Option 2", "opt2"),
	)
	doc.AppendChild(s)
	var order []event.EventType
	for _, typ := range []event.EventType{event.EventInput, event.EventChange} {
		s.AddEventListener(typ, func(e event.Event) { order = append(order, e.Type()) })
	}

	fm.SetFocus(s, focus.ReasonKeyboard)
	s.DispatchEvent(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyDown}))
	if scope := doc.ActiveScope(); scope != nil && scope.Autofocus != nil {
		fm.SetFocus(scope.Autofocus, focus.ReasonProgrammatic)
	}
	btn, ok := doc.ActiveElement().(*element.ButtonElement)
	if !ok {
		t.Fatalf("focused %T, want the first option button", doc.ActiveElement())
	}
	btn.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))

	want := []event.EventType{event.EventInput, event.EventChange}
	if len(order) != 2 || order[0] != want[0] || order[1] != want[1] {
		t.Fatalf("events = %v, want %v", order, want)
	}

	order = nil
	s.SetValue("opt2")
	if len(order) != 1 || order[0] != event.EventChange {
		t.Errorf("SetValue events = %v, want only change", order)
	}
}
