package tui_test

import (
	"image/color"
	"iter"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
	"github.com/masterkeysrd/kite/internal/tui"
	"github.com/masterkeysrd/kite/ports/tui/style"
)

type fakeNode struct {
	rawStyle            style.Style
	elementDefaultStyle style.Style // optional per-element-type default
	intrinsicStyle      style.Style // optional UA-forced intrinsic style
	kind                dom.Kind
	doc                 dom.Document
	hovered             bool
	active              bool
	disabled            bool
}

func (n *fakeNode) IsHovered() bool    { return n.hovered }
func (n *fakeNode) IsActive() bool     { return n.active }
func (n *fakeNode) IsDisabled() bool   { return n.disabled }
func (n *fakeNode) SetDisabled(v bool) { n.disabled = v }

func (n *fakeNode) Kind() dom.Kind                           { return n.kind }
func (n *fakeNode) NodeName() string                         { return "fake" }
func (n *fakeNode) Parent() dom.Node                         { return nil }
func (n *fakeNode) ParentElement() dom.Element               { return nil }
func (n *fakeNode) NextSibling() dom.Node                    { return nil }
func (n *fakeNode) PreviousSibling() dom.Node                { return nil }
func (n *fakeNode) OwnerDocument() dom.Document              { return n.doc }
func (n *fakeNode) IsConnected() bool                        { return true }
func (n *fakeNode) AppendChild(dom.Node) dom.Node            { return nil }
func (n *fakeNode) InsertBefore(dom.Node, dom.Node) dom.Node { return nil }
func (n *fakeNode) RemoveChild(dom.Node) dom.Node            { return nil }
func (n *fakeNode) ReplaceChild(dom.Node, dom.Node) dom.Node { return nil }
func (n *fakeNode) FirstChild() dom.Node                     { return nil }
func (n *fakeNode) LastChild() dom.Node                      { return nil }
func (n *fakeNode) HasChildNodes() bool                      { return false }
func (n *fakeNode) Contains(dom.Node) bool                   { return false }
func (n *fakeNode) ChildNodes() iter.Seq[dom.Node]           { return nil }
func (n *fakeNode) Unwrap() dom.Node                         { return nil }
func (n *fakeNode) TextContent() string                      { return "" }
func (n *fakeNode) CloneNode(bool) dom.Node                  { return nil }
func (n *fakeNode) EventTarget() event.EventTarget           { return nil }
func (n *fakeNode) AddEventListener(event.EventType, event.Listener, ...event.Option) event.Subscription {
	return nil
}
func (n *fakeNode) DispatchTo(event.Event)       {}
func (n *fakeNode) DispatchToTarget(event.Event) {}
func (n *fakeNode) RemoveRegistration(uint64)    {}

func (n *fakeNode) TagName() string                          { return "fake" }
func (n *fakeNode) ID() string                               { return "" }
func (n *fakeNode) SetID(string)                             {}
func (n *fakeNode) Class() string                            { return "" }
func (n *fakeNode) SetClass(string)                          {}
func (n *fakeNode) Attribute(string) (string, bool)          { return "", false }
func (n *fakeNode) SetAttribute(string, string)              {}
func (n *fakeNode) RemoveAttribute(string)                   {}
func (n *fakeNode) HasAttribute(string) bool                 { return false }
func (n *fakeNode) EachAttribute(func(string, string) bool)  {}
func (n *fakeNode) QuerySelector(string) dom.Element         { return nil }
func (n *fakeNode) ReplaceWith(...dom.Node) dom.Element      { return nil }
func (n *fakeNode) AttachUARoot(dom.Node)                    {}
func (n *fakeNode) Scroll() (float32, float32)               { return 0, 0 }
func (n *fakeNode) ScrollTo(float32, float32)                {}
func (n *fakeNode) ScrollBy(float32, float32)                {}
func (n *fakeNode) ScrollCursorIntoView()                    {}
func (n *fakeNode) ProvidesCursor() bool                     { return false }
func (n *fakeNode) GetBoundingClientRect() (geom.Rect, bool) { return geom.Rect{}, false }
func (n *fakeNode) TabIndex() int                            { return -1 }
func (n *fakeNode) SetTabIndex(int)                          {}
func (n *fakeNode) Focus()                                   {}
func (n *fakeNode) Blur()                                    {}
func (n *fakeNode) IsFocusable() bool                        { return false }

