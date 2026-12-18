package osdrive

import (
	"strconv"
	"strings"
)

const (
	// DefaultMaxDepth bounds recursive access, counting the root at depth zero.
	DefaultMaxDepth = 32
	// DefaultMaxNodes caps work on large or cyclic accessibility trees.
	DefaultMaxNodes = 2048
)

// Node holds copied accessibility attributes. Ref belongs to a single Tree.
type Node struct {
	Ref         string
	Role        string
	Subrole     string
	Title       string
	Description string
	Value       string
	Bounds      Rect
	Actions     []string
	Enabled     bool
	Focused     bool
	Children    []*Node
}

// Tree is a detached snapshot. Truncated reports omitted descendants.
type Tree struct {
	Root      *Node
	Truncated bool
}

// ReadOptions limits traversal. Zero selects DefaultMaxDepth or DefaultMaxNodes.
type ReadOptions struct {
	MaxDepth int
	MaxNodes int
}

// nodeSource keeps borrowed child handles alive only during enumeration.
type nodeSource func(uintptr, func(uintptr) bool) Node

type walker struct {
	limits ReadOptions
	source nodeSource
	tree   Tree
	count  int
}

// Read copies this window's accessibility tree without retaining OS handles.
func (w Window) Read(opts ReadOptions) (*Tree, error) { return read(w, opts) }

// Find looks up a reference in this snapshot.
func (t *Tree) Find(ref string) (*Node, bool) {
	if t == nil || ref == "" {
		return nil, false
	}

	return t.Root.find(ref)
}

func (n *Node) find(ref string) (*Node, bool) {
	if n == nil {
		return nil, false
	}
	if n.Ref == ref {
		return n, true
	}

	for _, child := range n.Children {
		if found, ok := child.find(ref); ok {
			return found, true
		}
	}

	return nil, false
}

// Center returns the midpoint in global screen points.
func (n *Node) Center() Point {
	return Point{
		X: n.Bounds.Origin.X + n.Bounds.Size.Width/2,
		Y: n.Bounds.Origin.Y + n.Bounds.Size.Height/2,
	}
}

func (w *walker) visit(id uintptr, depth int) *Node {
	w.count++
	ref := "e" + strconv.Itoa(w.count)
	var children []*Node
	node := w.source(id, func(child uintptr) bool {
		if depth >= w.limits.MaxDepth || w.count >= w.limits.MaxNodes {
			w.tree.Truncated = true

			return false
		}
		children = append(children, w.visit(child, depth+1))

		return true
	})

	node.Ref = ref
	node.Children = children
	node.Role = role(node.Role)
	node.Subrole = role(node.Subrole)
	if secure(node.Role, node.Subrole) {
		node.Value = ""
	}

	return &node
}

func snapshot(root uintptr, opts ReadOptions, source nodeSource) *Tree {
	if opts.MaxDepth <= 0 {
		opts.MaxDepth = DefaultMaxDepth
	}
	if opts.MaxNodes <= 0 {
		opts.MaxNodes = DefaultMaxNodes
	}

	w := walker{limits: opts, source: source}
	w.tree.Root = w.visit(root, 0)

	return &w.tree
}

func role(s string) string { return strings.ToLower(strings.TrimPrefix(s, "AX")) }

func secure(kind, subrole string) bool {
	return role(kind) == "securetextfield" || role(subrole) == "securetextfield"
}

// matchAX resolves same-owner windows by geometry. The window server and the
// accessibility API often title one window differently (a browser appends its
// name and profile), so a title only breaks ties between windows that share
// the same bounds.
func matchAX(target Window, candidates []Window) int {
	var sameBounds []int
	for i, c := range candidates {
		if c.Owner.PID == target.Owner.PID && c.Bounds == target.Bounds {
			sameBounds = append(sameBounds, i)
		}
	}

	switch len(sameBounds) {
	case 0:
		return -1
	case 1:
		return sameBounds[0]
	}
	if target.Title == "" {
		return -1
	}

	for _, i := range sameBounds {
		if candidates[i].Title == target.Title {
			return i
		}
	}

	return uniqueTitlePrefix(target.Title, candidates, sameBounds)
}

// uniqueTitlePrefix returns the only listed candidate whose title extends
// title, or -1 when none or several do.
func uniqueTitlePrefix(title string, candidates []Window, listed []int) int {
	found := -1
	for _, i := range listed {
		if !strings.HasPrefix(candidates[i].Title, title) {
			continue
		}
		if found >= 0 {
			return -1
		}
		found = i
	}

	return found
}
