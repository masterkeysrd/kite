package termtest_test

import (
	"bytes"
	"context"
	"fmt"
	stdcolor "image/color"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestEnvironmentClipboard(t *testing.T) {
	for _, env := range []*termtest.Environment{
		termtest.New(t, termtest.Config{}),
		termtest.Bind(t, nil, headless.New(80, 24)),
	} {
		memory := env.MemoryClipboard()
		if memory == nil || env.Clipboard() == nil {
			t.Fatal("expected harness clipboard")
		}
		item, err := clipboard.NewItem(map[string]clipboard.ItemData{
			"image/png":  clipboard.StringData("x"),
			"text/plain": clipboard.StringData("notes"),
		})
		if err != nil {
			t.Fatal(err)
		}
		done := false
		var failure error
		env.Clipboard().Write(item).Then(
			func(promise.None) { done = true },
			func(err error) { done, failure = true, err },
		)
		for range 200 {
			if done {
				break
			}
			env.Flush()
			time.Sleep(time.Millisecond)
		}
		if !done || failure != nil {
			t.Fatalf("Write() done = %v, error = %v", done, failure)
		}
		got := memory.RawItems()
		if len(got) != 1 || len(got[0]) != 1 || string(got[0]["text/plain"]) != "notes" {
			t.Fatalf("item = %v", got)
		}
	}
}

func TestEnvironmentSuppliedClipboard(t *testing.T) {
	custom := new(clipboard.Memory)
	b := headless.New(80, 24)
	app := term.New(b, term.WithClipboard(custom))
	for _, env := range []*termtest.Environment{
		termtest.New(t, termtest.Config{Clipboard: custom}),
		termtest.Bind(t, app, b),
	} {
		if env.MemoryClipboard() != nil || env.Clipboard() == nil {
			t.Fatal("harness replaced the supplied provider")
		}
	}
}

func TestEnvironmentContrast(t *testing.T) {
	black := style.RGB(0, 0, 0)
	white := style.RGB(255, 255, 255)

	for _, tc := range []struct {
		name   string
		fg, bg stdcolor.Color
		want   float64
	}{
		{name: "truecolor", fg: black, bg: white, want: 21},
		{name: "equal", fg: white, bg: white, want: 1},
		{name: "named", fg: ansi.Red, bg: white},
		{name: "indexed", fg: white, bg: ansi.IndexedColor(42)},
		{name: "default background", fg: black, bg: style.TerminalDefault},
		{name: "default foreground", fg: style.TerminalDefault, bg: white},
	} {
		env := termtest.New(t, termtest.Config{})
		label := element.Box("Ready").Style(style.S().Foreground(tc.fg).Background(tc.bg))
		env.Mount(label)
		env.Flush()

		if style.IsTerminalDefault(tc.fg) {
			frame := env.Backend.LastFrame().Surface
			if frame == nil {
				t.Fatal("missing terminal frame")
			}

			cell := frame.CellAt(0, 0)
			cell.Fg = tc.fg
			frame.Set(0, 0, cell)
		}

		got, ok := env.Contrast(label)
		if got != tc.want || ok != (tc.want != 0) {
			t.Errorf("%s: Contrast = (%g, %t), want %g", tc.name, got, ok, tc.want)
		}
	}
}

func TestEnvironment_Type(t *testing.T) {
	// 1. Setup environment.
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	// 2. Mount an input field declaratively.
	env.Mount(element.Input("").WithID("my-input"))
	input := env.GetNodeByID("my-input").(*element.InputElement)

	// 3. Simulation.
	env.Flush() // Initial render and auto-focus
	env.Type("hello")
	env.Flush() // Flush after typing

	// 4. Assertions.
	got := input.Value()
	if got != "hello" {
		t.Errorf("expected input value 'hello', got %q", got)
	}
}

func TestEnvironment_QuerySelector(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	env.Mount(element.Box().WithID("target").WithClass("my-class"))
	env.Flush()

	// Test ID selector
	found := env.QuerySelector("#target")
	if found == nil || found.ID() != "target" {
		t.Errorf("expected to find element with ID 'target'")
	}

	// Test Tag selector
	found = env.QuerySelector("box")
	if found == nil || found.TagName() != "box" {
		t.Errorf("expected to find element with tag 'box', got %v", found)
	}

	// Test Class selector
	found = env.QuerySelector(".my-class")
	if found == nil {
		t.Errorf("expected to find element with class 'my-class'")
	}
}

func TestEnvironment_Wheel(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	box := element.Box().WithID("scroller")
	// Make it scrollable by giving it fixed size and content that exceeds it
	box.Style(style.S().Width(style.Cells(5)).Height(style.Cells(5)).OverflowY(style.OverflowScroll))
	// Add a tall child to ensure there is something to scroll
	box.AddChild(element.Box().Style(style.S().Height(style.Cells(20))))

	env.Mount(box)
	env.Flush()

	// Simulate wheel at (0,0) which should hit the box
	env.Wheel(0, 0, 0, 2)
	env.Flush()

	// Verify scroll offset
	_, gotY := box.Scroll()
	if gotY == 0 {
		t.Errorf("expected Y scroll offset > 0, got 0")
	}
	if gotY != 2 {
		t.Errorf("expected Y scroll offset 2, got %v", gotY)
	}
}

func TestNewAssertions(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	box := element.Box().WithID("my-box").WithClass("active")
	box.AddChild(element.Text("Hello World"))

	checkbox := element.Checkbox(true).WithName("check-me").Disabled(true)

	env.Mount(box)
	env.Mount(checkbox)
	env.Flush()

	// Use assertions
	domtest.Expect(t, box).
		ToHaveID("my-box").
		ToHaveClass("active").
		ToHaveExactTextContent("Hello World")

	domtest.Expect(t, checkbox).
		ToBeChecked(true).
		ToBeDisabled(true).
		ToHaveValue(true)
}

func TestMoreNewFeatures(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	box := element.Box().WithID("my-box").Style(style.S().Width(style.Cells(5)).Height(style.Cells(5)))
	input := element.Input("").WithID("input-field")

	container := element.Box()
	container.AddChild(box)
	container.AddChild(input)

	env.Mount(container)
	env.Flush()

	// 1. Test Play (Option A)
	input.Focus()
	env.Play("hello", "<Tab>", "<Shift+Tab>", " world")
	env.Flush()

	domtest.Expect(t, input).ToHaveValue("hello world")

	// 2. Test Eventually
	var counter atomic.Int64
	go func() {
		for range 3 {
			time.Sleep(5 * time.Millisecond)
			counter.Add(1)
		}
	}()

	domtest.Eventually(t, func() bool {
		return counter.Load() == 3
	}, 100*time.Millisecond)

	// 3. Test EventSpy / SpyEvents
	spy := domtest.SpyEvents(t, box, "click")
	env.Click(0, 0)
	spy.AssertFired()
	spy.AssertFiredCount(1)

	// 4. DoubleClick
	spy2 := domtest.SpyEvents(t, box, "click")
	env.DoubleClick(0, 0)
	spy2.AssertFiredCount(2)
}

func TestEnvironment_New_And_Options(t *testing.T) {
	cleanupCalled := false

	t.Run("subtest with New and options", func(subT *testing.T) {
		caps := backend.Caps{TrueColor: true}
		env := termtest.New(subT, termtest.Config{Width: 80, Height: 24, Caps: caps})
		env.Cleanup(func() {
			cleanupCalled = true
		})

		if !env.Backend.Caps().TrueColor {
			subT.Error("expected TrueColor capability to be set on backend")
		}

		env.Mount(element.Box().WithID("my-box"))
		env.Flush()
		if env.GetNodeByID("my-box") == nil {
			subT.Fatal("expected my-box to be found")
		}
	})

	if !cleanupCalled {
		t.Errorf("expected cleanup to have been called when subtest finished")
	}
}

type spyTB struct {
	testing.TB
	failed  bool
	message string
}

func (s *spyTB) Helper() {}

func (s *spyTB) Fatalf(format string, args ...any) {
	s.failed = true
	s.message = fmt.Sprintf(format, args...)
}

func TestByID(t *testing.T) {
	t.Run("returns typed element when found", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
		env.Mount(element.Input("initial").WithID("my-input"))
		env.Flush()

		inp := domtest.ByID[*element.InputElement](t, env, "my-input")
		if inp.Value() != "initial" {
			t.Errorf("expected value 'initial', got %q", inp.Value())
		}
	})

	t.Run("fails when env is nil", func(t *testing.T) {
		spy := &spyTB{TB: t}
		_ = domtest.ByID[*element.InputElement](spy, nil, "my-input")
		if !spy.failed || !strings.Contains(spy.message, "env is nil") {
			t.Errorf("expected failure mentioning env is nil, got failed=%v msg=%q", spy.failed, spy.message)
		}
	})

	t.Run("fails when id is missing", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
		env.Mount(element.Box().WithID("other"))
		env.Flush()

		spy := &spyTB{TB: t}
		_ = domtest.ByID[*element.InputElement](spy, env, "missing")
		if !spy.failed || !strings.Contains(spy.message, "missing") {
			t.Errorf("expected failure mentioning missing id, got failed=%v msg=%q", spy.failed, spy.message)
		}
	})

	t.Run("fails when element has wrong type", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
		env.Mount(element.Box().WithID("my-box"))
		env.Flush()

		spy := &spyTB{TB: t}
		_ = domtest.ByID[*element.InputElement](spy, env, "my-box")
		if !spy.failed || !strings.Contains(spy.message, "BoxElement") {
			t.Errorf("expected failure mentioning actual type, got failed=%v msg=%q", spy.failed, spy.message)
		}
	})
}

