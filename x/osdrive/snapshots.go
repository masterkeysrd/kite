package osdrive

import (
	"errors"
	"fmt"
	"math"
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
//
// Enabled defaults to true when the platform omits the enabled attribute, so
// containers and controls without an explicit disabled state are not reported
// disabled. Focused defaults to false.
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

// Point is a position in global screen points.
type Point struct{ X, Y float64 }

// Size is an extent in screen points.
type Size struct{ Width, Height float64 }

// Rect describes a screen region in points, not backing pixels.
type Rect struct {
	Origin Point
	Size   Size
}

// ErrNotFound indicates a missing desktop object.
var ErrNotFound = errors.New("osdrive: not found")

// DisplayID identifies an active desktop monitor.
type DisplayID uint32

// Display describes an active display in global points and pixels per point.
type Display struct {
	ID      DisplayID
	Bounds  Rect
	Scale   float64
	Main    bool
	Builtin bool
	Asleep  bool
}

// App describes a running application.
type App struct {
	PID      int
	Name     string
	BundleID string
}

// WindowID identifies a window in the current desktop session.
type WindowID uint32

// Window is a snapshot. Display holds the largest part of Bounds.
// Titles of other applications can be empty without Screen Recording.
type Window struct {
	ID       WindowID
	Owner    App
	Title    string
	Bounds   Rect
	Layer    int
	OnScreen bool
	Display  DisplayID
}

// WindowOptions filters by owner and includes only visible, titled or sized
// layer-zero windows unless IncludeAll is set. Zero PID matches all owners.
type WindowOptions struct {
	PID        int
	IncludeAll bool
}

// Displays lists active displays, main first.
func Displays() ([]Display, error) { return displays() }

// DisplayByID refreshes a display snapshot.
func DisplayByID(id DisplayID) (Display, error) {
	all, err := Displays()
	if err != nil {
		return Display{}, err
	}

	for _, d := range all {
		if d.ID == id {
			return d, nil
		}
	}

	return Display{}, fmt.Errorf("display %d: %w", id, ErrNotFound)
}

// Frontmost returns the foreground process.
func Frontmost() (App, error) { return frontmost() }

// Windows lists matching windows in front-to-back order.
func Windows(opts WindowOptions) ([]Window, error) { return windows(opts) }

// WindowByID refreshes a window snapshot, including off-screen windows.
func WindowByID(id WindowID) (Window, error) {
	all, err := Windows(WindowOptions{IncludeAll: true})
	if err != nil {
		return Window{}, err
	}

	for _, w := range all {
		if w.ID == id {
			return w, nil
		}
	}

	return Window{}, fmt.Errorf("window %d: %w", id, ErrNotFound)
}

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

// Read copies this window's accessibility tree without retaining OS handles.
func (w Window) Read(opts ReadOptions) (*Tree, error) { return read(w, opts) }

// Focus activates the owner and raises this window without posting input.
func (w Window) Focus() error { return focus(w) }

func (w Window) refresh() (Window, error) {
	live, err := WindowByID(w.ID)
	if err != nil {
		return Window{}, err
	}
	if live.Owner.PID != w.Owner.PID {
		return Window{}, fmt.Errorf("window %d changed owner: %w", w.ID, ErrNotFound)
	}

	return live, nil
}

func (r Rect) intersect(other Rect) Rect {
	x := math.Max(r.Origin.X, other.Origin.X)
	y := math.Max(r.Origin.Y, other.Origin.Y)
	right := math.Min(r.Origin.X+r.Size.Width, other.Origin.X+other.Size.Width)
	bottom := math.Min(r.Origin.Y+r.Size.Height, other.Origin.Y+other.Size.Height)
	if right <= x || bottom <= y {
		return Rect{}
	}

	return Rect{Origin: Point{X: x, Y: y}, Size: Size{Width: right - x, Height: bottom - y}}
}

func (r Rect) display(all []Display) DisplayID {
	var best float64
	var id DisplayID
	for _, d := range all {
		s := r.intersect(d.Bounds).Size
		if area := s.Width * s.Height; area > best {
			best, id = area, d.ID
		}
	}

	return id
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
