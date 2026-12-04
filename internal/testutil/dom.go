package testutil

import "github.com/masterkeysrd/kite/core/dom"

type Lookup uint8

const (
	Direct Lookup = iota
	UnwrapFallback
)

func Trait[T any](node dom.Node, lookup Lookup) (T, bool) {
	value, ok := node.(T)
	if !ok && lookup == UnwrapFallback {
		if wrapper, wrapped := node.(dom.Wrapper); wrapped {
			value, ok = wrapper.Unwrap().(T)
		}
	}
	return value, ok
}

func TextMatches(node dom.Node, want string) (string, bool) {
	got := node.TextContent()
	return got, got == want
}

func (lookup Lookup) ID(node dom.Node) (string, bool) {
	if el, ok := Trait[dom.Element](node, lookup); ok {
		return el.ID(), true
	}
	return "", false
}

func (lookup Lookup) Value(node dom.Node) (any, bool) {
	if control, ok := Trait[dom.FormControl](node, lookup); ok {
		return control.Value(), true
	}
	return nil, false
}

func (lookup Lookup) Disabled(node dom.Node) (bool, bool) {
	if lookup == Direct {
		if control, ok := node.(dom.Disableable); ok {
			return control.IsDisabled(), true
		}
	} else if control, ok := Trait[interface{ IsDisabled() bool }](node, lookup); ok {
		return control.IsDisabled(), true
	}
	return false, false
}
