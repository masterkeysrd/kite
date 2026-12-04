package reactive_test

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/ports/tui/terminal"
	"github.com/masterkeysrd/kite/ports/tui/tuitest"
)

type TestProps struct {
	Label string
}

type TestChildrenProps struct {
	Title string
}

func TestFCAndFCCConstruction(t *testing.T) {
	// Test FC
	myComp := kitex.FC("myComponent", func(props TestProps) kitex.Node {
		return tui.Box(tui.BoxProps{
			ID: props.Label,
		})
	})

	node := myComp.Props(TestProps{Label: "hello"})
	compNode, ok := node.(*kitex.ComponentNode[TestProps])
	if !ok {
		t.Fatalf("expected *ComponentNode[TestProps], got %T", node)
	}

	if compNode.TagName() != "myComponent" {
		t.Errorf("expected tag name myComponent, got %s", compNode.TagName())
	}
	if compNode.PropsVal.Label != "hello" {
		t.Errorf("expected Label hello, got %s", compNode.PropsVal.Label)
	}

	// Test FCC
	myCompWithChildren := kitex.FCC("myChildrenComponent", func(props TestChildrenProps, children ...kitex.Node) kitex.Node {
		return tui.Box(tui.BoxProps{
			ID: props.Title,
		}, children...)
	})

	child1 := kitex.Text("child1")
	child2 := kitex.Text("child2")
	nodeWithChildren := myCompWithChildren.Props(TestChildrenProps{Title: "layout"}, child1, child2)

	compNodeWithChildren, ok := nodeWithChildren.(*kitex.ComponentNode[TestChildrenProps])
	if !ok {
		t.Fatalf("expected *ComponentNode[TestChildrenProps], got %T", nodeWithChildren)
	}

	if compNodeWithChildren.PropsVal.Title != "layout" {
		t.Errorf("expected Title layout, got %s", compNodeWithChildren.PropsVal.Title)
	}
	children := compNodeWithChildren.PassedChildren
	if len(children) != 2 {
		t.Errorf("expected 2 passed children, got %d", len(children))
	}
	if children[0] != child1 || children[1] != child2 {
		t.Errorf("passed children do not match original children")
	}
}

func TestUseStateFunc(t *testing.T) {
	container := dom.NewDocument().CreateElement("container", nil)
	defer tui.Render(nil, container)
	calls := 0
	var get func() int
	var set kitex.StateSetter[int]
	var seen []int
	app := kitex.FC("Lazy", func(kitex.NoProps) kitex.Node {
		get, set = kitex.UseStateFunc(func() int { calls++; return 3 })
		seen = append(seen, get())
		return kitex.Textf("%d", get())
	})
	tui.Render(app(), container)
	firstGet, firstSet := get, set
	set(9)
	firstSet.Update(func(i int) int { return i + 2 })
	if calls != 1 || !reflect.DeepEqual(seen, []int{3, 9, 11}) || firstGet() != 11 || !sameFunction(firstSet, set) {
		t.Fatalf("init calls=%d, renders=%v, state=%d", calls, seen, firstGet())
	}
}

func TestNewHooksOutsideRender(t *testing.T) {
	for name, call := range map[string]func(){"UseStateFunc": func() { kitex.UseStateFunc[int](nil) }, "UseKey": func() { tui.UseKey("", nil) }} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if got := recover(); got != name+" must be called inside a functional component render phase" {
					t.Fatalf("unexpected panic: %v", got)
				}
			}()
			call()
		})
	}
}

func TestUseKeyLifecycle(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := doc.CreateElement("container", nil)
	type props struct {
		Combo    string
		Version  int
		Disabled bool
	}
	var hits []int
	app := kitex.FC("Shortcut", func(p props) kitex.Node {
		handler := func() { hits = append(hits, p.Version) }
		if p.Disabled {
			handler = nil
		}
		tui.UseKey(p.Combo, handler, p.Version)
		return kitex.Text("shortcut")
	})
	press := func(code rune, prevented bool) {
		ke := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: code})
		if prevented {
			ke.PreventDefault()
		}
		doc.DispatchToTarget(ke)
	}
	for _, p := range []props{{"q", 1, false}, {"q", 2, false}, {"x", 2, false}, {"x", 2, true}, {"", 2, false}} {
		tui.Render(app.Props(p), container)
		testScheduler.flushMacrotasks()
		press('q', true)
		press('q', false)
		press('x', false)
	}
	tui.Render(app.Props(props{"q", 3, false}), container)
	testScheduler.flushMacrotasks()
	tui.Render(nil, container)
	testScheduler.flushMacrotasks()
	press('q', false)
	if !reflect.DeepEqual(hits, []int{1, 2, 2}) {
		t.Fatalf("shortcut hits: %v", hits)
	}
}

func TestUseKeyFocusedInput(t *testing.T) {
	prev := kitex.CurrentScheduler()
	defer func() { kitex.SetScheduler(prev); promise.SetScheduler(prev) }()
	env := tuitest.New(t, 30, 5)
	defer env.Close()
	container := element.Box()
	env.Mount(container)
	var quit, save int
	app := kitex.FC("Editor", func(kitex.NoProps) kitex.Node {
		tui.UseKey("q", func() { quit++ })
		tui.UseKey("ctrl+s", func() { save++ })
		return tui.Input(tui.InputProps{ID: "editor"})
	})
	tui.Render(app(), container)
	defer tui.Render(nil, container)
	env.Flush()
	env.Click(0, 0)
	env.Flush()
	input := env.GetNodeByID("editor")
	tuitest.Expect(t, input).ToHaveFocus(env)
	env.Play("q", "<ctrl+s>")
	env.Flush()
	tuitest.Expect(t, input).ToHaveValue("q")
	if quit != 0 || save != 1 {
		t.Fatalf("quit=%d, save=%d", quit, save)
	}
}

func TestUseStatePersistence(t *testing.T) {
	doc := dom.NewDocument()

	var getState1 func() int
	var setState1 func(int)
	var getState2 func(string) string
	var setState2 func(string)

	renderCount := 0

	myComp := kitex.FC("testComp", func(props kitex.NoProps) kitex.Node {
		renderCount++

		// Multiple hooks to test order-based tracking
		get1, set1 := kitex.UseState(10)
		getState1 = get1
		setState1 = set1

		get2, set2 := kitex.UseState("initial")
		getState2 = func(_ string) string { return get2() }
		setState2 = set2

		return tui.Box(tui.BoxProps{})
	})

	// 1. Initial instantiate
	node := myComp()
	realNodes := tui.Instantiate(node, doc)

	if renderCount != 1 {
		t.Fatalf("expected renderCount to be 1, got %d", renderCount)
	}
	if getState1() != 10 {
		t.Errorf("expected initial state to be 10, got %d", getState1())
	}
	if getState2("") != "initial" {
		t.Errorf("expected initial state to be 'initial', got %s", getState2(""))
	}

	// 2. Simulate update/re-render without state changes
	node2 := myComp()
	tui.Update(node2, realNodes, node)

	if renderCount != 2 {
		t.Fatalf("expected renderCount to be 2, got %d", renderCount)
	}
	if getState1() != 10 {
		t.Errorf("expected persisted state to be 10, got %d", getState1())
	}

	// 3. Mutate state
	var dirtyNode kitex.Node
	oldDirty := kitex.OnComponentDirty
	defer func() {
		kitex.OnComponentDirty = oldDirty
	}()
	kitex.OnComponentDirty = func(n kitex.Node) {
		dirtyNode = n
	}

	// Trigger set
	setState1(42)
	setState2("updated")

	if dirtyNode != node2 {
		t.Errorf("expected dirtyNode callback to be triggered with component node")
	}
	compNode := node2.(*kitex.ComponentNode[struct{}])
	if !compNode.IsDirty() {
		t.Errorf("expected component to be marked dirty")
	}

	// In a real reconciler, it would re-render. Let's simulate that re-render:
	node3 := myComp()
	tui.Update(node3, realNodes, node2)

	if renderCount != 3 {
		t.Fatalf("expected renderCount to be 3, got %d", renderCount)
	}
	if getState1() != 42 {
		t.Errorf("expected updated state to be 42, got %d", getState1())
	}
	if getState2("") != "updated" {
		t.Errorf("expected updated state to be 'updated', got %s", getState2(""))
	}
}

