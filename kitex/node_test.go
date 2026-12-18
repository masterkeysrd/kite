package kitex_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

type reuseNode = kitextest.MemoryNode

type reuseHost struct {
	kitextest.MemoryHost
	container reuseNode
	created   map[*reuseNode]bool
	released  map[*reuseNode]bool
}

var _ kitex.Host = (*reuseHost)(nil)

func (h *reuseHost) NewText(value string) kitex.HostNode {
	n := &reuseNode{Value: value}
	h.created[n] = true
	return n
}

func (h *reuseHost) ReleaseNode(node kitex.HostNode) {
	n, ok := node.(*reuseNode)
	if !ok || h.released[n] {
		return
	}
	h.released[n] = true
	for _, child := range n.Children {
		h.ReleaseNode(child)
	}
}

type reuseProps struct {
	Key, Label string
	ref        kitex.Ref[*reuseNode]
}

func (p *reuseProps) HostRef() kitex.RefSetter {
	if p.ref == nil {
		return nil
	}
	return p.ref
}

var reuseBox = kitex.NewHostElement("box", func(host kitex.Host) kitex.HostNode {
	h, ok := host.(*reuseHost)
	n := &reuseNode{Tag: "box"}
	if ok {
		h.created[n] = true
	}
	return n
}, func(node kitex.HostNode, _, p *reuseProps) {
	if n, ok := node.(*reuseNode); ok {
		n.NodeID = p.Label
	}
})

var reuseSide = kitex.CreateContext("siblings")
var reuseInner = kitex.CreateContext("outer")

type reuseCase struct {
	name, from, to, key string
}

type reuseFixture struct {
	reuseHost
	root          *kitex.Root
	kind          string
	scenario      reuseCase
	shared        kitex.Node
	refs          []kitex.Ref[*reuseNode]
	setters       []func(int)
	starts, stops []string
}

func newReuseFixture(t *testing.T, kind string, scenario reuseCase) *reuseFixture {
	f := &reuseFixture{kind: kind, scenario: scenario}
	f.created = make(map[*reuseNode]bool)
	f.released = make(map[*reuseNode]bool)
	f.root = kitex.CreateRoot(&f.reuseHost, &f.container)
	t.Cleanup(f.root.Unmount)
	return f
}

func (f *reuseFixture) node() kitex.Node {
	if f.shared != nil {
		return f.shared
	}
	key := f.scenario.key
	switch f.kind {
	case "text":
		return kitex.Text("x")
	case "element":
		ref := kitex.CreateRef[*reuseNode]()
		f.refs = append(f.refs, ref)
		return reuseBox(reuseProps{Key: key, Label: "x", ref: ref})
	case "fragment":
		return kitex.Fragment(kitex.Text("x"), kitex.Text("y"))
	}
	probe := kitex.FC("Probe", func(reuseProps) kitex.Node {
		side := kitex.UseContext(reuseSide)
		inner := kitex.UseContext(reuseInner)
		value, set := kitex.UseState(0)
		ref := kitex.UseRef[*reuseNode](nil)
		f.setters = append(f.setters, set)
		f.refs = append(f.refs, ref)
		kitex.UseEffectCleanup(func() func() {
			f.starts = append(f.starts, side)
			return func() { f.stops = append(f.stops, side) }
		})
		label := fmt.Sprintf("%s:%s:%d", side, inner, value())
		return reuseBox(reuseProps{Label: label, ref: ref})
	})
	child := probe.Props(reuseProps{Key: key})
	if f.kind == "provider" {
		return reuseInner.Provider("inner", child)
	}
	return child
}

func (f *reuseFixture) tree(positions string) kitex.Node {
	if f.scenario.name == "siblings" {
		if positions == "" {
			return reuseBox(reuseProps{})
		}
		return reuseBox(reuseProps{}, f.node(), f.node())
	}
	slot := func(side string) kitex.Node {
		p := reuseProps{Label: side}
		if f.scenario.key != "" {
			p.Key = side
		}
		var children []kitex.Node
		if strings.Contains(positions, side) {
			children = []kitex.Node{f.node()}
		}
		if f.scenario.name == "props" {
			type slotProps struct{ Child kitex.Node }
			wrapper := kitex.FC(side, func(props slotProps) kitex.Node {
				if props.Child == nil {
					return reuseSide.Provider(side, reuseBox(p))
				}
				return reuseSide.Provider(side, reuseBox(p, props.Child))
			})
			if len(children) == 0 {
				return wrapper()
			}
			return wrapper.Props(slotProps{children[0]})
		}
		return reuseSide.Provider(side, reuseBox(p, children...))
	}
	return reuseBox(reuseProps{}, slot("L"), slot("R"))
}

