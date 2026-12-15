package kitex_test

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"unsafe"

	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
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
		return boxWith(testProps{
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
		return boxWith(testProps{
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
	root := newTestRoot(t)

	calls := 0
	var get func() int
	var set kitex.StateSetter[int]
	var seen []int
	app := kitex.FC("Lazy", func(kitex.NoProps) kitex.Node {
		get, set = kitex.UseStateFunc(func() int { calls++; return 3 })
		seen = append(seen, get())
		return kitex.Textf("%d", get())
	})
	root.Render(app())
	firstGet, firstSet := get, set
	set(9)
	firstSet.Update(func(i int) int { return i + 2 })
	if calls != 1 || !reflect.DeepEqual(seen, []int{3, 9, 11}) || firstGet() != 11 || !sameFunction(firstSet, set) {
		t.Fatalf("init calls=%d, renders=%v, state=%d", calls, seen, firstGet())
	}
}

func TestUseStatePersistence(t *testing.T) {
	host := new(kitextest.MemoryHost)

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

		return testBox()
	})

	// 1. Initial instantiate
	node := myComp()
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node)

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
	renderAndFlush(root, host, node2)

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
	if !root.InspectDirty() {
		t.Errorf("expected component to be marked dirty")
	}

	// In a real reconciler, it would re-render. Let's simulate that re-render:
	node3 := myComp()
	renderAndFlush(root, host, node3)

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
	host := new(kitextest.MemoryHost)

	var setState func(int)

	myComp := kitex.FC("testSync", func(props kitex.NoProps) kitex.Node {
		_, set := kitex.UseState(0)
		setState = set
		return testBox()
	})

	node := myComp()
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node)

	_, ok := node.(*kitex.ComponentNode[struct{}])
	if !ok {
		t.Fatalf("expected *ComponentNode[struct{}], got %T", node)
	}

	if root.InspectDirty() {
		t.Errorf("expected component node to be clean initially")
	}

	// Trigger state change
	setState(1)

	// Verify that the ComponentNode is now dirty
	if !root.InspectDirty() {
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
	host := new(kitextest.MemoryHost)

	var myRef kitex.Ref[int]
	renderCount := 0

	myComp := kitex.FC("testRefComp", func(props kitex.NoProps) kitex.Node {
		renderCount++
		myRef = kitex.UseRef(100)
		return testBox()
	})

	// 1. Initial instantiate
	node1 := myComp()
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node1)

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

	if root.InspectDirty() {
		t.Errorf("expected modifying ref value not to mark component dirty")
	}
	if dirtyCalled {
		t.Errorf("expected modifying ref value not to trigger OnComponentDirty callback")
	}

	// 3. Simulate update/re-render and verify persistence
	node2 := myComp()
	renderAndFlush(root, host, node2)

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
	host := new(kitextest.MemoryHost)
	var getState func() int

	myComp := kitex.FC("testReducerComp", func(props kitex.NoProps) kitex.Node {
		getState, _ = kitex.UseReducer(func(s int, a string) int {
			return s
		}, 42)
		return testBox()
	})

	node := myComp()
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node)

	if getState() != 42 {
		t.Errorf("expected initial state 42, got %d", getState())
	}
}

func TestUseReducer_Dispatch(t *testing.T) {
	host := new(kitextest.MemoryHost)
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
		return testBox()
	})

	node := myComp()
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node)

	dispatch("inc")

	// Simulate re-render
	node2 := myComp()
	renderAndFlush(root, host, node2)

	if getState() != 11 {
		t.Errorf("expected state to be 11 after inc dispatch, got %d", getState())
	}
}

func TestUseReducer_MultipleDispatches(t *testing.T) {
	host := new(kitextest.MemoryHost)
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
		return testBox()
	})

	node := myComp()
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node)

	dispatch("inc")
	dispatch("inc")
	dispatch("dec")
	dispatch("inc")

	// Simulate re-render
	node2 := myComp()
	renderAndFlush(root, host, node2)

	if getState() != 12 {
		t.Errorf("expected state to be 12 after multiple dispatches, got %d", getState())
	}
}

func TestUseReducer_DispatchTriggersReRender(t *testing.T) {
	host := new(kitextest.MemoryHost)
	var dispatch func(string)

	myComp := kitex.FC("testReducerComp", func(props kitex.NoProps) kitex.Node {
		_, dispatch = kitex.UseReducer(func(state int, action string) int {
			return state + 1
		}, 0)
		return testBox()
	})

	node := myComp()
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node)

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
	if !root.InspectDirty() {
		t.Errorf("expected component node to be marked dirty after dispatch")
	}
}

