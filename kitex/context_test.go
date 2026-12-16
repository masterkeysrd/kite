package kitex_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

type contextData struct {
	Items    []string
	Counts   map[string]int
	Callback func() int
}

func contextConstant() int { return 1 }

type contextRevision struct {
	ID     int
	Detail []string
}

var _ kitex.EquatableProps = contextRevision{}

func (r contextRevision) Equal(other any) bool {
	v, ok := other.(contextRevision)
	return ok && r.ID == v.ID
}

func TestContextCompositeUpdates(t *testing.T) {
	ctx := kitex.CreateContext[any](nil)
	root := newTestRoot(t)

	var seen any
	renders := 0
	consumer := kitex.FC("CompositeConsumer", func(kitex.NoProps) kitex.Node {
		renders++
		seen = kitex.UseContext(ctx)
		return testBox(kitex.Text("a"), kitex.Text("b"), kitex.Text("c"), kitex.Text("d"), kitex.Text("e"))
	})
	render := func(value any, want int) {
		t.Helper()
		root.Render(ctx.Provider(value, consumer()))
		if renders != want {
			t.Fatalf("%T: got %d consumer renders, want %d", value, renders, want)
		}
	}
	data := contextData{[]string{"a"}, map[string]int{"a": 1}, contextConstant}
	render(data, 1)
	data.Items = []string{"a"}
	data.Counts = map[string]int{"a": 1}
	render(data, 1)
	data.Items = []string{"b"}
	render(data, 2)
	data.Counts = map[string]int{"a": 2}
	render(data, 3)
	callback := func(n int) func() int { return func() int { return n } }
	data.Callback = callback(2)
	render(data, 4)
	render(data, 4)
	data.Callback = callback(3)
	render(data, 5)
	if got := seen.(contextData); got.Items[0] != "b" || got.Counts["a"] != 2 || got.Callback() != 3 {
		t.Fatal("consumer received stale context")
	}
	payload, err := json.Marshal(kitex.BuildDevToolsSnapshot(nil))
	if err != nil || !bytes.Contains(payload, []byte(`"Callback":"ƒ () {}"`)) {
		t.Fatalf("missing sanitized callback in snapshot: %v", err)
	}
	type private struct{ items []string }
	render(private{[]string{"old"}}, 6)
	render(private{[]string{"new"}}, 7)
	render(contextRevision{1, nil}, 8)
	render(contextRevision{1, []string{"ignored"}}, 8)
	render(contextRevision{2, nil}, 9)
}

func TestContextPointerIdentity(t *testing.T) {
	type handle struct {
		mu       sync.Mutex
		state    int
		callback func()
	}
	first := &handle{state: 1, callback: func() {}}
	second := &handle{state: 2, callback: first.callback}
	ctx := kitex.CreateContext[any](nil)
	root := newTestRoot(t)

	var seen any
	renders := 0
	consumer := kitex.FC("HandleConsumer", func(kitex.NoProps) kitex.Node {
		renders++
		seen = kitex.UseContext(ctx)
		return testBox(kitex.Text("a"), kitex.Text("b"), kitex.Text("c"), kitex.Text("d"), kitex.Text("e"))
	})
	root.Render(ctx.Provider(first, consumer()))
	first.mu.Lock()
	first.state = 3
	first.mu.Unlock()
	root.Render(ctx.Provider(first, consumer()))
	if renders != 1 || seen != first {
		t.Fatalf("same handle: got %d renders, want 1 with first handle", renders)
	}
	root.Render(ctx.Provider(second, consumer()))
	if renders != 2 || seen != second {
		t.Fatalf("changed handle: got %d renders, want 2 with second handle", renders)
	}
}

