package ui_test

import (
	"context"
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
)

func TestDefaultBodyFillsViewport(t *testing.T) {
	env := termtest.New(t, 80, 24)
	doc := env.Document()
	body := doc.Body()
	for _, size := range []geom.Size{{Width: 80, Height: 24}, {Width: 42, Height: 9}} {
		env.Resize(int(size.Width), int(size.Height))
		env.Flush()
		rect, ok := doc.Layout().GetBoundingClientRect(body)
		if !ok || rect != (geom.Rect{Size: size}) {
			t.Errorf("body bounds = %v, found = %v, want viewport %v", rect, ok, size)
		}
	}
}

func TestBodyRootStop(t *testing.T) {
	for _, mode := range []string{"stop", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			env := termtest.New(t, 40, 10)
			eng := env.Engine
			body := eng.Document().Body()
			cleanups := 0
			content := kitex.FC("Content", func(kitex.NoProps) kitex.Node {
				kitex.UseEffectCleanup(func() func() {
					return func() {
						cleanups++
					}
				})
				return kitex.Text("mounted")
			})
			root := ui.CreateRoot(body)
			root.Render(content())
			env.Flush()
			termtest.ExpectScreen(t, env).ToContainText("mounted")
			if eng.Document().Body() != body || body.FirstChild() == nil || cleanups != 0 {
				t.Fatal("expected live content in the original body")
			}
			eng.OnStop(func() {
				if body.FirstChild() != nil {
					t.Error("body still has children after root cleanup")
				}
			})
			if mode == "cancel" {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				eng.PostMacro(cancel)
				if err := eng.Run(ctx); !errors.Is(err, context.Canceled) {
					t.Fatalf("Run returned %v, want context cancellation", err)
				}
			} else {
				eng.Stop()
			}
			if cleanups != 1 {
				t.Errorf("effect cleanups = %d, want 1", cleanups)
			}
		})
	}
}

func TestAppRootSurvivesStop(t *testing.T) {
	env := termtest.New(t, 40, 10)
	pane := element.Box()
	env.Document().Body().AppendChild(pane)
	root := ui.CreateRoot(pane)
	root.Render(kitex.Text("owned"))
	env.Flush()
	termtest.ExpectScreen(t, env).ToContainText("owned")
	child := pane.FirstChild()
	env.Engine.Stop()
	if child == nil || pane.FirstChild() != child || !pane.IsConnected() {
		t.Fatal("engine stop removed app-owned content")
	}
	root.Unmount()
	if pane.FirstChild() != nil || !pane.IsConnected() {
		t.Fatal("Unmount must clear the content but retain the pane")
	}
}