func (n *fakeNode) RawStyle() style.Style       { return n.rawStyle }
func (n *fakeNode) DefaultStyle() style.Style   { return n.elementDefaultStyle }
func (n *fakeNode) IntrinsicStyle() style.Style { return n.intrinsicStyle }

type fakeDocument struct {
	dom.Document
	view    dom.View
	focused dom.Element
}

func (d *fakeDocument) DefaultView() dom.View     { return d.view }
func (d *fakeDocument) CurrentFocus() dom.Element { return d.focused }

type fakeView struct {
	dom.View
	size geom.Size
}

func (v *fakeView) ViewportSize() geom.Size { return v.size }

func TestResolver_DefaultsApplied(t *testing.T) {
	r := styler.NewResolver(tui.StyleSpec())
	n := &fakeNode{kind: dom.KindElement}
	ro := render.NewBox(n, nil)
	ro.MarkDirty(render.DirtyStyle)

	got := r.Resolve(ro, nil)
	want := style.DefaultStyle()

	if got.Display != want.Display {
		t.Errorf("Display = %v, want %v", got.Display, want.Display)
	}
	if got.Foreground != want.Foreground {
		t.Errorf("Foreground = %v, want %v", got.Foreground, want.Foreground)
	}
}

func TestResolver_InheritsColor(t *testing.T) {
	r := styler.NewResolver(tui.StyleSpec())

	parentFG := color.RGBA{R: 100, G: 200, B: 50, A: 255}
	parentComputed := &style.Computed{
		Foreground: parentFG,
	}

	childNode := &fakeNode{kind: dom.KindElement}
	childRO := render.NewBox(childNode, nil)
	childRO.MarkDirty(render.DirtyStyle)

	got := r.Resolve(childRO, parentComputed)

	if got.Foreground != parentFG {
		t.Errorf("child: Foreground = %v, want inherited %v", got.Foreground, parentFG)
	}
}

func TestResolver_InheritsTextAlign(t *testing.T) {
	r := styler.NewResolver(tui.StyleSpec())

	parentComputed := &style.Computed{
		TextAlign: style.TextAlignCenter,
	}

	childNode := &fakeNode{kind: dom.KindElement}
	childRO := render.NewBox(childNode, nil)
	childRO.MarkDirty(render.DirtyStyle)

	got := r.Resolve(childRO, parentComputed)

	if got.TextAlign != style.TextAlignCenter {
		t.Errorf("child: TextAlign = %v, want inherited TextAlignCenter", got.TextAlign)
	}
}

func TestRegression_InheritancePropagation(t *testing.T) {
	view := render.NewRenderView()
	view.SetViewportSize(geom.Size{Width: 80, Height: 24})

	pNode := &fakeNode{kind: dom.KindElement, rawStyle: style.S().Foreground(color.White)}
	parent := render.NewBlock(pNode, nil)
	view.InsertChild(parent, nil)

	cNode := &fakeNode{kind: dom.KindElement, rawStyle: style.S()}
	child := render.NewBlock(cNode, nil)
	// child does not set foreground, should inherit
	parent.InsertChild(child, nil)

	// Resolve the tree.
	resolver := styler.NewResolver(tui.StyleSpec())
	resolver.ResolveTree(view, nil, false)

	if tui.ComputedStyle(child).Foreground != color.White {
		t.Fatalf("Child should inherit white, got %v", tui.ComputedStyle(child).Foreground)
	}

	// Change parent foreground
	red := color.RGBA{R: 255, G: 0, B: 0, A: 255}
	pNode.rawStyle = style.S().Foreground(red)
	parent.MarkDirty(render.DirtyStyle)

	// Resolve again
	resolver.ResolveTree(view, nil, false)

	if tui.ComputedStyle(child).Foreground != red {
		t.Fatalf("Child should inherit red, got %v", tui.ComputedStyle(child).Foreground)
	}
}

