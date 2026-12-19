package spatial_test

import (
	"iter"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/event/interest"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/internal/focus/spatial"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

// ---------------------------------------------------------------------------
// Minimal render.Object implementation for spatial tests
// ---------------------------------------------------------------------------

// spatialObj is a lightweight dom.Node for spatial tests.
type spatialObj struct {
	dom.Element   // stub
	target        event.EventTarget
	parent        *spatialObj
	children      []*spatialObj
	focusable     bool
	disabled      bool
	display       layout.Display
	bounds        geom.Rect
	computedStyle *layout.Style // cached to avoid per-call allocs
	render        *spatialRender
	tabIndex      int
}

type spatialRender struct {
	node *spatialObj
}

// newFocusable creates a focusable spatialObj at the given bounds.
func newFocusable(b geom.Rect) *spatialObj {
	obj := &spatialObj{
		focusable: true,
		display:   layout.DisplayBlock,
		bounds:    b,
		target:    event.NewTarget(),
	}
	obj.render = &spatialRender{node: obj}
	return obj
}

// newContainer creates a non-focusable spatialObj (container / root).
func newContainer() *spatialObj {
	obj := &spatialObj{display: layout.DisplayBlock, target: event.NewTarget()}
	obj.render = &spatialRender{node: obj}
	return obj
}

// link appends child under parent in DOM order.
func link(parent, child *spatialObj) {
	child.parent = parent
	parent.children = append(parent.children, child)
}

// --- dom.Node interface ---

func (o *spatialObj) Kind() dom.Kind   { return dom.KindElement }
func (o *spatialObj) NodeName() string { return "test" }
func (o *spatialObj) Parent() dom.Node {
	if o.parent == nil {
		return nil
	}
	return o.parent
}
func (o *spatialObj) ParentElement() dom.Element { return nil }
func (o *spatialObj) NextSibling() dom.Node {
	if o.parent == nil {
		return nil
	}
	for i, c := range o.parent.children {
		if c == o && i+1 < len(o.parent.children) {
			return o.parent.children[i+1]
		}
	}
	return nil
}
func (o *spatialObj) PreviousSibling() dom.Node {
	if o.parent == nil {
		return nil
	}
	for i, c := range o.parent.children {
		if c == o && i > 0 {
			return o.parent.children[i-1]
		}
	}
	return nil
}
func (o *spatialObj) OwnerDocument() dom.Document { return nil }
func (o *spatialObj) IsConnected() bool           { return true }
func (o *spatialObj) AppendChild(n dom.Node) dom.Node {
	o.children = append(o.children, n.(*spatialObj))
	n.(*spatialObj).parent = o
	return n
}
func (o *spatialObj) CreateElement(tag string, self dom.Node) dom.Element    { return nil }
func (o *spatialObj) CreateTextNode(data string, self dom.Node) dom.TextNode { return nil }
func (o *spatialObj) GetElementByID(id string) dom.Element                   { return nil }
func (o *spatialObj) Body() dom.Element                                      { return nil }
func (o *spatialObj) IsFocused(el dom.Element) bool                          { return false }
func (o *spatialObj) PushScope(scope *dom.FocusScope)                        {}
func (o *spatialObj) PopScope()                                              {}
func (o *spatialObj) ActiveScope() *dom.FocusScope                           { return nil }
func (o *spatialObj) CurrentFocus() dom.Element                              { return nil }
func (o *spatialObj) NextFocus() bool                                        { return false }
func (o *spatialObj) PreviousFocus() bool                                    { return false }
func (o *spatialObj) QuerySelector(selector string) dom.Element              { return nil }
func (o *spatialObj) ShowOverlay(el dom.Element, zIndex int)                 {}
func (o *spatialObj) HideOverlay(el dom.Element)                             {}
func (o *spatialObj) Overlays() iter.Seq[dom.Element]                        { return nil }
func (o *spatialObj) Selection() dom.Selection                               { return nil }
func (o *spatialObj) CreateRange() dom.Range                                 { return nil }
func (o *spatialObj) Host() any                                              { return nil }
func (o *spatialObj) SetHost(any)                                            {}
func (o *spatialObj) Layout() dom.Layout                                     { return nil }
func (o *spatialObj) SetLayout(v dom.Layout)                                 {}

func (o *spatialObj) InsertBefore(n, ref dom.Node) dom.Node             { return nil }
func (o *spatialObj) RemoveChild(n dom.Node) dom.Node                   { return nil }
func (o *spatialObj) ReplaceChild(newChild, oldChild dom.Node) dom.Node { return nil }
func (o *spatialObj) FirstChild() dom.Node {
	if len(o.children) == 0 {
		return nil
	}
	return o.children[0]
}
func (o *spatialObj) LastChild() dom.Node {
	if len(o.children) == 0 {
		return nil
	}
	return o.children[len(o.children)-1]
}
func (o *spatialObj) HasChildNodes() bool { return len(o.children) > 0 }
func (o *spatialObj) Contains(n dom.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if cur == o {
			return true
		}
	}
	return false
}
func (o *spatialObj) ChildNodes() iter.Seq[dom.Node] {
	return func(yield func(dom.Node) bool) {
		for _, child := range o.children {
			if !yield(child) {
				return
			}
		}
	}
}

