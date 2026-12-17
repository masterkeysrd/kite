package uitest_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

type counterProps struct {
	Initial int
}

var Counter = kitex.FC("Counter", func(props counterProps) kitex.Node {
	count, setCount := kitex.UseState(props.Initial)

	return ui.Box(ui.BoxProps{
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn),
	},
		ui.Span(ui.SpanProps{ID: "count-text"}, kitex.Textf("Count: %d", count())),
		ui.Box(ui.BoxProps{
			Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexRow),
		},
			ui.Button(ui.ButtonProps{
				ID: "inc-btn",
				OnPress: func() {
					setCount.Update(func(c int) int { return c + 1 })
				},
			}, kitex.Text("Increment")),
			ui.Button(ui.ButtonProps{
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

	return ui.Box(ui.BoxProps{
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn),
	},
		ui.Input(ui.InputProps{
			ID:            "name-input",
			Value:         name(),
			OnValueChange: setName,
			Style:         style.S().Width(style.Cells(20)),
		}),
		ui.Span(ui.SpanProps{ID: "greeting"}, kitex.Textf("Hello, %s", name())),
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
		return ui.Span(ui.SpanProps{ID: "status"}, kitex.Text("Loading..."))
	}
	return ui.Span(ui.SpanProps{ID: "status"}, kitex.Text("Loaded!"))
})

var Greeter = kitex.FC("Greeter", func(props struct{ Name string }) kitex.Node {
	return ui.Span(ui.SpanProps{ID: "greeter"}, kitex.Textf("Welcome, %s", props.Name))
})

func TestHarness_InteractiveCounter(t *testing.T) {
	h := uitest.Render(t, Counter.Props(counterProps{Initial: 0}), termtest.Config{})

	h.ExpectScreen().
		ToContainText("Count: 0").
		ToNotContainText("Count: 1")

	h.User().Click(h.Screen().GetByText("Increment"))
	h.ExpectScreen().ToContainText("Count: 1")
	h.Expect(h.GetByText("Count: 1")).ToHaveID("count-text")

	h.User().Click(h.Screen().GetByText("Increment"))
	h.ExpectScreen().ToContainText("Count: 2")

	h.User().Click(h.Screen().GetByID("reset-btn"))
	h.ExpectScreen().ToContainText("Count: 0")
}

func TestHarness_InputTypingAndPlay(t *testing.T) {
	h := uitest.Render(t, InputApp(), termtest.Config{})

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
	h := uitest.Render(t, Greeter.Props(struct{ Name string }{Name: "Alice"}), termtest.Config{})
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
	h := uitest.Render(t, AsyncLoader(), termtest.Config{})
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

func TestHarness_NestedFlexRowPaintAfterTextUpdateAndResize(t *testing.T) {
	header := func(title string) kitex.Node {
		return ui.Box(ui.BoxProps{Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn)},
			ui.Box(ui.BoxProps{Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexRow).JustifyContent(style.JustifyBetween)},
				ui.Span(ui.SpanProps{}, kitex.Text(title)),
				ui.Span(ui.SpanProps{}, kitex.Text("[OK]")),
			),
		)
	}

	h := uitest.Render(t, header("Overview"), termtest.Config{Width: 16, Height: 3})
	h.ExpectScreen().ToHaveLine(0, "Overview    [OK]", "initial frame")

	h.Rerender(header("Log"))
	h.ExpectScreen().ToHaveLine(0, "Log         [OK]", "updated title")

	h.Resize(12, 3)
	h.ExpectScreen().ToHaveLine(0, "Log     [OK]", "narrower viewport")
}

func TestHarness_SizeResizeAndQueries(t *testing.T) {
	h := uitest.Render(t, ui.Box(ui.BoxProps{
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn),
	},
		ui.Span(ui.SpanProps{ID: "first"}, kitex.Text("Item A")),
		ui.Span(ui.SpanProps{ID: "second"}, kitex.Text("Item B")),
	), termtest.Config{Width: 40, Height: 10})

	if got := len(h.ExpectScreen().Lines()); got != 10 {
		t.Fatalf("expected 10 lines at 40×10, got %d", got)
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

		return ui.Form(ui.FormProps{
			ID: "login-form",
			OnSubmit: func(data map[string]any) {
				submitted = data
			},
		},
			ui.Input(ui.InputProps{
				ID:            "pass-input",
				Name:          "password",
				Value:         pass(),
				Placeholder:   "Password",
				Password:      !show(),
				OnValueChange: setPass,
				Style:         style.S().Width(style.Cells(20)),
			}),
			ui.Button(ui.ButtonProps{
				ID:   "toggle-btn",
				Type: "button",
				OnPress: func() {
					setShow.Update(func(v bool) bool { return !v })
				},
			}, kitex.Text("Toggle")),
		)
	})

	h := uitest.Render(t, PasswordForm(), termtest.Config{})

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
	h.User().Click(h.Screen().GetByID("toggle-btn"))
	h.ExpectScreen().
		ToContainText("hunter2").
		ToNotContainText("•••••••")

	// Toggle visibility off -> masks again.
	h.User().Click(h.Screen().GetByID("toggle-btn"))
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
