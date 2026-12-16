// Regression tests for the Document ID index — covers a replaced element clearing the registration of the element that took over its ID.
package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
	termui "github.com/masterkeysrd/kite/term/ui"
)

func TestDocumentIDIndex_ImperativeReplaceKeepsNewElement(t *testing.T) {
	doc := dom.NewDocument()
	root := doc.CreateElement("div", nil)
	doc.AppendChild(root)

	oldEl := doc.CreateElement("span", nil)
	oldEl.SetID("stage")
	root.AppendChild(oldEl)

	newEl := doc.CreateElement("p", nil)
	newEl.SetID("stage")
	root.AppendChild(newEl)
	root.RemoveChild(oldEl)

	if got := doc.GetElementByID("stage"); got != newEl {
		t.Fatalf("GetElementByID after replace = %v, want new element", got)
	}

	root.RemoveChild(newEl)
	if got := doc.GetElementByID("stage"); got != nil {
		t.Fatalf("GetElementByID after removing owner = %v, want nil", got)
	}
}

func TestDocumentIDIndex_SetIDOnReplacedElementKeepsNewElement(t *testing.T) {
	doc := dom.NewDocument()
	root := doc.CreateElement("div", nil)
	doc.AppendChild(root)

	oldEl := doc.CreateElement("span", nil)
	oldEl.SetID("stage")
	root.AppendChild(oldEl)

	newEl := doc.CreateElement("p", nil)
	root.AppendChild(newEl)
	newEl.SetID("stage")

	oldEl.SetID("renamed")
	if got := doc.GetElementByID("stage"); got != newEl {
		t.Fatalf("GetElementByID after renaming old = %v, want new element", got)
	}
	if got := doc.GetElementByID("renamed"); got != oldEl {
		t.Fatalf("GetElementByID(renamed) = %v, want old element", got)
	}

	oldEl.SetID("")
	if got := doc.GetElementByID("stage"); got != newEl {
		t.Fatalf("GetElementByID after clearing old id = %v, want new element", got)
	}
}

func TestKitexIfElseFnSameIDKeepsNewElement_Term(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 5})
	defer env.Close()

	var setFirst func(bool)
	App := kitex.FC("App", func(kitex.NoProps) kitex.Node {
		first, set := kitex.UseState(true)
		setFirst = set
		return termui.Box(termui.BoxProps{},
			kitex.IfElseFn(first(),
				func() kitex.Node {
					return termui.Box(termui.BoxProps{ID: "stage"}, kitex.Text("one"))
				},
				func() kitex.Node {
					return termui.Span(termui.SpanProps{ID: "stage"}, kitex.Text("two"))
				},
			),
		)
	})

	container := element.Box()
	env.Mount(container)
	root := termui.CreateRoot(container)
	defer root.Unmount()
	root.Render(App())
	env.Flush()

	setFirst(false)
	env.Flush()

	got := env.Document().GetElementByID("stage")
	if got == nil {
		t.Fatal("GetElementByID(stage) = nil after branch swap")
	}
	if got.TagName() != "span" {
		t.Fatalf("GetElementByID(stage) tag = %q, want span", got.TagName())
	}
	if env.QuerySelector("#stage") == nil {
		t.Fatal("QuerySelector(#stage) = nil after branch swap")
	}
}

func TestKitexIfElseFnSameIDKeepsNewElement_GFX(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 200, Height: 100},
	})
	defer env.Close()

	var setFirst func(bool)
	App := kitex.FC("App", func(kitex.NoProps) kitex.Node {
		first, set := kitex.UseState(true)
		setFirst = set
		return ui.Box(ui.BoxProps{},
			kitex.IfElseFn(first(),
				func() kitex.Node {
					return ui.Box(ui.BoxProps{ID: "stage"}, kitex.Text("one"))
				},
				func() kitex.Node {
					return ui.Text(ui.TextProps{ID: "stage"}, kitex.Text("two"))
				},
			),
		)
	})

	uitest.Mount(t, env, App())
	setFirst(false)
	env.Flush()

	got := env.Window.Document().GetElementByID("stage")
	if got == nil {
		t.Fatal("GetElementByID(stage) = nil after branch swap")
	}
	if want := env.GetNodeByID("stage"); got != want {
		t.Fatalf("GetElementByID(stage) = %v, tree walk found %v", got, want)
	}
}