func TestContextUseCallback(t *testing.T) {
	ctx := kitex.CreateContext[func() int](nil)
	root := newTestRoot(t)

	var seen []int
	consumer := kitex.FC("CallbackConsumer", func(kitex.NoProps) kitex.Node {
		seen = append(seen, kitex.UseContext(ctx)())
		return testBox(kitex.Text("a"), kitex.Text("b"), kitex.Text("c"), kitex.Text("d"), kitex.Text("e"))
	})
	type props struct{ Value, Tick int }
	app := kitex.FC("CallbackProvider", func(p props) kitex.Node {
		return ctx.Provider(kitex.UseCallback(func() int { return p.Value }, p.Value), consumer())
	})
	for _, p := range []props{{1, 0}, {1, 1}, {2, 2}} {
		root.Render(app.Props(p))
	}
	if len(seen) != 2 || seen[0] != 1 || seen[1] != 2 {
		t.Fatalf("consumer rendered with %v", seen)
	}
}

func TestCreateContext_DefaultValue(t *testing.T) {
	root := newTestRoot(t)

	themeCtx := kitex.CreateContext("light")

	var themeVal string
	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		themeVal = kitex.UseContext(themeCtx)
		return kitex.Text(themeVal)
	})

	root.Render(Consumer())
	if themeVal != "light" {
		t.Errorf("expected default value 'light', got %s", themeVal)
	}
}

func TestProvider_ProvidesValue(t *testing.T) {
	root := newTestRoot(t)

	themeCtx := kitex.CreateContext("light")

	var themeVal string
	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		themeVal = kitex.UseContext(themeCtx)
		return kitex.Text(themeVal)
	})

	app := themeCtx.Provider("dark", Consumer())
	root.Render(app)

	if themeVal != "dark" {
		t.Errorf("expected provided value 'dark', got %s", themeVal)
	}
}

func TestProvider_NestedProviders(t *testing.T) {
	root := newTestRoot(t)

	themeCtx := kitex.CreateContext("light")

	var innerTheme, outerTheme string
	InnerConsumer := kitex.FC("InnerConsumer", func(_ kitex.NoProps) kitex.Node {
		innerTheme = kitex.UseContext(themeCtx)
		return kitex.Text(innerTheme)
	})
	OuterConsumer := kitex.FC("OuterConsumer", func(_ kitex.NoProps) kitex.Node {
		outerTheme = kitex.UseContext(themeCtx)
		return testBox(kitex.Text(outerTheme),
			themeCtx.Provider("blue", InnerConsumer()),
		)
	})

	app := themeCtx.Provider("dark", OuterConsumer())
	root.Render(app)

	if outerTheme != "dark" {
		t.Errorf("expected outer theme 'dark', got %s", outerTheme)
	}
	if innerTheme != "blue" {
		t.Errorf("expected inner theme 'blue', got %s", innerTheme)
	}
}

func TestProvider_ValueChange_TriggersConsumerReRender(t *testing.T) {
	root := newTestRoot(t)

	themeCtx := kitex.CreateContext("light")

	var themeVal string
	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		themeVal = kitex.UseContext(themeCtx)
		return kitex.Text(themeVal)
	})

	var setProviderValue func(string)
	ProviderWrapper := kitex.FC("ProviderWrapper", func(_ kitex.NoProps) kitex.Node {
		val, setVal := kitex.UseState("dark")
		setProviderValue = setVal
		return themeCtx.Provider(val(), Consumer())
	})

	root.Render(ProviderWrapper())
	if themeVal != "dark" {
		t.Errorf("expected initial theme 'dark', got %s", themeVal)
	}

	setProviderValue("blue")
	if themeVal != "blue" {
		t.Errorf("expected updated theme 'blue', got %s", themeVal)
	}
}

func TestProvider_ValueChange_BypassesMemoization(t *testing.T) {
	root := newTestRoot(t)

	themeCtx := kitex.CreateContext("light")

	var themeVal string
	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		themeVal = kitex.UseContext(themeCtx)
		return kitex.Text(themeVal)
	})

	Wrapper := kitex.FC("Wrapper", func(_ kitex.NoProps) kitex.Node {
		// Render >= 5 nodes to trigger c.MemoEnabled() = true
		return testBox(testBox(testBox(testBox(testBox(Consumer())))))
	})

	var setProviderValue func(string)
	ProviderWrapper := kitex.FC("ProviderWrapper", func(_ kitex.NoProps) kitex.Node {
		val, setVal := kitex.UseState("dark")
		setProviderValue = setVal
		return themeCtx.Provider(val(), Wrapper())
	})

	root.Render(ProviderWrapper())
	if themeVal != "dark" {
		t.Errorf("expected initial theme 'dark', got %s", themeVal)
	}

	setProviderValue("blue")
	if themeVal != "blue" {
		t.Errorf("expected updated theme 'blue', got %s", themeVal)
	}
}

