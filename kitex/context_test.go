package kitex

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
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

var _ EquatableProps = contextRevision{}

func (r contextRevision) Equal(other any) bool {
	v, ok := other.(contextRevision)
	return ok && r.ID == v.ID
}

func TestContextCompositeUpdates(t *testing.T) {
	ctx := CreateContext[any](nil)
	container := dom.NewDocument().CreateElement("container", nil)
	defer Render(nil, container)
	var seen any
	renders := 0
	consumer := FC("CompositeConsumer", func(NoProps) Node {
		renders++
		seen = UseContext(ctx)
		return Box(BoxProps{}, Text("a"), Text("b"), Text("c"), Text("d"), Text("e"))
	})
	render := func(value any, want int) {
		t.Helper()
		Render(ctx.Provider(value, consumer()), container)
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
	payload, err := json.Marshal(BuildDevToolsSnapshot(nil))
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
	ctx := CreateContext[any](nil)
	container := dom.NewDocument().CreateElement("container", nil)
	defer Render(nil, container)
	var seen any
	renders := 0
	consumer := FC("HandleConsumer", func(NoProps) Node {
		renders++
		seen = UseContext(ctx)
		return Box(BoxProps{}, Text("a"), Text("b"), Text("c"), Text("d"), Text("e"))
	})
	Render(ctx.Provider(first, consumer()), container)
	first.mu.Lock()
	first.state = 3
	first.mu.Unlock()
	Render(ctx.Provider(first, consumer()), container)
	if renders != 1 || seen != first {
		t.Fatalf("same handle: got %d renders, want 1 with first handle", renders)
	}
	Render(ctx.Provider(second, consumer()), container)
	if renders != 2 || seen != second {
		t.Fatalf("changed handle: got %d renders, want 2 with second handle", renders)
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
			if got := contextValuesEqual(tt.a, tt.b, false); got != tt.want {
				t.Errorf("context equality = %t, want %t", got, tt.want)
			}
			if got := deepEqualProps(tt.a, tt.b, 1); got != tt.want {
				t.Errorf("props equality = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestContextUseCallback(t *testing.T) {
	ctx := CreateContext[func() int](nil)
	container := dom.NewDocument().CreateElement("container", nil)
	defer Render(nil, container)
	var seen []int
	consumer := FC("CallbackConsumer", func(NoProps) Node {
		seen = append(seen, UseContext(ctx)())
		return Box(BoxProps{}, Text("a"), Text("b"), Text("c"), Text("d"), Text("e"))
	})
	type props struct{ Value, Tick int }
	app := FC("CallbackProvider", func(p props) Node {
		return ctx.Provider(UseCallback(func() int { return p.Value }, p.Value), consumer())
	})
	for _, p := range []props{{1, 0}, {1, 1}, {2, 2}} {
		Render(app.Props(p), container)
	}
	if len(seen) != 2 || seen[0] != 1 || seen[1] != 2 {
		t.Fatalf("consumer rendered with %v", seen)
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
	if payload, err := json.Marshal(cleanProps(a)); err != nil || !bytes.Contains(payload, []byte(`"Next":"[Circular]"`)) {
		t.Fatalf("unexpected cyclic snapshot: %s, %v", payload, err)
	}
	ctx := CreateContext[any](nil)
	old, updated := ctx.Provider(a), ctx.Provider(b)
	old.initEntry()
	updated.updateFrom(old)
	if updated.entry.value != a {
		t.Fatal("equal cycles triggered update")
	}
	b.Items = []int{2}
	updated.updateFrom(old)
	if updated.entry.value != b {
		t.Fatal("changed cyclic value lost")
	}
}

func BenchmarkContextProviderUpdate(b *testing.B) {
	b.Run("comparable", func(b *testing.B) { benchmarkContextUpdate(b, 1, 2) })
	b.Run("composite", func(b *testing.B) {
		benchmarkContextUpdate(b, contextData{[]string{"a"}, map[string]int{"n": 1}, contextConstant}, contextData{[]string{"a"}, map[string]int{"n": 2}, contextConstant})
	})
}

func benchmarkContextUpdate[T any](b *testing.B, first, second T) {
	ctx := CreateContext(first)
	prev, next := ctx.Provider(first), ctx.Provider(second)
	prev.initEntry()
	b.ReportAllocs()
	for b.Loop() {
		next.updateFrom(prev)
		prev, next = next, prev
	}
}

func TestCreateContext_DefaultValue(t *testing.T) {
	doc := dom.NewDocument()
	container := Div(BoxProps{}).Instantiate(doc)[0].(dom.Element)

	themeCtx := CreateContext("light")

	var themeVal string
	Consumer := FC("Consumer", func(_ NoProps) Node {
		themeVal = UseContext(themeCtx)
		return Text(themeVal)
	})

	Render(Consumer(), container)
	if themeVal != "light" {
		t.Errorf("expected default value 'light', got %s", themeVal)
	}
}

func TestProvider_ProvidesValue(t *testing.T) {
	doc := dom.NewDocument()
	container := Div(BoxProps{}).Instantiate(doc)[0].(dom.Element)

	themeCtx := CreateContext("light")

	var themeVal string
	Consumer := FC("Consumer", func(_ NoProps) Node {
		themeVal = UseContext(themeCtx)
		return Text(themeVal)
	})

	app := themeCtx.Provider("dark", Consumer())
	Render(app, container)

	if themeVal != "dark" {
		t.Errorf("expected provided value 'dark', got %s", themeVal)
	}
}

func TestProvider_NestedProviders(t *testing.T) {
	doc := dom.NewDocument()
	container := Div(BoxProps{}).Instantiate(doc)[0].(dom.Element)

	themeCtx := CreateContext("light")

	var innerTheme, outerTheme string
	InnerConsumer := FC("InnerConsumer", func(_ NoProps) Node {
		innerTheme = UseContext(themeCtx)
		return Text(innerTheme)
	})
	OuterConsumer := FC("OuterConsumer", func(_ NoProps) Node {
		outerTheme = UseContext(themeCtx)
		return Box(BoxProps{},
			Text(outerTheme),
			themeCtx.Provider("blue", InnerConsumer()),
		)
	})

	app := themeCtx.Provider("dark", OuterConsumer())
	Render(app, container)

	if outerTheme != "dark" {
		t.Errorf("expected outer theme 'dark', got %s", outerTheme)
	}
	if innerTheme != "blue" {
		t.Errorf("expected inner theme 'blue', got %s", innerTheme)
	}
}

func TestProvider_ValueChange_TriggersConsumerReRender(t *testing.T) {
	doc := dom.NewDocument()
	container := Div(BoxProps{}).Instantiate(doc)[0].(dom.Element)

	themeCtx := CreateContext("light")

	var themeVal string
	Consumer := FC("Consumer", func(_ NoProps) Node {
		themeVal = UseContext(themeCtx)
		return Text(themeVal)
	})

	var setProviderValue func(string)
	ProviderWrapper := FC("ProviderWrapper", func(_ NoProps) Node {
		val, setVal := UseState("dark")
		setProviderValue = setVal
		return themeCtx.Provider(val(), Consumer())
	})

	Render(ProviderWrapper(), container)
	if themeVal != "dark" {
		t.Errorf("expected initial theme 'dark', got %s", themeVal)
	}

	setProviderValue("blue")
	if themeVal != "blue" {
		t.Errorf("expected updated theme 'blue', got %s", themeVal)
	}
}

func TestProvider_ValueChange_BypassesMemoization(t *testing.T) {
	doc := dom.NewDocument()
	container := Div(BoxProps{}).Instantiate(doc)[0].(dom.Element)

	themeCtx := CreateContext("light")

	var themeVal string
	Consumer := FC("Consumer", func(_ NoProps) Node {
		themeVal = UseContext(themeCtx)
		return Text(themeVal)
	})

	Wrapper := FC("Wrapper", func(_ NoProps) Node {
		// Render >= 5 nodes to trigger c.shouldMemo = true
		return Box(BoxProps{},
			Box(BoxProps{},
				Box(BoxProps{},
					Box(BoxProps{},
						Box(BoxProps{},
							Consumer(),
						),
					),
				),
			),
		)
	})

	var setProviderValue func(string)
	ProviderWrapper := FC("ProviderWrapper", func(_ NoProps) Node {
		val, setVal := UseState("dark")
		setProviderValue = setVal
		return themeCtx.Provider(val(), Wrapper())
	})

	Render(ProviderWrapper(), container)
	if themeVal != "dark" {
		t.Errorf("expected initial theme 'dark', got %s", themeVal)
	}

	setProviderValue("blue")
	if themeVal != "blue" {
		t.Errorf("expected updated theme 'blue', got %s", themeVal)
	}
}

func TestProvider_Deduplication(t *testing.T) {
	doc := dom.NewDocument()
	container := Div(BoxProps{}).Instantiate(doc)[0].(dom.Element)

	themeCtx := CreateContext("light")

	renderCount := 0
	Consumer := FC("Consumer", func(_ NoProps) Node {
		renderCount++
		_ = UseContext(themeCtx)
		return Text("Consumer")
	})

	var setProviderValue func(string)
	ProviderWrapper := FC("ProviderWrapper", func(_ NoProps) Node {
		val, setVal := UseState("dark")
		setProviderValue = setVal
		return themeCtx.Provider(val(), Consumer())
	})

	Render(ProviderWrapper(), container)
	renderCountBefore := renderCount

	setProviderValue("blue")
	// The Consumer should render exactly once more (no double rendering from dirty state queue)
	if renderCount-renderCountBefore != 1 {
		t.Errorf("expected exactly 1 additional render, got %d", renderCount-renderCountBefore)
	}
}

func TestProvider_MultipleConsumers(t *testing.T) {
	doc := dom.NewDocument()
	container := Div(BoxProps{}).Instantiate(doc)[0].(dom.Element)

	themeCtx := CreateContext("light")

	var val1, val2 string
	Consumer1 := FC("Consumer1", func(_ NoProps) Node {
		val1 = UseContext(themeCtx)
		return Text(val1)
	})
	Consumer2 := FC("Consumer2", func(_ NoProps) Node {
		val2 = UseContext(themeCtx)
		return Text(val2)
	})

	var setProviderValue func(string)
	ProviderWrapper := FC("ProviderWrapper", func(_ NoProps) Node {
		val, setVal := UseState("dark")
		setProviderValue = setVal
		return themeCtx.Provider(val(), Box(BoxProps{},
			Consumer1(),
			Consumer2(),
		))
	})

	Render(ProviderWrapper(), container)
	if val1 != "dark" || val2 != "dark" {
		t.Errorf("expected both to be 'dark', got %s and %s", val1, val2)
	}

	setProviderValue("blue")
	if val1 != "blue" || val2 != "blue" {
		t.Errorf("expected both to be updated to 'blue', got %s and %s", val1, val2)
	}
}

func TestProvider_Unmount_Unsubscribes(t *testing.T) {
	doc := dom.NewDocument()
	container := Div(BoxProps{}).Instantiate(doc)[0].(dom.Element)

	themeCtx := CreateContext("light")

	var themeVal string
	Consumer := FC("Consumer", func(_ NoProps) Node {
		themeVal = UseContext(themeCtx)
		return Text(themeVal)
	})

	var setShowConsumer func(bool)
	var setProviderValue func(string)
	ProviderWrapper := FC("ProviderWrapper", func(_ NoProps) Node {
		val, setVal := UseState("dark")
		setProviderValue = setVal
		show, setShow := UseState(true)
		setShowConsumer = setShow

		if show() {
			return themeCtx.Provider(val(), Consumer())
		}
		return themeCtx.Provider(val(), Box(BoxProps{}, Text("Empty")))
	})

	Render(ProviderWrapper(), container)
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
	doc := dom.NewDocument()
	container := Div(BoxProps{}).Instantiate(doc)[0].(dom.Element)

	themeCtx := CreateContext("light")

	renderCount := 0
	Consumer := FC("Consumer", func(_ NoProps) Node {
		renderCount++
		val := UseContext(themeCtx)
		return Text(val)
	})

	var triggerUpdate func()
	ProviderWrapper := FC("ProviderWrapper", func(_ NoProps) Node {
		_, setDummy := UseState(0)
		triggerUpdate = func() { setDummy(1) }
		return themeCtx.Provider("dark", Consumer())
	})

	Render(ProviderWrapper(), container)
	// Trigger re-render of Consumer directly via parent re-render (without provider value change).
	// On subsequent renders, UseContext should read from stored reference.
	triggerUpdate()

	if renderCount != 2 {
		t.Errorf("expected 2 renders, got %d", renderCount)
	}
}

func TestProvider_DifferentContextTypes(t *testing.T) {
	doc := dom.NewDocument()
	container := Div(BoxProps{}).Instantiate(doc)[0].(dom.Element)

	themeCtx := CreateContext("light")
	countCtx := CreateContext(100)

	var themeVal string
	var countVal int
	Consumer := FC("Consumer", func(_ NoProps) Node {
		themeVal = UseContext(themeCtx)
		countVal = UseContext(countCtx)
		return Text(fmt.Sprintf("%s-%d", themeVal, countVal))
	})

	app := themeCtx.Provider("dark",
		countCtx.Provider(200,
			Consumer(),
		),
	)
	Render(app, container)

	if themeVal != "dark" {
		t.Errorf("expected theme 'dark', got %s", themeVal)
	}
	if countVal != 200 {
		t.Errorf("expected count 200, got %d", countVal)
	}
}

// BenchmarkContextRead measures the cost of UseContext lookup on subsequent renders (the O(1) path).
func BenchmarkContextRead(b *testing.B) {
	EnableDevMode = false
	doc := dom.NewDocument()
	container := Box(BoxProps{}).Instantiate(doc)[0].(dom.Element)

	ctx := CreateContext("value")

	Consumer := FC("Consumer", func(_ NoProps) Node {
		_ = UseContext(ctx)
		return Text("Consumer")
	})

	var triggerUpdate func()
	ProviderWrapper := FC("ProviderWrapper", func(_ NoProps) Node {
		_, setDummy := UseState(0)
		triggerUpdate = func() { setDummy(1) }
		return ctx.Provider("value", Consumer())
	})

	Render(ProviderWrapper(), container)

	b.ResetTimer()
	for b.Loop() {
		triggerUpdate()
	}
}

// BenchmarkContextPropagation measures propagation cost when the provider value changes,
// triggering subscriber dirty propagation and component re-render.
func BenchmarkContextPropagation(b *testing.B) {
	EnableDevMode = false
	doc := dom.NewDocument()
	container := Box(BoxProps{}).Instantiate(doc)[0].(dom.Element)

	ctx := CreateContext("value")

	Consumer := FC("Consumer", func(_ NoProps) Node {
		_ = UseContext(ctx)
		return Text("Consumer")
	})

	var setProviderValue func(string)
	var state int
	ProviderWrapper := FC("ProviderWrapper", func(_ NoProps) Node {
		val, setVal := UseState("value1")
		setProviderValue = setVal
		return ctx.Provider(val(), Consumer())
	})

	Render(ProviderWrapper(), container)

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
	doc := dom.NewDocument()
	container := Div(BoxProps{}).Instantiate(doc)[0].(dom.Element)

	themeCtx := CreateContext("light")

	var themeVal string
	Consumer := FC("Consumer", func(_ NoProps) Node {
		themeVal = UseContext(themeCtx)
		return Text(themeVal)
	})

	var toggleShow func()
	MiddleComponent := FC("MiddleComponent", func(_ NoProps) Node {
		show, setShow := UseState(false)
		toggleShow = func() {
			setShow(!show())
		}
		if show() {
			return Consumer()
		}
		return Text("hidden")
	})

	app := themeCtx.Provider("dark", MiddleComponent())
	Render(app, container)

	if themeVal != "" {
		t.Errorf("expected Consumer not to be rendered yet, got themeVal=%q", themeVal)
	}

	// Trigger re-render of MiddleComponent. This will mount Consumer for the first time.
	toggleShow()

	if themeVal != "dark" {
		t.Errorf("expected Consumer to receive 'dark' context, got %q", themeVal)
	}
}
