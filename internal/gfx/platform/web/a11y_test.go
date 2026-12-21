package web

import (
	"maps"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
)

const testPrefix = "t-"

func TestMirrorTagAndRole(t *testing.T) {
	tests := []struct {
		name string
		node a11y.Node
		tag  string
		role string
	}{
		{"button", a11y.Node{Role: "button"}, "button", "button"},
		{"link", a11y.Node{Role: "link"}, "a", "link"},
		{"textbox", a11y.Node{Role: "textbox"}, "input", "textbox"},
		{
			"multiline",
			a11y.Node{Role: "textbox", States: a11y.StateMultiline},
			"textarea",
			"textbox",
		},
		{"searchbox", a11y.Node{Role: "searchbox"}, "input", "searchbox"},
		{"checkbox", a11y.Node{Role: "checkbox"}, "div", "checkbox"},
		{"dialog", a11y.Node{Role: "dialog"}, "div", "dialog"},
		{"heading", a11y.Node{Role: "heading"}, "div", "heading"},
		{"slider", a11y.Node{Role: "slider"}, "div", "slider"},
		{"generic", a11y.Node{Role: "generic"}, "div", ""},
		{"empty", a11y.Node{}, "div", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			spec := mirrorSpecOf(&tc.node, testPrefix)
			if spec.Tag != tc.tag {
				t.Errorf("tag = %q, want %q", spec.Tag, tc.tag)
			}

			if got := spec.Attrs["role"]; got != tc.role {
				t.Errorf("role = %q, want %q", got, tc.role)
			}
		})
	}
}