func TestUseStateMarkDirty(t *testing.T) {
	doc := dom.NewDocument()

	var setState func(int)

	myComp := kitex.FC("testSync", func(props kitex.NoProps) kitex.Node {
		_, set := kitex.UseState(0)
		setState = set
		return tui.Box(tui.BoxProps{})
	})

	node := myComp()
	_ = tui.Instantiate(node, doc)

	compNode, ok := node.(*kitex.ComponentNode[struct{}])
	if !ok {
		t.Fatalf("expected *ComponentNode[struct{}], got %T", node)
	}

	if compNode.IsDirty() {
		t.Errorf("expected component node to be clean initially")
	}

	// Trigger state change
	setState(1)

	// Verify that the ComponentNode is now dirty
	if !compNode.IsDirty() {
		t.Errorf("expected component node to be marked dirty after state update")
	}
}

func TestUseStatePanicOutsideRender(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("expected UseState to panic when called outside a component render cycle")
		}
	}()

	// Call UseState outside of any functional component rendering context
	kitex.UseState(100)
}

func TestUseRef(t *testing.T) {
	doc := dom.NewDocument()

	var myRef kitex.Ref[int]
	renderCount := 0

	myComp := kitex.FC("testRefComp", func(props kitex.NoProps) kitex.Node {
		renderCount++
		myRef = kitex.UseRef(100)
		return tui.Box(tui.BoxProps{})
	})

	// 1. Initial instantiate
	node1 := myComp()
	realNodes := tui.Instantiate(node1, doc)

	if renderCount != 1 {
		t.Fatalf("expected renderCount to be 1, got %d", renderCount)
	}
	if myRef == nil {
		t.Fatalf("expected ref to be initialized")
	}
	if myRef.Current != 100 {
		t.Errorf("expected ref current to be 100, got %d", myRef.Current)
	}

	// 2. Mutate ref current value
	var dirtyCalled bool
	oldDirty := kitex.OnComponentDirty
	defer func() {
		kitex.OnComponentDirty = oldDirty
	}()
	kitex.OnComponentDirty = func(n kitex.Node) {
		dirtyCalled = true
	}

	myRef.Current = 200

	compNode := node1.(*kitex.ComponentNode[struct{}])
	if compNode.IsDirty() {
		t.Errorf("expected modifying ref value not to mark component dirty")
	}
	if dirtyCalled {
		t.Errorf("expected modifying ref value not to trigger OnComponentDirty callback")
	}

	// 3. Simulate update/re-render and verify persistence
	node2 := myComp()
	tui.Update(node2, realNodes, node1)

	if renderCount != 2 {
		t.Fatalf("expected renderCount to be 2, got %d", renderCount)
	}
	if myRef.Current != 200 {
		t.Errorf("expected ref current to persist as 200, got %d", myRef.Current)
	}
}

func TestUseRefPanicOutsideRender(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("expected UseRef to panic when called outside a component render cycle")
		}
	}()
	kitex.UseRef(100)
}

func TestCreateRef(t *testing.T) {
	r := kitex.CreateRef[string]()
	if r == nil {
		t.Fatalf("expected CreateRef to return non-nil")
	}
	if r.Current != "" {
		t.Errorf("expected initial Current to be empty, got %s", r.Current)
	}
	r.Current = "test"
	if r.Current != "test" {
		t.Errorf("expected Current to be test, got %s", r.Current)
	}
}

func TestUseReducer_InitialState(t *testing.T) {
	doc := dom.NewDocument()
	var getState func() int

	myComp := kitex.FC("testReducerComp", func(props kitex.NoProps) kitex.Node {
		getState, _ = kitex.UseReducer(func(s int, a string) int {
			return s
		}, 42)
		return tui.Box(tui.BoxProps{})
	})

	node := myComp()
	_ = tui.Instantiate(node, doc)

	if getState() != 42 {
		t.Errorf("expected initial state 42, got %d", getState())
	}
}

func TestUseReducer_Dispatch(t *testing.T) {
	doc := dom.NewDocument()
	var getState func() int
	var dispatch func(string)

	reducer := func(state int, action string) int {
		switch action {
		case "inc":
			return state + 1
		case "dec":
			return state - 1
		default:
			return state
		}
	}

	myComp := kitex.FC("testReducerComp", func(props kitex.NoProps) kitex.Node {
		getState, dispatch = kitex.UseReducer(reducer, 10)
		return tui.Box(tui.BoxProps{})
	})

	node := myComp()
	realNodes := tui.Instantiate(node, doc)

	dispatch("inc")

	// Simulate re-render
	node2 := myComp()
	tui.Update(node2, realNodes, node)

	if getState() != 11 {
		t.Errorf("expected state to be 11 after inc dispatch, got %d", getState())
	}
}

func TestUseReducer_MultipleDispatches(t *testing.T) {
	doc := dom.NewDocument()
	var getState func() int
	var dispatch func(string)

	reducer := func(state int, action string) int {
		switch action {
		case "inc":
			return state + 1
		case "dec":
			return state - 1
		default:
			return state
		}
	}

	myComp := kitex.FC("testReducerComp", func(props kitex.NoProps) kitex.Node {
		getState, dispatch = kitex.UseReducer(reducer, 10)
		return tui.Box(tui.BoxProps{})
	})

	node := myComp()
	realNodes := tui.Instantiate(node, doc)

	dispatch("inc")
	dispatch("inc")
	dispatch("dec")
	dispatch("inc")

	// Simulate re-render
	node2 := myComp()
	tui.Update(node2, realNodes, node)

	if getState() != 12 {
		t.Errorf("expected state to be 12 after multiple dispatches, got %d", getState())
	}
}

func TestUseReducer_DispatchTriggersReRender(t *testing.T) {
	doc := dom.NewDocument()
	var dispatch func(string)

	myComp := kitex.FC("testReducerComp", func(props kitex.NoProps) kitex.Node {
		_, dispatch = kitex.UseReducer(func(state int, action string) int {
			return state + 1
		}, 0)
		return tui.Box(tui.BoxProps{})
	})

	node := myComp()
	_ = tui.Instantiate(node, doc)

	var dirtyNode kitex.Node
	oldDirty := kitex.OnComponentDirty
	defer func() {
		kitex.OnComponentDirty = oldDirty
	}()
	kitex.OnComponentDirty = func(n kitex.Node) {
		dirtyNode = n
	}

	dispatch("inc")

	if dirtyNode != node {
		t.Errorf("expected OnComponentDirty to be triggered with component node")
	}
	compNode := node.(*kitex.ComponentNode[struct{}])
	if !compNode.IsDirty() {
		t.Errorf("expected component node to be marked dirty after dispatch")
	}
}