func (o *spatialObj) Unwrap() dom.Node     { return nil }
func (o *spatialObj) TextContent() string  { return "" }
func (o *spatialObj) NeedsSync() bool      { return false }
func (o *spatialObj) ChildNeedsSync() bool { return false }
func (o *spatialObj) MarkNeedsSync()       {}
func (o *spatialObj) ClearSyncFlags()      {}
func (o *spatialObj) AddEventListener(typ event.EventType, fn event.Listener, opts ...event.Option) event.Subscription {
	return o.target.AddEventListener(typ, fn, opts...)
}

func (o *spatialObj) ListenerSnapshot(
	typ event.EventType,
) interest.Snapshot[event.Listener] {
	return o.target.ListenerSnapshot(typ)
}

func (o *spatialObj) RemoveRegistration(id uint64) {
	o.target.RemoveRegistration(id)
}

func (o *spatialObj) EventTarget() event.EventTarget { return o }

// --- dom.Focusable and dom.Disableable ---

func (o *spatialObj) IsFocusable() bool { return o.focusable }
func (o *spatialObj) Focus()            {}
func (o *spatialObj) Blur()             {}
func (o *spatialObj) IsDisabled() bool  { return o.disabled }
func (o *spatialObj) SetDisabled(v bool) {
	o.disabled = v
}
func (o *spatialObj) TabIndex() int         { return o.tabIndex }
func (o *spatialObj) SetTabIndex(index int) { o.tabIndex = index }

// --- render.Object interface (spatialRender) ---

func (r *spatialRender) EventTarget() event.EventTarget { return r.node }
func (r *spatialRender) Parent() render.Object {
	if r.node.parent != nil {
		return r.node.parent.render
	}
	return nil
}
func (r *spatialRender) FirstChild() render.Object {
	if len(r.node.children) > 0 {
		return r.node.children[0].render
	}
	return nil
}
func (r *spatialRender) LastChild() render.Object {
	if len(r.node.children) > 0 {
		return r.node.children[len(r.node.children)-1].render
	}
	return nil
}
func (r *spatialRender) NextSibling() render.Object {
	if ns := r.node.NextSibling(); ns != nil {
		return ns.(*spatialObj).render
	}
	return nil
}
func (r *spatialRender) PreviousSibling() render.Object {
	if ps := r.node.PreviousSibling(); ps != nil {
		return ps.(*spatialObj).render
	}
	return nil
}
func (r *spatialRender) Children() iter.Seq[render.Object] {
	return func(yield func(render.Object) bool) {
		for _, c := range r.node.children {
			if !yield(c.render) {
				return
			}
		}
	}
}
func (r *spatialRender) InsertChild(child, before render.Object) {}
func (r *spatialRender) RemoveChild(child render.Object)         {}
func (r *spatialRender) ComputedStyle() *layout.Style {
	if r.node.computedStyle == nil {
		r.node.computedStyle = &layout.Style{Display: r.node.display}
	}
	return r.node.computedStyle
}
func (r *spatialRender) Computed() any { return r.ComputedStyle() }
func (r *spatialRender) SetComputed(value any) {
	r.node.computedStyle = value.(*layout.Style)
}
func (r *spatialRender) SetLayoutStyle(layout.Style)            {}
func (r *spatialRender) Flags() render.DirtyFlag                { return 0 }
func (r *spatialRender) MarkDirty(_ render.DirtyFlag)           {}
func (r *spatialRender) ClearDirty(_ render.DirtyFlag)          {}
func (r *spatialRender) MarkChildrenDirty()                     {}
func (r *spatialRender) ClearDirtyRecursive(_ render.DirtyFlag) {}
func (r *spatialRender) IsDetached() bool                       { return false }

