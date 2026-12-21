package a11y

import "testing"

func sampleTree() Tree {
	return Tree{
		Version: 3,
		Root:    1,
		Focused: 2,
		Nodes: []Node{
			{ID: 1, Role: "generic", Children: []NodeID{2}},
			{
				ID:         2,
				ParentID:   1,
				Role:       "button",
				Name:       "Save",
				States:     StateFocusable | StateFocused,
				Actions:    ActionPress | ActionFocus,
				LabelledBy: []NodeID{1},
			},
		},
	}
}

func TestMasksHas(t *testing.T) {
	states := StateFocused | StateChecked
	actions := ActionPress | ActionFocus

	tests := []struct {
		name string
		got  bool
		want bool
	}{
		{name: "state present", got: states.Has(StateChecked), want: true},
		{name: "state both", got: states.Has(StateFocused | StateChecked), want: true},
		{name: "state absent", got: states.Has(StateMixed), want: false},
		{name: "state partial", got: states.Has(StateChecked | StateMixed), want: false},
		{name: "action present", got: actions.Has(ActionPress), want: true},
		{name: "action absent", got: actions.Has(ActionExpand), want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Errorf("Has = %v, want %v", tc.got, tc.want)
			}
		})
	}
}

func TestTreeNode(t *testing.T) {
	tree := sampleTree()

	node, ok := tree.Node(2)
	if !ok || node.Name != "Save" {
		t.Errorf("Node(2) = %+v, %v; want Save", node, ok)
	}

	if _, ok := tree.Node(0); ok {
		t.Error("Node(0) found a node")
	}

	if _, ok := tree.Node(99); ok {
		t.Error("Node(99) found a node")
	}
}

func TestTreeCloneIsDeep(t *testing.T) {
	tree := sampleTree()
	clone := tree.Clone()

	if !clone.Equal(tree) {
		t.Fatal("clone differs from original")
	}

	clone.Nodes[0].Children[0] = 9
	clone.Nodes[1].LabelledBy[0] = 9
	clone.Nodes[1].Name = "Other"

	if tree.Nodes[0].Children[0] != 2 || tree.Nodes[1].LabelledBy[0] != 1 {
		t.Error("mutating the clone changed the original slices")
	}

	if tree.Nodes[1].Name != "Save" {
		t.Error("mutating the clone changed the original node")
	}
}

func TestTreeEqual(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Tree)
		want   bool
	}{
		{name: "identical", mutate: func(*Tree) {}, want: true},
		{name: "version ignored", mutate: func(t *Tree) { t.Version = 99 }, want: true},
		{name: "focused", mutate: func(t *Tree) { t.Focused = 1 }, want: false},
		{name: "root", mutate: func(t *Tree) { t.Root = 2 }, want: false},
		{name: "node count", mutate: func(t *Tree) { t.Nodes = t.Nodes[:1] }, want: false},
		{name: "name", mutate: func(t *Tree) { t.Nodes[1].Name = "x" }, want: false},
		{name: "states", mutate: func(t *Tree) { t.Nodes[1].States = 0 }, want: false},
		{name: "bounds", mutate: func(t *Tree) { t.Nodes[1].Bounds.Size.Width = 4 }, want: false},
		{name: "children", mutate: func(t *Tree) { t.Nodes[0].Children = nil }, want: false},
		{name: "labelledby", mutate: func(t *Tree) { t.Nodes[1].LabelledBy = nil }, want: false},
		{name: "value now", mutate: func(t *Tree) { t.Nodes[1].ValueNow = 1 }, want: false},
		{name: "level", mutate: func(t *Tree) { t.Nodes[1].Level = 2 }, want: false},
		{name: "live", mutate: func(t *Tree) { t.Nodes[1].Live = "polite" }, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			other := sampleTree().Clone()
			tc.mutate(&other)

			if got := sampleTree().Equal(other); got != tc.want {
				t.Errorf("Equal = %v, want %v", got, tc.want)
			}
		})
	}
}
