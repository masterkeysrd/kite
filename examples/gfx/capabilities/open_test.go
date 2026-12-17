package main

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

func TestLauncherRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		type call struct{ id, target string }
		calls := make(chan call, 4)
		release := make(chan struct{}, 1)
		stub := func(id string, err error) openAction {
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

		env := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
		})
		revealErr := errors.New("file manager unavailable")
		uitest.Mount(t, env, App.Props(AppProps{
			Store: newCapabilitiesStore(),
			Actions: hostActions{
				OpenURL:    stub("open-url", nil),
				OpenPath:   stub("open-path", nil),
				RevealPath: stub("open-reveal-path", revealErr),
			},
		}))

		if env.GetNodeByID("overview-open") == nil {
			t.Fatal("expected the launcher overview card in the All tab")
		}
		env.User().Click(env.Screen().GetByID("nav-open"))

		status := domtest.Expect(t, env.GetNodeByID("open-status"))
		urlInput := domtest.Expect(t, env.GetNodeByID("open-url-input"))
		path := domtest.Expect(t, env.GetNodeByID("open-local-path"))
		urlInput.ToHaveValue(openDocsURL)
		path.ToHaveValue(openDefaultPath)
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
				id:     "open-reveal-path",
				target: "docs/My Notes.md",
				label:  "Reveal path",
				result: "Reveal path: file manager unavailable",
				edit:   true,
			},
		} {
			if tc.edit {
				env.User().Click(env.Screen().GetByID("open-local-path"))
				env.Play("<Ctrl+a>", tc.target, "<Enter>")
				path.ToHaveValue(tc.target)
				synctest.Wait()
				if len(calls) != 0 {
					t.Fatal("editing the path dispatched an action")
				}
			}

			env.User().Click(env.Screen().GetByID(tc.id))
			status.ToHaveExactTextContent(tc.label + ": sending request…")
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
			status.ToHaveExactTextContent(tc.result)
			domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
				ToHaveTextContent(tc.result)
		}

		// Preset chip updates input without dispatching.
		env.User().Click(env.Screen().GetByID("open-preset-gomod"))
		path.ToHaveValue("go.mod")
		synctest.Wait()
		if len(calls) != 0 {
			t.Fatal("selecting preset dispatched an action")
		}

		// Blank local path shows validation message without dispatching.
		env.User().Click(env.Screen().GetByID("open-local-path"))
		env.Play("<Ctrl+a>", "<Backspace>")
		env.User().Click(env.Screen().GetByID("open-path"))
		status.ToHaveExactTextContent("Enter a local path.")
		synctest.Wait()
		if len(calls) != 0 {
			t.Fatal("opening a blank path dispatched an action")
		}

		// Blank URL shows validation message without dispatching.
		env.User().Click(env.Screen().GetByID("open-url-input"))
		env.Play("<Ctrl+a>", "<Backspace>")
		env.User().Click(env.Screen().GetByID("open-url"))
		status.ToHaveExactTextContent("Enter a URL.")
		synctest.Wait()
		if len(calls) != 0 {
			t.Fatal("opening a blank URL dispatched an action")
		}
	})
}
