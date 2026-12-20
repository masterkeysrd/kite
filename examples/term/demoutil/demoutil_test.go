package demoutil

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kitelog "github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

func TestExitContext(t *testing.T) {
	for _, tc := range []struct {
		name          string
		keys          []string
		ignored, exit string
	}{
		{"default", nil, "q", "<Ctrl+c>"},
		{"clipboard", []string{"q"}, "<Ctrl+c>", "q"},
		{"multiple", []string{"q", "escape"}, "a", "<Esc>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 60, Height: 3})
			defer env.Close()
			env.Mount(element.Box("demo"))
			ctx, cancel := ExitContext(t.Context(), env.App, tc.keys...)
			defer cancel()
			env.Play(tc.ignored)
			env.Flush()
			if ctx.Err() != nil {
				t.Fatalf("unexpected exit on %s", tc.ignored)
			}
			env.Play(tc.exit)
			env.Flush()
			if ctx.Err() != context.Canceled {
				t.Fatalf("no exit on %s", tc.exit)
			}
		})
	}
}

func TestExitContextCtrlCCopiesSelection(t *testing.T) {
	for _, tc := range []struct {
		name     string
		selected bool
		wantExit bool
	}{
		{name: "selection copies", selected: true},
		{name: "nothing selected exits", wantExit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 60, Height: 3})
			defer env.Close()

			field := element.Input("abc")
			env.Mount(element.Box(field))
			field.Focus()

			if tc.selected {
				field.SetSelectionRange(0, 3)
			}

			ctx, cancel := ExitContext(t.Context(), env.App)
			defer cancel()

			env.Play("<Ctrl+c>")
			env.Flush()

			if exited := ctx.Err() != nil; exited != tc.wantExit {
				t.Fatalf("exited = %v, want %v", exited, tc.wantExit)
			}
		})
	}
}

func TestExitContextCancelAfterClose(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 60, Height: 3})
	env.Mount(element.Box("demo"))

	ctx, cancel := ExitContext(t.Context(), env.App)

	env.Close()
	cancel()

	if ctx.Err() == nil {
		t.Fatal("cancel did not end the context")
	}
}

func TestExitBars(t *testing.T) {
	for _, tc := range []struct {
		name  string
		hints []Hint
		want  string
	}{
		{"default", nil, "[Ctrl+C] quit [F12] devtools [Ctrl+D] x-ray"},
		{"custom", []Hint{H("Tab", "focus"), H("q", "quit")}, "[Tab] focus [q] quit [F12] devtools [Ctrl+D] x-ray"},
	} {
		for _, vdom := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/kitex=%t", tc.name, vdom), func(t *testing.T) {
				env := termtest.New(t, termtest.Config{Width: 80, Height: 3})
				defer env.Close()
				if vdom {
					root := element.Box()
					env.Mount(root)
					mounted := ui.CreateRoot(root)
					defer mounted.Unmount()
					mounted.Render(KitexExitBar(tc.hints...))
				} else {
					env.Mount(ExitBar(tc.hints...))
				}
				env.Flush()
				if got := strings.TrimSpace(env.DumpText()); got != tc.want {
					t.Errorf("got %q, want %q", got, tc.want)
				}
			})
		}
	}
}

func TestSetupLogging(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.log")
	t.Setenv("KITE_LOG_FILE", path)
	func() {
		defer SetupLogging()()
		slog.Info("example message")
	}()
	if data, err := os.ReadFile(path); err != nil ||
		!strings.Contains(string(data), "example message") || kitelog.Logger().Handler() != slog.DiscardHandler {
		t.Fatal("unexpected log output or cleanup", string(data), err)
	}
}

