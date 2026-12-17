package term_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/ui"
)

func TestErrorBoundary_ResetInDOMOnlyTree(t *testing.T) {
	doc := dom.NewDocument()
	container := element.NewBox(doc)
	doc.AppendChild(container)

	root := ui.CreateRoot(container)
	defer root.Unmount()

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

	root.Render(tree)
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
	eng := term.New(headless.New(40, 10))
	container := element.NewBox(eng.Document())
	eng.Document().AppendChild(container)

	root := ui.CreateRoot(container)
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
	eng.Frame()
	if resetFn == nil {
		t.Fatal("initial render did not install the boundary reset")
	}

	shouldPanic = false
	resetFn()
	eng.Stop()

	// Drain any queued dirty flush after Stop() — the closed terminal must skip retry.
	eng.Frame()
	if remounted {
		t.Fatal("expected boundary retry to be skipped on a closed terminal")
	}
}