func TestUseReducer_StableGetterAcrossRenders(t *testing.T) {
	doc := dom.NewDocument()
	var getStates []func() int

	myComp := kitex.FC("testReducerComp", func(props kitex.NoProps) kitex.Node {
		getState, _ := kitex.UseReducer(func(state int, action string) int {
			return state
		}, 0)
		getStates = append(getStates, getState)
		return tui.Box(tui.BoxProps{})
	})

	node1 := myComp()
	realNodes := tui.Instantiate(node1, doc)

	node2 := myComp()
	tui.Update(node2, realNodes, node1)

	if len(getStates) != 2 {
		t.Fatalf("expected 2 renders, got %d", len(getStates))
	}

	ptr1 := reflect.ValueOf(getStates[0]).Pointer()
	ptr2 := reflect.ValueOf(getStates[1]).Pointer()
	if ptr1 != ptr2 {
		t.Errorf("expected stable getState closure across renders, got different pointers")
	}
}

func TestUseCallback_ReturnsSameRef(t *testing.T) {
	doc := dom.NewDocument()
	var callbacks []func()

	func1 := func() {}
	func2 := func() {}

	myComp := kitex.FC("testCallbackComp", func(props struct {
		useSecond bool
		x         int
	}) kitex.Node {
		var cb func()
		if props.useSecond {
			cb = func2
		} else {
			cb = func1
		}
		cbCached := kitex.UseCallback(cb, props.x)
		callbacks = append(callbacks, cbCached)
		return tui.Box(tui.BoxProps{})
	})

	node1 := myComp.Props(struct {
		useSecond bool
		x         int
	}{useSecond: false, x: 1})
	realNodes := tui.Instantiate(node1, doc)

	node2 := myComp.Props(struct {
		useSecond bool
		x         int
	}{useSecond: true, x: 1})
	tui.Update(node2, realNodes, node1)

	if len(callbacks) != 2 {
		t.Fatalf("expected 2 renders, got %d", len(callbacks))
	}

	ptr1 := reflect.ValueOf(callbacks[0]).Pointer()
	ptr2 := reflect.ValueOf(callbacks[1]).Pointer()
	if ptr1 != ptr2 {
		t.Errorf("expected same callback reference with same deps, got different pointers")
	}
}

func TestUseCallback_UpdatesOnDepsChange(t *testing.T) {
	doc := dom.NewDocument()
	var callbacks []func()

	func1 := func() {}
	func2 := func() {}

	myComp := kitex.FC("testCallbackComp", func(props struct {
		useSecond bool
		x         int
	}) kitex.Node {
		var cb func()
		if props.useSecond {
			cb = func2
		} else {
			cb = func1
		}
		cbCached := kitex.UseCallback(cb, props.x)
		callbacks = append(callbacks, cbCached)
		return tui.Box(tui.BoxProps{})
	})

	node1 := myComp.Props(struct {
		useSecond bool
		x         int
	}{useSecond: false, x: 1})
	realNodes := tui.Instantiate(node1, doc)

	node2 := myComp.Props(struct {
		useSecond bool
		x         int
	}{useSecond: true, x: 2})
	tui.Update(node2, realNodes, node1)

	if len(callbacks) != 2 {
		t.Fatalf("expected 2 renders, got %d", len(callbacks))
	}

	ptr1 := reflect.ValueOf(callbacks[0]).Pointer()
	ptr2 := reflect.ValueOf(callbacks[1]).Pointer()
	if ptr1 == ptr2 {
		t.Errorf("expected different callback references with different deps, got same pointers")
	}
}

func TestUseCallback_NoDeps_MemoizesAcrossLifetime(t *testing.T) {
	doc := dom.NewDocument()
	var callbacks []func()

	func1 := func() {}
	func2 := func() {}

	myComp := kitex.FC("testCallbackComp", func(props struct{ useSecond bool }) kitex.Node {
		var cb func()
		if props.useSecond {
			cb = func2
		} else {
			cb = func1
		}
		cbCached := kitex.UseCallback(cb)
		callbacks = append(callbacks, cbCached)
		return tui.Box(tui.BoxProps{})
	})

	node1 := myComp.Props(struct{ useSecond bool }{useSecond: false})
	realNodes := tui.Instantiate(node1, doc)

	node2 := myComp.Props(struct{ useSecond bool }{useSecond: true})
	tui.Update(node2, realNodes, node1)

	if len(callbacks) != 2 {
		t.Fatalf("expected 2 renders, got %d", len(callbacks))
	}

	ptr1 := reflect.ValueOf(callbacks[0]).Pointer()
	ptr2 := reflect.ValueOf(callbacks[1]).Pointer()
	if ptr1 != ptr2 {
		t.Errorf("expected same callback reference with no deps (memoized across lifetime), got different pointers")
	}
}

// BenchmarkContextFlatReconcile measures the reconciliation cost of 100 elements
// wrapped inside a Context.Provider (requiring reconciler-level flattening and context push/pop).
func BenchmarkContextFlatReconcile(b *testing.B) {
	kitex.EnableDevMode = false
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Box(tui.BoxProps{}), doc)[0].(dom.Element)

	ctx := kitex.CreateContext("value")

	listA := make([]kitex.Node, 100)
	for i := range 100 {
		listA[i] = tui.Span(tui.SpanProps{ID: fmt.Sprintf("id-%d", i)}, kitex.Text(fmt.Sprintf("Item %d", i)))
	}
	rootA := tui.Box(tui.BoxProps{}, ctx.Provider("value", listA...))

	listB := make([]kitex.Node, 100)
	for i := range 100 {
		idx := 99 - i
		listB[i] = tui.Span(tui.SpanProps{ID: fmt.Sprintf("id-%d", idx)}, kitex.Text(fmt.Sprintf("Item %d-updated", idx)))
	}
	rootB := tui.Box(tui.BoxProps{}, ctx.Provider("value", listB...))

	b.ResetTimer()
	for b.Loop() {
		tui.Render(rootA, container)
		tui.Render(rootB, container)
	}
}

var (
	testScheduler = &mockScheduler{}
)

func init() {
	kitex.SetScheduler(testScheduler)
}

func useTestScheduler(t *testing.T) {
	t.Helper()
	prev := kitex.CurrentScheduler()
	kitex.SetScheduler(testScheduler)
	t.Cleanup(func() {
		kitex.SetScheduler(prev)
	})
}

func TestUseEffect_RunsAfterFlush(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	effectCalled := false
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffect(func() {
			effectCalled = true
		})
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)

	if effectCalled {
		t.Error("expected effect to not have run immediately after render")
	}

	testScheduler.flushMacrotasks()

	if !effectCalled {
		t.Error("expected effect to have run after flushing")
	}
}

func TestUseEffectEveryRender_RunsEveryRender(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setTrigger func(int)
	runCount := 0
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		_, set := kitex.UseState(0)
		setTrigger = set
		kitex.UseEffectEveryRender(func() {
			runCount++
		})
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()
	if runCount != 1 {
		t.Errorf("expected 1 run on mount, got %d", runCount)
	}

	setTrigger(1) // Trigger re-render
	testScheduler.flushMacrotasks()
	if runCount != 2 {
		t.Errorf("expected 2 runs after first re-render, got %d", runCount)
	}

	setTrigger(2) // Trigger another re-render
	testScheduler.flushMacrotasks()
	if runCount != 3 {
		t.Errorf("expected 3 runs after second re-render, got %d", runCount)
	}
}

func TestUseEffectEveryRenderCleanup_RunsAndCleansEveryRender(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setTrigger func(int)
	var events []string
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		val, set := kitex.UseState(0)
		setTrigger = set
		cur := val()
		kitex.UseEffectEveryRenderCleanup(func() func() {
			events = append(events, fmt.Sprintf("run-%d", cur))
			return func() {
				events = append(events, fmt.Sprintf("clean-%d", cur))
			}
		})
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()
	setTrigger(1)
	testScheduler.flushMacrotasks()
	tui.Render(nil, container)

	want := []string{"run-0", "clean-0", "run-1", "clean-1"}
	if !reflect.DeepEqual(events, want) {
		t.Errorf("got %v, want %v", events, want)
	}
}

