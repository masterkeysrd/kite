package ui

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/term/host"
	"github.com/masterkeysrd/kite/internal/vdom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
)

// CreateRoot renders into container without replacing it. The engine owns a
// root on its body until Stop. Callers unmount roots on their own elements.
// A nil container yields an inert root.
func CreateRoot(container dom.Element) *kitex.Root {
	cfg := vdom.Config{Text: textFactory{}}
	root := kitex.CreateRoot(vdom.NewHost(container, cfg), container)
	if container != nil {
		doc := container.OwnerDocument()
		if doc != nil && doc.Body() == container {
			if proxy, ok := dom.HostAs[*host.TerminalProxy](doc); ok {
				proxy.OnStop(root.Unmount)
			}
		}
	}
	return root
}

// textFactory preserves the concrete node exposed to terminal DOM traversals.
type textFactory struct{}

var _ vdom.TextFactory = textFactory{}

// NewText creates a terminal text wrapper on the document loop.
func (textFactory) NewText(doc dom.Document, data string) dom.TextNode {
	return element.NewText(doc, data)
}

// ClearAllSubscriptions releases Kitex listeners on n and its descendants.
func ClearAllSubscriptions(n dom.Node) { vdom.ClearAllSubscriptions(n) }
