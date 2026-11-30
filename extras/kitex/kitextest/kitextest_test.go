package kitextest_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitextest"
	"github.com/masterkeysrd/kite/style"
)

type counterProps struct {
	Initial int
}

var Counter = kitex.FC("Counter", func(props counterProps) kitex.Node {
	count, setCount := kitex.UseState(props.Initial)

	return kitex.Box(kitex.BoxProps{
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn),
	},
		kitex.Span(kitex.SpanProps{ID: "count-text"}, kitex.Textf("Count: %d", count())),
		kitex.Box(kitex.BoxProps{
			Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexRow),
		},
			kitex.Button(kitex.ButtonProps{
				ID: "inc-btn",
				OnPress: func() {
					setCount.Update(func(c int) int { return c + 1 })
				},
			}, kitex.Text("Increment")),
			kitex.Button(kitex.ButtonProps{
				ID: "reset-btn",
				OnPress: func() {
					setCount(0)
				},
			}, kitex.Text("Reset")),
		),
	)
})

var InputApp = kitex.FC("InputApp", func(_ kitex.NoProps) kitex.Node {
	name, setName := kitex.UseState("")

	return kitex.Box(kitex.BoxProps{
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn),
	},
		kitex.Input(kitex.InputProps{
			ID:            "name-input",
			Value:         name(),
			OnValueChange: setName,
			Style:         style.S().Width(style.Cells(20)),
		}),
		kitex.Span(kitex.SpanProps{ID: "greeting"}, kitex.Textf("Hello, %s", name())),
	)
})

var AsyncLoader = kitex.FC("AsyncLoader", func(_ kitex.NoProps) kitex.Node {
	loaded, setLoaded := kitex.UseState(false)

	kitex.UseEffect(func() {
		go func() {
			time.Sleep(15 * time.Millisecond)
			setLoaded(true)
		}()
	})

	if !loaded() {
		return kitex.Span(kitex.SpanProps{ID: "status"}, kitex.Text("Loading..."))
	}
	return kitex.Span(kitex.SpanProps{ID: "status"}, kitex.Text("Loaded!"))
})

var Greeter = kitex.FC("Greeter", func(props struct{ Name string }) kitex.Node {
	return kitex.Span(kitex.SpanProps{ID: "greeter"}, kitex.Textf("Welcome, %s", props.Name))
})

func TestHarness_InteractiveCounter(t *testing.T) {
	h := kitextest.Render(t, Counter.Props(counterProps{Initial: 0}))

	h.ExpectScreen().
		ToContainText("Count: 0").
		ToNotContainText("Count: 1")

	h.ClickByText("Increment")
	h.ExpectScreen().ToContainText("Count: 1")
	h.Expect(h.GetByText("Count: 1")).ToHaveID("count-text")

	h.ClickByText("Increment")
	h.ExpectScreen().ToContainText("Count: 2")

	h.ClickByID("reset-btn")
	h.ExpectScreen().ToContainText("Count: 0")
}

func TestHarness_InputTypingAndPlay(t *testing.T) {
	h := kitextest.Render(t, InputApp())

	inputEl := h.GetNodeByID("name-input").(*element.InputElement)
	inputEl.Focus()
	h.Flush()

	h.Type("kite")
	h.Expect(inputEl).ToHaveValue("kite")
	h.ExpectScreen().ToContainText("Hello, kite")

	h.Play("<Backspace>", "<Backspace>", "ng")
	h.Expect(inputEl).ToHaveValue("king")
	h.ExpectScreen().ToContainText("Hello, king")
}

func TestHarness_RerenderAndUnmount(t *testing.T) {
	h := kitextest.Render(t, Greeter.Props(struct{ Name string }{Name: "Alice"}))
	h.ExpectScreen().ToContainText("Welcome, Alice")

	h.Rerender(Greeter.Props(struct{ Name string }{Name: "Bob"}))
	h.ExpectScreen().
		ToContainText("Welcome, Bob").
		ToNotContainText("Alice")

	h.Unmount()
	if got := h.QueryByText("Welcome"); got != nil {
		t.Errorf("expected no element after unmount, got %v", got)
	}
	h.ExpectScreen().ToNotContainText("Welcome, Bob")
}

func TestHarness_FindByTextAsync(t *testing.T) {
	h := kitextest.Render(t, AsyncLoader())
	h.ExpectScreen().ToContainText("Loading...")

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	el, err := h.FindByText(ctx, "Loaded!")
	if err != nil {
		t.Fatalf("FindByText failed: %v", err)
	}
	h.Expect(el).ToHaveID("status")
	h.ExpectScreen().ToContainText("Loaded!")
}

func TestHarness_SizeResizeAndQueries(t *testing.T) {
	h := kitextest.Render(t, kitex.Box(kitex.BoxProps{
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn),
	},
		kitex.Span(kitex.SpanProps{ID: "first"}, kitex.Text("Item A")),
		kitex.Span(kitex.SpanProps{ID: "second"}, kitex.Text("Item B")),
	), kitextest.WithSize(40, 10))

	if got := len(h.ExpectScreen().Lines()); got != 10 {
		t.Fatalf("expected 10 lines with WithSize(40, 10), got %d", got)
	}

	items := h.GetAllByText("Item")
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if len(h.QueryAllByText("Item")) != 2 {
		t.Fatalf("expected 2 items from QueryAllByText")
	}

	h.Resize(50, 12)
	if got := len(h.ExpectScreen().Lines()); got != 12 {
		t.Fatalf("expected 12 lines after Resize(50, 12), got %d", got)
	}

	if h.Document() == nil {
		t.Error("expected non-nil Document()")
	}
	if !strings.Contains(h.DumpText(), "Item A") {
		t.Errorf("expected DumpText() to contain 'Item A'")
	}
}