func (f *reuseFixture) snapshot(t *testing.T, step string) (string, map[*reuseNode]bool) {
	t.Helper()
	seen := make(map[*reuseNode]bool)
	var walk func(*reuseNode) string
	walk = func(n *reuseNode) string {
		var b strings.Builder
		b.WriteString(n.NodeID)
		b.WriteString(n.Value)
		b.WriteString("[")
		for _, c := range n.Children {
			if c == nil || seen[c] || c.Parent != n || !f.created[c] {
				t.Errorf("%s: invalid or duplicate child of %q", step, n.NodeID)
				continue
			}
			if f.released[c] {
				t.Errorf("%s: released child still attached to %q", step, n.NodeID)
			}
			seen[c] = true
			b.WriteString(walk(c))
		}
		return b.String() + "]"
	}
	shape := walk(&f.container)
	if len(seen)+len(f.released) != len(f.created) {
		t.Errorf("%s: reachable=%d released=%d created=%d", step,
			len(seen), len(f.released), len(f.created))
	}
	return shape, seen
}

func (f *reuseFixture) check(t *testing.T, step, positions string) map[*reuseNode]bool {
	t.Helper()
	f.Flush()
	fresh := newReuseFixture(t, f.kind, f.scenario)
	if step != "unmount" {
		fresh.root.Render(fresh.tree(positions))
		fresh.Flush()
		if step == "state" && len(fresh.setters) > 0 {
			fresh.setters[0](1)
			fresh.Flush()
		}
	}
	want, expected := fresh.snapshot(t, "fresh")
	got, seen := f.snapshot(t, step)
	if got != want || len(seen) != len(expected) {
		t.Errorf("%s: %s (%d reachable), want %s (%d)", step, got, len(seen), want, len(expected))
	}
	live := make(map[*reuseNode]bool)
	for _, ref := range f.refs {
		if n := ref.Current; n != nil {
			if !seen[n] {
				t.Errorf("%s: ref to detached %q", step, n.NodeID)
			}
			live[n] = true
		}
	}
	wantRefs := len(fresh.starts)
	if f.kind == "element" {
		wantRefs = len(fresh.refs)
		if f.shared != nil {
			wantRefs = min(1, wantRefs)
		}
	}
	if len(live) != wantRefs {
		t.Errorf("%s: %d live refs, want %d", step, len(live), wantRefs)
	}

	checkEffects := func() {
		starts, stops := f.scenario.from, ""
		if step == "change" || step == "unmount" {
			stops = "L"
			if f.scenario.name != "props" {
				starts += f.scenario.to
				stops = f.scenario.from
			}
		}
		if step == "unmount" {
			stops += f.scenario.to
		}
		if f.scenario.name == "siblings" {
			starts = "siblingssiblings"
			if stops != "" {
				stops = starts
			}
		}
		if strings.Join(f.starts, "") != starts || strings.Join(f.stops, "") != stops {
			t.Errorf("%s: effects %v/%v, want %q/%q", step, f.starts, f.stops, starts, stops)
		}
	}

	if f.kind == "component" || f.kind == "provider" {
		checkEffects()
	}
	fresh.root.Unmount()
	return seen
}

func TestSharedNodeIsolation(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"nil siblings", sharedNil},
		{"independent roots", sharedRoots},
		{"provider subscribers", sharedProvider},
		{"boundary reset", sharedBoundary},
	} {
		t.Run(tc.name, tc.run)
	}
}

func sharedNil(t *testing.T) {
	var setters []func(string)
	n := kitex.FC("Late", func(kitex.NoProps) kitex.Node {
		value, set := kitex.UseState("")
		setters = append(setters, set)
		if value() == "" {
			return nil
		}
		return kitex.Text(value())
	})()
	h := kitextest.Render(t, kitex.Fragment(n, kitex.Text("|"), n))
	if len(setters) != 2 {
		t.Fatalf("got %d setters", len(setters))
	}
	setters[1]("R")
	setters[0]("L")
	expectText(t, h, "L|R")
}

func sharedRoots(t *testing.T) {
	var setters []func(string)
	n := kitex.FC("Root", func(kitex.NoProps) kitex.Node {
		value, set := kitex.UseState("x")
		setters = append(setters, set)
		return kitex.Text(value())
	})()
	a, b := kitextest.Render(t, n), kitextest.Render(t, n)
	if len(setters) != 2 {
		t.Fatalf("got %d setters", len(setters))
	}
	a.Root.Unmount()
	setters[0]("stale")
	setters[1]("live")
	expectText(t, a, "")
	expectText(t, b, "live")
}

func sharedProvider(t *testing.T) {
	ctx := kitex.CreateContext("")
	var calls int
	consumer := kitex.FC("Reader", func(kitex.NoProps) kitex.Node {
		calls++
		return kitex.Text(kitex.UseContext(ctx))
	})()
	p := ctx.Provider("x", consumer)
	h := kitextest.Render(t, kitex.Fragment(p, p))
	h.Root.Render(kitex.Fragment(ctx.Provider("y", consumer), p))
	expectText(t, h, "yx")
	if calls != 3 {
		t.Errorf("consumer rendered %d times, want 3", calls)
	}
}

