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
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestExitContext(t *testing.T) {
	for _, tc := range []struct {
		name          string
		keys          []string
		ignored, exit string
	}{{"default", nil, "q", "<Ctrl+c>"}, {"clipboard", []string{"q"}, "<Ctrl+c>", "q"}, {"multiple", []string{"q", "escape"}, "a", "<Esc>"}} {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, 60, 3)
			defer env.Close()
			env.Mount(element.Box("demo"))
			ctx, cancel := ExitContext(t.Context(), env.Engine, tc.keys...)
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
				env := termtest.New(t, 80, 3)
				defer env.Close()
				if vdom {
					root := element.Box()
					env.Mount(root)
					term.Render(KitexExitBar(tc.hints...), root)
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
	func() { defer SetupLogging()(); slog.Info("example message") }()
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "example message") || kitelog.Logger().Handler() != slog.DiscardHandler {
		t.Fatal("unexpected log output or cleanup", string(data), err)
	}
}

func TestWithExitBars(t *testing.T) {
	t.Run("dom", func(t *testing.T) {
		env := termtest.New(t, 40, 4)
		defer env.Close()

		env.Mount(WithExitBar(element.Box("hello"), H("q", "quit")))
		env.Flush()

		got := env.DumpText()
		if !strings.Contains(got, "hello") || !strings.Contains(got, "[q] quit") || !strings.Contains(got, "[F12] devtools") || !strings.Contains(got, "[Ctrl+D] x-ray") {
			t.Fatalf("unexpected render: %q", got)
		}
	})

	t.Run("kitex", func(t *testing.T) {
		env := termtest.New(t, 40, 4)
		defer env.Close()

		root := element.Box()
		env.Mount(root)
		term.Render(KitexWithExitBar(term.Box(term.BoxProps{}, kitex.Text("hello")), H("q", "quit")), root)
		env.Flush()

		got := env.DumpText()
		if !strings.Contains(got, "hello") || !strings.Contains(got, "[q] quit") || !strings.Contains(got, "[F12] devtools") || !strings.Contains(got, "[Ctrl+D] x-ray") {
			t.Fatalf("unexpected render: %q", got)
		}
	})

	t.Run("tall_content_keeps_exit_bar_visible", func(t *testing.T) {
		env := termtest.New(t, 40, 4)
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
		if ro := env.RenderObject(shell.FirstChild()); ro == nil || ro.Fragment() == nil || ro.Fragment().Size.Height != 3 {
			t.Fatalf("expected content wrapper height 3, got %v", ro.Fragment())
		}
	})
}