func TestProvider_Deduplication(t *testing.T) {
	root := newTestRoot(t)

	themeCtx := kitex.CreateContext("light")

	renderCount := 0
	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		renderCount++
		_ = kitex.UseContext(themeCtx)
		return kitex.Text("Consumer")
	})

	var setProviderValue func(string)
	ProviderWrapper := kitex.FC("ProviderWrapper", func(_ kitex.NoProps) kitex.Node {
		val, setVal := kitex.UseState("dark")
		setProviderValue = setVal
		return themeCtx.Provider(val(), Consumer())
	})

	root.Render(ProviderWrapper())
	renderCountBefore := renderCount

	setProviderValue("blue")
	// The Consumer should render exactly once more (no double rendering from dirty state queue)
	if renderCount-renderCountBefore != 1 {
		t.Errorf("expected exactly 1 additional render, got %d", renderCount-renderCountBefore)
	}
}

func TestProvider_MultipleConsumers(t *testing.T) {
	root := newTestRoot(t)

	themeCtx := kitex.CreateContext("light")

	var val1, val2 string
	Consumer1 := kitex.FC("Consumer1", func(_ kitex.NoProps) kitex.Node {
		val1 = kitex.UseContext(themeCtx)
		return kitex.Text(val1)
	})
	Consumer2 := kitex.FC("Consumer2", func(_ kitex.NoProps) kitex.Node {
		val2 = kitex.UseContext(themeCtx)
		return kitex.Text(val2)
	})

	var setProviderValue func(string)
	ProviderWrapper := kitex.FC("ProviderWrapper", func(_ kitex.NoProps) kitex.Node {
		val, setVal := kitex.UseState("dark")
		setProviderValue = setVal
		return themeCtx.Provider(val(), testBox(Consumer1(),
			Consumer2(),
		))
	})

	root.Render(ProviderWrapper())
	if val1 != "dark" || val2 != "dark" {
		t.Errorf("expected both to be 'dark', got %s and %s", val1, val2)
	}

	setProviderValue("blue")
	if val1 != "blue" || val2 != "blue" {
		t.Errorf("expected both to be updated to 'blue', got %s and %s", val1, val2)
	}
}

func TestProvider_Unmount_Unsubscribes(t *testing.T) {
	root := newTestRoot(t)

	themeCtx := kitex.CreateContext("light")

	var themeVal string
	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		themeVal = kitex.UseContext(themeCtx)
		return kitex.Text(themeVal)
	})

	var setShowConsumer func(bool)
	var setProviderValue func(string)
	ProviderWrapper := kitex.FC("ProviderWrapper", func(_ kitex.NoProps) kitex.Node {
		val, setVal := kitex.UseState("dark")
		setProviderValue = setVal
		show, setShow := kitex.UseState(true)
		setShowConsumer = setShow

		if show() {
			return themeCtx.Provider(val(), Consumer())
		}
		return themeCtx.Provider(val(), testBox(kitex.Text("Empty")))
	})

	root.Render(ProviderWrapper())
	if themeVal != "dark" {
		t.Errorf("expected initial value 'dark', got %s", themeVal)
	}
	// Unmount consumer
	setShowConsumer(false)
	// Change value after unmount
	setProviderValue("blue")

	// The themeVal should NOT be updated to "blue" because Consumer was unmounted
	if themeVal != "dark" {
		t.Errorf("expected themeVal to remain 'dark', got %s", themeVal)
	}
}