func TestTextQueriesAndOverlays(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	root := element.Box().WithID("root")
	header := element.Box().WithID("header").AddChild(
		element.Span("Increment Counter").WithID("sub-match"),
	)
	btn := element.Button("  Increment  ").WithID("exact-match")
	second := element.Span("Counter: 0").WithID("counter")

	root.AddChild(header)
	root.AddChild(btn)
	root.AddChild(second)
	env.Mount(root)

	overlay := element.Box().WithID("modal").AddChild(
		element.Span("Overlay Notice").WithID("overlay-text"),
	)
	overlay.SetPopover(dom.PopoverManual)
	root.AddChild(overlay)
	if err := overlay.ShowPopover(dom.PopoverOptions{}); err != nil {
		t.Fatalf("ShowPopover: %v", err)
	}
	env.Flush()

	// QueryAllByText returns deepest matches with exact trimmed matches first.
	all := env.QueryAllByText("Increment")
	if len(all) != 2 {
		t.Fatalf("expected 2 deepest matches for 'Increment', got %d", len(all))
	}
	if all[0].ID() != "exact-match" {
		t.Errorf("expected exact match first, got %q", all[0].ID())
	}
	if all[1].ID() != "sub-match" {
		t.Errorf("expected substring match second, got %q", all[1].ID())
	}

	// QueryByText returns the highest-ranked match.
	if got := env.QueryByText("Increment"); got == nil || got.ID() != "exact-match" {
		t.Errorf("QueryByText('Increment') = %v, want exact-match", got)
	}

	// GetByText finds elements inside active overlays too.
	ovEl := env.GetByText(t, "Overlay Notice")
	if ovEl.ID() != "overlay-text" {
		t.Errorf("GetByText('Overlay Notice') = %q, want overlay-text", ovEl.ID())
	}

	// GetAllByText returns all matching elements.
	counters := env.GetAllByText(t, "Counter")
	if len(counters) != 2 {
		t.Errorf("expected 2 matches for 'Counter', got %d", len(counters))
	}

	// Empty text matches only elements with empty TextContent.
	emptyBox := element.Box().WithID("empty-box")
	root.AddChild(emptyBox)
	env.Flush()
	if got := env.QueryByText(""); got == nil || got.ID() != "empty-box" {
		t.Errorf("QueryByText('') = %v, want empty-box", got)
	}

	// Regex queries.
	re := regexp.MustCompile(`Counter:\s+\d+`)
	if got := env.GetByTextMatch(t, re); got.ID() != "counter" {
		t.Errorf("GetByTextMatch = %q, want counter", got.ID())
	}
	if got := env.QueryByTextMatch(regexp.MustCompile(`does-not-exist`)); got != nil {
		t.Errorf("expected nil for non-matching regex, got %v", got)
	}

	// Failure paths via spyTB.
	spy := &spyTB{TB: t}
	_ = env.GetByText(spy, "missing text")
	if !spy.failed || !strings.Contains(spy.message, "missing text") {
		t.Errorf("expected GetByText failure for missing text, got failed=%v msg=%q", spy.failed, spy.message)
	}

	spyAll := &spyTB{TB: t}
	_ = env.GetAllByText(spyAll, "missing text")
	if !spyAll.failed {
		t.Errorf("expected GetAllByText failure for missing text")
	}

	spyRe := &spyTB{TB: t}
	_ = env.GetByTextMatch(spyRe, regexp.MustCompile(`missing`))
	if !spyRe.failed {
		t.Errorf("expected GetByTextMatch failure for missing pattern")
	}
}

