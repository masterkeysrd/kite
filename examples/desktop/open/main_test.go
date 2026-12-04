package main

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/masterkeysrd/kite/desktop/desktoptest"
)

func TestLauncherRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		type call struct{ id, target string }
		calls := make(chan call, 4)
		release := make(chan struct{}, 1)
		stub := func(id string, err error) action {
			return func(ctx context.Context, target string) error {
				calls <- call{id, target}
				select {
				case <-release:
					return err
				case <-ctx.Done():
					return ctx.Err()
				}
			}
		}

		env := desktoptest.New(t, width, height)
		revealErr := errors.New("file manager unavailable")
		env.Render(App.Props(AppProps{
			OpenURL:  stub("open-url", nil),
			OpenPath: stub("open-path", nil),
			Reveal:   stub("reveal-path", revealErr),
		}))
		status := desktoptest.Expect(t, env.GetNodeByID("status"))
		path := desktoptest.Expect(t, env.GetNodeByID("local-path"))
		path.ToHaveValue("README.md")
		synctest.Wait()
		if len(calls) != 0 {
			t.Fatal("rendering the launcher dispatched an action")
		}

		for _, tc := range []struct {
			id, target, label, result string
			edit                      bool
		}{
			{
				id:     "open-url",
				target: "https://masterkeysrd.github.io/kite/",
				label:  "Open documentation",
				result: "Open documentation: request sent.",
			},
			{
				id:     "open-path",
				target: "README.md",
				label:  "Open path",
				result: "Open path: request sent.",
			},
			{
				id:     "reveal-path",
				target: "docs/My Notes.md",
				label:  "Reveal path",
				result: "Reveal path: file manager unavailable",
				edit:   true,
			},
		} {
			if tc.edit {
				click(t, env, "local-path")
				env.Play("<Ctrl+a>", tc.target, "<Enter>")
				path.ToHaveValue(tc.target)
				synctest.Wait()
				if len(calls) != 0 {
					t.Fatal("editing the path dispatched an action")
				}
			}

			click(t, env, tc.id)
			status.ToHaveTextContent(tc.label + ": sending request…")
			synctest.Wait()
			if n := len(calls); n != 1 {
				t.Fatalf("%s dispatched %d actions, want 1", tc.id, n)
			}
			if got, want := <-calls, (call{tc.id, tc.target}); got != want {
				t.Errorf("dispatched %+v, want %+v", got, want)
			}
			release <- struct{}{}
			synctest.Wait()
			env.Flush()
			status.ToHaveTextContent(tc.result)
		}

		click(t, env, "local-path")
		env.Play("<Ctrl+a>", "<Backspace>")
		click(t, env, "open-path")
		status.ToHaveTextContent("Enter a local path.")
		synctest.Wait()
		if len(calls) != 0 {
			t.Fatal("opening a blank path dispatched an action")
		}
	})
}

func click(t *testing.T, env *desktoptest.Environment, id string) {
	t.Helper()
	node := env.GetNodeByID(id)
	if node == nil {
		t.Fatalf("missing %q", id)
	}
	bounds, ok := node.GetBoundingClientRect()
	if !ok || bounds.Size.Width <= 0 || bounds.Size.Height <= 0 {
		t.Fatalf("%s has no clickable bounds: %+v", id, bounds)
	}
	x := bounds.Origin.X + bounds.Size.Width/2
	y := bounds.Origin.Y + bounds.Size.Height/2
	env.Click(x, y)
}