func sharedBoundary(t *testing.T) {
	var resets []func()
	ready := false
	child := kitex.FC("Child", func(kitex.NoProps) kitex.Node {
		if !ready {
			panic("not ready")
		}
		return kitex.Text("ok")
	})()
	n := kitex.ErrorBoundary(kitex.ErrorBoundaryProps{
		Fallback: func(_ any, reset func()) kitex.Node {
			resets = append(resets, reset)
			return kitex.Text("!")
		},
	}, child)
	h := kitextest.Render(t, kitex.Fragment(n, n))
	expectText(t, h, "!!")
	if len(resets) != 2 {
		t.Fatalf("got %d resets", len(resets))
	}
	ready = true
	resets[0]()
	expectText(t, h, "ok!")
	resets[1]()
	expectText(t, h, "okok")
}

func TestNodeReuseOnUpdate(t *testing.T) {
	for _, kind := range []string{"element", "text", "component", "fragment", "provider"} {
		t.Run(kind, func(t *testing.T) {
			f := newReuseFixture(t, kind, reuseCase{name: "siblings", from: "LR"})
			f.root.Render(f.tree("LR"))
			before := f.check(t, "mount", "LR")
			f.shared = f.node()
			f.root.Render(f.tree("LR"))
			after := f.check(t, "update", "LR")
			for n := range before {
				if !after[n] {
					t.Errorf("update replaced %q", n.NodeID+n.Value)
				}
			}
			f.root.Render(f.tree(""))
			f.check(t, "change", "")
			f.root.Unmount()
			f.check(t, "unmount", "")
		})
	}
}

func TestNodeReuse(t *testing.T) {
	for _, tc := range []reuseCase{
		{"siblings", "LR", "", ""},
		{"props", "LR", "R", ""},
		{"before", "R", "L", ""},
		{"after", "L", "R", ""},
		{"before-keyed", "R", "L", "item"},
		{"after-keyed", "L", "R", "item"},
	} {
		for _, kind := range []string{"element", "text", "component", "fragment", "provider"} {
			t.Run(tc.name+"/"+kind, func(t *testing.T) {
				f := newReuseFixture(t, kind, tc)
				f.shared = f.node()
				f.root.Render(f.tree(tc.from))
				before := f.check(t, "mount", tc.from)
				if len(f.setters) > 0 {
					f.setters[0](1)
					f.check(t, "state", tc.from)
				}
				for n := range before {
					parent := n.Parent
					before[n] = parent == &f.container || n.NodeID == "L" || n.NodeID == "R" ||
						tc.name == "props" && parent != nil && parent.NodeID == "R"
				}
				f.root.Render(f.tree(tc.to))
				after := f.check(t, "change", tc.to)
				for n, keep := range before {
					if after[n] != keep {
						t.Errorf("change: retained %q = %v, want %v", n.NodeID+n.Value, after[n], keep)
					}
				}
				f.root.Unmount()
				f.check(t, "unmount", "")
			})
		}
	}
}

func TestFragment_Basic(t *testing.T) {
	nodes := kitex.Fragment(kitex.Text("a"), kitex.Text("b"), kitex.Text("c")).Children()
	if len(nodes) != 3 {
		t.Fatalf("expected 3 nodes, got %d", len(nodes))
	}
}

func TestFragment_FiltersNil(t *testing.T) {
	nodes := kitex.Fragment(kitex.Text("a"), nil, kitex.Text("b")).Children()
	if len(nodes) != 3 {
		t.Fatalf("expected 3 nodes, got %d", len(nodes))
	}
}

func TestFragment_Empty(t *testing.T) {
	nodes := kitex.Fragment().Children()
	if len(nodes) != 0 {
		t.Fatalf("expected empty fragment, got %d", len(nodes))
	}
}

func TestTextf(t *testing.T) {
	kitex.EnableDevMode = true
	defer func() { kitex.EnableDevMode = false }()

	n := kitex.Textf("count=%d name=%s", 42, "kite")
	if n.Props() != "count=42 name=kite" {
		t.Fatalf("Textf Props() = %q, want %q", n.Props(), "count=42 name=kite")
	}
	{
		st := n
		declFile, declLine, _, _ := kitex.InspectSourceOf(st)
		if declFile == "" || declLine == 0 {
			t.Errorf("expected Textf DevMode source tracking to populate declFile/declLine")
		}
	}
}

func TestTextNodeFactory(t *testing.T) {
	// Test Text node factory
	textNode := kitex.Text("hello")
	if textNode.TagName() != "#text" {
		t.Errorf("expected tag name #text, got %s", textNode.TagName())
	}
	if textNode.Props().(string) != "hello" {
		t.Errorf("expected content hello, got %v", textNode.Props())
	}
	if len(textNode.Children()) != 0 {
		t.Errorf("expected 0 children for text node, got %d", len(textNode.Children()))
	}
}
