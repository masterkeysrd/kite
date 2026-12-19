package dom

// LayoutOf returns the geometry provider for n on its document loop, or nil
// when n has no host.
func LayoutOf(n Node) Layout {
	if n == nil {
		return nil
	}

	doc, ok := n.(Document)
	if !ok {
		doc = n.OwnerDocument()
	}
	if doc == nil {
		return nil
	}

	host := doc.Host()
	if host == nil {
		return nil
	}

	return host.Layout()
}

// HostAs returns the document's host as T on the document loop and reports
// whether the host implements T.
func HostAs[T any](doc Document) (T, bool) {
	if doc == nil {
		var zero T
		return zero, false
	}
	h, ok := doc.Host().(T)
	return h, ok
}