func TestWithExitBars(t *testing.T) {
	t.Run("dom", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 40, Height: 4})
		defer env.Close()

		env.Mount(WithExitBar(element.Box("hello"), H("q", "quit")))
		env.Flush()

		got := env.DumpText()
		if !strings.Contains(got, "hello") || !strings.Contains(got, "[q] quit") ||
			!strings.Contains(got, "[F12] devtools") || !strings.Contains(got, "[Ctrl+D] x-ray") {
			t.Fatalf("unexpected render: %q", got)
		}
	})

	t.Run("kitex", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 40, Height: 4})
		defer env.Close()

		root := element.Box()
		env.Mount(root)
		mounted := ui.CreateRoot(root)
		defer mounted.Unmount()

		mounted.Render(KitexWithExitBar(
			ui.Box(ui.BoxProps{}, kitex.Text("hello")), H("q", "quit")))
		env.Flush()

		got := env.DumpText()
		if !strings.Contains(got, "hello") || !strings.Contains(got, "[q] quit") ||
			!strings.Contains(got, "[F12] devtools") || !strings.Contains(got, "[Ctrl+D] x-ray") {
			t.Fatalf("unexpected render: %q", got)
		}
	})

	t.Run("tall_content_keeps_exit_bar_visible", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 40, Height: 4})
		defer env.Close()

		var rows []any
		for i := range 10 {
			rows = append(rows, element.Box(fmt.Sprintf("line %d", i)))
		}
		shell := WithExitBar(element.Box(rows...), H("q", "quit"))
		env.Mount(shell)
		env.Flush()

		lines := strings.Split(env.DumpText(), "\n")
		if len(lines) < 4 || !strings.Contains(lines[3], "[q] quit") {
			t.Fatalf("expected exit bar on bottom row, got lines=%q", lines)
		}
		if ro := env.RenderObject(shell.FirstChild()); ro == nil ||
			ro.Fragment() == nil || ro.Fragment().Size.Height != 3 {
			t.Fatalf("expected content wrapper height 3, got %v", ro.Fragment())
		}
	})
}

func TestShowcaseAndDOMShowcase(t *testing.T) {
	t.Run("kitex_showcase_tabs", func(t *testing.T) {
		app := kitex.FC("TestShowcase", func(_ kitex.NoProps) kitex.Node {
			active, setActive := kitex.UseState(0)
			UseTabKeys(2, setActive)
			return Showcase(ShowcaseProps{
				IDPrefix:  "demo",
				Title:     "Demo Title",
				Subtitle:  "Demo Subtitle",
				Badge:     "KITE / DEMO",
				Tabs:      []TabSpec{{ID: "one", Label: "1: One"}, {ID: "two", Label: "2: Two"}},
				ActiveTab: active(),
				OnTab:     setActive,
			}, kitex.Textf("Active=%d", active()))
		})

		h := uitest.Render(t, app(), termtest.Config{Width: 80, Height: 14})
		h.ExpectScreen().
			ToContainText("Demo Title").
			ToContainText("Demo Subtitle").
			ToContainText("KITE / DEMO").
			ToContainText("Active=0")

		h.Press("2")
		h.Flush()
		h.ExpectScreen().ToContainText("Active=1")

		h.User().Click(h.Screen().GetByID("tab-one"))
		h.Flush()
		h.ExpectScreen().ToContainText("Active=0")
	})

	t.Run("dom_showcase_tabs", func(t *testing.T) {
		env := termtest.New(t, termtest.Config{Width: 80, Height: 14})
		defer env.Close()
		var setTab func(int)
		root, body, setActive := DOMShowcase("domdemo", "DOM Title", "DOM Sub", "KITE / DOM",
			[]TabSpec{{ID: "a", Label: "1: A"}, {ID: "b", Label: "2: B"}},
			func(idx int) {
				setTab(idx)
			}, false)
		status := element.Box("Tab=0")
		body.AddChild(status)
		setTab = func(idx int) {
			setActive(idx)
			status.SetTextf("Tab=%d", idx)
		}
		env.Mount(root)
		env.Flush()

		termtest.ExpectScreen(t, env).
			ToContainText("DOM Title").
			ToContainText("KITE / DOM").
			ToContainText("Tab=0")

		env.User().Click(env.Screen().GetByID("tab-b"))
		env.Flush()
		termtest.ExpectScreen(t, env).ToContainText("Tab=1")
	})
}