func TestUseReducer_StableGetterAcrossRenders(t *testing.T) {
	host := new(kitextest.MemoryHost)
	var getStates []func() int

	myComp := kitex.FC("testReducerComp", func(props kitex.NoProps) kitex.Node {
		getState, _ := kitex.UseReducer(func(state int, action string) int {
			return state
		}, 0)
		getStates = append(getStates, getState)
		return testBox()
	})

	node1 := myComp()
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node1)

	node2 := myComp()
	renderAndFlush(root, host, node2)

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
	host := new(kitextest.MemoryHost)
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
		return testBox()
	})

	node1 := myComp.Props(struct {
		useSecond bool
		x         int
	}{useSecond: false, x: 1})
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node1)

	node2 := myComp.Props(struct {
		useSecond bool
		x         int
	}{useSecond: true, x: 1})
	renderAndFlush(root, host, node2)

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
	host := new(kitextest.MemoryHost)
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
		return testBox()
	})

	node1 := myComp.Props(struct {
		useSecond bool
		x         int
	}{useSecond: false, x: 1})
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node1)

	node2 := myComp.Props(struct {
		useSecond bool
		x         int
	}{useSecond: true, x: 2})
	renderAndFlush(root, host, node2)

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
	host := new(kitextest.MemoryHost)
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
		return testBox()
	})

	node1 := myComp.Props(struct{ useSecond bool }{useSecond: false})
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node1)

	node2 := myComp.Props(struct{ useSecond bool }{useSecond: true})
	renderAndFlush(root, host, node2)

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
	root := newTestRoot(b)

	ctx := kitex.CreateContext("value")

	listA := make([]kitex.Node, 100)
	for i := range 100 {
		listA[i] = testSpan(testProps{ID: fmt.Sprintf("id-%d", i)}, kitex.Text(fmt.Sprintf("Item %d", i)))
	}
	rootA := testBox(ctx.Provider("value", listA...))

	listB := make([]kitex.Node, 100)
	for i := range 100 {
		idx := 99 - i
		listB[i] = testSpan(testProps{ID: fmt.Sprintf("id-%d", idx)}, kitex.Text(fmt.Sprintf("Item %d-updated", idx)))
	}
	rootB := testBox(ctx.Provider("value", listB...))

	b.ResetTimer()
	for b.Loop() {
		root.Render(rootA)
		root.Render(rootB)
	}
}

func TestUseAsyncUnmount(t *testing.T) {
	synctest.Test(t, exerciseAsyncUnmount)
}

func exerciseAsyncUnmount(t *testing.T) {
	var trigger func()
	var started, resumed, renders int
	p, finish := promise.Deferred[int](t.Context())
	component := kitex.FC("Async", func(kitex.NoProps) kitex.Node {
		renders++
		_, set := kitex.UseState(0)
		trigger = kitex.UseAsync(func(ctx context.Context) {
			started++
			_, err := p.Await(ctx)
			if err != context.Canceled {
				t.Errorf("await returned %v", err)
			}
			resumed++
			set(1)
		})
		return testBox()
	})
	h := kitextest.Render(t, component())
	trigger()
	h.Flush()
	synctest.Wait()
	if started != 1 || resumed != 0 {
		t.Fatal("handler was not waiting")
	}
	h.Root.Unmount()
	synctest.Wait()
	h.Flush()
	finish(1, nil)
	trigger()
	h.Flush()
	synctest.Wait()
	if started != 1 || resumed != 1 || renders != 1 {
		t.Errorf("starts=%d resumes=%d renders=%d", started, resumed, renders)
	}
}

func TestUseEffect_RunsAfterFlush(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

	effectCalled := false
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffect(func() {
			effectCalled = true
		})
		return testBox()
	})

	root.Render(comp())

	if effectCalled {
		t.Error("expected effect to not have run immediately after render")
	}

	scheduler.Flush()

	if !effectCalled {
		t.Error("expected effect to have run after flushing")
	}
}

func TestUseEffectEveryRender_RunsEveryRender(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

	var setTrigger func(int)
	runCount := 0
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		_, set := kitex.UseState(0)
		setTrigger = set
		kitex.UseEffectEveryRender(func() {
			runCount++
		})
		return testBox()
	})

	root.Render(comp())
	scheduler.Flush()
	if runCount != 1 {
		t.Errorf("expected 1 run on mount, got %d", runCount)
	}

	setTrigger(1) // Trigger re-render
	scheduler.Flush()
	if runCount != 2 {
		t.Errorf("expected 2 runs after first re-render, got %d", runCount)
	}

	setTrigger(2) // Trigger another re-render
	scheduler.Flush()
	if runCount != 3 {
		t.Errorf("expected 3 runs after second re-render, got %d", runCount)
	}
}

func TestUseEffectEveryRenderCleanup_RunsAndCleansEveryRender(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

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
		return testBox()
	})

	root.Render(comp())
	scheduler.Flush()
	setTrigger(1)
	scheduler.Flush()
	root.Render(nil)

	want := []string{"run-0", "clean-0", "run-1", "clean-1"}
	if !reflect.DeepEqual(events, want) {
		t.Errorf("got %v, want %v", events, want)
	}
}