func TestUseEffect_NoDeps_RunsOnce(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setTrigger func(int)
	runCount := 0
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		_, set := kitex.UseState(0)
		setTrigger = set
		kitex.UseEffect(func() {
			runCount++
		})
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()
	if runCount != 1 {
		t.Errorf("expected 1 run on mount, got %d", runCount)
	}

	setTrigger(1) // Trigger re-render
	testScheduler.flushMacrotasks()
	if runCount != 1 {
		t.Errorf("expected still 1 run after re-render, got %d", runCount)
	}
}

func TestUseEffect_DepsChanged_Reruns(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setVal func(int)
	runCount := 0
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		val, set := kitex.UseState(0)
		setVal = set
		kitex.UseEffect(func() {
			runCount++
		}, val())
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()
	if runCount != 1 {
		t.Errorf("expected 1 run on mount, got %d", runCount)
	}

	setVal(0) // No change
	testScheduler.flushMacrotasks()
	if runCount != 1 {
		t.Errorf("expected 1 run when deps do not change, got %d", runCount)
	}

	setVal(1) // Change
	testScheduler.flushMacrotasks()
	if runCount != 2 {
		t.Errorf("expected 2 runs after deps change, got %d", runCount)
	}
}

func TestUseEffectCleanup_CleansUpBeforeRerun(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setVal func(int)
	var order []string
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		val, set := kitex.UseState(0)
		setVal = set
		valVal := val()
		kitex.UseEffectCleanup(func() func() {
			order = append(order, fmt.Sprintf("effect-%d", valVal))
			return func() {
				order = append(order, fmt.Sprintf("cleanup-%d", valVal))
			}
		}, valVal)
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()

	setVal(1) // Change
	testScheduler.flushMacrotasks()

	expected := []string{"effect-0", "cleanup-0", "effect-1"}
	if !reflect.DeepEqual(order, expected) {
		t.Errorf("unexpected execution order: %v, expected %v", order, expected)
	}
}

func TestUseEffectCleanup_CleansUpOnUnmount(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	cleanupCalled := false
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() {
				cleanupCalled = true
			}
		})
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()

	if cleanupCalled {
		t.Error("cleanup should not run before unmount")
	}

	tui.Render(nil, container) // Unmount
	if !cleanupCalled {
		t.Error("cleanup should have run on unmount")
	}
}

func TestUseLayoutEffect_RunsSynchronouslyAfterReconcile(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setTrigger func(int)
	layoutEffectCalled := false
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		_, set := kitex.UseState(0)
		setTrigger = set
		kitex.UseLayoutEffectEveryRender(func() {
			layoutEffectCalled = true
		})
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	if !layoutEffectCalled {
		t.Error("expected layout effect to run synchronously during Render mount")
	}

	layoutEffectCalled = false
	setTrigger(1) // Re-render
	if !layoutEffectCalled {
		t.Error("expected layout effect to run synchronously after re-render")
	}
}

func TestUseLayoutEffect_NoDeps_RunsOnceAndEveryRenderCleanup(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setTrigger func(int)
	mountRuns := 0
	var everyEvents []string
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		val, set := kitex.UseState(0)
		setTrigger = set
		cur := val()
		kitex.UseLayoutEffect(func() {
			mountRuns++
		})
		kitex.UseLayoutEffectEveryRenderCleanup(func() func() {
			everyEvents = append(everyEvents, fmt.Sprintf("run-%d", cur))
			return func() {
				everyEvents = append(everyEvents, fmt.Sprintf("clean-%d", cur))
			}
		})
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	setTrigger(1)
	tui.Render(nil, container)

	if mountRuns != 1 {
		t.Errorf("expected mount-only UseLayoutEffect to run once, got %d", mountRuns)
	}
	want := []string{"run-0", "clean-0", "run-1", "clean-1"}
	if !reflect.DeepEqual(everyEvents, want) {
		t.Errorf("got %v, want %v", everyEvents, want)
	}
}

func TestUseLayoutEffect_CanTriggerReRender(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	renderCount := 0
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		renderCount++
		val, setVal := kitex.UseState(0)

		kitex.UseLayoutEffect(func() {
			if val() == 0 {
				setVal(1)
			}
		}, val())

		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	if renderCount != 2 {
		t.Errorf("expected 2 renders due to state update in layout effect, got %d", renderCount)
	}
}

func TestUseLayoutEffect_ReentrancyCap(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	renderCount := 0
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		renderCount++
		_, setVal := kitex.UseState(0)

		kitex.UseLayoutEffectEveryRender(func() {
			setVal(renderCount) // Infinite loop trigger
		})

		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	// Unmount to clear global activeRoots state and prevent dirty-component
	// pollution from leaking into subsequent benchmarks.
	defer tui.Render(nil, container)

	// Initial render + 10 re-renders = 11 total renders (cap at 10 iterations)
	if renderCount != 11 {
		t.Errorf("expected renderCount to be capped at 11, got %d", renderCount)
	}
}

func TestDestroy_RunsAllCleanups(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	cleanup1Called := false
	cleanup2Called := false

	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() { cleanup1Called = true }
		})

		kitex.UseLayoutEffectCleanup(func() func() {
			return func() { cleanup2Called = true }
		})

		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()

	tui.Render(nil, container) // Destroy/unmount

	if !cleanup1Called {
		t.Error("expected UseEffectCleanup cleanup to run")
	}
	if !cleanup2Called {
		t.Error("expected UseLayoutEffectCleanup cleanup to run")
	}
}

func TestDestroy_RecursiveChildren(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	childCleanupCalled := false
	childComp := kitex.FC("ChildComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() { childCleanupCalled = true }
		})
		return tui.Box(tui.BoxProps{})
	})

	parentComp := kitex.FC("ParentComp", func(_ kitex.NoProps) kitex.Node {
		return tui.Box(tui.BoxProps{}, childComp())
	})

	tui.Render(parentComp(), container)
	testScheduler.flushMacrotasks()

	tui.Render(nil, container) // Destroy/unmount

	if !childCleanupCalled {
		t.Error("expected nested child component cleanup to run on unmount")
	}
}

func TestFlushBeforeRender_Guarantee(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setTrigger func(int)
	effectRan := false
	renderedVal := -1

	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		val, set := kitex.UseState(0)
		setTrigger = set

		kitex.UseEffect(func() {
			effectRan = true
		})

		renderedVal = val()
		if val() > 0 {
			if !effectRan {
				t.Error("expected effect from mount to run before the second render")
			}
		}

		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	// Do NOT call testScheduler.flushMacrotasks().
	// Trigger state update
	setTrigger(1)

	if renderedVal != 1 {
		t.Errorf("expected to have rendered val 1, got %d", renderedVal)
	}
	if !effectRan {
		t.Error("expected effect to have run")
	}
}

func BenchmarkUseEffect(b *testing.B) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	comp := kitex.FC("BenchComp", func(_ kitex.NoProps) kitex.Node {
		// Queue up 100 effects
		for range 100 {
			kitex.UseEffectEveryRender(func() {})
		}
		return tui.Box(tui.BoxProps{})
	})

	for b.Loop() {
		tui.Render(comp(), container)
		testScheduler.flushMacrotasks()
	}
}

func BenchmarkDestroy(b *testing.B) {
	doc := dom.NewDocument()

	var buildTree func(depth int) kitex.Node
	buildTree = func(depth int) kitex.Node {
		if depth <= 0 {
			return tui.Box(tui.BoxProps{})
		}
		c := kitex.FC("Child", func(_ kitex.NoProps) kitex.Node {
			kitex.UseEffectCleanup(func() func() {
				return func() {}
			})
			return tui.Box(tui.BoxProps{}, buildTree(depth-1))
		})
		return c()
	}

	for b.Loop() {
		container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
		tui.Render(buildTree(5), container)
		testScheduler.flushMacrotasks()
		tui.Render(nil, container) // Destroy
	}
}

