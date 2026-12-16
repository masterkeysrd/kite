// Regression tests for the Document ID index — covers a replaced element clearing the registration of the element that took over its ID.
package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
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
	env := termtest.New(t, 40, 5)
	defer env.Close()

	var setFirst func(bool)
	App := kitex.FC("App", func(kitex.NoProps) kitex.Node {
		first, set := kitex.UseState(true)
		setFirst = set
		return term.Box(term.BoxProps{},
			kitex.IfElseFn(first(),
				func() kitex.Node {
					return term.Box(term.BoxProps{ID: "stage"}, kitex.Text("one"))
				},
				func() kitex.Node {
					return term.Span(term.SpanProps{ID: "stage"}, kitex.Text("two"))
				},
			),
		)
	})

	container := element.Box()
	env.Mount(container)
	root := term.CreateRootIn(container)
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
	env := gfxtest.New(t, 200, 100)
	defer env.Close()

	var setFirst func(bool)
	App := kitex.FC("App", func(kitex.NoProps) kitex.Node {
		first, set := kitex.UseState(true)
		setFirst = set
		return gfx.View(gfx.ViewProps{},
			kitex.IfElseFn(first(),
				func() kitex.Node {
					return gfx.View(gfx.ViewProps{ID: "stage"}, kitex.Text("one"))
				},
				func() kitex.Node {
					return gfx.Text(gfx.TextProps{ID: "stage"}, kitex.Text("two"))
				},
			),
		)
	})

	env.Render(App())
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