// layout.Node implementation
func (r *spatialRender) LayoutStyle() *layout.Style {
	return r.ComputedStyle()
}
func (r *spatialRender) FirstLayoutChild() layout.Node {
	if len(r.node.children) == 0 {
		return nil
	}
	return r.node.children[0].render
}
func (r *spatialRender) NextLayoutSibling(child layout.Node) layout.Node {
	for i, c := range r.node.children {
		if c.render == child {
			if i+1 < len(r.node.children) {
				return r.node.children[i+1].render
			}
			break
		}
	}
	return nil
}
func (r *spatialRender) IsDirtyLayout() bool      { return false }
func (r *spatialRender) IsDirtyPaint() bool       { return false }
func (r *spatialRender) HasChildNeedsPaint() bool { return false }
func (r *spatialRender) ClearDirtyLayout()        {}
func (r *spatialRender) Fragment() *layout.Fragment {
	// Build a mock fragment tree recursively so that layout.AbsoluteBounds works.
	frag := &layout.Fragment{
		Node: r,
		Size: layout.Sz(layout.Unit(r.node.bounds.Size.Width), layout.Unit(r.node.bounds.Size.Height)),
	}
	for _, c := range r.node.children {
		cFrag := c.render.Fragment()
		// Convert absolute bounds back to relative offsets for the mock tree.
		offset := geom.Point{
			X: c.bounds.Origin.X - r.node.bounds.Origin.X,
			Y: c.bounds.Origin.Y - r.node.bounds.Origin.Y,
		}
		frag.Children = append(frag.Children, layout.FragmentLink{
			Offset:   layout.Pt(layout.Unit(offset.X), layout.Unit(offset.Y)),
			Fragment: cFrag,
		})
	}
	return frag
}
func (r *spatialRender) CachedLayout(space layout.ConstraintSpace) *layout.Fragment {
	// For testing, mock a fragment using the manually set bounds.
	return &layout.Fragment{
		Node: r,
		Size: layout.Sz(layout.Unit(r.node.bounds.Size.Width), layout.Unit(r.node.bounds.Size.Height)),
	}
}
func (r *spatialRender) SetCachedLayout(layout.ConstraintSpace, *layout.Fragment) {}
func (r *spatialRender) CachedMinMaxSizes(metrics layout.LayoutMetrics) (layout.MinMaxSizes, bool) {
	return layout.MinMaxSizes{}, false
}
func (r *spatialRender) SetCachedMinMaxSizes(layout.LayoutMetrics, layout.MinMaxSizes) {}
func (r *spatialRender) CachedBlockSize(metrics layout.LayoutMetrics, width layout.Unit) (layout.Unit, bool) {
	return 0, false
}
func (r *spatialRender) SetCachedBlockSize(metrics layout.LayoutMetrics, width, height layout.Unit) {}
func (r *spatialRender) LogicalNode() dom.Node                                                      { return r.node }

func (r *spatialRender) Offset() layout.Point                  { return layout.Point{} }
func (r *spatialRender) SetOffset(layout.Point)                {}
func (r *spatialRender) IsAnonymous() bool                     { return false }
func (r *spatialRender) MaxScroll() (layout.Unit, layout.Unit) { return 0, 0 }

type testDocument struct {
	*spatialObj
}

func (d *testDocument) Focus(el dom.Element) {}
func (d *testDocument) IsFocused(el dom.Element) bool {
	return false
}
func (d *testDocument) Unwrap() dom.Node                     { return d.spatialObj }
func (d *testDocument) Layout() dom.Layout                   { return &testLayout{} }
func (d *testDocument) NavigateFocus(dir dom.Direction) bool { return false }
func (d *testDocument) MoveCaret(dir dom.Direction) bool     { return false }

