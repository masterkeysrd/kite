package reactive_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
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
	container := dom.NewDocument().CreateElement("container", nil)
	defer tui.Render(nil, container)
	var seen any
	renders := 0
	consumer := kitex.FC("CompositeConsumer", func(kitex.NoProps) kitex.Node {
		renders++
		seen = kitex.UseContext(ctx)
		return tui.Box(tui.BoxProps{}, kitex.Text("a"), kitex.Text("b"), kitex.Text("c"), kitex.Text("d"), kitex.Text("e"))
	})
	render := func(value any, want int) {
		t.Helper()
		tui.Render(ctx.Provider(value, consumer()), container)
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
	container := dom.NewDocument().CreateElement("container", nil)
	defer tui.Render(nil, container)
	var seen any
	renders := 0
	consumer := kitex.FC("HandleConsumer", func(kitex.NoProps) kitex.Node {
		renders++
		seen = kitex.UseContext(ctx)
		return tui.Box(tui.BoxProps{}, kitex.Text("a"), kitex.Text("b"), kitex.Text("c"), kitex.Text("d"), kitex.Text("e"))
	})
	tui.Render(ctx.Provider(first, consumer()), container)
	first.mu.Lock()
	first.state = 3
	first.mu.Unlock()
	tui.Render(ctx.Provider(first, consumer()), container)
	if renders != 1 || seen != first {
		t.Fatalf("same handle: got %d renders, want 1 with first handle", renders)
	}
	tui.Render(ctx.Provider(second, consumer()), container)
	if renders != 2 || seen != second {
		t.Fatalf("changed handle: got %d renders, want 2 with second handle", renders)
	}
}

func TestContextUseCallback(t *testing.T) {
	ctx := kitex.CreateContext[func() int](nil)
	container := dom.NewDocument().CreateElement("container", nil)
	defer tui.Render(nil, container)
	var seen []int
	consumer := kitex.FC("CallbackConsumer", func(kitex.NoProps) kitex.Node {
		seen = append(seen, kitex.UseContext(ctx)())
		return tui.Box(tui.BoxProps{}, kitex.Text("a"), kitex.Text("b"), kitex.Text("c"), kitex.Text("d"), kitex.Text("e"))
	})
	type props struct{ Value, Tick int }
	app := kitex.FC("CallbackProvider", func(p props) kitex.Node {
		return ctx.Provider(kitex.UseCallback(func() int { return p.Value }, p.Value), consumer())
	})
	for _, p := range []props{{1, 0}, {1, 1}, {2, 2}} {
		tui.Render(app.Props(p), container)
	}
	if len(seen) != 2 || seen[0] != 1 || seen[1] != 2 {
		t.Fatalf("consumer rendered with %v", seen)
	}
}

func TestCreateContext_DefaultValue(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	themeCtx := kitex.CreateContext("light")

	var themeVal string
	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		themeVal = kitex.UseContext(themeCtx)
		return kitex.Text(themeVal)
	})

	tui.Render(Consumer(), container)
	if themeVal != "light" {
		t.Errorf("expected default value 'light', got %s", themeVal)
	}
}

func TestProvider_ProvidesValue(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	themeCtx := kitex.CreateContext("light")

	var themeVal string
	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		themeVal = kitex.UseContext(themeCtx)
		return kitex.Text(themeVal)
	})

	app := themeCtx.Provider("dark", Consumer())
	tui.Render(app, container)

	if themeVal != "dark" {
		t.Errorf("expected provided value 'dark', got %s", themeVal)
	}
}

func TestProvider_NestedProviders(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	themeCtx := kitex.CreateContext("light")

	var innerTheme, outerTheme string
	InnerConsumer := kitex.FC("InnerConsumer", func(_ kitex.NoProps) kitex.Node {
		innerTheme = kitex.UseContext(themeCtx)
		return kitex.Text(innerTheme)
	})
	OuterConsumer := kitex.FC("OuterConsumer", func(_ kitex.NoProps) kitex.Node {
		outerTheme = kitex.UseContext(themeCtx)
		return tui.Box(tui.BoxProps{},
			kitex.Text(outerTheme),
			themeCtx.Provider("blue", InnerConsumer()),
		)
	})

	app := themeCtx.Provider("dark", OuterConsumer())
	tui.Render(app, container)

	if outerTheme != "dark" {
		t.Errorf("expected outer theme 'dark', got %s", outerTheme)
	}
	if innerTheme != "blue" {
		t.Errorf("expected inner theme 'blue', got %s", innerTheme)
	}
}

