package domtest

import "github.com/masterkeysrd/kite/core/dom"

type lookupMode uint8

const (
	direct lookupMode = iota
	unwrapFallback
)

func trait[T any](node dom.Node, lookup lookupMode) (T, bool) {
	value, ok := node.(T)
	if !ok && lookup == unwrapFallback {
		if wrapper, wrapped := node.(dom.Wrapper); wrapped {
			value, ok = wrapper.Unwrap().(T)
		}
	}
	return value, ok
}

func textMatches(node dom.Node, want string) (string, bool) {
	got := node.TextContent()
	return got, got == want
}

func (lookup lookupMode) ID(node dom.Node) (string, bool) {
	if el, ok := trait[dom.Element](node, lookup); ok {
		return el.ID(), true
	}
	return "", false
}

func (lookup lookupMode) Value(node dom.Node) (any, bool) {
	if control, ok := trait[dom.FormControl](node, lookup); ok {
		return control.Value(), true
	}
	return nil, false
}

func (lookup lookupMode) Disabled(node dom.Node) (bool, bool) {
	if control, ok := node.(dom.Disableable); ok {
		return control.IsDisabled(), true
	}
	if lookup == unwrapFallback {
		if control, ok := trait[dom.DisabledState](node, lookup); ok {
			return control.IsDisabled(), true
		}
	}
	return false, false
}