type testLayout struct {
	dom.Layout // stub
}

func (v *testLayout) GetBoundingClientRect(n dom.Node) (geom.Rect, bool) {
	curr := n
	for {
		if u := internaldom.Unwrap(curr); u != nil && u != curr {
			curr = u
		} else {
			break
		}
	}
	if to, ok := curr.(*spatialObj); ok {
		return to.bounds, true
	}
	return geom.Rect{}, false
}

func (v *testLayout) IsRendered(n dom.Node) bool {
	curr := n
	for {
		if u := internaldom.Unwrap(curr); u != nil && u != curr {
			curr = u
		} else {
			break
		}
	}
	if to, ok := curr.(*spatialObj); ok {
		return to.render != nil && to.render.LayoutStyle().Display != layout.DisplayNone
	}
	return false
}

func (*testDocument) Loop() dom.Loop { return nil }

var _ dom.Element = (*spatialObj)(nil)
var _ dom.Document = (*testDocument)(nil)
var _ render.Object = (*spatialRender)(nil)

// ---------------------------------------------------------------------------
// Manager factory
// ---------------------------------------------------------------------------

// makeManager returns a focus.Manager with a no-op event dispatcher.
func makeManager(root *spatialObj) *focus.Manager {
	doc := &testDocument{spatialObj: root}
	d := internaldom.NewDispatcher()
	return focus.NewManager(doc, d)
}