func TestFindByText(t *testing.T) {
	t.Run("resolves async update", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
		root := element.Box().WithID("root").AddChild(element.Span("Loading..."))
		env.Mount(root)
		env.Flush()

		go func() {
			time.Sleep(15 * time.Millisecond)
			env.App.Scheduler().QueueMacrotask(func() {
				root.AddChild(element.Span("Ready!").WithID("ready"))
			})
		}()

		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		el, err := env.FindByText(ctx, "Ready!")
		if err != nil {
			t.Fatalf("FindByText failed: %v", err)
		}
		if el.ID() != "ready" {
			t.Errorf("expected element 'ready', got %q", el.ID())
		}
	})

	t.Run("returns error on context timeout", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
		env.Mount(element.Box().AddChild(element.Span("Still here")))
		env.Flush()

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()

		el, err := env.FindByText(ctx, "Never appears")
		if err == nil {
			t.Fatalf("expected timeout error, got element %v", el)
		}
	})
}

func TestElementClicks(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})

	var clicks atomic.Int32
	btn := element.Button("Press Me").WithID("press-btn")
	btn.OnEvent(event.EventClick, func(e event.Event) {
		clicks.Add(1)
	})

	root := element.Box().AddChild(btn)
	env.Mount(root)

	// user click works even before an explicit Flush().
	env.User().Click(btn)
	if clicks.Load() != 1 {
		t.Fatalf("expected 1 click after user click, got %d", clicks.Load())
	}

	env.User().Click(env.Screen().GetByText("Press Me"))
	if clicks.Load() != 2 {
		t.Fatalf("expected 2 clicks after user click, got %d", clicks.Load())
	}

	env.User().Click(env.Screen().GetByID("press-btn"))
	if clicks.Load() != 3 {
		t.Fatalf("expected 3 clicks after user click, got %d", clicks.Load())
	}

	if env.User().TryClick(nil) == nil || clicks.Load() != 3 {
		t.Error("nil click must fail without activation")
	}

	// Missing ID fails tb.
	spy := &spyTB{TB: t}
	env.Queries.Bind(spy).GetByID("no-such-id")
	if !spy.failed {
		t.Errorf("expected user click to fail for missing ID")
	}
}