func TestCursorInheritance(t *testing.T) {
	resolver := styler.NewResolver(tui.StyleSpec())

	parent := &fakeNode{
		kind: dom.KindElement, // Element
		rawStyle: style.S().Cursor(style.Cursor{
			Shape: style.Some(style.CursorBar),
			Blink: style.Some(false),
			Color: style.Some[color.Color](color.RGBA{R: 255, G: 0, B: 0, A: 255}),
		}),
	}
	parentRO := render.NewBox(parent, nil)
	parentRO.MarkDirty(render.DirtyStyle)

	child := &fakeNode{kind: dom.KindElement}
	childRO := render.NewBox(child, nil)
	childRO.MarkDirty(render.DirtyStyle)

	parentComputed := resolver.Resolve(parentRO, nil)
	childComputed := resolver.Resolve(childRO, parentComputed)

	if childComputed.Cursor.Shape.UnwrapOr(style.CursorBlock) != style.CursorBar {
		t.Errorf("child: expected inherited Bar shape, got %v", childComputed.Cursor.Shape)
	}
	if childComputed.Cursor.Blink.UnwrapOr(true) != false {
		t.Errorf("child: expected inherited non-blinking, got %v", childComputed.Cursor.Blink)
	}
	if childComputed.Cursor.Color.UnwrapOr(nil) != (color.RGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Errorf("child: expected inherited red color, got %v", childComputed.Cursor.Color)
	}
}

func TestCursorOverride(t *testing.T) {
	resolver := styler.NewResolver(tui.StyleSpec())

	parent := &fakeNode{
		kind: dom.KindElement,
		rawStyle: style.S().Cursor(style.Cursor{
			Shape: style.Some(style.CursorBar),
		}),
	}
	parentRO := render.NewBox(parent, nil)
	parentRO.MarkDirty(render.DirtyStyle)

	child := &fakeNode{
		kind: dom.KindElement,
		rawStyle: style.S().Cursor(style.Cursor{
			Shape: style.Some(style.CursorBlock),
		}),
	}
	childRO := render.NewBox(child, nil)
	childRO.MarkDirty(render.DirtyStyle)

	parentComputed := resolver.Resolve(parentRO, nil)
	childComputed := resolver.Resolve(childRO, parentComputed)

	if childComputed.Cursor.Shape.UnwrapOr(style.CursorBar) != style.CursorBlock {
		t.Errorf("child: expected overridden Block shape, got %v", childComputed.Cursor.Shape)
	}
}

func TestResolver_ElementDefaults_AppliedBeforeInheritance(t *testing.T) {
	r := styler.NewResolver(tui.StyleSpec())

	node := &fakeNode{
		kind:                dom.KindElement,
		elementDefaultStyle: style.S().Display(style.DisplayInline),
	}
	ro := render.NewBox(node, nil)
	ro.MarkDirty(render.DirtyStyle)

	got := r.Resolve(ro, nil)

	if got.Display != style.DisplayInline {
		t.Errorf("Display = %v, want DisplayInline (from element default)", got.Display)
	}
}

func TestResolver_ElementDefaults_InheritanceOverridesElementDefault(t *testing.T) {
	r := styler.NewResolver(tui.StyleSpec())

	parentFG := color.RGBA{R: 0, G: 0, B: 255, A: 255}
	parentComputed := &style.Computed{
		Foreground: parentFG,
	}

	defaultFG := color.RGBA{R: 255, G: 0, B: 0, A: 255}
	node := &fakeNode{
		kind:                dom.KindElement,
		elementDefaultStyle: style.S().Foreground(defaultFG),
	}
	ro := render.NewBox(node, nil)
	ro.MarkDirty(render.DirtyStyle)

	got := r.Resolve(ro, parentComputed)

	if got.Foreground != parentFG {
		t.Errorf("Foreground = %v, want inherited parent value %v (not element default %v)",
			got.Foreground, parentFG, defaultFG)
	}
}

func TestResolver_ElementDefaults_OverriddenByExplicitStyle(t *testing.T) {
	r := styler.NewResolver(tui.StyleSpec())

	node := &fakeNode{
		kind:                dom.KindElement,
		elementDefaultStyle: style.S().Display(style.DisplayInline),
		rawStyle:            style.S().Display(style.DisplayFlex),
	}
	ro := render.NewBox(node, nil)
	ro.MarkDirty(render.DirtyStyle)

	got := r.Resolve(ro, nil)

	if got.Display != style.DisplayFlex {
		t.Errorf("Display = %v, want DisplayFlex (author style overrides element default)", got.Display)
	}
}

func TestResolver_ElementDefaults_ZeroStyleIsNoop(t *testing.T) {
	r := styler.NewResolver(tui.StyleSpec())

	want := style.DefaultStyle()
	node := &fakeNode{
		kind:                dom.KindElement,
		elementDefaultStyle: style.S(), // all unset
	}
	ro := render.NewBox(node, nil)
	ro.MarkDirty(render.DirtyStyle)

	got := r.Resolve(ro, nil)

	if got.Display != want.Display {
		t.Errorf("Display = %v, want %v (zero element default must not change baseline)",
			got.Display, want.Display)
	}
}