// rect is a convenience constructor for geom.Rect.
func rect(x, y, w, h int) geom.Rect {
	return geom.Rect{
		Origin: geom.Point{X: float32(x), Y: float32(y)},
		Size:   geom.Size{Width: float32(w), Height: float32(h)},
	}
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

// TestNavigate_PicksClosestInDirection verifies that Navigate picks the
// nearest candidate (by primary axis distance) in the requested direction.
//
// Layout (each cell = 1):
//
//	[a]  [b]  [c]   — row at y=0..2
//	     [cur]      — current focus at y=5..7
func TestNavigate_PicksClosestInDirection(t *testing.T) {
	t.Parallel()

	root := newContainer()

	//         x   y   w  h
	cur := newFocusable(rect(4, 5, 3, 2))
	a := newFocusable(rect(0, 0, 3, 2))
	b := newFocusable(rect(4, 0, 3, 2)) // directly above, closest
	c := newFocusable(rect(8, 0, 3, 2))

	for _, n := range []*spatialObj{cur, a, b, c} {
		link(root, n)
	}

	m := makeManager(root)
	m.SetFocus(cur, focus.ReasonProgrammatic)

	if !spatial.Navigate(m, spatial.DirectionUp) {
		t.Fatal("Navigate returned false; expected true")
	}
	if m.Current() != dom.Node(b) {
		t.Errorf("Navigate Up: got %v, want b (directly above)", m.Current())
	}
}

// TestNavigate_OffAxisPenaltyAffectsTiebreaker verifies that when two
// candidates are equidistant on the primary axis, the one with less off-axis
// offset wins.
//
// Layout:
//
//	[left]          [right]    — both at y=0..2, primary distance = 3
//	      [cur]               — at y=5..7, x=5..7
//
// left  is far off-axis; right is close off-axis → right should win.
func TestNavigate_OffAxisPenaltyAffectsTiebreaker(t *testing.T) {
	t.Parallel()

	root := newContainer()

	cur := newFocusable(rect(5, 5, 2, 2))   // x=5..7, y=5..7
	left := newFocusable(rect(0, 0, 2, 2))  // x=0..2, y=0..2  — far off-axis
	right := newFocusable(rect(5, 0, 2, 2)) // x=5..7, y=0..2  — on-axis

	for _, n := range []*spatialObj{cur, left, right} {
		link(root, n)
	}

	m := makeManager(root)
	m.SetFocus(cur, focus.ReasonProgrammatic)

	if !spatial.Navigate(m, spatial.DirectionUp) {
		t.Fatal("Navigate returned false; expected true")
	}
	if m.Current() != dom.Node(right) {
		t.Errorf("off-axis penalty: got %v, want right (on-axis above)", m.Current())
	}
}

// TestNavigate_RejectsCandidatesBehind verifies that candidates behind the
// current focus (in the opposite direction) are excluded from the candidate
// set and Navigate returns false if they are the only options.
func TestNavigate_RejectsCandidatesBehind(t *testing.T) {
	t.Parallel()

	root := newContainer()

	cur := newFocusable(rect(5, 5, 2, 2))
	// Both candidates are below cur; navigating Up should find nothing.
	below1 := newFocusable(rect(0, 8, 2, 2))
	below2 := newFocusable(rect(5, 9, 2, 2))

	for _, n := range []*spatialObj{cur, below1, below2} {
		link(root, n)
	}

	m := makeManager(root)
	m.SetFocus(cur, focus.ReasonProgrammatic)

	if spatial.Navigate(m, spatial.DirectionUp) {
		t.Error("Navigate Up returned true; expected false (all candidates behind)")
	}
	if m.Current() != dom.Node(cur) {
		t.Errorf("focus should stay on cur; got %v", m.Current())
	}
}

// TestNavigate_NoCandidate_ReturnsFalse verifies that Navigate returns false
// and does not change focus when there are no focusable candidates in the
// requested direction.
func TestNavigate_NoCandidate_ReturnsFalse(t *testing.T) {
	t.Parallel()

	root := newContainer()

	// Only one focusable — navigating in any direction should fail.
	cur := newFocusable(rect(5, 5, 2, 2))
	link(root, cur)

	m := makeManager(root)
	m.SetFocus(cur, focus.ReasonProgrammatic)

	for _, dir := range []spatial.Direction{
		spatial.DirectionUp,
		spatial.DirectionDown,
		spatial.DirectionLeft,
		spatial.DirectionRight,
	} {
		moved := spatial.Navigate(m, dir)
		if moved {
			t.Errorf("Navigate(%v) returned true with a single focusable; expected false", dir)
		}
		if m.Current() != dom.Node(cur) {
			t.Errorf("focus changed unexpectedly; got %v, want cur", m.Current())
		}
	}
}

// TestNavigate_RespectsActiveScope verifies that Navigate only considers
// candidates within the active scope's subtree, ignoring focusables outside.
func TestNavigate_RespectsActiveScope(t *testing.T) {
	t.Parallel()

	root := newContainer()

	// outside is above cur but lives outside the modal scope.
	outside := newFocusable(rect(5, 0, 2, 2))

	modal := newContainer()
	cur := newFocusable(rect(5, 5, 2, 2))
	// inside is above cur and within the modal scope.
	inside := newFocusable(rect(5, 3, 2, 1))

	link(root, outside)
	link(root, modal)
	link(modal, cur)
	link(modal, inside)

	m := makeManager(root)
	// Push a scope rooted at modal so only modal subtree is considered.
	m.PushScope(&dom.FocusScope{Root: modal})
	m.SetFocus(cur, focus.ReasonProgrammatic)

	if !spatial.Navigate(m, spatial.DirectionUp) {
		t.Fatal("Navigate returned false; expected true (inside is above cur)")
	}
	if m.Current() != dom.Node(inside) {
		t.Errorf("Navigate Up: got %v, want inside (outside scope should be ignored)", m.Current())
	}
}

// TestNavigate_AllFourDirections exercises all four directions in a cross
// layout where each direction has exactly one candidate.
//
// Layout:
//
//	      [up]
//	[left][cur][right]
//	      [down]
func TestNavigate_AllFourDirections(t *testing.T) {
	t.Parallel()

	root := newContainer()

	cur := newFocusable(rect(4, 4, 2, 2))    // x=4..6, y=4..6
	up := newFocusable(rect(4, 0, 2, 3))     // x=4..6, y=0..3  — above
	down := newFocusable(rect(4, 7, 2, 3))   // x=4..6, y=7..10 — below
	leftN := newFocusable(rect(0, 4, 3, 2))  // x=0..3, y=4..6  — left
	rightN := newFocusable(rect(7, 4, 3, 2)) // x=7..10, y=4..6 — right

	for _, n := range []*spatialObj{cur, up, down, leftN, rightN} {
		link(root, n)
	}

	m := makeManager(root)

	cases := []struct {
		dir  spatial.Direction
		want *spatialObj
		name string
	}{
		{spatial.DirectionUp, up, "Up"},
		{spatial.DirectionDown, down, "Down"},
		{spatial.DirectionLeft, leftN, "Left"},
		{spatial.DirectionRight, rightN, "Right"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Reset focus to cur before each sub-test.
			m.SetFocus(cur, focus.ReasonProgrammatic)

			if !spatial.Navigate(m, tc.dir) {
				t.Fatalf("Navigate(%s) returned false; expected true", tc.name)
			}
			if m.Current() != dom.Node(tc.want) {
				t.Errorf("Navigate(%s): got %v, want %v", tc.name, m.Current(), tc.want)
			}
		})
	}
}

