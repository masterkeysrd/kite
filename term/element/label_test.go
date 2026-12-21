package element_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestLabelWrappingCheckbox(t *testing.T) {
	for _, display := range []string{"inline", "flex"} {
		t.Run(display, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 40, Height: 8})
			cb := element.Checkbox(false)
			lbl := element.Label(cb, " Send release notes")
			if display == "flex" {
				lbl.Style(style.S().Display(style.DisplayFlex).FlexDirection(style.FlexRow))
			}
			env.Mount(element.Box(lbl))
			env.Flush()
			line, _, _ := strings.Cut(env.DumpText(), "\n")
			x, glyph := strings.Index(line, "Send"), strings.Index(line, "[ ]")
			if x < 0 || glyph < 0 {
				t.Fatalf("missing caption or checkbox: %q", line)
			}
			spy := domtest.SpyEvents(t, cb, event.EventClick)
			env.Click(x, 0)
			env.Flush()
			domtest.Expect(t, cb).ToBeChecked(true)
			env.Click(glyph+1, 0)
			env.Flush()
			domtest.Expect(t, cb).ToBeChecked(false)
			spy.AssertFiredCount(2)
			env.DragAndDrop(x, 0, x+2, 0)
			env.Flush()
			if env.Document().Selection().RangeCount() != 0 {
				t.Fatal("label drag started selection")
			}
		})
	}
}

func TestLabelExplicitControls(t *testing.T) {
	for _, ctrl := range []element.Element{element.Checkbox(false), element.Radio("one"), element.Input(""), element.TextArea(""), element.Button("Apply"), element.Select(element.Option("One", "one"))} {
		t.Run(ctrl.TagName(), func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
			ctrl.SetID("control")
			var mounted = ctrl
			if _, ok := ctrl.(*element.RadioElement); ok {
				mounted = element.RadioGroup(ctrl)
			}
			lbl := element.Label("Activate").For("control")
			env.Mount(element.Box(element.Box(lbl), element.Input("initial"), mounted))
			env.Flush()
			if lbl.Control() != ctrl {
				t.Fatal("explicit association missing")
			}
			spy := domtest.SpyEvents(t, ctrl, event.EventClick)
			env.Click(1, 0)
			env.Flush()
			if _, ok := ctrl.(*element.SelectElement); ok {
				if len(slices.Collect(internaldom.TopLayer(env.Document()))) != 1 {
					t.Fatal("select did not open")
				}
			} else if !env.Document().IsElementFocused(ctrl) {
				t.Fatal("control did not receive focus")
			}
			switch ctrl.(type) {
			case *element.RadioElement, *element.CheckboxElement:
				domtest.Expect(t, ctrl).ToBeChecked(true)
				spy.AssertFiredCount(1)
			case *element.InputElement, *element.TextAreaElement:
				spy.AssertFiredCount(0)
			default:
				spy.AssertFiredCount(1)
			}
		})
	}
}

func TestLabelDisabledControls(t *testing.T) {
	radio := element.Radio("one")
	for _, tc := range []struct {
		name          string
		ctrl, mounted element.Element
	}{
		{"checkbox", element.Checkbox(false).Disabled(true), nil}, {"button", element.Button("Apply").Disabled(true), nil}, {"radio", element.Radio("one").Disabled(true), nil}, {"radio group", radio, element.RadioGroup(radio).Disabled(true)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
			tc.ctrl.SetID("control")
			if tc.mounted == nil {
				tc.mounted = tc.ctrl
			}
			env.Mount(element.Box(element.Box(element.Label("Activate").For("control")), element.Input("initial"), tc.mounted))
			env.Flush()
			spy := domtest.SpyEvents(t, tc.ctrl, event.EventClick)
			env.Click(1, 0)
			env.DragAndDrop(1, 0, 3, 0)
			env.Flush()
			spy.AssertFiredCount(0)
			doc := env.Document()
			if doc.IsElementFocused(tc.ctrl) || doc.Selection().RangeCount() != 0 {
				t.Fatal("disabled label focused control or selected text")
			}
		})
	}
}

func TestLabelInteractiveDescendant(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	btn := element.Button(element.Span("Apply"))
	cb := element.Checkbox(false).WithID("other")
	lbl := element.Label(element.Span(btn), cb).For("other")
	env.Mount(element.Box(lbl))
	env.Flush()
	spy := domtest.SpyEvents(t, btn, event.EventClick)
	env.Click(3, 1)
	env.Flush()
	spy.AssertFiredCount(1)
	domtest.Expect(t, cb).ToBeChecked(false)
	for _, id := range []string{"missing", "not-control"} {
		lbl.SetID("not-control")
		lbl.SetFor(id)
		if lbl.Control() != nil {
			t.Fatalf("unexpected association for %q", id)
		}
	}
	lbl.SetFor("")
	if lbl.Control() != btn {
		t.Fatal("implicit label did not pick first nested control")
	}
}
