package domtest

import "github.com/masterkeysrd/kite/core/dom"

type lookupMode uint8

const (
	direct lookupMode = iota
	readState
)

func textMatches(node dom.Node, want string) (string, bool) {
	got := node.TextContent()

	return got, got == want
}

func (lookupMode) ID(node dom.Node) (string, bool) {
	if el, ok := node.(dom.Element); ok {
		return el.ID(), true
	}

	return "", false
}

func (lookupMode) Value(node dom.Node) (any, bool) {
	if control, ok := node.(dom.FormControl); ok {
		return control.Value(), true
	}

	return nil, false
}

func (lookup lookupMode) Disabled(node dom.Node) (bool, bool) {
	if control, ok := node.(dom.Disableable); ok {
		return control.IsDisabled(), true
	}
	if lookup == readState {
		if control, ok := node.(dom.DisabledState); ok {
			return control.IsDisabled(), true
		}
	}

	return false, false
}