func TestProvider_ValueChange_TriggersConsumerReRender(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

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

	tui.Render(ProviderWrapper(), container)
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
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	themeCtx := kitex.CreateContext("light")

	var themeVal string
	Consumer := kitex.FC("Consumer", func(_ kitex.NoProps) kitex.Node {
		themeVal = kitex.UseContext(themeCtx)
		return kitex.Text(themeVal)
	})

	Wrapper := kitex.FC("Wrapper", func(_ kitex.NoProps) kitex.Node {
		// Render >= 5 nodes to trigger c.MemoEnabled() = true
		return tui.Box(tui.BoxProps{},
			tui.Box(tui.BoxProps{},
				tui.Box(tui.BoxProps{},
					tui.Box(tui.BoxProps{},
						tui.Box(tui.BoxProps{},
							Consumer(),
						),
					),
				),
			),
		)
	})

	var setProviderValue func(string)
	ProviderWrapper := kitex.FC("ProviderWrapper", func(_ kitex.NoProps) kitex.Node {
		val, setVal := kitex.UseState("dark")
		setProviderValue = setVal
		return themeCtx.Provider(val(), Wrapper())
	})

	tui.Render(ProviderWrapper(), container)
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
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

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

	tui.Render(ProviderWrapper(), container)
	renderCountBefore := renderCount

	setProviderValue("blue")
	// The Consumer should render exactly once more (no double rendering from dirty state queue)
	if renderCount-renderCountBefore != 1 {
		t.Errorf("expected exactly 1 additional render, got %d", renderCount-renderCountBefore)
	}
}

func TestProvider_MultipleConsumers(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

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
		return themeCtx.Provider(val(), tui.Box(tui.BoxProps{},
			Consumer1(),
			Consumer2(),
		))
	})

	tui.Render(ProviderWrapper(), container)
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
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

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
		return themeCtx.Provider(val(), tui.Box(tui.BoxProps{}, kitex.Text("Empty")))
	})

	tui.Render(ProviderWrapper(), container)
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
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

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

	tui.Render(ProviderWrapper(), container)
	// Trigger re-render of Consumer directly via parent re-render (without provider value change).
	// On subsequent renders, UseContext should read from stored reference.
	triggerUpdate()

	if renderCount != 2 {
		t.Errorf("expected 2 renders, got %d", renderCount)
	}
}

func TestProvider_DifferentContextTypes(t *testing.T) {
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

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
	tui.Render(app, container)

	if themeVal != "dark" {
		t.Errorf("expected theme 'dark', got %s", themeVal)
	}
	if countVal != 200 {
		t.Errorf("expected count 200, got %d", countVal)
	}
}

// BenchmarkContextRead measures the cost of UseContext lookup on subsequent renders (the O(1) path).
func BenchmarkContextRead(b *testing.B) {
	kitex.EnableDevMode = false
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Box(tui.BoxProps{}), doc)[0].(dom.Element)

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

	tui.Render(ProviderWrapper(), container)

	b.ResetTimer()
	for b.Loop() {
		triggerUpdate()
	}
}

// BenchmarkContextPropagation measures propagation cost when the provider value changes,
// triggering subscriber dirty propagation and component re-render.
func BenchmarkContextPropagation(b *testing.B) {
	kitex.EnableDevMode = false
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Box(tui.BoxProps{}), doc)[0].(dom.Element)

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

	tui.Render(ProviderWrapper(), container)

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
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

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
	tui.Render(app, container)

	if themeVal != "" {
		t.Errorf("expected Consumer not to be rendered yet, got themeVal=%q", themeVal)
	}

	// Trigger re-render of MiddleComponent. This will mount Consumer for the first time.
	toggleShow()

	if themeVal != "dark" {
		t.Errorf("expected Consumer to receive 'dark' context, got %q", themeVal)
	}
}