func TestUseEffect_NoDeps_RunsOnce(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

	var setTrigger func(int)
	runCount := 0
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		_, set := kitex.UseState(0)
		setTrigger = set
		kitex.UseEffect(func() {
			runCount++
		})
		return testBox()
	})

	root.Render(comp())
	scheduler.Flush()
	if runCount != 1 {
		t.Errorf("expected 1 run on mount, got %d", runCount)
	}

	setTrigger(1) // Trigger re-render
	scheduler.Flush()
	if runCount != 1 {
		t.Errorf("expected still 1 run after re-render, got %d", runCount)
	}
}

func TestUseEffect_DepsChanged_Reruns(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

	var setVal func(int)
	runCount := 0
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		val, set := kitex.UseState(0)
		setVal = set
		kitex.UseEffect(func() {
			runCount++
		}, val())
		return testBox()
	})

	root.Render(comp())
	scheduler.Flush()
	if runCount != 1 {
		t.Errorf("expected 1 run on mount, got %d", runCount)
	}

	setVal(0) // No change
	scheduler.Flush()
	if runCount != 1 {
		t.Errorf("expected 1 run when deps do not change, got %d", runCount)
	}

	setVal(1) // Change
	scheduler.Flush()
	if runCount != 2 {
		t.Errorf("expected 2 runs after deps change, got %d", runCount)
	}
}

func TestUseEffectCleanup_CleansUpBeforeRerun(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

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
		return testBox()
	})

	root.Render(comp())
	scheduler.Flush()

	setVal(1) // Change
	scheduler.Flush()

	expected := []string{"effect-0", "cleanup-0", "effect-1"}
	if !reflect.DeepEqual(order, expected) {
		t.Errorf("unexpected execution order: %v, expected %v", order, expected)
	}
}

func TestUseEffectCleanup_CleansUpOnUnmount(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

	cleanupCalled := false
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() {
				cleanupCalled = true
			}
		})
		return testBox()
	})

	root.Render(comp())
	scheduler.Flush()

	if cleanupCalled {
		t.Error("cleanup should not run before unmount")
	}

	root.Render(nil) // Unmount
	if !cleanupCalled {
		t.Error("cleanup should have run on unmount")
	}
}

func TestUseLayoutEffect_RunsSynchronouslyAfterReconcile(t *testing.T) {
	root := newTestRoot(t)

	var setTrigger func(int)
	layoutEffectCalled := false
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		_, set := kitex.UseState(0)
		setTrigger = set
		kitex.UseLayoutEffectEveryRender(func() {
			layoutEffectCalled = true
		})
		return testBox()
	})

	root.Render(comp())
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
	root := newTestRoot(t)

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
		return testBox()
	})

	root.Render(comp())
	setTrigger(1)
	root.Render(nil)

	if mountRuns != 1 {
		t.Errorf("expected mount-only UseLayoutEffect to run once, got %d", mountRuns)
	}
	want := []string{"run-0", "clean-0", "run-1", "clean-1"}
	if !reflect.DeepEqual(everyEvents, want) {
		t.Errorf("got %v, want %v", everyEvents, want)
	}
}

func TestUseLayoutEffect_CanTriggerReRender(t *testing.T) {
	root := newTestRoot(t)

	renderCount := 0
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		renderCount++
		val, setVal := kitex.UseState(0)

		kitex.UseLayoutEffect(func() {
			if val() == 0 {
				setVal(1)
			}
		}, val())

		return testBox()
	})

	root.Render(comp())
	if renderCount != 2 {
		t.Errorf("expected 2 renders due to state update in layout effect, got %d", renderCount)
	}
}

func TestUseLayoutEffect_ReentrancyCap(t *testing.T) {
	root := newTestRoot(t)

	renderCount := 0
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		renderCount++
		_, setVal := kitex.UseState(0)

		kitex.UseLayoutEffectEveryRender(func() {
			setVal(renderCount) // Infinite loop trigger
		})

		return testBox()
	})

	root.Render(comp())
	// Unmount to clear global activeRoots state and prevent dirty-component
	// pollution from leaking into subsequent benchmarks.

	// Initial render + 10 re-renders = 11 total renders (cap at 10 iterations)
	if renderCount != 11 {
		t.Errorf("expected renderCount to be capped at 11, got %d", renderCount)
	}
}

func TestDestroy_RunsAllCleanups(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

	cleanup1Called := false
	cleanup2Called := false

	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() { cleanup1Called = true }
		})

		kitex.UseLayoutEffectCleanup(func() func() {
			return func() { cleanup2Called = true }
		})

		return testBox()
	})

	root.Render(comp())
	scheduler.Flush()

	root.Render(nil) // Destroy/unmount

	if !cleanup1Called {
		t.Error("expected UseEffectCleanup cleanup to run")
	}
	if !cleanup2Called {
		t.Error("expected UseLayoutEffectCleanup cleanup to run")
	}
}

func TestDestroy_RecursiveChildren(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

	childCleanupCalled := false
	childComp := kitex.FC("ChildComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() { childCleanupCalled = true }
		})
		return testBox()
	})

	parentComp := kitex.FC("ParentComp", func(_ kitex.NoProps) kitex.Node {
		return testBox(childComp())
	})

	root.Render(parentComp())
	scheduler.Flush()

	root.Render(nil) // Destroy/unmount

	if !childCleanupCalled {
		t.Error("expected nested child component cleanup to run on unmount")
	}
}