// buildGridRightAnchor creates a root with n focusable children in a horizontal
// row. Current focus is at the far right so all others are candidates for
// DirectionLeft.
func buildGridRightAnchor(n int) (*spatialObj, *spatialObj, *focus.Manager) {
	root := newContainer()

	const w, h = 3, 2
	for i := range n - 1 {
		x := i * (w + 1)
		node := newFocusable(geom.Rect{
			Origin: geom.Point{X: float32(x), Y: 0},
			Size:   geom.Size{Width: w, Height: h},
		})
		link(root, node)
	}

	curX := (n - 1) * (w + 1)
	cur := newFocusable(geom.Rect{
		Origin: geom.Point{X: float32(curX), Y: 0},
		Size:   geom.Size{Width: w, Height: h},
	})
	link(root, cur)

	m := makeManager(root)
	m.SetFocus(cur, focus.ReasonProgrammatic)
	return root, cur, m
}

// buildGridLeftAnchor creates a root with n focusable children in a horizontal
// row. Current focus is at the far LEFT so DirectionLeft has NO candidates.
// Navigate returns false without calling m.Focus, isolating the pure traversal
// and scoring hot-path.
func buildGridLeftAnchor(n int) (*spatialObj, *spatialObj, *focus.Manager) {
	root := newContainer()

	const w, h = 3, 2
	cur := newFocusable(geom.Rect{
		Origin: geom.Point{X: 0, Y: 0},
		Size:   geom.Size{Width: w, Height: h},
	})
	link(root, cur)

	for i := range n - 1 {
		x := (i + 1) * (w + 1)
		node := newFocusable(geom.Rect{
			Origin: geom.Point{X: float32(x), Y: 0},
			Size:   geom.Size{Width: w, Height: h},
		})
		link(root, node)
	}

	m := makeManager(root)
	m.SetFocus(cur, focus.ReasonProgrammatic)
	return root, cur, m
}

// BenchmarkNavigate_100Candidates measures Navigate with 100 candidates.
//
// The anchor is at the leftmost position so DirectionLeft finds no candidate
// and returns false without dispatching focus events. This isolates the
// traversal + scoring hot-path and must report 0 allocs/op.
func BenchmarkNavigate_100Candidates(b *testing.B) {
	_, _, m := buildGridLeftAnchor(100)

	b.ReportAllocs()
	for b.Loop() {
		spatial.Navigate(m, spatial.DirectionLeft)
	}
}

// BenchmarkNavigate_1000Candidates is a scaling sanity benchmark with 1000
// candidates. Same no-candidate setup as the 100-candidate benchmark.
func BenchmarkNavigate_1000Candidates(b *testing.B) {
	_, _, m := buildGridLeftAnchor(1000)

	b.ReportAllocs()
	for b.Loop() {
		spatial.Navigate(m, spatial.DirectionLeft)
	}
}

// BenchmarkNavigate_100Candidates_WithMove benchmarks the full Navigate path
// including m.Focus (focus mutation + event dispatch) when a candidate is
// found. Focus is reset to cur before each iteration so the scoring loop
// executes on every call.
func BenchmarkNavigate_100Candidates_WithMove(b *testing.B) {
	_, cur, m := buildGridRightAnchor(100)

	b.ReportAllocs()
	for b.Loop() {
		m.SetFocus(cur, focus.ReasonProgrammatic)
		spatial.Navigate(m, spatial.DirectionLeft)
	}
}
