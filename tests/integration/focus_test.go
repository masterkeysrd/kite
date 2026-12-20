package integration_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	gfx "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	gs "github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	term "github.com/masterkeysrd/kite/term/element"
	ts "github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

type focusFixture struct {
	doc     dom.Document
	play    func(...string)
	flush   func()
	button  func() dom.Element
	row     func(...any) dom.Element
	column  func(...any) dom.Element
	hide    func(dom.Element)
	disable func(dom.Element)
}

func focusPorts(t *testing.T, check func(*testing.T, focusFixture)) {
	t.Helper()
	t.Run("terminal", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{})
		row := ts.S().Display(ts.DisplayFlex).Gap(2).FlexDirection(ts.FlexRow)
		button := ts.S().Width(ts.Cells(10)).Height(ts.Cells(3))
		check(t, focusFixture{
			doc:    env.Document(),
			play:   env.Play,
			flush:  env.Flush,
			button: func() dom.Element { return term.Button("Go").Style(button) },
			row:    func(items ...any) dom.Element { return term.Box(items...).Style(row) },
			column: func(items ...any) dom.Element {
				return term.Box(items...).Style(row.FlexDirection(ts.FlexColumn))
			},
			hide: func(el dom.Element) {
				el.(*term.BoxElement).Style(ts.S().Display(ts.DisplayNone))
			},
			disable: func(el dom.Element) { el.(*term.ButtonElement).SetDisabled(true) },
		})
	})
	t.Run("gfx", func(t *testing.T) {
		env := gfxtest.New(t, gfxtest.Config{})
		row := gs.S().Display(gs.DisplayFlex).Gap(2).FlexDirection(gs.FlexRow)
		button := gs.S().Width(gs.Px(80)).Height(gs.Px(30))
		check(t, focusFixture{
			doc:    env.Window.Document(),
			play:   env.Play,
			flush:  env.Flush,
			button: func() dom.Element { return gfx.Button("Go").Style(button) },
			row:    func(items ...any) dom.Element { return gfx.Box(items...).Style(row) },
			column: func(items ...any) dom.Element {
				return gfx.Box(items...).Style(row.FlexDirection(gs.FlexColumn))
			},
			hide: func(el dom.Element) {
				el.(*gfx.BoxElement).Style(gs.S().Display(gs.DisplayNone))
			},
			disable: func(el dom.Element) { el.(*gfx.ButtonElement).SetDisabled(true) },
		})
	})
}

func TestHostFocusNavigation(t *testing.T) {
	focusPorts(t, func(t *testing.T, f focusFixture) {
		a, b, c, d := f.button(), f.button(), f.button(), f.button()
		top := f.row(a, b)
		f.doc.Body().AppendChild(f.column(top, f.row(c, d)))
		f.flush()
		a.Focus()
		for _, step := range []struct {
			key  string
			want dom.Element
		}{
			{key: "<Tab>", want: b},
			{key: "<Shift+Tab>", want: a},
			{key: "<Right>", want: b},
			{key: "<Down>", want: d},
			{key: "<Left>", want: c},
			{key: "<Up>", want: a},
			{key: "<Up>", want: a},
		} {
			f.play(step.key)
			if got := f.doc.ActiveElement(); got != step.want {
				t.Fatalf("%s: got %p, want %p", step.key, got, step.want)
			}
		}
		if f.doc.NavigateFocus(dom.DirectionUp) || f.doc.ActiveElement() != a {
			t.Fatal("navigation beyond top edge should leave focus unchanged")
		}

		c.Focus()
		scope := &dom.FocusScope{Root: top, Autofocus: b}
		f.doc.PushScope(scope)
		if f.doc.ActiveScope() != scope || f.doc.ActiveElement() != b {
			t.Fatal("scope did not focus b")
		}
		f.play("<Tab>")
		if f.doc.ActiveElement() != a || !f.doc.FocusPrev() || f.doc.ActiveElement() != b {
			t.Fatal("scope did not wrap in both directions")
		}
		f.doc.PopScope()
		if f.doc.ActiveElement() != c {
			t.Fatal("pop did not restore c")
		}
	})
}

func TestHostFocusEligibility(t *testing.T) {
	focusPorts(t, func(t *testing.T, f focusFixture) {
		a, disabled, nested := f.button(), f.button(), f.button()
		hidden := f.row(nested)
		hidden.SetTabIndex(0)
		f.hide(hidden)
		f.disable(disabled)
		root := f.row(a, disabled, hidden)
		f.doc.Body().AppendChild(root)
		f.flush()
		a.Focus()
		detached := f.button()
		root.AppendChild(detached)
		root.RemoveChild(detached)
		if f.doc.ActiveElement() != a {
			t.Fatal("setup did not focus a")
		}

		for _, typ := range []event.EventType{
			event.EventBlur, event.EventFocusOut, event.EventFocus, event.EventFocusIn,
		} {
			defer f.doc.AddEventListener(typ, func(e event.Event) {
				t.Errorf("unexpected %s", e.Type())
			}, event.Capture()).Cancel()
		}
		for _, el := range []dom.Element{hidden, disabled, detached, nested} {
			el.Focus()
			if f.doc.ActiveElement() != a {
				t.Fatalf("ineligible %T captured focus", el)
			}
			el.Blur()
			if f.doc.ActiveElement() != a {
				t.Fatal("inactive blur cleared focus")
			}
		}
	})
}