func TestFlushBeforeRender_Guarantee(t *testing.T) {
	root := newTestRoot(t)
	root.host.loop = new(kitextest.Scheduler)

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

		return testBox()
	})

	root.Render(comp())
	// Do NOT call scheduler.Flush().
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
	root := newTestRoot(b)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

	comp := kitex.FC("BenchComp", func(_ kitex.NoProps) kitex.Node {
		// Queue up 100 effects
		for range 100 {
			kitex.UseEffectEveryRender(func() {})
		}
		return testBox()
	})

	for b.Loop() {
		root.Render(comp())
		scheduler.Flush()
	}
}

func BenchmarkDestroy(b *testing.B) {
	host := new(kitextest.MemoryHost)
	scheduler := host

	var buildTree func(depth int) kitex.Node
	buildTree = func(depth int) kitex.Node {
		if depth <= 0 {
			return testBox()
		}
		c := kitex.FC("Child", func(_ kitex.NoProps) kitex.Node {
			kitex.UseEffectCleanup(func() func() {
				return func() {}
			})
			return testBox(buildTree(depth - 1))
		})
		return c()
	}

	for b.Loop() {
		root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
		root.Render(buildTree(5))
		host.Flush()
		scheduler.Flush()
		root.Render(nil) // Destroy
		host.Flush()
	}
}

func BenchmarkLayoutEffectReRender(b *testing.B) {
	root := newTestRoot(b)

	comp := kitex.FC("BenchComp", func(_ kitex.NoProps) kitex.Node {
		val, setVal := kitex.UseState(0)
		kitex.UseLayoutEffect(func() {
			if val() == 0 {
				setVal(1)
			}
		}, val())
		return testBox()
	})

	for b.Loop() {
		root.Render(comp())
		root.Render(nil) // cleanup
	}
}

func TestUseState_UnmountedComponentNoop(t *testing.T) {
	root := newTestRoot(t)

	var setState func(int)
	var getState func() int
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		get, set := kitex.UseState(10)
		setState = set
		getState = get
		return testBox()
	})

	root.Render(comp())

	if getState() != 10 {
		t.Errorf("expected 10, got %d", getState())
	}

	root.Render(nil) // Unmount/destroy component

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
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

	var called atomic.Bool
	TimeoutApp := kitex.FC("TimeoutApp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseTimeout(func() {
			called.Store(true)
		}, 10*time.Millisecond)

		return testBox(kitex.Text("Timeout app"))
	})

	root.Render(TimeoutApp())
	scheduler.Flush()

	// Poll with a generous deadline so coarse timers (e.g., Windows CI) never flake.
	deadline := time.Now().Add(2 * time.Second)
	for !called.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		scheduler.Flush()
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

		return testBox(kitex.Text("Timeout app 2"))
	})

	root.Render(TimeoutApp2())
	scheduler.Flush()

	// Immediately unmount to trigger cleanup
	root.Render(nil)
	scheduler.Flush()

	// Wait past the timeout duration and verify no macrotask fires
	time.Sleep(50 * time.Millisecond)
	scheduler.Flush()

	if called2.Load() {
		t.Error("expected UseTimeout callback NOT to be executed after unmount")
	}
}

func TestUseInterval(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

	var ticks atomic.Int32
	IntervalApp := kitex.FC("IntervalApp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseInterval(func() {
			ticks.Add(1)
		}, 10*time.Millisecond)

		return testBox(kitex.Text("Interval app"))
	})

	root.Render(IntervalApp())
	scheduler.Flush()

	// Poll until at least 2 ticks arrive so coarse OS timers never flake.
	deadline := time.Now().Add(2 * time.Second)
	for ticks.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		scheduler.Flush()
	}

	currentTicks := ticks.Load()
	if currentTicks < 2 {
		t.Errorf("expected at least 2 ticks, got %d", currentTicks)
	}

	// Unmount to stop interval
	root.Render(nil)
	scheduler.Flush()

	// Wait more time
	time.Sleep(40 * time.Millisecond)
	scheduler.Flush()

	if ticks.Load() != currentTicks {
		t.Errorf("ticks continued after unmount: was %d, now %d", currentTicks, ticks.Load())
	}
}

type intervalProps struct {
	Interval time.Duration
	Handler  string
}

type intervalStep struct {
	props intervalProps
	wait  time.Duration
	want  map[string]int32
}

