package tuitest_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/ports/tui/tuitest"
)

type counterProps struct {
	Initial int
}

var Counter = kitex.FC("Counter", func(props counterProps) kitex.Node {
	count, setCount := kitex.UseState(props.Initial)

	return tui.Box(tui.BoxProps{
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn),
	},
		tui.Span(tui.SpanProps{ID: "count-text"}, kitex.Textf("Count: %d", count())),
		tui.Box(tui.BoxProps{
			Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexRow),
		},
			tui.Button(tui.ButtonProps{
				ID: "inc-btn",
				OnPress: func() {
					setCount.Update(func(c int) int { return c + 1 })
				},
			}, kitex.Text("Increment")),
			tui.Button(tui.ButtonProps{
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

	return tui.Box(tui.BoxProps{
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn),
	},
		tui.Input(tui.InputProps{
			ID:            "name-input",
			Value:         name(),
			OnValueChange: setName,
			Style:         style.S().Width(style.Cells(20)),
		}),
		tui.Span(tui.SpanProps{ID: "greeting"}, kitex.Textf("Hello, %s", name())),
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
		return tui.Span(tui.SpanProps{ID: "status"}, kitex.Text("Loading..."))
	}
	return tui.Span(tui.SpanProps{ID: "status"}, kitex.Text("Loaded!"))
})

var Greeter = kitex.FC("Greeter", func(props struct{ Name string }) kitex.Node {
	return tui.Span(tui.SpanProps{ID: "greeter"}, kitex.Textf("Welcome, %s", props.Name))
})

func TestHarness_InteractiveCounter(t *testing.T) {
	h := tuitest.Render(t, Counter.Props(counterProps{Initial: 0}))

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
	h := tuitest.Render(t, InputApp())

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
	h := tuitest.Render(t, Greeter.Props(struct{ Name string }{Name: "Alice"}))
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
	h := tuitest.Render(t, AsyncLoader())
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
	h := tuitest.Render(t, tui.Box(tui.BoxProps{
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn),
	},
		tui.Span(tui.SpanProps{ID: "first"}, kitex.Text("Item A")),
		tui.Span(tui.SpanProps{ID: "second"}, kitex.Text("Item B")),
	), tuitest.WithSize(40, 10))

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

func TestHarness_PasswordInputAndFormSubmit(t *testing.T) {
	var submitted map[string]any

	PasswordForm := kitex.FC("PasswordForm", func(_ kitex.NoProps) kitex.Node {
		pass, setPass := kitex.UseState("")
		show, setShow := kitex.UseState(false)

		return tui.Form(tui.FormProps{
			ID: "login-form",
			OnSubmit: func(data map[string]any) {
				submitted = data
			},
		},
			tui.Input(tui.InputProps{
				ID:            "pass-input",
				Name:          "password",
				Value:         pass(),
				Placeholder:   "Password",
				Password:      !show(),
				OnValueChange: setPass,
				Style:         style.S().Width(style.Cells(20)),
			}),
			tui.Button(tui.ButtonProps{
				ID:   "toggle-btn",
				Type: "button",
				OnPress: func() {
					setShow.Update(func(v bool) bool { return !v })
				},
			}, kitex.Text("Toggle")),
		)
	})

	h := tuitest.Render(t, PasswordForm())

	// Empty state shows unmasked placeholder.
	h.ExpectScreen().
		ToContainText("Password").
		ToNotContainText("•")

	inputEl := h.GetNodeByID("pass-input").(*element.InputElement)
	inputEl.Focus()
	h.Flush()

	h.Type("hunter2")
	h.Expect(inputEl).ToHaveValue("hunter2")
	h.ExpectScreen().
		ToContainText("•••••••").
		ToNotContainText("hunter2")

	// Toggle visibility on -> reveals real password.
	h.ClickByID("toggle-btn")
	h.ExpectScreen().
		ToContainText("hunter2").
		ToNotContainText("•••••••")

	// Toggle visibility off -> masks again.
	h.ClickByID("toggle-btn")
	h.ExpectScreen().
		ToContainText("•••••••").
		ToNotContainText("hunter2")

	// Submit form via Enter inside input -> submits real secret.
	inputEl.Focus()
	h.Flush()
	h.Play("<Enter>")

	if submitted == nil {
		t.Fatal("expected form submit")
	}
	if submitted["password"] != "hunter2" {
		t.Errorf("submitted[password] = %v, want %q", submitted["password"], "hunter2")
	}
}