func TestScreenTextAssertions(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 20, Height: 4})

	root := element.Box().Style(style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn))
	root.AddChild(element.Span("Line Zero"))
	root.AddChild(element.Span("Line One"))
	env.Mount(root)
	env.Flush()

	sa := termtest.ExpectScreen(t, env)
	lines := sa.Lines()
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines, got %d", len(lines))
	}
	if lines[0] != "Line Zero" || lines[1] != "Line One" {
		t.Errorf("unexpected lines: %#v", lines)
	}
	if !strings.Contains(sa.Text(), "Line Zero\nLine One") {
		t.Errorf("unexpected Text(): %q", sa.Text())
	}

	sa.ToContainText("Line Zero").
		ToNotContainText("Missing").
		ToHaveLine(0, "Line Zero   ").
		ToHaveLine(1, "Line One")
}

func TestMatchGolden_NormalizesCRLF(t *testing.T) {
	t.Chdir(t.TempDir())

	env := termtest.New(t, termtest.Config{Width: 12, Height: 2})
	env.Mount(element.Box("Hello"))
	env.Flush()

	// Create the initial LF golden file.
	env.MatchGolden(t, "crlf_case")

	goldenPath := filepath.Join("testdata", "crlf_case.golden")
	data, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}

	// Simulate Windows Git checkout converting LF to CRLF.
	crlf := bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n"))
	if err := os.WriteFile(goldenPath, crlf, 0644); err != nil {
		t.Fatalf("write crlf golden: %v", err)
	}

	env.MatchGolden(t, "crlf_case")
}