func TestMirrorAttributes(t *testing.T) {
	tests := []struct {
		name string
		node a11y.Node
		want map[string]string
	}{
		{
			"names",
			a11y.Node{
				Role:            "button",
				Name:            "Save",
				Description:     "Saves it",
				RoleDescription: "fancy",
				KeyShortcuts:    "Ctrl+S",
				Live:            "polite",
			},
			map[string]string{
				"aria-label":           "Save",
				"aria-description":     "Saves it",
				"aria-roledescription": "fancy",
				"aria-keyshortcuts":    "Ctrl+S",
				"aria-live":            "polite",
			},
		},
		{
			"checked",
			a11y.Node{Role: "checkbox", States: a11y.StateChecked},
			map[string]string{"aria-checked": "true"},
		},
		{
			"unchecked",
			a11y.Node{Role: "switch"},
			map[string]string{"aria-checked": "false"},
		},
		{
			"mixed",
			a11y.Node{Role: "checkbox", States: a11y.StateChecked | a11y.StateMixed},
			map[string]string{"aria-checked": "mixed"},
		},
		{
			"expanded",
			a11y.Node{Role: "button", States: a11y.StateExpanded},
			map[string]string{"aria-expanded": "true"},
		},
		{
			"collapsed",
			a11y.Node{Role: "button", States: a11y.StateCollapsed},
			map[string]string{"aria-expanded": "false"},
		},
		{
			"selected tab",
			a11y.Node{Role: "tab", States: a11y.StateSelected},
			map[string]string{"aria-selected": "true"},
		},
		{
			"unselected option",
			a11y.Node{Role: "option"},
			map[string]string{"aria-selected": "false"},
		},
		{
			"pressed",
			a11y.Node{Role: "button", States: a11y.StatePressed},
			map[string]string{"aria-pressed": "true"},
		},
		{
			"flags",
			a11y.Node{
				Role: "textbox",
				States: a11y.StateDisabled | a11y.StateReadOnly | a11y.StateRequired |
					a11y.StateInvalid | a11y.StateBusy | a11y.StateModal,
			},
			map[string]string{
				"aria-disabled": "true",
				"aria-readonly": "true",
				"aria-required": "true",
				"aria-invalid":  "true",
				"aria-busy":     "true",
				"aria-modal":    "true",
			},
		},
		{
			"multiselectable",
			a11y.Node{Role: "listbox", States: a11y.StateMultiselectable},
			map[string]string{"aria-multiselectable": "true"},
		},
		{
			"range",
			a11y.Node{
				Role:        "slider",
				HasValueNow: true,
				HasValueMin: true,
				HasValueMax: true,
				ValueNow:    2.5,
				ValueMin:    0,
				ValueMax:    10,
				ValueText:   "low",
			},
			map[string]string{
				"aria-valuenow":  "2.5",
				"aria-valuemin":  "0",
				"aria-valuemax":  "10",
				"aria-valuetext": "low",
			},
		},
		{
			"positions",
			a11y.Node{
				Role:     "gridcell",
				Level:    2,
				PosInSet: 3,
				SetSize:  4,
				RowCount: 5,
				ColCount: 6,
				RowIndex: 7,
				ColIndex: 8,
			},
			map[string]string{
				"aria-selected": "false",
				"aria-level":    "2",
				"aria-posinset": "3",
				"aria-setsize":  "4",
				"aria-rowcount": "5",
				"aria-colcount": "6",
				"aria-rowindex": "7",
				"aria-colindex": "8",
			},
		},
		{
			"relations",
			a11y.Node{
				Role:             "listbox",
				ActiveDescendant: 9,
				LabelledBy:       []a11y.NodeID{1, 2},
				DescribedBy:      []a11y.NodeID{3},
				Controls:         []a11y.NodeID{4},
			},
			map[string]string{
				"aria-activedescendant": "t-9",
				"aria-labelledby":       "t-1 t-2",
				"aria-describedby":      "t-3",
				"aria-controls":         "t-4",
			},
		},
		{
			"input placeholder",
			a11y.Node{Role: "textbox", Placeholder: "Name"},
			map[string]string{"placeholder": "Name"},
		},
		{
			"non-input placeholder",
			a11y.Node{Role: "combobox", Placeholder: "Pick"},
			map[string]string{"aria-placeholder": "Pick"},
		},
		{
			"focusable",
			a11y.Node{Role: "button", States: a11y.StateFocusable},
			map[string]string{"tabindex": "-1"},
		},
		{
			"disabled is not focusable",
			a11y.Node{Role: "button", States: a11y.StateFocusable | a11y.StateDisabled},
			map[string]string{"aria-disabled": "true"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			spec := mirrorSpecOf(&tc.node, testPrefix)
			got := maps.Clone(spec.Attrs)

			delete(got, "id")
			delete(got, "role")

			if !maps.Equal(got, tc.want) {
				t.Errorf("attrs = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMirrorGeometryTextAndID(t *testing.T) {
	node := a11y.Node{
		ID:   12,
		Role: "heading",
		Name: "Title",
		Bounds: geom.Rect{
			Origin: geom.Point{X: 1, Y: 2},
			Size:   geom.Size{Width: 30, Height: 40},
		},
	}

	spec := mirrorSpecOf(&node, testPrefix)
	if spec.Left != 1 || spec.Top != 2 || spec.Width != 30 || spec.Height != 40 {
		t.Errorf("rect = %v %v %v %v", spec.Left, spec.Top, spec.Width, spec.Height)
	}

	if spec.Attrs["id"] != "t-12" {
		t.Errorf("id = %q, want t-12", spec.Attrs["id"])
	}

	if spec.Text != "Title" {
		t.Errorf("text = %q, want Title", spec.Text)
	}

	input := mirrorSpecOf(&a11y.Node{Role: "textbox", Value: "abc", Name: "n"}, testPrefix)
	if input.Value != "abc" || input.Text != "" {
		t.Errorf("input value = %q, text = %q", input.Value, input.Text)
	}
}

func TestMirrorPrefixOf(t *testing.T) {
	if got := mirrorPrefixOf(7); got != "kite-ax-7-" {
		t.Errorf("prefix = %q, want kite-ax-7-", got)
	}
}

func TestMirrorSpecEqual(t *testing.T) {
	node := a11y.Node{ID: 1, Role: "button", Name: "a"}
	first := mirrorSpecOf(&node, testPrefix)
	same := mirrorSpecOf(&node, testPrefix)

	if !first.equal(&same) {
		t.Error("identical specs differ")
	}

	node.Name = "b"
	other := mirrorSpecOf(&node, testPrefix)

	if first.equal(&other) {
		t.Error("renamed spec still equal")
	}
}

func TestAttrChanges(t *testing.T) {
	before := map[string]string{"keep": "1", "change": "1", "drop": "1", "also-drop": "1"}
	after := map[string]string{"keep": "1", "change": "2", "new": "3"}

	set, remove := attrChanges(before, after)

	if want := map[string]string{"change": "2", "new": "3"}; !maps.Equal(set, want) {
		t.Errorf("set = %v, want %v", set, want)
	}

	if want := []string{"also-drop", "drop"}; !slices.Equal(remove, want) {
		t.Errorf("remove = %v, want %v", remove, want)
	}
}

func TestLiveRegionAndText(t *testing.T) {
	if got := liveRegionFor(a11y.Announcement{HighPriority: true}); got != "assertive" {
		t.Errorf("high = %q", got)
	}

	if got := liveRegionFor(a11y.Announcement{}); got != "polite" {
		t.Errorf("normal = %q", got)
	}

	if got := liveText("a", "b"); got != "b" {
		t.Errorf("new text = %q", got)
	}

	repeated := liveText("a", "a")
	if repeated == "a" {
		t.Error("repeated text unchanged")
	}

	if got := liveText(repeated, "a"); got != "a" {
		t.Errorf("third text = %q, want a", got)
	}

	if got := liveText("a", ""); got != "" {
		t.Errorf("empty text = %q", got)
	}
}