func TestUseContext_StableAcrossReRenders(t *testing.T) {
	root := newTestRoot(t)

	themeCtx := kitex.CreateContext("light")

	renderCount := 0
	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		renderCount++
		val := kitex.UseContext(themeCtx)
		return kitex.Text(val)
	})

	var triggerUpdate func()
	ProviderWrapper := kitex.FC("ProviderWrapper", func(_ kitex.NoProps) kitex.Node {
		_, setDummy := kitex.UseState(0)
		triggerUpdate = func() { setDummy(1) }
		return themeCtx.Provider("dark", Consumer())
	})

	root.Render(ProviderWrapper())
	// Trigger re-render of Consumer directly via parent re-render (without provider value change).
	// On subsequent renders, UseContext should read from stored reference.
	triggerUpdate()

	if renderCount != 2 {
		t.Errorf("expected 2 renders, got %d", renderCount)
	}
}

func TestProvider_DifferentContextTypes(t *testing.T) {
	root := newTestRoot(t)

	themeCtx := kitex.CreateContext("light")
	countCtx := kitex.CreateContext(100)

	var themeVal string
	var countVal int
	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		themeVal = kitex.UseContext(themeCtx)
		countVal = kitex.UseContext(countCtx)
		return kitex.Text(fmt.Sprintf("%s-%d", themeVal, countVal))
	})

	app := themeCtx.Provider("dark",
		countCtx.Provider(200,
			Consumer(),
		),
	)
	root.Render(app)

	if themeVal != "dark" {
		t.Errorf("expected theme 'dark', got %s", themeVal)
	}
	if countVal != 200 {
		t.Errorf("expected count 200, got %d", countVal)
	}
}

// BenchmarkContextRead measures repeated reads from an ancestor provider.
func BenchmarkContextRead(b *testing.B) {
	kitex.EnableDevMode = false
	root := newTestRoot(b)

	ctx := kitex.CreateContext("value")

	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		_ = kitex.UseContext(ctx)
		return kitex.Text("Consumer")
	})

	var triggerUpdate func()
	ProviderWrapper := kitex.FC("ProviderWrapper", func(_ kitex.NoProps) kitex.Node {
		_, setDummy := kitex.UseState(0)
		triggerUpdate = func() { setDummy(1) }
		return ctx.Provider("value", Consumer())
	})

	root.Render(ProviderWrapper())

	b.ResetTimer()
	for b.Loop() {
		triggerUpdate()
	}
}

// BenchmarkContextPropagation measures propagation cost when the provider value changes,
// triggering subscriber dirty propagation and component re-render.
func BenchmarkContextPropagation(b *testing.B) {
	kitex.EnableDevMode = false
	root := newTestRoot(b)

	ctx := kitex.CreateContext("value")

	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		_ = kitex.UseContext(ctx)
		return kitex.Text("Consumer")
	})

	var setProviderValue func(string)
	var state int
	ProviderWrapper := kitex.FC("ProviderWrapper", func(_ kitex.NoProps) kitex.Node {
		val, setVal := kitex.UseState("value1")
		setProviderValue = setVal
		return ctx.Provider(val(), Consumer())
	})

	root.Render(ProviderWrapper())

	for i := 0; b.Loop(); i++ {
		state = i % 2
		if state == 0 {
			setProviderValue("value1")
		} else {
			setProviderValue("value2")
		}
	}
}

func TestContextPropagation_DirtyComponentRerender(t *testing.T) {
	root := newTestRoot(t)

	themeCtx := kitex.CreateContext("light")

	var themeVal string
	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		themeVal = kitex.UseContext(themeCtx)
		return kitex.Text(themeVal)
	})

	var toggleShow func()
	MiddleComponent := kitex.FC("MiddleComponent", func(_ kitex.NoProps) kitex.Node {
		show, setShow := kitex.UseState(false)
		toggleShow = func() {
			setShow(!show())
		}
		if show() {
			return Consumer()
		}
		return kitex.Text("hidden")
	})

	app := themeCtx.Provider("dark", MiddleComponent())
	root.Render(app)

	if themeVal != "" {
		t.Errorf("expected Consumer not to be rendered yet, got themeVal=%q", themeVal)
	}

	// Trigger re-render of MiddleComponent. This will mount Consumer for the first time.
	toggleShow()

	if themeVal != "dark" {
		t.Errorf("expected Consumer to receive 'dark' context, got %q", themeVal)
	}
}

