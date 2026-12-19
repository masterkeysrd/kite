package focus_test

import (
	"iter"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/event/interest"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

// testObject is a lightweight dom.Node for focus tests.
type testObject struct {
	dom.Element  // stub
	target       event.EventTarget
	parent       *testObject
	children     []*testObject
	focusable    bool
	disabled     bool
	disconnected bool
	display      layout.Display
	render       *testRender
	tabIndex     int
}

type testRender struct {
	node  *testObject
	dirty int
}

// newFocusable returns a testObject that can receive focus (display=Block).
func newFocusable() *testObject {
	obj := &testObject{focusable: true, display: layout.DisplayBlock, target: event.NewTarget()}
	obj.render = &testRender{node: obj}
	return obj
}

// newNonFocusable returns a testObject that cannot receive focus.
func newNonFocusable() *testObject {
	obj := &testObject{focusable: false, display: layout.DisplayBlock, target: event.NewTarget()}
	obj.render = &testRender{node: obj}
	return obj
}

// link appends child to parent's children list (DOM order).
func link(parent, child *testObject) {
	child.parent = parent
	parent.children = append(parent.children, child)
}

// --- dom.Node interface ------------------------------------------------------

func (o *testObject) Kind() dom.Kind   { return dom.KindElement }
func (o *testObject) NodeName() string { return "test" }
func (o *testObject) Parent() dom.Node {
	if o.parent == nil {
		return nil
	}
	return o.parent
}
func (o *testObject) ParentElement() dom.Element { return nil }
func (o *testObject) NextSibling() dom.Node {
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
func (o *testObject) PreviousSibling() dom.Node {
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
func (o *testObject) OwnerDocument() dom.Document { return nil }
func (o *testObject) IsConnected() bool           { return !o.disconnected }
func (o *testObject) AppendChild(n dom.Node) dom.Node {
	o.children = append(o.children, n.(*testObject))
	n.(*testObject).parent = o
	return n
}
func (o *testObject) CreateElement(tag string, self dom.Node) dom.Element    { return nil }
func (o *testObject) CreateTextNode(data string, self dom.Node) dom.TextNode { return nil }
func (o *testObject) GetElementByID(id string) dom.Element                   { return nil }
func (o *testObject) Body() dom.Element                                      { return nil }
func (o *testObject) IsFocused(el dom.Element) bool                          { return false }
func (o *testObject) PushScope(scope *dom.FocusScope)                        {}
func (o *testObject) PopScope()                                              {}
func (o *testObject) ActiveScope() *dom.FocusScope                           { return nil }
func (o *testObject) CurrentFocus() dom.Element                              { return nil }
func (o *testObject) NextFocus() bool                                        { return false }
func (o *testObject) PreviousFocus() bool                                    { return false }
func (o *testObject) QuerySelector(selector string) dom.Element              { return nil }
func (o *testObject) ShowOverlay(el dom.Element, zIndex int)                 {}
func (o *testObject) HideOverlay(el dom.Element)                             {}
func (o *testObject) Overlays() iter.Seq[dom.Element]                        { return nil }
func (o *testObject) Selection() dom.Selection                               { return nil }
func (o *testObject) CreateRange() dom.Range                                 { return nil }
func (o *testObject) Host() any                                              { return nil }
func (o *testObject) SetHost(any)                                            {}
func (o *testObject) Layout() dom.Layout                                     { return nil }
func (o *testObject) SetLayout(v dom.Layout)                                 {}

func (o *testObject) InsertBefore(n, ref dom.Node) dom.Node             { return nil }
func (o *testObject) RemoveChild(n dom.Node) dom.Node                   { return nil }
func (o *testObject) ReplaceChild(newChild, oldChild dom.Node) dom.Node { return nil }
func (o *testObject) FirstChild() dom.Node {
	if len(o.children) == 0 {
		return nil
	}
	return o.children[0]
}
func (o *testObject) LastChild() dom.Node {
	if len(o.children) == 0 {
		return nil
	}
	return o.children[len(o.children)-1]
}
func (o *testObject) HasChildNodes() bool { return len(o.children) > 0 }
func (o *testObject) Contains(n dom.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if cur == o {
			return true
		}
	}
	return false
}
func (o *testObject) ChildNodes() iter.Seq[dom.Node] {
	return func(yield func(dom.Node) bool) {
		for _, child := range o.children {
			if !yield(child) {
				return
			}
		}
	}
}

func (o *testObject) Unwrap() dom.Node     { return nil }
func (o *testObject) TextContent() string  { return "" }
func (o *testObject) NeedsSync() bool      { return false }
func (o *testObject) ChildNeedsSync() bool { return false }
func (o *testObject) MarkNeedsSync()       {}
func (o *testObject) ClearSyncFlags()      {}
func (o *testObject) AddEventListener(typ event.EventType, fn event.Listener, opts ...event.Option) event.Subscription {
	return o.target.AddEventListener(typ, fn, opts...)
}

func (o *testObject) ListenerSnapshot(
	typ event.EventType,
) interest.Snapshot[event.Listener] {
	return o.target.ListenerSnapshot(typ)
}

func (o *testObject) RemoveRegistration(id uint64) {
	o.target.RemoveRegistration(id)
}

func (o *testObject) EventTarget() event.EventTarget { return o }

// --- dom.Focusable and dom.Disableable ---------------------------------------

func (o *testObject) IsFocusable() bool { return o.focusable }
func (o *testObject) Focus()            {}
func (o *testObject) Blur()             {}
func (o *testObject) IsDisabled() bool  { return o.disabled }
func (o *testObject) SetDisabled(v bool) {
	o.disabled = v
}
func (o *testObject) TabIndex() int         { return o.tabIndex }
func (o *testObject) SetTabIndex(index int) { o.tabIndex = index }

// --- render.Object interface (testRender) ------------------------------------

func (r *testRender) EventTarget() event.EventTarget { return r.node }
func (r *testRender) Parent() render.Object {
	if r.node.parent != nil {
		return r.node.parent.render
	}
	return nil
}
func (r *testRender) FirstChild() render.Object {
	if len(r.node.children) > 0 {
		return r.node.children[0].render
	}
	return nil
}
func (r *testRender) LastChild() render.Object {
	if len(r.node.children) > 0 {
		return r.node.children[len(r.node.children)-1].render
	}
	return nil
}
func (r *testRender) NextSibling() render.Object {
	if ns := r.node.NextSibling(); ns != nil {
		return ns.(*testObject).render
	}
	return nil
}
func (r *testRender) PreviousSibling() render.Object {
	if ps := r.node.PreviousSibling(); ps != nil {
		return ps.(*testObject).render
	}
	return nil
}
func (r *testRender) Children() iter.Seq[render.Object] {
	return func(yield func(render.Object) bool) {
		for _, c := range r.node.children {
			if !yield(c.render) {
				return
			}
		}
	}
}
func (r *testRender) InsertChild(child, before render.Object) {}
func (r *testRender) RemoveChild(child render.Object)         {}
func (r *testRender) ComputedStyle() *layout.Style {
	return &layout.Style{Display: r.node.display}
}
func (r *testRender) Computed() any                        { return r.ComputedStyle() }
func (r *testRender) SetComputed(any)                      {}
func (r *testRender) SetLayoutStyle(layout.Style)          {}
func (r *testRender) Flags() render.DirtyFlag              { return 0 }
func (r *testRender) MarkDirty(f render.DirtyFlag)         { r.dirty++ }
func (r *testRender) ClearDirty(render.DirtyFlag)          {}
func (r *testRender) MarkChildrenDirty()                   {}
func (r *testRender) ClearDirtyRecursive(render.DirtyFlag) {}
func (r *testRender) IsDetached() bool                     { return false }

// layout.Node implementation
func (r *testRender) LayoutStyle() *layout.Style {
	return r.ComputedStyle()
}
func (r *testRender) FirstLayoutChild() layout.Node {
	if len(r.node.children) == 0 {
		return nil
	}
	return r.node.children[0].render
}
func (r *testRender) NextLayoutSibling(child layout.Node) layout.Node {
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
func (r *testRender) IsDirtyLayout() bool                                      { return false }
func (r *testRender) IsDirtyPaint() bool                                       { return false }
func (r *testRender) HasChildNeedsPaint() bool                                 { return false }
func (r *testRender) ClearDirtyLayout()                                        {}
func (r *testRender) Fragment() *layout.Fragment                               { return nil }
func (r *testRender) CachedLayout(layout.ConstraintSpace) *layout.Fragment     { return nil }
func (r *testRender) SetCachedLayout(layout.ConstraintSpace, *layout.Fragment) {}
func (r *testRender) CachedMinMaxSizes(metrics layout.LayoutMetrics) (layout.MinMaxSizes, bool) {
	return layout.MinMaxSizes{}, false
}
func (r *testRender) SetCachedMinMaxSizes(layout.LayoutMetrics, layout.MinMaxSizes) {}
func (r *testRender) CachedBlockSize(metrics layout.LayoutMetrics, width layout.Unit) (layout.Unit, bool) {
	return 0, false
}
func (r *testRender) SetCachedBlockSize(metrics layout.LayoutMetrics, width, height layout.Unit) {}
func (r *testRender) LogicalNode() dom.Node                                                      { return r.node }

func (r *testRender) Offset() layout.Point                  { return layout.Point{} }
func (r *testRender) SetOffset(layout.Point)                {}
func (r *testRender) IsAnonymous() bool                     { return false }
func (r *testRender) MaxScroll() (layout.Unit, layout.Unit) { return 0, 0 }

type testDocument struct {
	*testObject
}

func (d *testDocument) Focus(el dom.Element) {}
func (d *testDocument) IsFocused(el dom.Element) bool {
	return false
}
func (d *testDocument) Unwrap() dom.Node                     { return d.testObject }
func (d *testDocument) Layout() dom.Layout                   { return &testLayout{} }
func (d *testDocument) NavigateFocus(dir dom.Direction) bool { return false }
func (d *testDocument) MoveCaret(dir dom.Direction) bool     { return false }

type testLayout struct {
	dom.Layout // stub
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
	if to, ok := curr.(*testObject); ok {
		return to.render != nil && to.render.LayoutStyle().Display != layout.DisplayNone
	}
	return false
}

func (v *testLayout) GetBoundingClientRect(n dom.Node) (geom.Rect, bool) {
	return geom.Rect{}, false
}

func (*testDocument) Loop() dom.Loop { return nil }

var _ dom.Element = (*testObject)(nil)
var _ dom.Document = (*testDocument)(nil)
var _ render.Object = (*testRender)(nil)

// ---------------------------------------------------------------------------
// Manager factory helpers
// ---------------------------------------------------------------------------

// makeManager returns a Manager and its event-capture infrastructure.
// root is the default scope root. captured accumulates dispatched focus
// event types in order.
func makeManager(root *testObject) (*focus.Manager, *[]event.EventType) {
	doc := &testDocument{testObject: root}
	dispatcher := internaldom.NewDispatcher()
	m := focus.NewManager(doc, dispatcher)

	var captured []event.EventType
	for _, typ := range []event.EventType{
		event.EventFocus, event.EventBlur,
		event.EventFocusIn, event.EventFocusOut,
	} {
		t := typ
		root.AddEventListener(t, func(e event.Event) {
			captured = append(captured, e.Type())
		})
		root.AddEventListener(t, func(e event.Event) {
			captured = append(captured, e.Type())
		}, event.Capture())
	}
	return m, &captured
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

// TestManager_SetFocus_EmitsFocusevent verifies that switching focus from one
// element to another emits blur/focusout on the old target and focus/focusin on
// the new target.
func TestManager_SetFocus_EmitsFocusevent(t *testing.T) {
	t.Parallel()

	root := newNonFocusable()
	a := newFocusable()
	b := newFocusable()
	link(root, a)
	link(root, b)

	d := internaldom.NewDispatcher()
	doc := &testDocument{testObject: root}
	m := focus.NewManager(doc, d)

	var fired []event.EventType
	for _, typ := range []event.EventType{event.EventFocusIn, event.EventFocusOut} {
		t2 := typ
		root.AddEventListener(t2, func(e event.Event) {
			fired = append(fired, e.Type())
		})
	}

	// Focus a → b: should emit focusout (bubbling) then focusin (bubbling).
	m.SetFocus(a, focus.ReasonProgrammatic)
	fired = nil // reset; we only care about the a→b transition

	m.SetFocus(b, focus.ReasonProgrammatic)

	hasFocusOut := false
	hasFocusIn := false
	for _, typ := range fired {
		if typ == event.EventFocusOut {
			hasFocusOut = true
		}
		if typ == event.EventFocusIn {
			hasFocusIn = true
		}
	}
	if !hasFocusOut {
		t.Error("expected focusout event on focus transition, got none")
	}
	if !hasFocusIn {
		t.Error("expected focusin event on focus transition, got none")
	}
}

// TestManager_Next_DOMOrderWithinScope verifies that Next walks focusable
// nodes in DOM tree order within the active scope.
func TestManager_Next_DOMOrderWithinScope(t *testing.T) {
	t.Parallel()

	root := newNonFocusable()
	a := newFocusable()
	b := newFocusable()
	c := newFocusable()
	link(root, a)
	link(root, b)
	link(root, c)

	m, _ := makeManager(root)

	m.Next() // nil → a
	if m.Current() != a {
		t.Errorf("after 1st Next: got %v, want a", m.Current())
	}
	m.Next() // a → b
	if m.Current() != b {
		t.Errorf("after 2nd Next: got %v, want b", m.Current())
	}
	m.Next() // b → c
	if m.Current() != c {
		t.Errorf("after 3rd Next: got %v, want c", m.Current())
	}
	m.Next() // c → a (wrap)
	if m.Current() != a {
		t.Errorf("after wrap Next: got %v, want a", m.Current())
	}
}

// TestManager_Previous_ReverseOrder verifies that Previous walks focusable
// nodes in reverse DOM order, wrapping correctly.
func TestManager_Previous_ReverseOrder(t *testing.T) {
	t.Parallel()

	root := newNonFocusable()
	a := newFocusable()
	b := newFocusable()
	c := newFocusable()
	link(root, a)
	link(root, b)
	link(root, c)

	m, _ := makeManager(root)

	m.Previous() // nil → c (last)
	if m.Current() != c {
		t.Errorf("after 1st Previous: got %v, want c", m.Current())
	}
	m.Previous() // c → b
	if m.Current() != b {
		t.Errorf("after 2nd Previous: got %v, want b", m.Current())
	}
	m.Previous() // b → a
	if m.Current() != a {
		t.Errorf("after 3rd Previous: got %v, want a", m.Current())
	}
	m.Previous() // a → c (wrap)
	if m.Current() != c {
		t.Errorf("after wrap Previous: got %v, want c", m.Current())
	}
}

// TestManager_SkipsNonFocusable verifies that non-focusable nodes are excluded
// from tab navigation.
func TestManager_SkipsNonFocusable(t *testing.T) {
	t.Parallel()

	root := newNonFocusable()
	a := newFocusable()
	skip := newNonFocusable() // focusable == false
	b := newFocusable()
	link(root, a)
	link(root, skip)
	link(root, b)

	m, _ := makeManager(root)
	m.SetFocus(a, focus.ReasonProgrammatic)
	m.Next()

	if m.Current() != b {
		t.Errorf("Next should skip non-focusable; got %v, want b", m.Current())
	}
}

// TestManager_SkipsDisabled verifies that disabled nodes are excluded from
// tab navigation.
func TestManager_SkipsDisabled(t *testing.T) {
	t.Parallel()

	root := newNonFocusable()
	a := newFocusable()
	disabled := newFocusable()
	disabled.disabled = true
	b := newFocusable()
	link(root, a)
	link(root, disabled)
	link(root, b)

	m, _ := makeManager(root)
	m.SetFocus(a, focus.ReasonProgrammatic)
	m.Next()

	if m.Current() != b {
		t.Errorf("Next should skip disabled node; got %v, want b", m.Current())
	}
}

// TestManager_SkipsDisplayNone verifies that display:none nodes are excluded
// from tab navigation.
func TestManager_SkipsDisplayNone(t *testing.T) {
	t.Parallel()

	root := newNonFocusable()
	a := newFocusable()
	hidden := newFocusable()
	hidden.display = layout.DisplayNone
	b := newFocusable()
	link(root, a)
	link(root, hidden)
	link(root, b)

	m, _ := makeManager(root)
	m.SetFocus(a, focus.ReasonProgrammatic)
	m.Next()

	if m.Current() != b {
		t.Errorf("Next should skip display:none node; got %v, want b", m.Current())
	}
}

// TestScope_PushCapturesPreviousFocus verifies that PushScope records the
// current focus in Scope.PreviousFocus.
func TestScope_PushCapturesPreviousFocus(t *testing.T) {
	t.Parallel()

	root := newNonFocusable()
	a := newFocusable()
	link(root, a)

	modal := newNonFocusable()
	link(root, modal)

	m, _ := makeManager(root)
	m.SetFocus(a, focus.ReasonProgrammatic)

	s := &dom.FocusScope{Root: modal}
	m.PushScope(s)

	if s.PreviousFocus != a {
		t.Errorf("PushScope should capture previous focus; got %v, want a", s.PreviousFocus)
	}
}

// TestScope_PopRestoresFocus_ReasonRestore verifies that PopScope restores
// PreviousFocus with ReasonRestore.
func TestScope_PopRestoresFocus_ReasonRestore(t *testing.T) {
	t.Parallel()

	root := newNonFocusable()
	a := newFocusable()
	link(root, a)

	modal := newNonFocusable()
	modalBtn := newFocusable()
	link(root, modal)
	link(modal, modalBtn)

	m, _ := makeManager(root)
	m.SetFocus(a, focus.ReasonProgrammatic)

	s := &dom.FocusScope{Root: modal}
	m.PushScope(s)
	m.SetFocus(modalBtn, focus.ReasonProgrammatic)

	m.PopScope()

	if m.Current() != a {
		t.Errorf("PopScope should restore previous focus; got %v, want a", m.Current())
	}
	if m.Reason() != focus.ReasonRestore {
		t.Errorf("PopScope should use ReasonRestore; got %v", m.Reason())
	}
}

// TestIsFocusVisible_OnlyKeyboardReason verifies that IsFocusVisible returns
// true only when focus was acquired via the keyboard.
func TestIsFocusVisible_OnlyKeyboardReason(t *testing.T) {
	t.Parallel()

	root := newNonFocusable()
	a := newFocusable()
	link(root, a)

	m, _ := makeManager(root)

	m.SetFocus(a, focus.ReasonPointer)
	if m.IsFocusVisible(a) {
		t.Error("IsFocusVisible should be false for ReasonPointer")
	}

	m.SetFocus(a, focus.ReasonProgrammatic)
	if m.IsFocusVisible(a) {
		t.Error("IsFocusVisible should be false for ReasonProgrammatic")
	}

	m.SetFocus(a, focus.ReasonKeyboard)
	if !m.IsFocusVisible(a) {
		t.Error("IsFocusVisible should be true for ReasonKeyboard")
	}

	m.SetFocus(a, focus.ReasonRestore)
	if m.IsFocusVisible(a) {
		t.Error("IsFocusVisible should be false for ReasonRestore")
	}
}

// TestFocusFilter_RespectsScopeBoundary verifies that Focus returns false and
// Next skips objects outside the active scope.
func TestFocusFilter_RespectsScopeBoundary(t *testing.T) {
	t.Parallel()

	root := newNonFocusable()
	outside := newFocusable() // in root scope but not in inner scope
	modal := newNonFocusable()
	inside := newFocusable()
	link(root, outside)
	link(root, modal)
	link(modal, inside)

	m, _ := makeManager(root)
	// Focus outside first (in root scope).
	m.SetFocus(outside, focus.ReasonProgrammatic)

	// Push inner scope limited to modal subtree.
	s := &dom.FocusScope{Root: modal}
	m.PushScope(s)

	// Direct focus on outside should fail — it's not in the inner scope.
	ok := m.SetFocus(outside, focus.ReasonProgrammatic)
	if ok {
		t.Error("Focus on object outside active scope should return false")
	}

	// Next should only reach inside (the only focusable in the inner scope).
	m.Next()
	if m.Current() != inside {
		t.Errorf("Next within inner scope: got %v, want inside", m.Current())
	}
}

// TestManager_SetFocus_NilClearsFocus verifies that calling SetFocus(nil) clears the current focus.
func TestManager_SetFocus_NilClearsFocus(t *testing.T) {
	t.Parallel()

	root := newNonFocusable()
	a := newFocusable()
	link(root, a)

	m, captured := makeManager(root)

	// Initial focus on a.
	ok := m.SetFocus(a, focus.ReasonProgrammatic)
	if !ok {
		t.Fatal("failed to focus a")
	}
	if m.Current() != a {
		t.Errorf("expected current focus to be a, got %v", m.Current())
	}

	// Clear focus using SetFocus(nil).
	*captured = nil
	ok = m.SetFocus(nil, focus.ReasonProgrammatic)
	if !ok {
		t.Error("SetFocus(nil) should return true")
	}
	if m.Current() != nil {
		t.Errorf("expected current focus to be nil, got %v", m.Current())
	}

	// Verify blur events were fired.
	hasBlur := slices.Contains(*captured, event.EventBlur)
	if !hasBlur {
		t.Error("expected EventBlur to be fired on focus clear")
	}
}

// TestScope_PrunesDisconnectedScopes verifies that if the active focus scope's
// Root is disconnected/unmounted from the DOM, it is automatically pruned
// from the stack, preventing view lockout.
func TestScope_PrunesDisconnectedScopes(t *testing.T) {
	t.Parallel()

	root := newNonFocusable()
	a := newFocusable()
	link(root, a)

	modal := newNonFocusable()
	modalBtn := newFocusable()
	link(root, modal)
	link(modal, modalBtn)

	m, _ := makeManager(root)
	m.SetFocus(a, focus.ReasonProgrammatic)

	s := &dom.FocusScope{Root: modal}
	m.PushScope(s)
	m.SetFocus(modalBtn, focus.ReasonProgrammatic)

	// Simulate unmounting the modal
	modal.disconnected = true

	// Accessing the active scope should prune the disconnected scope
	active := m.ActiveScope()
	if active == s {
		t.Error("expected disconnected scope to be pruned from the stack")
	}

	// Focus should now be allowed to move back to a connected element in the root scope
	ok := m.SetFocus(a, focus.ReasonProgrammatic)
	if !ok {
		t.Error("expected SetFocus(a) to succeed after active scope was pruned")
	}
}

// newBenchManager returns a Manager with a simple no-op dispatcher/resolver,
// suitable for benchmarks that don't care about event dispatch.
func newBenchManager(root *testObject) *focus.Manager {
	d := internaldom.NewDispatcher()
	doc := &testDocument{testObject: root}
	return focus.NewManager(doc, d)
}

// BenchmarkManager_Next_LargeTree measures Next() over a flat tree with many
// focusable siblings, approximating a toolbar or menu bar scenario.
func BenchmarkManager_Next_LargeTree(b *testing.B) {
	const n = 256
	root := newNonFocusable()
	for range n {
		link(root, newFocusable())
	}

	m := newBenchManager(root)
	m.Next() // land on first element

	for b.Loop() {
		m.Next()
	}
}

// BenchmarkScope_PushPop_Cost measures the combined cost of PushScope +
// PopScope, which includes focus capture and restore.
func BenchmarkScope_PushPop_Cost(b *testing.B) {
	root := newNonFocusable()
	prev := newFocusable()
	link(root, prev)

	modal := newNonFocusable()
	inside := newFocusable()
	link(root, modal)
	link(modal, inside)

	m := newBenchManager(root)
	m.SetFocus(prev, focus.ReasonProgrammatic)

	for b.Loop() {
		s := &dom.FocusScope{Root: modal, Autofocus: inside}
		m.PushScope(s)
		m.PopScope()
	}
}