// TestUseIntervalPausesAndCallsTheLatestHandler runs on synctest's fake
// clock: each wait advances virtual time without sleeping for real.
func TestUseIntervalPausesAndCallsTheLatestHandler(t *testing.T) {
	ms := time.Millisecond
	for _, tc := range []struct {
		name  string
		steps []intervalStep
	}{
		{"zero never ticks", []intervalStep{
			{intervalProps{0, "a"}, 50 * ms, map[string]int32{"a": 0}},
		}},
		{"negative never ticks", []intervalStep{
			{intervalProps{-ms, "a"}, 50 * ms, map[string]int32{"a": 0}},
		}},
		{"pause then resume", []intervalStep{
			{intervalProps{10 * ms, "a"}, 25 * ms, map[string]int32{"a": 2}},
			{intervalProps{0, "a"}, 50 * ms, map[string]int32{"a": 2}},
			{intervalProps{10 * ms, "a"}, 25 * ms, map[string]int32{"a": 4}},
		}},
		{"new handler keeps the timer", []intervalStep{
			{intervalProps{10 * ms, "a"}, 15 * ms, map[string]int32{"a": 1, "b": 0}},
			{intervalProps{10 * ms, "b"}, 8 * ms, map[string]int32{"a": 1, "b": 1}},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				runIntervalSteps(t, tc.steps)
			})
		})
	}
}

func runIntervalSteps(t *testing.T, steps []intervalStep) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler
	counts := map[string]*atomic.Int32{"a": new(atomic.Int32), "b": new(atomic.Int32)}
	app := kitex.FC("IntervalApp", func(p intervalProps) kitex.Node {
		kitex.UseInterval(func() {
			counts[p.Handler].Add(1)
		}, p.Interval)
		return testBox()
	})
	for i, s := range steps {
		root.Render(app.Props(s.props))
		scheduler.Flush()
		time.Sleep(s.wait)
		synctest.Wait()
		for name, want := range s.want {
			if got := counts[name].Load(); got != want {
				t.Errorf("step %d: handler %s ran %d times, want %d", i, name, got, want)
			}
		}
	}
	root.Render(nil)
	scheduler.Flush()
}

func TestUseAsyncEffect(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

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
		return testBox()
	})

	// Mount with Dep=1
	root.Render(comp.Props(struct{ Dep int }{Dep: 1}))
	scheduler.Flush()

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
	root.Render(comp.Props(struct{ Dep int }{Dep: 1}))
	scheduler.Flush()

	mu.Lock()
	countSameDep := len(runs)
	mu.Unlock()
	if countSameDep != 1 {
		t.Fatalf("expected 1 run when dep is unchanged, got %d", countSameDep)
	}

	// Re-render with Dep=2: cancels run1 and starts run2
	root.Render(comp.Props(struct{ Dep int }{Dep: 2}))
	scheduler.Flush()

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
	root.Render(nil)
	scheduler.Flush()

	select {
	case <-run2.cancelled:
	case <-time.After(time.Second):
		t.Fatal("expected run2 ctx to be cancelled on unmount")
	}
}

func TestUseAsyncEffect_NilEffect(t *testing.T) {
	root := newTestRoot(t)
	scheduler := new(kitextest.Scheduler)
	root.host.loop = scheduler

	comp := kitex.FC("NilAsyncComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseAsyncEffect(nil)
		return testBox()
	})

	root.Render(comp())
	scheduler.Flush()
	root.Render(nil)
	scheduler.Flush()
}

func TestStateSetter_DirectAndFunctionalUpdate(t *testing.T) {
	root := newTestRoot(t)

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

	root.Render(comp())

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
	root := newTestRoot(t)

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

	root.Render(comp())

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

	if got := getCount(); got != workers {
		t.Fatalf("StateSetter.Update concurrent count = %d, want %d", got, workers)
	}
}

func TestStateSetter_NilSafety(t *testing.T) {
	var nilSetter kitex.StateSetter[int]
	// Calling Update on nil StateSetter must be a safe no-op.
	nilSetter.Update(func(n int) int { return n + 1 })

	root := newTestRoot(t)

	var (
		getVal func() int
		setVal kitex.StateSetter[int]
	)
	comp := kitex.FC("NilUpdateComp", func(_ kitex.NoProps) kitex.Node {
		g, s := kitex.UseState(7)
		getVal = g
		setVal = s
		return testBox()
	})

	root.Render(comp())

	// Calling set.Update(nil) must be a safe no-op.
	setVal.Update(nil)
	if got := getVal(); got != 7 {
		t.Fatalf("after Update(nil), value = %d, want 7", got)
	}
}

