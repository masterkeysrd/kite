package chrome

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
)

// TitleBarClass is the class of a titlebar's root element. A slot that finds
// an ancestor with this class knows it sits inside a titlebar: [AutoForm] uses
// it to pick the compact button instead of the bar.
const TitleBarClass = "kite-titlebar"

// Window is anything that owns a document the chrome widgets can build
// elements in, such as a window or panel handle.
type Window interface {
	Document() dom.Document
}

type documentWindow struct{ doc dom.Document }

func (w documentWindow) Document() dom.Document { return w.doc }

// InDocument adapts doc to a [Window], for code that has a document but no
// handle.
func InDocument(doc dom.Document) Window { return documentWindow{doc: doc} }

// InTitleBar reports whether el sits inside a titlebar, that is, whether one
// of its ancestors has [TitleBarClass].
func InTitleBar(el dom.Node) bool {
	for n := el; n != nil; n = n.Parent() {
		if e, ok := n.(dom.Element); ok && e.Class() == TitleBarClass {
			return true
		}
	}
	return false
}

func engineOfDoc(doc dom.Document) *engine.Engine {
	if doc == nil {
		return nil
	}
	eng, _ := dom.HostAs[*engine.Engine](doc)
	return eng
}

// envOf builds the environment a renderer needs for elements of doc. Without
// an engine behind the document it falls back to the default theme.
func envOf(doc dom.Document) MenuEnv {
	env := MenuEnv{Document: doc, Theme: theme.Theme{}.Normalized()}
	eng := engineOfDoc(doc)
	if eng == nil {
		return env
	}
	w, h, _ := engine.ViewportSize(eng)
	env.Traits = eng.Traits()
	env.Theme = eng.Theme()
	env.BackdropActive = eng.BackdropActive()
	env.Viewport = geom.Size{Width: w, Height: h}
	return env
}