func TestContextCollectionIdentity(t *testing.T) {
	type item struct{ callback func() }
	s := []item{{func() {}}}
	m := map[int]item{0: s[0]}
	for _, tt := range []struct {
		name string
		a, b any
		want bool
	}{
		{"same slice", s, s, true},
		{"different length", s, s[:0], false},
		{"nil and empty slice", []item(nil), []item{}, false},
		{"same map", m, m, true},
		{"nil and empty map", map[int]item(nil), map[int]item{}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := kitex.InspectContextEqual(tt.a, tt.b, false); got != tt.want {
				t.Errorf("context equality = %t, want %t", got, tt.want)
			}
			if got := kitex.InspectDeepEqual(tt.a, tt.b, 1); got != tt.want {
				t.Errorf("props equality = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestContextCycle(t *testing.T) {
	type link struct {
		Next  *link
		Items []int
	}
	a, b := &link{Items: []int{1}}, &link{Items: []int{1}}
	a.Next = a
	b.Next = b
	if payload, err := json.Marshal(kitex.InspectCleanProps(a)); err != nil || !bytes.Contains(payload, []byte(`"Next":"[Circular]"`)) {
		t.Fatalf("unexpected cyclic snapshot: %s, %v", payload, err)
	}
	ctx := kitex.CreateContext[any](nil)
	old, updated := ctx.Provider(a), ctx.Provider(b)
	entry := kitex.InspectEntry(old)
	entry.Apply(old, updated)
	if entry.Value() != a {
		t.Fatal("equal cycles triggered update")
	}
	b.Items = []int{2}
	entry.Apply(old, updated)
	if entry.Value() != b {
		t.Fatal("changed cyclic value lost")
	}
}

func BenchmarkContextProviderUpdate(b *testing.B) {
	b.Run("comparable", func(b *testing.B) { benchmarkContextUpdate(b, 1, 2) })
	b.Run("composite", func(b *testing.B) {
		benchmarkContextUpdate(b, benchmarkContextData{[]string{"a"}, map[string]int{"n": 1}, benchmarkConstant}, benchmarkContextData{[]string{"a"}, map[string]int{"n": 2}, benchmarkConstant})
	})
}

func benchmarkContextUpdate[T any](b *testing.B, first, second T) {
	ctx := kitex.CreateContext(first)
	prev, next := ctx.Provider(first), ctx.Provider(second)
	entry := kitex.InspectEntry(prev)
	b.ReportAllocs()
	for b.Loop() {
		entry.Apply(prev, next)
		prev, next = next, prev
	}
}

type benchmarkContextData struct {
	items    []string
	counts   map[string]int
	callback func() int
}

func benchmarkConstant() int { return 1 }

// BenchmarkContextFlatReconcile measures 100 siblings under a single provider.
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

func TestContextAfterKeyedMove(t *testing.T) {
	ctx := kitex.CreateContext("outside")
	other := kitex.CreateContext("default")
	fallback := kitex.CreateContext("fallback")
	var change kitex.StateSetter[int]
	reader := kitex.FC("Reader", func(testProps) kitex.Node {
		state, set := kitex.UseState(0)
		change = set
		selected := ctx
		switch state() {
		case 1:
			selected = other
		case 2:
			selected = fallback
		}
		return kitex.Text(kitex.UseContext(selected))
	}).Props(testProps{Key: "reader"})
	tree := func(side string) kitex.Node {
		slot := func(name string) kitex.Node {
			return ctx.Provider(name, testBox(kitex.If(side == name, func() kitex.Node {
				return reader
			})))
		}
		return ctx.Provider("outer", testBox(slot("left"), slot("right")))
	}
	h := kitextest.Render(t, tree("left"))
	expectText(t, h, "left")
	h.Root.Render(tree("right"))
	expectText(t, h, "right")
	for _, tc := range []struct {
		state int
		want  string
	}{{1, "default"}, {2, "fallback"}, {3, "right"}} {
		if change == nil {
			t.Fatal("reader not mounted")
		}
		change(tc.state)
		expectText(t, h, tc.want)
	}
}