func TestStateSetter_AssignabilityAndStableIdentity(t *testing.T) {
	root := newTestRoot(t)

	var (
		setters  []kitex.StateSetter[string]
		handlers []func(string)
	)

	comp := kitex.FC("AssignComp", func(props struct{ Step int }) kitex.Node {
		query, setQuery := kitex.UseState("")
		setters = append(setters, setQuery)

		// Verify direct assignability to func(string) without casts.
		var fn func(string) = setQuery
		handlers = append(handlers, fn)

		return kitex.Text(query())
	})

	root.Render(comp.Props(struct{ Step int }{Step: 1}))
	root.Render(comp.Props(struct{ Step int }{Step: 2}))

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

func TestUseStateFuncBoundary(t *testing.T) {
	for _, tc := range []struct {
		name string
		init func() int
		want string
	}{{"nil", nil, "UseStateFunc requires a non-nil initializer"}, {"panic", func() int { panic("not ready") }, "not ready"}} {
		t.Run(tc.name, func(t *testing.T) {
			root := kitextest.NewImmediateRoot()
			defer root.Unmount()
			var failed func(int) (any, bool)
			app := kitex.FC("Lazy", func(kitex.NoProps) kitex.Node {
				failed = kitex.InspectHookReader()
				get, _ := kitex.UseStateFunc(tc.init)
				return kitex.Textf("%d", get())
			})
			var caught any
			root.Render(kitex.ErrorBoundary(kitex.ErrorBoundaryProps{Fallback: func(err any, _ func()) kitex.Node { caught = err; return kitex.Text("fallback") }}, app()))
			if caught != tc.want {
				t.Fatalf("boundary caught %v", caught)
			}
			if _, ok := failed(0); ok {
				t.Fatal("failed initializer published state")
			}
		})
	}
}

func BenchmarkDepsChange(b *testing.B) {
	dep1 := []any{1, "test", true}
	dep2 := []any{2, "test", true}

	for b.Loop() {
		_ = kitex.InspectDepsEqual(dep1, dep2)
	}
}

func BenchmarkNoDepsChange(b *testing.B) {
	dep1 := []any{1, "test", true}

	for b.Loop() {
		_ = kitex.InspectDepsEqual(dep1, dep1)
	}
}

func TestStateSetter_UnmountCleanup(t *testing.T) {
	root := kitextest.NewImmediateRoot()

	var (
		getVal func() int
		setVal kitex.StateSetter[int]
	)

	comp := kitex.FC("CleanupComp", func(_ kitex.NoProps) kitex.Node {
		g, s := kitex.UseState(5)
		getVal = g
		setVal = s
		return kitex.Textf("%d", g())
	})

	root.Render(comp())

	key := *(*uintptr)(unsafe.Pointer(&setVal))
	if _, ok := kitex.InspectSetters.Load(key); !ok {
		t.Fatalf("expected setterRegistry to contain mounted setter key %#x", key)
	}

	// Unmount triggers ComponentNode.Destroy(), which must clean up setterRegistry.
	root.Unmount()

	if _, ok := kitex.InspectSetters.Load(key); ok {
		t.Fatalf("expected setterRegistry to remove key %#x after ComponentNode.Destroy()", key)
	}

	// Subsequent calls after unmount must be safe no-ops.
	setVal(99)
	setVal.Update(func(n int) int { return n + 1 })
	if got := getVal(); got != 5 {
		t.Fatalf("expected unmounted state to remain 5, got %d", got)
	}
}

type depTestEquatable struct {
	id   int
	note string
}

func (d depTestEquatable) Equal(other any) bool {
	o, ok := other.(depTestEquatable)
	return ok && d.id == o.id
}

type depTestPtrEquatable struct {
	id int
}

func (d *depTestPtrEquatable) Equal(other any) bool {
	o, ok := other.(*depTestPtrEquatable)
	if !ok {
		return false
	}
	if d == nil || o == nil {
		return d == o
	}
	return d.id == o.id
}

func TestDepsEqual_PointerIdentityAndConcurrency(t *testing.T) {
	type guarded struct {
		mu    sync.Mutex
		value int
	}

	a := &guarded{value: 1}
	b := &guarded{value: 1}

	if !kitex.InspectDepsEqual([]any{a}, []any{a}) {
		t.Fatal("same pointer should compare equal")
	}
	if kitex.InspectDepsEqual([]any{a}, []any{b}) {
		t.Fatal("distinct pointers with equal field values must not compare equal")
	}

	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := 0; ; i++ {
			select {
			case <-done:
				return
			default:
			}
			a.mu.Lock()
			a.value = i
			a.mu.Unlock()
		}
	})

	type nonComparableWithPtr struct {
		tags []string
		ref  *guarded
	}

	for range 200 {
		if kitex.InspectDepsEqual([]any{a}, []any{b}) {
			t.Fatal("distinct guarded pointers must remain unequal")
		}
		if kitex.InspectDepsEqual([]any{[]*guarded{a}}, []any{[]*guarded{b}}) {
			t.Fatal("slices containing distinct guarded pointers must remain unequal")
		}
		if kitex.InspectDepsEqual(
			[]any{nonComparableWithPtr{tags: []string{"x"}, ref: a}},
			[]any{nonComparableWithPtr{tags: []string{"x"}, ref: b}},
		) {
			t.Fatal("non-comparable structs containing distinct guarded pointers must remain unequal")
		}
	}

	close(done)
	wg.Wait()
}

