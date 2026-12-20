package dom

import "github.com/masterkeysrd/kite/core/dom"

type fragment struct{ parentNode }

var _ dom.DocumentFragment = (*fragment)(nil)

// CreateDocumentFragment returns an empty detached group owned by d.
func (d *Document) CreateDocumentFragment() dom.DocumentFragment {
	d.assertMutable()
	f := &fragment{}
	f.serial = creationOrder.Add(1)
	f.ownerDocument = d
	f.self = f
	f.name = "#document-fragment"
	f.kind = dom.KindDocumentFragment

	return f
}

func (f *fragment) asBase() *BaseNode { return &f.BaseNode }

// GetElementByID searches public descendants in tree order.
func (f *fragment) GetElementByID(id string) dom.Element {
	f.assertInTask()
	if id == "" {
		return nil
	}

	return f.find(func(el dom.Element) bool { return el.ID() == id })
}