func TestStyle_ResolverScrollbarDefaults(t *testing.T) {
	resolver := styler.NewResolver(tui.StyleSpec())
	node := &fakeNode{
		kind:     dom.KindElement,
		rawStyle: style.S().ScrollbarY(true),
	}
	ro := render.NewBox(node, nil)
	ro.MarkDirty(render.DirtyStyle)

	computed := resolver.Resolve(ro, nil)
	sb := computed.Scrollbar

	if !sb.Y.UnwrapOr(false) {
		t.Error("expected Y scrollbar")
	}
	if sb.TrackGlyph.Value() != style.DefaultScrollbarTrackVertical {
		t.Errorf("expected default vertical track glyph, got %c", sb.TrackGlyph.Value())
	}
	if sb.ThumbGlyph.Value() != style.DefaultScrollbarThumbVertical {
		t.Errorf("expected default vertical thumb glyph, got %c", sb.ThumbGlyph.Value())
	}
}

func TestResolver_MediaQueries(t *testing.T) {
	r := styler.NewResolver(tui.StyleSpec())

	view := &fakeView{size: geom.Size{Width: 40, Height: 20}}
	doc := &fakeDocument{view: view}

	red := color.RGBA{R: 255, G: 0, B: 0, A: 255}
	blue := color.RGBA{R: 0, G: 0, B: 255, A: 255}

	s := style.S().
		Foreground(red).
		Media(style.Query().MinWidth(80), style.S().Foreground(blue))

	node := &fakeNode{
		kind:     dom.KindElement,
		rawStyle: s,
		doc:      doc,
	}
	ro := render.NewBlock(node, nil)

	// Resolve style when width = 40 (should remain red)
	r.ResolveTree(ro, nil, false)
	if tui.ComputedStyle(ro).Foreground != red {
		t.Errorf("expected red foreground, got %v", tui.ComputedStyle(ro).Foreground)
	}

	// Change viewport width to 100 (matches query)
	view.size = geom.Size{Width: 100, Height: 20}
	ro.MarkDirty(render.DirtyStyle)
	r.Invalidate(node) // clear cache

	// Re-resolve
	r.ResolveTree(ro, nil, false)
	if tui.ComputedStyle(ro).Foreground != blue {
		t.Errorf("expected blue foreground after matching media query, got %v", tui.ComputedStyle(ro).Foreground)
	}
}

func TestResolver_PseudoStates(t *testing.T) {
	r := styler.NewResolver(tui.StyleSpec())
	view := &fakeView{size: geom.Size{Width: 80, Height: 24}}
	doc := &fakeDocument{view: view}

	cBase := style.Hex("#111111")
	cHover := style.Hex("#222222")
	cFocus := style.Hex("#333333")
	cActive := style.Hex("#444444")
	cDisabled := style.Hex("#555555")

	node := &fakeNode{
		kind: dom.KindElement,
		doc:  doc,
		rawStyle: style.S().
			Background(cBase).
			Hover(style.S().Background(cHover)).
			Focus(style.S().Background(cFocus)).
			Active(style.S().Background(cActive)).
			Disabled(style.S().Background(cDisabled)),
	}
	ro := render.NewBlock(node, nil)

	r.ResolveTree(ro, nil, false)
	if tui.ComputedStyle(ro).Background != cBase {
		t.Fatalf("initial Background = %v, want %v", tui.ComputedStyle(ro).Background, cBase)
	}

	// Hover
	node.hovered = true
	ro.MarkDirty(render.DirtyStyle)
	r.ResolveTree(ro, nil, false)
	if tui.ComputedStyle(ro).Background != cHover {
		t.Fatalf("hover Background = %v, want %v", tui.ComputedStyle(ro).Background, cHover)
	}

	// Focus (overrides hover due to declaration order)
	doc.focused = node
	ro.MarkDirty(render.DirtyStyle)
	r.ResolveTree(ro, nil, false)
	if tui.ComputedStyle(ro).Background != cFocus {
		t.Fatalf("focus Background = %v, want %v", tui.ComputedStyle(ro).Background, cFocus)
	}

	// Active
	node.active = true
	ro.MarkDirty(render.DirtyStyle)
	r.ResolveTree(ro, nil, false)
	if tui.ComputedStyle(ro).Background != cActive {
		t.Fatalf("active Background = %v, want %v", tui.ComputedStyle(ro).Background, cActive)
	}

	// Disabled
	node.disabled = true
	ro.MarkDirty(render.DirtyStyle)
	r.ResolveTree(ro, nil, false)
	if tui.ComputedStyle(ro).Background != cDisabled {
		t.Fatalf("disabled Background = %v, want %v", tui.ComputedStyle(ro).Background, cDisabled)
	}

	// Clear all states -> returns to base
	node.hovered = false
	node.active = false
	node.disabled = false
	doc.focused = nil
	ro.MarkDirty(render.DirtyStyle)
	r.ResolveTree(ro, nil, false)
	if tui.ComputedStyle(ro).Background != cBase {
		t.Fatalf("reset Background = %v, want %v", tui.ComputedStyle(ro).Background, cBase)
	}
}