func TestDepsEqual_ValueAndSpecialTypes(t *testing.T) {
	var nilPtr *int
	fn1 := func() {}
	fn2 := func() {}

	s1 := equalValue{}.withValue(10)
	s2 := equalValue{}.withValue(10)
	s3 := equalValue{}.withValue(20)

	pEq1 := &depTestPtrEquatable{id: 7}
	pEq2 := &depTestPtrEquatable{id: 7}
	var nilPEq *depTestPtrEquatable

	valEqPtr1 := &depTestEquatable{id: 1, note: "a"}
	valEqPtr2 := &depTestEquatable{id: 1, note: "a"}
	type valEqPtrWrap struct{ Ptr *depTestEquatable }

	tests := []struct {
		name string
		a, b []any
		want bool
	}{
		{"nil_vs_empty", nil, []any{}, true},
		{"different_len", []any{1}, []any{1, 2}, false},
		{"nil_vs_nil_elem", []any{nil}, []any{nil}, true},
		{"nil_vs_typed_nil", []any{nil}, []any{nilPtr}, false},
		{"typed_nil_equal", []any{nilPtr}, []any{nilPtr}, true},
		{"different_types", []any{int(1)}, []any{int64(1)}, false},
		{"slices_equal", []any{[]int{1, 2}}, []any{[]int{1, 2}}, true},
		{"slices_diff", []any{[]int{1, 2}}, []any{[]int{1, 3}}, false},
		{"maps_equal", []any{map[string]int{"a": 1}}, []any{map[string]int{"a": 1}}, true},
		{"maps_diff", []any{map[string]int{"a": 1}}, []any{map[string]int{"a": 2}}, false},
		{"style_equal", []any{s1}, []any{s2}, true},
		{"style_diff", []any{s1}, []any{s3}, false},
		{"equatable_value_equal", []any{depTestEquatable{id: 1, note: "a"}}, []any{depTestEquatable{id: 1, note: "b"}}, true},
		{"equatable_value_diff", []any{depTestEquatable{id: 1}}, []any{depTestEquatable{id: 2}}, false},
		{"equatable_value_ptr_same", []any{valEqPtr1}, []any{valEqPtr1}, true},
		{"equatable_value_ptr_diff", []any{valEqPtr1}, []any{valEqPtr2}, false},
		{"equatable_value_ptr_slice_same", []any{[]*depTestEquatable{valEqPtr1}}, []any{[]*depTestEquatable{valEqPtr1}}, true},
		{"equatable_value_ptr_slice_diff", []any{[]*depTestEquatable{valEqPtr1}}, []any{[]*depTestEquatable{valEqPtr2}}, false},
		{"equatable_value_ptr_struct_same", []any{valEqPtrWrap{Ptr: valEqPtr1}}, []any{valEqPtrWrap{Ptr: valEqPtr1}}, true},
		{"equatable_value_ptr_struct_diff", []any{valEqPtrWrap{Ptr: valEqPtr1}}, []any{valEqPtrWrap{Ptr: valEqPtr2}}, false},
		{"equatable_ptr_equal", []any{pEq1}, []any{pEq2}, true},
		{"equatable_ptr_nil_vs_nonnil", []any{nilPEq}, []any{pEq1}, false},
		{"equatable_ptr_nil_vs_nil", []any{nilPEq}, []any{nilPEq}, true},
		{"funcs_non_nil_unequal", []any{fn1}, []any{fn2}, false},
		{"funcs_nil_equal", []any{(func())(nil)}, []any{(func())(nil)}, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := kitex.InspectDepsEqual(tc.a, tc.b); got != tc.want {
				t.Fatalf("kitex.InspectDepsEqual(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func BenchmarkUseState_Set(b *testing.B) {
	var setVal kitex.StateSetter[int]
	comp := kitex.FC("BenchSetComp", func(_ kitex.NoProps) kitex.Node {
		_, s := kitex.UseState(0)
		setVal = s
		return testBox()
	})

	kitextest.Render(b, comp())

	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		setVal(i)
	}
}

func BenchmarkUseState_Update(b *testing.B) {
	var setVal kitex.StateSetter[int]
	comp := kitex.FC("BenchUpdateComp", func(_ kitex.NoProps) kitex.Node {
		_, s := kitex.UseState(0)
		setVal = s
		return testBox()
	})

	kitextest.Render(b, comp())

	inc := func(n int) int { return n + 1 }

	b.ReportAllocs()
	for b.Loop() {
		setVal.Update(inc)
	}
}

func TestUseStateFuncOutsideRender(t *testing.T) {
	defer func() {
		if got := recover(); got != "UseStateFunc must be called inside a functional component render phase" {
			t.Errorf("unexpected panic: %v", got)
		}
	}()
	kitex.UseStateFunc[int](nil)
}

func TestUseMemoCallsFactoryOnFirstRender(t *testing.T) {
	host := new(kitextest.MemoryHost)
	callCount := 0

	myComp := kitex.FC("MemoComp", func(props kitex.NoProps) kitex.Node {
		val := kitex.UseMemo(func() int {
			callCount++
			return 42
		})
		_ = val
		return testBox()
	})

	node := myComp()
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node)

	if callCount != 1 {
		t.Errorf("expected factory to be called once on first render, got %d", callCount)
	}
}

// TestUseMemoReturnsCachedValueWhenDepsUnchanged verifies factory is NOT called again
// when deps are the same between renders.
func TestUseMemoReturnsCachedValueWhenDepsUnchanged(t *testing.T) {
	host := new(kitextest.MemoryHost)
	callCount := 0
	var lastVal int

	type P struct{ Dep int }

	myComp := kitex.FC("MemoComp", func(props P) kitex.Node {
		val := kitex.UseMemo(func() int {
			callCount++
			return props.Dep * 10
		}, props.Dep)
		lastVal = val
		return testBox()
	})

	// Initial render: dep=5
	node1 := myComp.Props(P{Dep: 5})
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node1)
	if callCount != 1 || lastVal != 50 {
		t.Fatalf("initial render: callCount=%d lastVal=%d, want 1 / 50", callCount, lastVal)
	}

	// Re-render with same dep → factory should NOT be called.
	node2 := myComp.Props(P{Dep: 5})
	renderAndFlush(root, host, node2)
	if callCount != 1 {
		t.Errorf("same deps: factory should not be called again, got callCount=%d", callCount)
	}
	if lastVal != 50 {
		t.Errorf("expected cached value 50, got %d", lastVal)
	}

	// Re-render with changed dep → factory MUST be called.
	node3 := myComp.Props(P{Dep: 7})
	renderAndFlush(root, host, node3)
	if callCount != 2 {
		t.Errorf("changed deps: factory should be called, got callCount=%d", callCount)
	}
	if lastVal != 70 {
		t.Errorf("expected new value 70, got %d", lastVal)
	}
}

// TestUseMemoMultipleDeps verifies that all deps are checked; changing any one triggers re-eval.
func TestUseMemoMultipleDeps(t *testing.T) {
	host := new(kitextest.MemoryHost)
	callCount := 0

	type P struct {
		A int
		B string
	}

	myComp := kitex.FC("MultiDep", func(props P) kitex.Node {
		_ = kitex.UseMemo(func() string {
			callCount++
			return "computed"
		}, props.A, props.B)
		return testBox()
	})

	node1 := myComp.Props(P{A: 1, B: "x"})
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node1)
	if callCount != 1 {
		t.Fatalf("initial: callCount=%d, want 1", callCount)
	}

	// Same deps → no re-eval.
	node2 := myComp.Props(P{A: 1, B: "x"})
	renderAndFlush(root, host, node2)
	if callCount != 1 {
		t.Errorf("same deps: callCount=%d, want 1", callCount)
	}

	// Changing B only → re-eval.
	node3 := myComp.Props(P{A: 1, B: "y"})
	renderAndFlush(root, host, node3)
	if callCount != 2 {
		t.Errorf("changed B: callCount=%d, want 2", callCount)
	}
}

