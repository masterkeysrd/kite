package a11y

import (
	"slices"

	"github.com/masterkeysrd/kite/core/geom"
)

// NodeID identifies one node within a [Tree]. The zero value means none.
type NodeID uint64

// StateMask is a set of node states.
type StateMask uint32

const (
	// StateFocused marks the node holding keyboard focus.
	StateFocused StateMask = 1 << iota
	// StateFocusable marks a node that can take focus.
	StateFocusable
	// StateDisabled marks a node that ignores interaction.
	StateDisabled
	// StateChecked marks a checked checkbox, radio or switch.
	StateChecked
	// StateMixed marks a partially checked node.
	StateMixed
	// StateExpanded marks an expanded node.
	StateExpanded
	// StateCollapsed marks an expandable node that is collapsed.
	StateCollapsed
	// StateSelected marks a selected node.
	StateSelected
	// StatePressed marks a pressed toggle button.
	StatePressed
	// StateModal marks a node that blocks the content behind it.
	StateModal
	// StateReadOnly marks a node whose value cannot be edited.
	StateReadOnly
	// StateRequired marks a node that needs a value.
	StateRequired
	// StateInvalid marks a node whose value is invalid.
	StateInvalid
	// StateBusy marks a node that is being updated.
	StateBusy
	// StateMultiline marks a text box that accepts several lines.
	StateMultiline
	// StateMultiselectable marks a node that allows several selections.
	StateMultiselectable
)

// Has reports whether every state in want is set.
func (m StateMask) Has(want StateMask) bool { return m&want == want }

// ActionMask is a set of actions a node accepts.
type ActionMask uint16

const (
	// ActionPress activates the node.
	ActionPress ActionMask = 1 << iota
	// ActionFocus moves focus to the node.
	ActionFocus
	// ActionExpand expands the node.
	ActionExpand
	// ActionCollapse collapses the node.
	ActionCollapse
	// ActionSetValue replaces the node's value.
	ActionSetValue
	// ActionScrollIntoView scrolls the node into view.
	ActionScrollIntoView
)

// Has reports whether every action in want is set.
func (m ActionMask) Has(want ActionMask) bool { return m&want == want }

// ActionKind names one action requested by assistive technology.
type ActionKind uint8

const (
	// ActionKindPress activates the node.
	ActionKindPress ActionKind = iota
	// ActionKindFocus moves focus to the node.
	ActionKindFocus
	// ActionKindExpand expands the node.
	ActionKindExpand
	// ActionKindCollapse collapses the node.
	ActionKindCollapse
	// ActionKindSetValue replaces the node's value with [ActionRequest.Value].
	ActionKindSetValue
	// ActionKindScrollIntoView scrolls the node into view.
	ActionKindScrollIntoView
)

// ActionRequest asks the engine to act on one node.
type ActionRequest struct {
	// NodeID is the target node.
	NodeID NodeID
	// Action is the requested action.
	Action ActionKind
	// Value carries the new value for [ActionKindSetValue].
	Value string
}

// Announcement is a message assistive technology speaks without moving focus.
type Announcement struct {
	// Text is the message.
	Text string
	// HighPriority interrupts pending announcements.
	HighPriority bool
}

// Node is one accessible element. It holds no pointers into the DOM.
type Node struct {
	ID       NodeID
	ParentID NodeID
	Children []NodeID

	Role            string
	Name            string
	Description     string
	Value           string
	RoleDescription string
	Placeholder     string
	KeyShortcuts    string
	Live            string
	ValueText       string

	// Bounds is the border box in viewport coordinates.
	Bounds geom.Rect

	States  StateMask
	Actions ActionMask

	HasValueNow bool
	HasValueMin bool
	HasValueMax bool
	ValueNow    float64
	ValueMin    float64
	ValueMax    float64

	Level    int
	PosInSet int
	SetSize  int
	RowCount int
	ColCount int
	RowIndex int
	ColIndex int

	ActiveDescendant NodeID
	LabelledBy       []NodeID
	DescribedBy      []NodeID
	Controls         []NodeID
}

// Tree is one accessibility snapshot. Nodes are listed parents first.
type Tree struct {
	// Version increases with every published snapshot.
	Version uint64
	// Root is the top node, or zero for an empty tree.
	Root NodeID
	// Focused is the focused node, or zero.
	Focused NodeID
	// Nodes lists every node.
	Nodes []Node
}

// Clone returns a deep copy that shares no memory with t.
func (t Tree) Clone() Tree {
	out := t
	out.Nodes = make([]Node, len(t.Nodes))

	for i, node := range t.Nodes {
		node.Children = slices.Clone(node.Children)
		node.LabelledBy = slices.Clone(node.LabelledBy)
		node.DescribedBy = slices.Clone(node.DescribedBy)
		node.Controls = slices.Clone(node.Controls)
		out.Nodes[i] = node
	}

	return out
}

// Node returns the node with id.
func (t Tree) Node(id NodeID) (Node, bool) {
	if id == 0 {
		return Node{}, false
	}

	for _, node := range t.Nodes {
		if node.ID == id {
			return node, true
		}
	}

	return Node{}, false
}

// Equal reports whether t and other describe the same content, ignoring
// Version.
func (t Tree) Equal(other Tree) bool {
	if t.Root != other.Root || t.Focused != other.Focused {
		return false
	}

	if len(t.Nodes) != len(other.Nodes) {
		return false
	}

	for i := range t.Nodes {
		if !t.Nodes[i].equal(&other.Nodes[i]) {
			return false
		}
	}

	return true
}

// equal compares every field of n and other.
func (n *Node) equal(other *Node) bool {
	return n.scalarsEqual(other) &&
		slices.Equal(n.Children, other.Children) &&
		slices.Equal(n.LabelledBy, other.LabelledBy) &&
		slices.Equal(n.DescribedBy, other.DescribedBy) &&
		slices.Equal(n.Controls, other.Controls)
}

// scalarsEqual compares the fields of n that need no slice comparison.
func (n *Node) scalarsEqual(other *Node) bool {
	return n.ID == other.ID &&
		n.ParentID == other.ParentID &&
		n.textEqual(other) &&
		n.Bounds == other.Bounds &&
		n.States == other.States &&
		n.Actions == other.Actions &&
		n.rangeEqual(other) &&
		n.positionEqual(other) &&
		n.ActiveDescendant == other.ActiveDescendant
}

func (n *Node) textEqual(other *Node) bool {
	return n.Role == other.Role &&
		n.Name == other.Name &&
		n.Description == other.Description &&
		n.Value == other.Value &&
		n.RoleDescription == other.RoleDescription &&
		n.Placeholder == other.Placeholder &&
		n.KeyShortcuts == other.KeyShortcuts &&
		n.Live == other.Live &&
		n.ValueText == other.ValueText
}

func (n *Node) rangeEqual(other *Node) bool {
	return n.HasValueNow == other.HasValueNow &&
		n.HasValueMin == other.HasValueMin &&
		n.HasValueMax == other.HasValueMax &&
		n.ValueNow == other.ValueNow &&
		n.ValueMin == other.ValueMin &&
		n.ValueMax == other.ValueMax
}

func (n *Node) positionEqual(other *Node) bool {
	return n.Level == other.Level &&
		n.PosInSet == other.PosInSet &&
		n.SetSize == other.SetSize &&
		n.RowCount == other.RowCount &&
		n.ColCount == other.ColCount &&
		n.RowIndex == other.RowIndex &&
		n.ColIndex == other.ColIndex
}