func BenchmarkResolveInheritedCursor(b *testing.B) {
	resolver := styler.NewResolver(tui.StyleSpec())
	parent := &style.Computed{Cursor: style.Cursor{Shape: style.Some(style.CursorUnderline)}}
	child := render.NewBox(&fakeNode{kind: dom.KindElement}, nil)

	for b.Loop() {
		child.MarkDirty(render.DirtyStyle)
		resolver.Resolve(child, parent)
	}
}

func BenchmarkResolver_FullResolve(b *testing.B) {
	r := styler.NewResolver(tui.StyleSpec())

	// 3-5 forced properties modelling a replaced element (e.g. <input>).
	intrinsic := style.S().Display(style.DisplayInlineBlock).OverflowX(style.OverflowClip).WhiteSpace(style.WhiteSpacePre)

	// build a 1000-node linear tree
	nodes := make([]*fakeNode, 1000)
	ros := make([]render.Object, 1000)
	for i := range 1000 {
		nodes[i] = &fakeNode{
			kind:           dom.KindElement,
			intrinsicStyle: intrinsic,
		}
		ros[i] = render.NewBox(nodes[i], nil)
		if i > 0 {
			ros[i-1].InsertChild(ros[i], nil)
		}
	}

	b.ReportAllocs()
	for b.Loop() {
		// Force re-resolve by marking all nodes dirty
		for _, nd := range ros {
			nd.MarkDirty(render.DirtyStyle)
		}
		r.ResolveTree(ros[0], nil, false)
	}
}

func BenchmarkResolver_FullResolve_RealElements(b *testing.B) {
	r := styler.NewResolver(tui.StyleSpec())
	doc := dom.NewDocument()

	// build a 1000-node linear tree of real elements
	nodes := make([]dom.Element, 1000)
	ros := make([]render.Object, 1000)
	for i := range 1000 {
		nodes[i] = dom.NewElement(doc, "div", nil)
		ros[i] = render.NewBox(nodes[i], nil)
		if i > 0 {
			ros[i-1].InsertChild(ros[i], nil)
		}
	}

	b.ReportAllocs()
	for b.Loop() {
		for _, nd := range ros {
			nd.MarkDirty(render.DirtyStyle)
		}
		r.ResolveTree(ros[0], nil, false)
	}
}

func BenchmarkResolver_PseudoRules(b *testing.B) {
	b.Run("WithoutPseudoRules", func(b *testing.B) {
		r := styler.NewResolver(tui.StyleSpec())
		node := &fakeNode{
			kind:     dom.KindElement,
			rawStyle: style.S().Background(style.Hex("#111111")).Padding(1),
		}
		ro := render.NewBox(node, nil)
		b.ReportAllocs()
		for b.Loop() {
			ro.MarkDirty(render.DirtyStyle)
			_ = r.Resolve(ro, nil)
		}
	})

	b.Run("WithPseudoRules", func(b *testing.B) {
		r := styler.NewResolver(tui.StyleSpec())
		node := &fakeNode{
			kind: dom.KindElement,
			rawStyle: style.S().
				Background(style.Hex("#111111")).
				Padding(1).
				Hover(style.S().Background(style.Hex("#222222"))).
				Focus(style.S().Bold(true)).
				Active(style.S().Reverse(true)),
			hovered: true,
		}
		ro := render.NewBox(node, nil)
		b.ReportAllocs()
		for b.Loop() {
			ro.MarkDirty(render.DirtyStyle)
			_ = r.Resolve(ro, nil)
		}
	})
}
