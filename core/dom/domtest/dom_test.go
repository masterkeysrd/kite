package domtest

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

type reports struct {
	testing.TB
	errors, fatals int
}

func (r *reports) Errorf(string, ...any) { r.errors++ }
func (r *reports) Fatalf(string, ...any) { r.fatals++ }

func TestLookup(t *testing.T) {
	inner := control{label: "inner"}
	outer := outerControl{control{label: "outermost"}, inner}
	t.Run("assertion chain", func(t *testing.T) {
		Expect(t, outer).ToHaveID("outermost").ToHaveValue(9)
		Expect(t, wrapper{inner}).ToHaveID("inner").ToHaveValue(5).ToBeDisabled(true)
		r := &reports{TB: t}
		Expect(r, outer).ToHaveID("inner").ToHaveValue(5).ToBeDisabled(false)
		if r.errors != 3 || r.fatals != 0 {
			t.Errorf("errors = %d, fatals = %d; want 3, 0", r.errors, r.fatals)
		}
		Expect(r, nil)
		if r.fatals != 1 {
			t.Errorf("nil node: got %d fatal reports, want 1", r.fatals)
		}
	})
	for _, tc := range []struct {
		name   string
		lookup lookupMode
		node   dom.Node
		id     string
		ok     bool
	}{
		{"direct", direct, inner, "inner", true},
		{"wrapper not followed", direct, wrapper{inner}, "", false},
		{"wrapper fallback", unwrapFallback, wrapper{inner}, "inner", true},
		{"outer wins", unwrapFallback, outer, "outermost", true},
		{"unwrap once", unwrapFallback, wrapper{wrapper{inner}}, "", false},
		{"nil inner", unwrapFallback, wrapper{}, "", false},
		{"nil node", unwrapFallback, nil, "", false},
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
	if _, ok := direct.Disabled(readOnly{}); ok {
		t.Error("direct assertion accepted a node without SetDisabled")
	}
	if disabled, ok := unwrapFallback.Disabled(readOnly{}); !ok || disabled {
		t.Errorf("Disabled = (%t, %t), want (false, true)", disabled, ok)
	}
}

func TestTextMatches(t *testing.T) {
	node := control{label: "hello"}
	for _, want := range []string{"hello", "other"} {
		if got, ok := textMatches(node, want); got != "hello" || ok != (want == "hello") {
			t.Errorf("TextMatches(%q) = (%q, %t)", want, got, ok)
		}
	}
}