func TestHostFocusTransition(t *testing.T) {
	focusPorts(t, func(t *testing.T, f focusFixture) {
		a, control := f.button(), f.button()
		control.SetTabIndex(-1)
		private := f.row()
		internaldom.AttachUARoot(control, private)
		f.doc.Body().AppendChild(f.row(a, control))
		f.flush()
		a.Focus()
		if !f.doc.FocusNext() || f.doc.ActiveElement() != a {
			t.Fatal("Tab visited a negative tab index")
		}
		want := []event.EventType{
			event.EventBlur, event.EventFocusOut, event.EventFocus, event.EventFocusIn,
		}
		var got []event.EventType
		for _, typ := range want {
			defer f.doc.AddEventListener(typ, func(e event.Event) {
				got = append(got, e.Type())
				expected := control
				if e.Type() == event.EventBlur || e.Type() == event.EventFocusOut {
					expected = f.doc.Body()
					if f.doc.IsElementFocused(a) || f.doc.IsElementFocused(control) {
						t.Errorf("unexpected focus during %s", e.Type())
					}
				}
				if !f.doc.IsElementActive(expected) || f.doc.ActiveElement() != expected {
					t.Errorf("wrong active element during %s", e.Type())
				}
			}, event.Capture()).Cancel()
		}
		private.Focus()
		if !f.doc.IsElementFocused(control) || f.doc.IsElementFocused(private) {
			t.Fatal("private focus must belong to the visible control")
		}
		if !slices.Equal(got, want) || f.doc.ActiveElement() != control {
			t.Fatalf("private focus: events %v, active %T", got, f.doc.ActiveElement())
		}
	})
}

func watchFocus(t *testing.T, doc dom.Document, target dom.Element) func(...event.EventType) {
	t.Helper()
	var got []event.EventType
	for _, typ := range []event.EventType{
		event.EventFocus, event.EventFocusIn, event.EventBlur, event.EventFocusOut,
	} {
		sub := doc.AddEventListener(typ, func(e event.Event) {
			got = append(got, e.Type())
			fe, ok := e.(*event.FocusEvent)
			if !ok || e.Target() != target || fe.RelatedTarget != nil {
				t.Errorf("%s: expected only %T as target and no related target", e.Type(), target)
			}
		}, event.Capture())
		t.Cleanup(sub.Cancel)
	}

	return func(want ...event.EventType) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Fatalf("focus events = %v, want %v", got, want)
		}
		got = nil
	}
}

func TestHostFocusBodyFallback(t *testing.T) {
	focusPorts(t, func(t *testing.T, f focusFixture) {
		button := f.button()
		body := f.doc.Body()
		body.AppendChild(button)
		f.flush()
		button.Blur()
		check := watchFocus(t, f.doc, button)
		if f.doc.ActiveElement() != body || f.doc.IsElementFocused(f.doc.Body()) {
			t.Fatal("expected unfocused body fallback")
		}
		button.Focus()
		check(event.EventFocus, event.EventFocusIn)
		button.Blur()
		check(event.EventBlur, event.EventFocusOut)
		if f.doc.ActiveElement() != body || !f.doc.IsElementActive(body) {
			t.Fatal("expected body after blur")
		}
	})
}

func TestMountedInputBodyFocus(t *testing.T) {
	env := termtest.New(t, termtest.Config{})
	doc := env.Document()
	input := term.NewInput(doc, "text")
	check := watchFocus(t, doc, input)
	env.Mount(input)
	assertFocus := func(want bool) {
		t.Helper()
		if doc.Body() != input || env.ActiveElement() != input || !doc.IsElementActive(input) {
			t.Fatal("mounted input must remain the active element")
		}
		if doc.IsElementFocused(input) != want || env.HasFocus(input) != want {
			t.Fatalf("expected real focus = %t", want)
		}
	}
	assertFocus(false)
	check()
	env.RenderFrame()
	assertFocus(true)
	check(event.EventFocus, event.EventFocusIn)
	input.Blur()
	assertFocus(false)
	check(event.EventBlur, event.EventFocusOut)
	input.Blur()
	check()
	input.Focus()
	assertFocus(true)
	check(event.EventFocus, event.EventFocusIn)
}

func TestHostFocusLeaving(t *testing.T) {
	focusPorts(t, func(t *testing.T, f focusFixture) {
		button := f.button()
		subtree := f.row(button)
		ancestor := f.row(subtree)
		ancestor.SetTabIndex(0)
		root := f.row(ancestor)
		f.doc.Body().AppendChild(root)
		f.flush()
		button.Focus()
		if f.doc.ActiveElement() != button {
			t.Fatal("button not focused before removal")
		}
		button.AddEventListener(event.EventBlur, func(event.Event) {
			if !button.IsConnected() || f.doc.ActiveElement() != f.doc.Body() {
				t.Error("blur must precede ancestor focus and unlinking")
			}
		})
		ancestor.RemoveChild(subtree)
		if f.doc.IsElementFocused(button) || !f.doc.IsElementFocused(ancestor) {
			t.Fatal("detached button retained focus instead of its ancestor")
		}
		if f.doc.ActiveElement() != ancestor {
			t.Fatal("expected nearest focusable ancestor")
		}
		f.doc.Body().RemoveChild(root)
		if f.doc.ActiveElement() != f.doc.Body() || f.doc.IsElementFocused(f.doc.Body()) {
			t.Fatal("focus retained after removing root")
		}

		parent, child := f.button(), f.button()
		parent.AppendChild(child)
		f.doc.Body().AppendChild(parent)
		f.flush()
		child.Focus()
		if f.doc.ActiveElement() != child {
			t.Fatal("child not focused before removal")
		}
		f.disable(parent)
		parent.RemoveChild(child)
		if f.doc.ActiveElement() != f.doc.Body() || f.doc.IsElementFocused(f.doc.Body()) {
			t.Fatal("rejected fallback left stale focus")
		}
	})
}