func BenchmarkLayoutEffectReRender(b *testing.B) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	comp := kitex.FC("BenchComp", func(_ kitex.NoProps) kitex.Node {
		val, setVal := kitex.UseState(0)
		kitex.UseLayoutEffect(func() {
			if val() == 0 {
				setVal(1)
			}
		}, val())
		return tui.Box(tui.BoxProps{})
	})

	for b.Loop() {
		tui.Render(comp(), container)
		tui.Render(nil, container) // cleanup
	}
}

func TestUseFocus(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()

	type State struct {
		isFocused bool
	}

	state := &State{}

	FocusApp := kitex.FC("FocusApp", func(_ kitex.NoProps) kitex.Node {
		ref := kitex.UseRef[dom.Element](nil)

		isFocused := tui.UseFocus(ref)
		state.isFocused = isFocused

		return tui.Box(tui.BoxProps{
			Ref: ref,
		}, kitex.Text("Focus me!"))
	})

	container := doc.CreateElement("container", nil)
	tui.Render(FocusApp(), container)
	testScheduler.flushMacrotasks()

	tui.Render(FocusApp(), container)
	testScheduler.flushMacrotasks()

	// TestUseFocus_InitiallyFalse
	if state.isFocused != false {
		t.Errorf("Expected isFocused to be false initially")
	}

	boxEl := container.FirstChild().(dom.Element)

	// TestUseFocus_TrueOnFocus
	focusEv := event.NewFocusEvent(event.EventFocus, nil)
	boxEl.DispatchToTarget(focusEv)

	// Since we are mocking render loop, the state update schedules a re-render.
	// We need to re-render to see the new state.
	tui.Render(FocusApp(), container)

	if state.isFocused != true {
		t.Errorf("Expected isFocused to be true after focus event")
	}

	// TestUseFocus_FalseOnBlur
	blurEv := event.NewFocusEvent(event.EventBlur, nil)
	boxEl.DispatchToTarget(blurEv)

	tui.Render(FocusApp(), container)

	if state.isFocused != false {
		t.Errorf("Expected isFocused to be false after blur event")
	}

	// TestUseFocus_NilRef
	// Let's create another component with a nil ref
	NilRefApp := kitex.FC("NilRefApp", func(_ kitex.NoProps) kitex.Node {
		ref := kitex.CreateRef[dom.Element]() // Empty ref
		tui.UseFocus(ref)                     // Should not panic
		return tui.Box(tui.BoxProps{}, kitex.Text("Nil ref"))
	})

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("UseFocus panicked on nil ref: %v", r)
		}
	}()
	tui.Render(NilRefApp(), container)
}

func TestUseKeyboard(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()

	type State struct {
		lastPressed string
	}

	state := &State{}

	KeyboardApp := kitex.FC("KeyboardApp", func(_ kitex.NoProps) kitex.Node {
		tui.UseKeyboard(func(e event.KeyEvent) {
			state.lastPressed = e.Text
		})

		return tui.Box(tui.BoxProps{}, kitex.Text("Keyboard hook app"))
	})

	// TestUseKeyboard_HandlerCalled
	// We need to simulate the macro/micro loop to flush the UseEffect
	container := doc.CreateElement("container", nil)
	tui.Render(KeyboardApp(), container)
	testScheduler.flushMacrotasks()

	// Dispatch key press to document
	keyEv := event.NewKeyEvent(event.EventKeyDown, key.Key{Text: "A", Code: 'A'})
	doc.DispatchToTarget(keyEv)

	if state.lastPressed != "A" {
		t.Errorf("Expected lastPressed to be 'A', got %q", state.lastPressed)
	}

	// TestUseKeyboard_Cleanup
	// Unmount the component to trigger cleanup
	tui.Render(nil, container)
	testScheduler.flushMacrotasks()

	// Dispatch another key press
	keyEv2 := event.NewKeyEvent(event.EventKeyDown, key.Key{Text: "B", Code: 'B'})
	doc.DispatchToTarget(keyEv2)

	// Since the component is unmounted and listener removed, state should not update
	if state.lastPressed == "B" {
		t.Errorf("Expected handler to be removed on unmount, but it was still called")
	}
}

func TestUseState_UnmountedComponentNoop(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var setState func(int)
	var getState func() int
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		get, set := kitex.UseState(10)
		setState = set
		getState = get
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)

	if getState() != 10 {
		t.Errorf("expected 10, got %d", getState())
	}

	tui.Render(nil, container) // Unmount/destroy component

	// Trigger state update after unmount
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("UseState set function panicked on unmounted component: %v", r)
		}
	}()

	setState(42)

	// Getter should return last known value
	if getState() != 10 {
		t.Errorf("expected getter to return last known value 10, got %d", getState())
	}
}

func TestUseTimeout(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := doc.CreateElement("container", nil)

	var called atomic.Bool
	TimeoutApp := kitex.FC("TimeoutApp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseTimeout(func() {
			called.Store(true)
		}, 10*time.Millisecond)

		return tui.Box(tui.BoxProps{}, kitex.Text("Timeout app"))
	})

	tui.Render(TimeoutApp(), container)
	testScheduler.flushMacrotasks()

	// Poll with a generous deadline so coarse timers (e.g., Windows CI) never flake.
	deadline := time.Now().Add(2 * time.Second)
	for !called.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		testScheduler.flushMacrotasks()
	}

	if !called.Load() {
		t.Error("expected UseTimeout callback to be executed")
	}

	// Now test unmount cleanup
	var called2 atomic.Bool
	TimeoutApp2 := kitex.FC("TimeoutApp2", func(_ kitex.NoProps) kitex.Node {
		kitex.UseTimeout(func() {
			called2.Store(true)
		}, 20*time.Millisecond)

		return tui.Box(tui.BoxProps{}, kitex.Text("Timeout app 2"))
	})

	tui.Render(TimeoutApp2(), container)
	testScheduler.flushMacrotasks()

	// Immediately unmount to trigger cleanup
	tui.Render(nil, container)
	testScheduler.flushMacrotasks()

	// Wait past the timeout duration and verify no macrotask fires
	time.Sleep(50 * time.Millisecond)
	testScheduler.flushMacrotasks()

	if called2.Load() {
		t.Error("expected UseTimeout callback NOT to be executed after unmount")
	}
}

func TestUseInterval(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := doc.CreateElement("container", nil)

	var ticks atomic.Int32
	IntervalApp := kitex.FC("IntervalApp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseInterval(func() {
			ticks.Add(1)
		}, 10*time.Millisecond)

		return tui.Box(tui.BoxProps{}, kitex.Text("Interval app"))
	})

	tui.Render(IntervalApp(), container)
	testScheduler.flushMacrotasks()

	// Poll until at least 2 ticks arrive so coarse OS timers never flake.
	deadline := time.Now().Add(2 * time.Second)
	for ticks.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		testScheduler.flushMacrotasks()
	}

	currentTicks := ticks.Load()
	if currentTicks < 2 {
		t.Errorf("expected at least 2 ticks, got %d", currentTicks)
	}

	// Unmount to stop interval
	tui.Render(nil, container)
	testScheduler.flushMacrotasks()

	// Wait more time
	time.Sleep(40 * time.Millisecond)
	testScheduler.flushMacrotasks()

	if ticks.Load() != currentTicks {
		t.Errorf("ticks continued after unmount: was %d, now %d", currentTicks, ticks.Load())
	}
}

type mockViewportView struct {
	dom.View // stub
	size     geom.Size
}

func (v *mockViewportView) ViewportSize() geom.Size { return v.size }

