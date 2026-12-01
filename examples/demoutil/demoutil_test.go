package demoutil

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/extras/kitex"
	kitelog "github.com/masterkeysrd/kite/log"
	"github.com/masterkeysrd/kite/testenv"
)

func TestExitContext(t *testing.T) {
	for _, tc := range []struct {
		name          string
		keys          []string
		ignored, exit string
	}{{"default", nil, "q", "<Ctrl+c>"}, {"clipboard", []string{"q"}, "<Ctrl+c>", "q"}, {"multiple", []string{"q", "escape"}, "a", "<Esc>"}} {
		t.Run(tc.name, func(t *testing.T) {
			env := testenv.New(t, 60, 3)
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
	}{{"default", nil, "[Ctrl+C] quit"}, {"custom", []Hint{H("Tab", "focus"), H("q", "quit")}, "[Tab] focus [q] quit"}} {
		for _, vdom := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/kitex=%t", tc.name, vdom), func(t *testing.T) {
				env := testenv.New(t, 60, 3)
				defer env.Close()
				if vdom {
					root := element.Box()
					env.Mount(root)
					kitex.Render(KitexExitBar(tc.hints...), root)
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
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "example message") || kitelog.Logger().Handler() != slog.DiscardHandler {
		t.Fatal("unexpected log output or cleanup", string(data), err)
	}
}
