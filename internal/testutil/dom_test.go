package testutil

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

type control struct {
	dom.Element
	label string
}

func (c control) ID() string {
	return c.label
}

func (c control) Name() string {
	return "field"
}

func (c control) Value() any {
	return len(c.label)
}

func (c control) TextContent() string {
	return c.label
}

func (c control) IsDisabled() bool {
	return true
}

func (c control) SetDisabled(bool) {}

type wrapper struct{ dom.Node }

func (w wrapper) Unwrap() dom.Node {
	return w.Node
}

type outerControl struct {
	control
	inner dom.Node
}

func (o outerControl) Unwrap() dom.Node {
	return o.inner
}

type readOnly struct{ dom.Node }

func (readOnly) IsDisabled() bool {
	return false
}

var (
	_ dom.FormControl = control{}
	_ dom.Disableable = control{}
	_ dom.Wrapper     = wrapper{}
	_ dom.Wrapper     = outerControl{}
)

func TestLookup(t *testing.T) {
	inner := control{label: "inner"}
	outer := outerControl{control{label: "outermost"}, inner}
	for _, tc := range []struct {
		name   string
		lookup Lookup
		node   dom.Node
		id     string
		ok     bool
	}{
		{"direct", Direct, inner, "inner", true},
		{"wrapper not followed", Direct, wrapper{inner}, "", false},
		{"wrapper fallback", UnwrapFallback, wrapper{inner}, "inner", true},
		{"outer wins", UnwrapFallback, outer, "outermost", true},
		{"unwrap once", UnwrapFallback, wrapper{wrapper{inner}}, "", false},
		{"nil inner", UnwrapFallback, wrapper{}, "", false},
		{"nil node", UnwrapFallback, nil, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := tc.lookup.ID(tc.node); ok != tc.ok || got != tc.id {
				t.Errorf("ID = (%q, %t), want (%q, %t)", got, ok, tc.id, tc.ok)
			}
			var value any
			if tc.ok {
				value = len(tc.id)
			}
			if got, ok := tc.lookup.Value(tc.node); ok != tc.ok || got != value {
				t.Errorf("Value = (%v, %t), want (%v, %t)", got, ok, value, tc.ok)
			}
			if got, ok := tc.lookup.Disabled(tc.node); ok != tc.ok || got != tc.ok {
				t.Errorf("Disabled = (%t, %t), want (%t, %t)", got, ok, tc.ok, tc.ok)
			}
		})
	}
}

func TestReadOnlyDisabled(t *testing.T) {
	if _, ok := Direct.Disabled(readOnly{}); ok {
		t.Error("direct assertion accepted a node without SetDisabled")
	}
	if disabled, ok := UnwrapFallback.Disabled(readOnly{}); !ok || disabled {
		t.Errorf("Disabled = (%t, %t), want (false, true)", disabled, ok)
	}
}

func TestTextMatches(t *testing.T) {
	node := control{label: "hello"}
	for _, want := range []string{"hello", "other"} {
		if got, ok := TextMatches(node, want); got != "hello" || ok != (want == "hello") {
			t.Errorf("TextMatches(%q) = (%q, %t)", want, got, ok)
		}
	}
}