// TestUseMemoEmptyDeps verifies that an empty dep slice never re-triggers the factory
// (equivalent to "run once" semantics).
func TestUseMemoEmptyDeps(t *testing.T) {
	host := new(kitextest.MemoryHost)
	callCount := 0

	myComp := kitex.FC("EmptyDeps", func(props kitex.NoProps) kitex.Node {
		_ = kitex.UseMemo(func() int {
			callCount++
			return 99
		})
		return testBox()
	})

	node1 := myComp()
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node1)
	if callCount != 1 {
		t.Fatalf("initial: callCount=%d, want 1", callCount)
	}

	node2 := myComp()
	renderAndFlush(root, host, node2)
	node3 := myComp()
	renderAndFlush(root, host, node3)
	if callCount != 1 {
		t.Errorf("empty deps: factory should run only once, got callCount=%d", callCount)
	}
}

// TestUseMemoOutsideRenderPanics verifies that UseMemo panics when called outside a render cycle.
func TestUseMemoOutsideRenderPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("expected UseMemo to panic when called outside a component render phase")
		}
	}()
	kitex.UseMemo(func() int { return 0 })
}

func TestUseMemoNilVsEmptyDeps(t *testing.T) {
	// nil and []any{} have different lengths (0 == 0), so they are equal by kitex.InspectDepsEqual.
	if !kitex.InspectDepsEqual(nil, []any{}) {
		t.Errorf("nil and empty slice should be equal by kitex.InspectDepsEqual (both length 0)")
	}
}

func BenchmarkUseMemoHitRate(b *testing.B) {
	host := new(kitextest.MemoryHost)

	myComp := kitex.FC("UseMemoComp", func(props kitex.NoProps) kitex.Node {
		_ = kitex.UseMemo(func() []int {
			// Simulated "expensive" computation.
			out := make([]int, 100)
			for i := range out {
				out[i] = i * i
			}
			return out
		}, "stable-key")
		return testBox()
	})

	node1 := myComp()
	root := kitex.CreateRoot(host, new(kitextest.MemoryNode))
	defer root.Unmount()
	renderAndFlush(root, host, node1)

	for b.Loop() {
		node2 := myComp()
		renderAndFlush(root, host, node2)
	}
}
