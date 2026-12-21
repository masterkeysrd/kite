package focus_test

import (
	"iter"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

// testObject is a lightweight dom.Node for focus tests.
type testObject struct {
	dom.Element // stub
	internaldom.Target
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
	obj := &testObject{focusable: true, display: layout.DisplayBlock}
	obj.render = &testRender{node: obj}
	return obj
}

// newNonFocusable returns a testObject that cannot receive focus.
func newNonFocusable() *testObject {
	obj := &testObject{focusable: false, display: layout.DisplayBlock}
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
func (o *testObject) Inert() bool                 { return false }
func (o *testObject) AppendChild(n dom.Node) dom.Node {
	o.children = append(o.children, n.(*testObject))
	n.(*testObject).parent = o
	return n
}
func (o *testObject) CreateElement(tag string) dom.Element      { return nil }
func (o *testObject) CreateTextNode(data string) dom.TextNode   { return nil }
func (o *testObject) GetElementByID(id string) dom.Element      { return nil }
func (o *testObject) Body() dom.Element                         { return nil }
func (o *testObject) PushScope(scope *dom.FocusScope)           {}
func (o *testObject) PopScope()                                 {}
func (o *testObject) ActiveScope() *dom.FocusScope              { return nil }
func (o *testObject) FocusNext() bool                           { return false }
func (o *testObject) FocusPrev() bool                           { return false }
func (o *testObject) QuerySelector(selector string) dom.Element { return nil }
func (o *testObject) ShowOverlay(el dom.Element, zIndex int)    {}
func (o *testObject) HideOverlay(el dom.Element)                {}
func (o *testObject) Overlays() iter.Seq[dom.Element]           { return nil }
func (o *testObject) Selection() dom.Selection                  { return nil }
func (o *testObject) CreateRange() dom.Range                    { return nil }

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

func (o *testObject) TextContent() string  { return "" }
func (o *testObject) NeedsSync() bool      { return false }
func (o *testObject) ChildNeedsSync() bool { return false }
func (o *testObject) MarkNeedsSync()       {}
func (o *testObject) ClearSyncFlags()      {}

func (o *testObject) AddEventListener(
	typ event.EventType,
	fn event.Listener,
	opts ...event.ListenerOption,
) event.Subscription {
	return o.Target.AddEventListener(typ, fn, opts...)
}

func (o *testObject) DispatchEvent(ev event.Event) bool { return o.Target.DispatchEvent(ev) }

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

type testLayout struct {
	internaldom.Geometry // stub
}

func (v *testLayout) IsRendered(n dom.Node) bool {
	if to, ok := n.(*testObject); ok {
		return to.render != nil && to.render.LayoutStyle().Display != layout.DisplayNone
	}
	return false
}

func (v *testLayout) BoundingClientRect(n dom.Node) (geom.Rect, bool) {
	return geom.Rect{}, false
}

var _ dom.Element = (*testObject)(nil)
var _ render.Object = (*testRender)(nil)

// ---------------------------------------------------------------------------
// Manager factory helpers
// ---------------------------------------------------------------------------

// makeManager returns a Manager and its event-capture infrastructure.
// root is the default scope root. captured accumulates dispatched focus
// event types in order.
func makeManager(root *testObject) (*focus.Manager, *[]event.EventType) {
	m := newBenchManager(root)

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

	m := newBenchManager(root)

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

func TestFocusUpdateSteps(t *testing.T) {
	for _, mode := range []string{"normal", "redirect", "disable", "detach"} {
		t.Run(mode, func(t *testing.T) {
			root := newNonFocusable()
			old, next, other := newFocusable(), newFocusable(), newFocusable()
			link(root, old)
			link(root, next)
			link(root, other)
			m := newBenchManager(root)
			doc := m.Document()
			m.SetFocus(old, focus.ReasonKeyboard)

			var got []event.EventType
			observe := func(e event.Event) {
				got = append(got, e.Type())
				if !e.IsTrusted() || !e.Composed() || e.Cancelable() {
					t.Errorf("invalid flags on %s", e.Type())
				}
				if e.Target() == next {
					if doc.ActiveElement() != next || e.(*event.FocusEvent).RelatedTarget != old {
						t.Errorf("incorrect focus during %s", e.Type())
					}

					return
				}
				if doc.IsElementFocused(old) || e.(*event.FocusEvent).RelatedTarget != next {
					t.Errorf("incorrect blur during %s", e.Type())
				}
				if mode != "redirect" || e.Type() == event.EventBlur {
					if doc.ActiveElement() != doc.Body() {
						t.Errorf("missing body fallback during %s", e.Type())
					}
				}
			}
			old.AddEventListener(event.EventBlur, observe)
			old.AddEventListener(event.EventFocusOut, observe)
			next.AddEventListener(event.EventFocus, observe)
			next.AddEventListener(event.EventFocusIn, observe)
			var want dom.Element = next
			old.AddEventListener(event.EventBlur, func(event.Event) {
				switch mode {
				case "redirect":
					m.SetFocus(other, focus.ReasonKeyboard)
					want = other
				case "disable":
					next.disabled = true
					want = doc.Body()
				case "detach":
					next.parent = nil
					want = doc.Body()
				}
			})

			m.SetFocus(next, focus.ReasonPointer)
			order := []event.EventType{event.EventBlur, event.EventFocusOut}
			if mode == "normal" {
				order = append(order, event.EventFocus, event.EventFocusIn)
			}
			if doc.ActiveElement() != want || !slices.Equal(order, got) {
				active := doc.ActiveElement()
				t.Errorf("active=%p events=%v; want %p, %v", active, got, want, order)
			}
		})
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

	m.FocusNext() // nil → a
	if m.Document().ActiveElement() != a {
		t.Errorf("after 1st Next: got %v, want a", m.Document().ActiveElement())
	}
	m.FocusNext() // a → b
	if m.Document().ActiveElement() != b {
		t.Errorf("after 2nd Next: got %v, want b", m.Document().ActiveElement())
	}
	m.FocusNext() // b → c
	if m.Document().ActiveElement() != c {
		t.Errorf("after 3rd Next: got %v, want c", m.Document().ActiveElement())
	}
	m.FocusNext() // c → a (wrap)
	if m.Document().ActiveElement() != a {
		t.Errorf("after wrap Next: got %v, want a", m.Document().ActiveElement())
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

	m.FocusPrev() // nil → c (last)
	if m.Document().ActiveElement() != c {
		t.Errorf("after 1st Previous: got %v, want c", m.Document().ActiveElement())
	}
	m.FocusPrev() // c → b
	if m.Document().ActiveElement() != b {
		t.Errorf("after 2nd Previous: got %v, want b", m.Document().ActiveElement())
	}
	m.FocusPrev() // b → a
	if m.Document().ActiveElement() != a {
		t.Errorf("after 3rd Previous: got %v, want a", m.Document().ActiveElement())
	}
	m.FocusPrev() // a → c (wrap)
	if m.Document().ActiveElement() != c {
		t.Errorf("after wrap Previous: got %v, want c", m.Document().ActiveElement())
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
	m.FocusNext()

	if m.Document().ActiveElement() != b {
		t.Errorf("Next should skip non-focusable; got %v, want b", m.Document().ActiveElement())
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
	m.FocusNext()

	if m.Document().ActiveElement() != b {
		t.Errorf("Next should skip disabled node; got %v, want b", m.Document().ActiveElement())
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
	m.FocusNext()

	if m.Document().ActiveElement() != b {
		t.Errorf("Next should skip display:none node; got %v, want b", m.Document().ActiveElement())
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

	if m.Document().ActiveElement() != a {
		t.Errorf("PopScope: got %v, want previous focus a", m.Document().ActiveElement())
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
	m.FocusNext()
	if m.Document().ActiveElement() != inside {
		t.Errorf("Next within inner scope: got %v, want inside", m.Document().ActiveElement())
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
	if m.Document().ActiveElement() != a {
		t.Errorf("expected current focus to be a, got %v", m.Document().ActiveElement())
	}

	// Clear focus using SetFocus(nil).
	*captured = nil
	ok = m.SetFocus(nil, focus.ReasonProgrammatic)
	if !ok {
		t.Error("SetFocus(nil) should return true")
	}
	doc := m.Document()
	if got := doc.ActiveElement(); got != doc.Body() || doc.IsElementFocused(got) {
		t.Errorf("expected body without focus, got %v", got)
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

func TestManager_IsElementFocused(t *testing.T) {
	doc := internaldom.NewDocument()
	host := domtest.NewStandaloneHost(doc, nil, nil)
	host.BindFocus()
	body := doc.Body()
	body.SetTabIndex(0)
	child := doc.CreateElement("button")
	body.AppendChild(child)

	if !doc.IsElementActive(body) || doc.IsElementFocused(body) || doc.IsElementActive(child) {
		t.Fatal("only the unfocused body is a fallback")
	}
	body.Focus()
	if !doc.IsElementActive(body) || !doc.IsElementFocused(body) {
		t.Fatal("a focused body is not a fallback")
	}
	child.Focus()
	if !doc.IsElementActive(child) || !doc.IsElementFocused(child) || doc.IsElementFocused(body) {
		t.Fatal("child focus must suppress body fallback")
	}
	child.Blur()
	if !doc.IsElementActive(body) || doc.IsElementFocused(body) || doc.IsElementFocused(child) {
		t.Fatal("blur must restore the fallback")
	}
}

func TestManagerWithoutRenderedCheck(t *testing.T) {
	root, scope := newNonFocusable(), newNonFocusable()
	inside, outside, disabled := newFocusable(), newFocusable(), newFocusable()
	inside.render = nil
	disabled.disabled = true
	link(root, scope)
	link(root, outside)
	link(scope, inside)
	link(scope, disabled)

	doc := internaldom.NewDocument()
	host := domtest.NewStandaloneHost(doc, nil, nil)
	m := host.BindFocus()
	m.ActiveScope().Root = root
	m.PushScope(&dom.FocusScope{Root: scope})
	if !m.SetFocus(inside, focus.ReasonProgrammatic) || doc.ActiveElement() != inside {
		t.Fatal("missing rendered check blocked eligible element")
	}
	for _, el := range []dom.Element{disabled, outside, scope} {
		if m.SetFocus(el, focus.ReasonProgrammatic) || doc.ActiveElement() != inside {
			t.Fatal("missing rendered check bypassed logical eligibility")
		}
	}
}

func newBenchManager(root *testObject) *focus.Manager {
	doc := internaldom.NewDocument()
	host := domtest.NewStandaloneHost(doc, nil, nil)
	geometry := &testLayout{}
	host.LayoutSource = geometry
	host.Manager = focus.NewManager(doc, geometry.IsRendered)
	m := host.BindFocus()
	m.ActiveScope().Root = root

	return m
}

// BenchmarkManager_Next_LargeTree measures FocusNext() over a flat tree with many
// focusable siblings, approximating a toolbar or menu bar scenario.
func BenchmarkManager_Next_LargeTree(b *testing.B) {
	const n = 256
	root := newNonFocusable()
	for range n {
		link(root, newFocusable())
	}

	m := newBenchManager(root)
	m.FocusNext() // land on first element

	for b.Loop() {
		m.FocusNext()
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