func TestUseViewportSize(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	view := &mockViewportView{size: geom.Size{Width: 80, Height: 24}}
	if setter, ok := doc.(interface{ SetDefaultView(dom.View) }); ok {
		setter.SetDefaultView(view)
	}

	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var size geom.Size
	comp := kitex.FC("ViewportComp", func(_ kitex.NoProps) kitex.Node {
		size = tui.UseViewportSize()
		return tui.Box(tui.BoxProps{})
	})

	// 1. Initial render
	tui.Render(comp(), container)
	testScheduler.flushMacrotasks() // Run UseEffect which calls setSize
	testScheduler.flushMacrotasks() // Run re-render with the new size

	if size.Width != 80 || size.Height != 24 {
		t.Errorf("expected viewport size 80x24 on initial render, got %vx%v", size.Width, size.Height)
	}

	// 2. Change viewport size and dispatch EventResize
	view.size = geom.Size{Width: 100, Height: 40}
	doc.DispatchTo(event.NewResizeEvent(100, 40))
	testScheduler.flushMacrotasks() // Run resize listener which calls setSize
	testScheduler.flushMacrotasks() // Run re-render with the new size

	if size.Width != 100 || size.Height != 40 {
		t.Errorf("expected viewport size to update to 100x40, got %vx%v", size.Width, size.Height)
	}

	// 3. Unmount component
	tui.Render(nil, container)
	testScheduler.flushMacrotasks()
}

func TestUseColorScheme(t *testing.T) {
	prev := kitex.CurrentScheduler()
	defer func() { kitex.SetScheduler(prev); promise.SetScheduler(prev) }()
	env := tuitest.New(t, 20, 5)
	defer env.Close()
	container := element.Box()
	env.Mount(container)
	env.SetColorScheme(style.ColorSchemeDark)

	var seen []style.ColorScheme
	comp := kitex.FC("scheme", func(kitex.NoProps) kitex.Node {
		seen = append(seen, tui.UseColorScheme())
		return nil
	})
	tui.Render(comp(), container)
	env.Flush()
	env.SetColorScheme(style.ColorSchemeLight)
	env.Flush()
	if len(seen) != 2 || seen[0] != style.ColorSchemeDark || seen[1] != style.ColorSchemeLight {
		t.Fatalf("rendered schemes: %v", seen)
	}

	tui.Render(nil, container)
	env.Flush()
	env.SetColorScheme(style.ColorSchemeDark)
	env.Flush()
	if len(seen) != 2 {
		t.Fatalf("rendered after unmount: %v", seen)
	}
}

func TestUseViewportSize_NilInitialRender(t *testing.T) {
	prevSched := kitex.CurrentScheduler()
	defer func() {
		kitex.SetScheduler(prevSched)
		promise.SetScheduler(prevSched)
	}()

	env := tuitest.New(t, 80, 24)
	container := element.NewBox(env.Document())
	env.Mount(container)
	defer tui.Render(nil, container)

	var (
		size     geom.Size
		setReady kitex.StateSetter[bool]
		renders  int
	)

	comp := kitex.FC("NilMountViewportComp", func(_ kitex.NoProps) kitex.Node {
		renders++
		size = tui.UseViewportSize()
		ready, sr := kitex.UseState(false)
		setReady = sr
		if !ready() {
			return nil
		}
		return tui.Box(tui.BoxProps{ID: "viewport-ready"}, kitex.Textf("%vx%v", size.Width, size.Height))
	})

	// 1. Initial mount returns nil: UseViewportSize must still resolve 80x24 immediately.
	tui.Render(comp(), container)
	if size.Width != 80 || size.Height != 24 {
		t.Fatalf("expected initial viewport size 80x24 while returning nil, got %vx%v", size.Width, size.Height)
	}
	env.Flush()

	if size.Width != 80 || size.Height != 24 {
		t.Fatalf("expected viewport size 80x24 after initial flush, got %vx%v", size.Width, size.Height)
	}

	// 2. Transition to rendering a real Box.
	setReady(true)
	env.Flush()

	if env.GetNodeByID("viewport-ready") == nil {
		t.Fatalf("expected component to render Box#viewport-ready after setReady(true)")
	}

	// 3. Resize viewport and verify the listener was registered despite nil initial render.
	rendersBeforeResize := renders
	env.Resize(100, 40)
	env.Flush()

	if renders <= rendersBeforeResize {
		t.Fatalf("expected resize event to trigger re-render (renders=%d, before=%d)", renders, rendersBeforeResize)
	}
	if size.Width != 100 || size.Height != 40 {
		t.Fatalf("expected viewport size to update to 100x40 after resize, got %vx%v", size.Width, size.Height)
	}
}

type mockTerminal struct {
	terminal.Terminal
	title  string
	resume *terminal.ProgramResume
}

func (m *mockTerminal) SetTitle(title string)                           { m.title = title }
func (m *mockTerminal) SetProgramResume(resume *terminal.ProgramResume) { m.resume = resume }
func (m *mockTerminal) Scheduler() terminal.Scheduler                   { return testScheduler }
func (m *mockTerminal) OnClose(fn func())                               {}
func (m *mockTerminal) IsClosed() bool                                  { return false }

var _ terminal.Terminal = (*mockTerminal)(nil)
var _ terminal.Terminal = (*mockTitleBellTerminal)(nil)

// Cursor returns nil because this host does not render a hardware cursor.
func (m *mockTerminal) Cursor() terminal.Cursor {
	return nil
}

// Window returns nil because this test host does not render frames.
func (m *mockTerminal) Window() terminal.Window {
	return nil
}

