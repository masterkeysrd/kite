package tui_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/mock"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/engine"
)

func TestErrorBoundary_ResetInDOMOnlyTree(t *testing.T) {
	doc := dom.NewDocument()
	container := element.NewBox(doc)
	doc.AppendChild(container)
	defer tui.Unmount(container)

	shouldPanic := true
	var resetFn func()

	child := kitex.FC("Child", func(kitex.NoProps) kitex.Node {
		if shouldPanic {
			panic("boom")
		}
		return kitex.Text("recovered")
	})

	tree := kitex.ErrorBoundary(
		kitex.ErrorBoundaryProps{
			Fallback: func(_ any, reset func()) kitex.Node {
				resetFn = reset
				return kitex.Text("fallback")
			},
		},
		child(),
	)

	tui.Render(tree, container)
	if got := container.TextContent(); got != "fallback" {
		t.Fatalf("initial text = %q, want %q", got, "fallback")
	}

	// Without a terminal scheduler, reset() must flush synchronously.
	shouldPanic = false
	resetFn()

	if got := container.TextContent(); got != "recovered" {
		t.Fatalf("text after reset = %q, want %q", got, "recovered")
	}
}

func TestErrorBoundary_SkipsResetOnClosedTerminal(t *testing.T) {
	eng := engine.New(mock.New(40, 10), engine.Options{})
	container := element.NewBox(eng.Document())
	eng.Document().AppendChild(container)

	root := tui.CreateRootIn(container)
	defer root.Unmount()

	shouldPanic := true
	remounted := false
	var resetFn func()

	child := kitex.FC("Child", func(kitex.NoProps) kitex.Node {
		if shouldPanic {
			panic("boom")
		}
		remounted = true
		return kitex.Text("recovered")
	})

	root.Render(kitex.ErrorBoundary(
		kitex.ErrorBoundaryProps{
			Fallback: func(_ any, reset func()) kitex.Node {
				resetFn = reset
				return kitex.Text("fallback")
			},
		},
		child(),
	))

	shouldPanic = false
	resetFn()
	eng.Stop()

	// Drain any queued dirty flush after Stop() — the closed terminal must skip retry.
	eng.Frame()
	if remounted {
		t.Fatal("expected boundary retry to be skipped on a closed terminal")
	}
}