func TestUseTerminal(t *testing.T) {
	doc := dom.NewDocument()
	mockTerm := &mockTerminal{}
	terminal.SetOnDocument(doc, mockTerm)
	if doc.Host() != mockTerm {
		t.Fatal("SetOnDocument did not store the terminal directly")
	}

	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var term terminal.Terminal
	comp := kitex.FC("TerminalComp", func(_ kitex.NoProps) kitex.Node {
		getTerm := tui.UseTerminal()
		term = getTerm()
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()

	if term == nil {
		t.Fatalf("expected UseTerminal to return a terminal object")
	}

	term.SetTitle("Test Title")
	if mockTerm.title != "Test Title" {
		t.Errorf("expected title to be 'Test Title', got %q", mockTerm.title)
	}

	// Unmount
	tui.Render(nil, container)
	testScheduler.flushMacrotasks()
}

type mockTitleBellTerminal struct {
	terminal.Terminal
	title           string
	bell            int
	progressState   terminal.ProgressBarState
	progressPercent int
	resume          *terminal.ProgramResume
}

// Cursor returns nil because this host does not render a hardware cursor.
func (m *mockTitleBellTerminal) Cursor() terminal.Cursor {
	return nil
}

// Window returns nil because this test host does not render frames.
func (m *mockTitleBellTerminal) Window() terminal.Window {
	return nil
}

func (m *mockTitleBellTerminal) SetTitle(title string) { m.title = title }
func (m *mockTitleBellTerminal) Bell()                 { m.bell++ }
func (m *mockTitleBellTerminal) SetProgressBar(state terminal.ProgressBarState, percentage int) {
	m.progressState = state
	m.progressPercent = percentage
}
func (m *mockTitleBellTerminal) SetProgramResume(resume *terminal.ProgramResume) { m.resume = resume }
func (m *mockTitleBellTerminal) Scheduler() terminal.Scheduler                   { return testScheduler }
func (m *mockTitleBellTerminal) OnClose(fn func())                               {}
func (m *mockTitleBellTerminal) IsClosed() bool                                  { return false }

func TestUseTitleAndUseBell(t *testing.T) {
	doc := dom.NewDocument()
	mockTerm := &mockTitleBellTerminal{}
	terminal.SetOnDocument(doc, mockTerm)

	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var ringBell func()
	var ringBell2 func()
	var setTitle func(string)
	var setProgress func(terminal.ProgressBarState, int)
	var setProgress2 func(terminal.ProgressBarState, int)

	comp := kitex.FC("TitleBellComp", func(_ kitex.NoProps) kitex.Node {
		_, setTitleSetter := tui.UseTitle("Initial Title")
		setTitle = setTitleSetter

		ringBell = tui.UseBell()
		ringBell2 = tui.UseBell()

		setProgress = tui.UseProgressBar()
		setProgress2 = tui.UseProgressBar()

		return tui.Box(tui.BoxProps{})
	})

	// 1. Initial render
	tui.Render(comp(), container)
	testScheduler.flushMacrotasks() // runs UseEffect which sets the initial title

	if mockTerm.title != "Initial Title" {
		t.Errorf("expected title to be 'Initial Title', got %q", mockTerm.title)
	}

	// Verify that UseBell returns a memoized function
	if reflect.ValueOf(ringBell).Pointer() != reflect.ValueOf(ringBell2).Pointer() {
		t.Errorf("expected UseBell to return memoized function")
	}

	// Verify that UseProgressBar returns a memoized function
	if reflect.ValueOf(setProgress).Pointer() != reflect.ValueOf(setProgress2).Pointer() {
		t.Errorf("expected UseProgressBar to return memoized function")
	}

	// 2. Update title state
	setTitle("Updated Title")
	testScheduler.flushMacrotasks() // runs the re-render and UseEffect with the new title

	if mockTerm.title != "Updated Title" {
		t.Errorf("expected title to be updated to 'Updated Title', got %q", mockTerm.title)
	}

	// 3. Ring bell
	if mockTerm.bell != 0 {
		t.Errorf("expected bell to not have rung yet, got %d", mockTerm.bell)
	}
	ringBell()
	if mockTerm.bell != 1 {
		t.Errorf("expected bell to have rung once, got %d", mockTerm.bell)
	}

	// 4. Update progress bar
	if mockTerm.progressState != terminal.ProgressBarHide {
		t.Errorf("expected initial progress bar state to be Hide, got %v", mockTerm.progressState)
	}
	setProgress(terminal.ProgressBarNormal, 80)
	if mockTerm.progressState != terminal.ProgressBarNormal || mockTerm.progressPercent != 80 {
		t.Errorf("expected progress bar Normal at 80%%, got %v at %d%%", mockTerm.progressState, mockTerm.progressPercent)
	}

	// Unmount
	tui.Render(nil, container)
	testScheduler.flushMacrotasks()
}

func TestUseWindowFocus(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var isFocused bool
	comp := kitex.FC("WindowFocusComp", func(_ kitex.NoProps) kitex.Node {
		isFocused = tui.UseWindowFocus()
		return tui.Box(tui.BoxProps{})
	})

	// 1. Initial render
	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()

	// Initially, it should be true
	if !isFocused {
		t.Errorf("expected window focus to be initially true")
	}

	// 2. Dispatch blur event
	doc.DispatchTo(event.NewWindowFocusEvent(event.EventWindowBlur))
	testScheduler.flushMacrotasks() // runs setFocused(false)
	testScheduler.flushMacrotasks() // runs the re-render

	if isFocused {
		t.Errorf("expected window focus to update to false on EventWindowBlur")
	}

	// 3. Dispatch focus event
	doc.DispatchTo(event.NewWindowFocusEvent(event.EventWindowFocus))
	testScheduler.flushMacrotasks() // runs setFocused(true)
	testScheduler.flushMacrotasks() // runs the re-render

	if !isFocused {
		t.Errorf("expected window focus to update to true on EventWindowFocus")
	}

	// Unmount
	tui.Render(nil, container)
	testScheduler.flushMacrotasks()
}

func TestUseWindowFocus_NilInitialRender(t *testing.T) {
	prevSched := kitex.CurrentScheduler()
	defer func() {
		kitex.SetScheduler(prevSched)
		promise.SetScheduler(prevSched)
	}()

	env := tuitest.New(t, 80, 24)
	container := element.NewBox(env.Document())
	env.Mount(container)
	defer tui.Render(nil, container)

	var (
		focused  bool
		setReady kitex.StateSetter[bool]
	)

	comp := kitex.FC("NilMountWindowFocusComp", func(_ kitex.NoProps) kitex.Node {
		focused = tui.UseWindowFocus()
		ready, sr := kitex.UseState(false)
		setReady = sr
		if !ready() {
			return nil
		}
		return tui.Box(tui.BoxProps{ID: "focus-ready"}, kitex.Textf("focused=%v", focused))
	})

	// 1. Initial mount returns nil.
	tui.Render(comp(), container)
	env.Flush()

	if !focused {
		t.Fatalf("expected initial window focus to be true")
	}

	// 2. Transition to rendering a real Box.
	setReady(true)
	env.Flush()

	if env.GetNodeByID("focus-ready") == nil {
		t.Fatalf("expected component to render Box#focus-ready after setReady(true)")
	}

	// 3. Dispatch blur and focus events and verify reactive updates.
	env.Document().DispatchTo(event.NewWindowFocusEvent(event.EventWindowBlur))
	env.Flush()

	if focused {
		t.Fatalf("expected window focus to update to false on EventWindowBlur")
	}

	env.Document().DispatchTo(event.NewWindowFocusEvent(event.EventWindowFocus))
	env.Flush()

	if !focused {
		t.Fatalf("expected window focus to update to true on EventWindowFocus")
	}
}

func TestUseDocument_NilInitialRenderNested(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	defer func() {
		tui.Render(nil, container)
		testScheduler.flushMacrotasks()
	}()

	ctx := kitex.CreateContext("default")
	var gotDoc dom.Document

	child := kitex.FC("NilChildComp", func(_ kitex.NoProps) kitex.Node {
		getDoc := tui.UseDocument()
		gotDoc = getDoc()
		return nil
	})

	parent := kitex.FC("ParentComp", func(_ kitex.NoProps) kitex.Node {
		return ctx.Provider("val", kitex.Fragment(child()))
	})

	tui.Render(parent(), container)
	testScheduler.flushMacrotasks()

	if gotDoc != doc {
		t.Fatalf("expected UseDocument to resolve %v while returning nil inside Provider/Fragment, got %v", doc, gotDoc)
	}
}

func TestUseAsyncEffect(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	defer tui.Render(nil, container)

	type runRecord struct {
		dep       int
		cancelled chan struct{}
		started   chan struct{}
	}

	var mu sync.Mutex
	var runs []*runRecord

	comp := kitex.FC("AsyncComp", func(props struct{ Dep int }) kitex.Node {
		dep := props.Dep
		kitex.UseAsyncEffect(func(ctx context.Context) {
			rec := &runRecord{
				dep:       dep,
				cancelled: make(chan struct{}),
				started:   make(chan struct{}),
			}
			mu.Lock()
			runs = append(runs, rec)
			mu.Unlock()
			close(rec.started)

			<-ctx.Done()
			close(rec.cancelled)
		}, dep)
		return tui.Box(tui.BoxProps{})
	})

	// Mount with Dep=1
	tui.Render(comp.Props(struct{ Dep int }{Dep: 1}), container)
	testScheduler.flushMacrotasks()

	var run1 *runRecord
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		if len(runs) >= 1 {
			run1 = runs[0]
		}
		mu.Unlock()
		if run1 != nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if run1 == nil {
		t.Fatal("expected initial async effect to start")
	}
	<-run1.started

	select {
	case <-run1.cancelled:
		t.Fatal("did not expect initial async effect ctx to be cancelled while mounted")
	default:
	}

	// Re-render with same Dep=1: must not cancel or re-run
	tui.Render(comp.Props(struct{ Dep int }{Dep: 1}), container)
	testScheduler.flushMacrotasks()

	mu.Lock()
	countSameDep := len(runs)
	mu.Unlock()
	if countSameDep != 1 {
		t.Fatalf("expected 1 run when dep is unchanged, got %d", countSameDep)
	}

	// Re-render with Dep=2: cancels run1 and starts run2
	tui.Render(comp.Props(struct{ Dep int }{Dep: 2}), container)
	testScheduler.flushMacrotasks()

	select {
	case <-run1.cancelled:
	case <-time.After(time.Second):
		t.Fatal("expected run1 ctx to be cancelled when dep changed")
	}

	var run2 *runRecord
	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		if len(runs) >= 2 {
			run2 = runs[1]
		}
		mu.Unlock()
		if run2 != nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if run2 == nil {
		t.Fatal("expected second async effect to start on dep change")
	}
	<-run2.started

	// Unmount: cancels run2
	tui.Render(nil, container)
	testScheduler.flushMacrotasks()

	select {
	case <-run2.cancelled:
	case <-time.After(time.Second):
		t.Fatal("expected run2 ctx to be cancelled on unmount")
	}
}

func TestUseAsyncEffect_NilEffect(t *testing.T) {
	useTestScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	defer tui.Render(nil, container)

	comp := kitex.FC("NilAsyncComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseAsyncEffect(nil)
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()
	tui.Render(nil, container)
	testScheduler.flushMacrotasks()
}

func TestUseProgramResume(t *testing.T) {
	doc := dom.NewDocument()
	mockTerm := &mockTerminal{}
	terminal.SetOnDocument(doc, mockTerm)

	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	defer tui.Render(nil, container)

	var setResume1 func(*terminal.ProgramResume)
	var setResume2 func(*terminal.ProgramResume)

	comp := kitex.FC("ResumeComp", func(_ kitex.NoProps) kitex.Node {
		setResume1 = tui.UseProgramResume()
		setResume2 = tui.UseProgramResume()
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()

	if reflect.ValueOf(setResume1).Pointer() != reflect.ValueOf(setResume2).Pointer() {
		t.Fatal("expected UseProgramResume to return a memoized callback")
	}

	want := &terminal.ProgramResume{Args: []string{"kite-app", "--resume"}, Dir: "/tmp"}
	setResume1(want)
	if mockTerm.resume == nil || len(mockTerm.resume.Args) != 2 || mockTerm.resume.Dir != "/tmp" {
		t.Fatalf("expected mockTerm.resume to be set, got %+v", mockTerm.resume)
	}

	setResume1(nil)
	if mockTerm.resume != nil {
		t.Fatalf("expected mockTerm.resume to be cleared, got %+v", mockTerm.resume)
	}
}

func TestStateSetter_DirectAndFunctionalUpdate(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	defer tui.Render(nil, container)

	var (
		getCount func() int
		setCount kitex.StateSetter[int]
	)

	comp := kitex.FC("DirectUpdateComp", func(_ kitex.NoProps) kitex.Node {
		g, s := kitex.UseState(10)
		getCount = g
		setCount = s
		return kitex.Textf("count:%d", g())
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()

	if got := getCount(); got != 10 {
		t.Fatalf("initial count = %d, want 10", got)
	}

	// Direct call set(val)
	setCount(25)
	if got := getCount(); got != 25 {
		t.Fatalf("after setCount(25), count = %d, want 25", got)
	}

	// Functional update set.Update(fn)
	setCount.Update(func(prev int) int { return prev * 2 })
	if got := getCount(); got != 50 {
		t.Fatalf("after Update(*2), count = %d, want 50", got)
	}
}

func TestStateSetter_ConcurrentAtomicUpdates(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	defer tui.Render(nil, container)

	var (
		captureOnce sync.Once
		getCount    func() int
		setCount    kitex.StateSetter[int]
	)

	comp := kitex.FC("CounterComp", func(_ kitex.NoProps) kitex.Node {
		g, s := kitex.UseState(0)
		captureOnce.Do(func() {
			getCount = g
			setCount = s
		})
		return kitex.Textf("%d", g())
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()

	const workers = 100
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			setCount.Update(func(n int) int { return n + 1 })
		}()
	}
	wg.Wait()
	testScheduler.flushMacrotasks()

	if got := getCount(); got != workers {
		t.Fatalf("StateSetter.Update concurrent count = %d, want %d", got, workers)
	}
}

func TestStateSetter_NilSafety(t *testing.T) {
	var nilSetter kitex.StateSetter[int]
	// Calling Update on nil StateSetter must be a safe no-op.
	nilSetter.Update(func(n int) int { return n + 1 })

	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	defer tui.Render(nil, container)

	var (
		getVal func() int
		setVal kitex.StateSetter[int]
	)
	comp := kitex.FC("NilUpdateComp", func(_ kitex.NoProps) kitex.Node {
		g, s := kitex.UseState(7)
		getVal = g
		setVal = s
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()

	// Calling set.Update(nil) must be a safe no-op.
	setVal.Update(nil)
	if got := getVal(); got != 7 {
		t.Fatalf("after Update(nil), value = %d, want 7", got)
	}
}

func TestStateSetter_AssignabilityAndStableIdentity(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	defer tui.Render(nil, container)

	var (
		setters  []kitex.StateSetter[string]
		handlers []func(string)
	)

	comp := kitex.FC("AssignComp", func(props struct{ Step int }) kitex.Node {
		query, setQuery := kitex.UseState("")
		setters = append(setters, setQuery)

		// Verify direct assignability to func(string) without casts.
		inputNode := tui.Input(tui.InputProps{
			Value:         query(),
			OnValueChange: setQuery,
		})
		_ = inputNode
		var fn func(string) = setQuery
		handlers = append(handlers, fn)

		return kitex.Text(query())
	})

	tui.Render(comp.Props(struct{ Step int }{Step: 1}), container)
	testScheduler.flushMacrotasks()
	tui.Render(comp.Props(struct{ Step int }{Step: 2}), container)
	testScheduler.flushMacrotasks()

	if len(setters) != 2 || len(handlers) != 2 {
		t.Fatalf("expected 2 renders, got setters=%d handlers=%d", len(setters), len(handlers))
	}
	if !sameFunction(setters[0], setters[1]) {
		t.Errorf("expected StateSetter closure identity to remain stable across re-renders")
	}
	if !sameFunction(handlers[0], handlers[1]) {
		t.Errorf("expected assigned func(T) handler identity to remain stable across re-renders")
	}
}

func BenchmarkUseState_Set(b *testing.B) {
	doc := dom.NewDocument()
	terminal.SetOnDocument(doc, &mockTerminal{})
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	defer func() {
		tui.Render(nil, container)
		testScheduler.flushMacrotasks()
	}()

	var setVal kitex.StateSetter[int]
	comp := kitex.FC("BenchSetComp", func(_ kitex.NoProps) kitex.Node {
		_, s := kitex.UseState(0)
		setVal = s
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()

	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		setVal(i)
	}
}

func BenchmarkUseState_Update(b *testing.B) {
	doc := dom.NewDocument()
	terminal.SetOnDocument(doc, &mockTerminal{})
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	defer func() {
		tui.Render(nil, container)
		testScheduler.flushMacrotasks()
	}()

	var setVal kitex.StateSetter[int]
	comp := kitex.FC("BenchUpdateComp", func(_ kitex.NoProps) kitex.Node {
		_, s := kitex.UseState(0)
		setVal = s
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	testScheduler.flushMacrotasks()

	inc := func(n int) int { return n + 1 }

	b.ReportAllocs()
	for b.Loop() {
		setVal.Update(inc)
	}
}
