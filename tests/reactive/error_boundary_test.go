package reactive_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/mock"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/engine"
	"github.com/masterkeysrd/kite/ports/tui/tuitest"
)

func TestErrorBoundary_CatchesMountPanicAndResetsOnClick(t *testing.T) {
	shouldPanic := true
	errorReports := 0
	childLayoutEffects := 0
	childEffects := 0
	fallbackCleanups := 0

	var resetFn func()

	preview := kitex.FC("Preview", func(kitex.NoProps) kitex.Node {
		kitex.UseLayoutEffect(func() {
			childLayoutEffects++
		})
		kitex.UseEffect(func() {
			childEffects++
		})

		if shouldPanic {
			panic("preview crashed")
		}
		return kitex.Text("ready")
	})

	retryFallback := kitex.FC("RetryFallback", func(kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() {
				fallbackCleanups++
			}
		})

		return tui.Button(
			tui.ButtonProps{OnPress: resetFn},
			kitex.Text("retry"),
		)
	})

	props := kitex.ErrorBoundaryProps{
		OnError: func(err any, stack []byte) {
			errorReports++
			if err != "preview crashed" || len(stack) == 0 {
				t.Fatalf("unexpected OnError args: err=%v stackLen=%d", err, len(stack))
			}
		},
		Fallback: func(_ any, reset func()) kitex.Node {
			resetFn = reset
			return retryFallback()
		},
	}

	tree := kitex.Fragment(
		kitex.Text("before "),
		kitex.ErrorBoundary(props, preview()),
		kitex.Text(" after"),
	)

	h := tuitest.Render(t, tree)
	defer h.Unmount()

	// Sibling nodes render normally while the failed subtree shows its fallback.
	h.Expect(h.Container).ToHaveTextContent("before retry after")
	if errorReports != 1 || childLayoutEffects != 0 || childEffects != 0 {
		t.Fatalf(
			"unexpected counts on crash: reports=%d layouts=%d effects=%d",
			errorReports, childLayoutEffects, childEffects,
		)
	}

	// Recover by clicking the fallback's Retry button.
	shouldPanic = false
	h.ClickByText("retry")

	h.Expect(h.Container).ToHaveTextContent("before ready after")
	if childLayoutEffects != 1 || childEffects != 1 || fallbackCleanups != 1 {
		t.Fatalf(
			"unexpected counts after reset: layouts=%d effects=%d fallbackCleanups=%d",
			childLayoutEffects, childEffects, fallbackCleanups,
		)
	}
}

func TestErrorBoundary_ResetFromBackgroundGoroutine(t *testing.T) {
	shouldPanic := true
	var resetFn func()

	panel := kitex.FC("Panel", func(kitex.NoProps) kitex.Node {
		if shouldPanic {
			panic("boom")
		}
		return kitex.Text("recovered")
	})

	props := kitex.ErrorBoundaryProps{
		Fallback: func(_ any, reset func()) kitex.Node {
			resetFn = reset
			return kitex.Text("fallback")
		},
	}

	h := tuitest.Render(t, kitex.ErrorBoundary(props, panel()))
	defer h.Unmount()

	h.Expect(h.Container).ToHaveTextContent("fallback")

	// Calling reset() from another goroutine must safely schedule recovery on the main loop.
	shouldPanic = false
	done := make(chan struct{})
	go func() {
		resetFn()
		close(done)
	}()
	<-done

	h.Flush()
	h.Expect(h.Container).ToHaveTextContent("recovered")
}

func TestErrorBoundary_ResetsWhenResetKeysChange(t *testing.T) {
	shouldPanic := true

	panel := kitex.FC("Panel", func(kitex.NoProps) kitex.Node {
		if shouldPanic {
			panic("boom")
		}
		return kitex.Text("loaded")
	})

	renderTree := func(docID int) kitex.Node {
		props := kitex.ErrorBoundaryProps{
			ResetKeys: []any{docID},
			Fallback: func(_ any, _ func()) kitex.Node {
				return kitex.Text("error")
			},
		}
		return kitex.ErrorBoundary(props, panel())
	}

	h := tuitest.Render(t, renderTree(1))
	defer h.Unmount()

	h.Expect(h.Container).ToHaveTextContent("error")

	// Re-rendering with identical ResetKeys keeps showing the fallback.
	shouldPanic = false
	h.Rerender(renderTree(1))
	h.Expect(h.Container).ToHaveTextContent("error")

	// Changing ResetKeys automatically resets the boundary and re-mounts children.
	h.Rerender(renderTree(2))
	h.Expect(h.Container).ToHaveTextContent("loaded")
}

func TestErrorBoundary_CatchesDirtyChildRerenderPanic(t *testing.T) {
	var setCrash kitex.StateSetter[bool]
	var setSiblingDone kitex.StateSetter[bool]

	childCleanups := 0
	fallbackCleanups := 0

	child := kitex.FC("Child", func(kitex.NoProps) kitex.Node {
		crashed, setCrashed := kitex.UseState(false)
		setCrash = setCrashed

		kitex.UseLayoutEffectCleanup(func() func() {
			return func() {
				childCleanups++
			}
		})

		if crashed() {
			panic("state update crash")
		}
		return kitex.Text("healthy")
	})

	sibling := kitex.FC("Sibling", func(kitex.NoProps) kitex.Node {
		done, setDone := kitex.UseState(false)
		setSiblingDone = setDone

		if done() {
			return kitex.Text(" sibling-ok")
		}
		return kitex.Empty()
	})

	fallback := kitex.FC("Fallback", func(kitex.NoProps) kitex.Node {
		kitex.UseLayoutEffectCleanup(func() func() {
			return func() {
				fallbackCleanups++
			}
		})
		return kitex.Text("failed")
	})

	boundary := kitex.ErrorBoundary(
		kitex.ErrorBoundaryProps{
			Fallback: func(_ any, _ func()) kitex.Node {
				return fallback()
			},
		},
		tui.Box(tui.BoxProps{}, child()),
	)

	h := tuitest.Render(t, kitex.Fragment(boundary, sibling()))

	// Both the boundary's child and an outside sibling update in the same batch.
	setCrash(true)
	setSiblingDone(true)
	h.Flush()

	h.Expect(h.Container).ToHaveTextContent("failed sibling-ok")

	h.Unmount()
	if childCleanups != 1 || fallbackCleanups != 1 {
		t.Fatalf("cleanups: child=%d fallback=%d, want 1 and 1", childCleanups, fallbackCleanups)
	}
}

func TestErrorBoundary_FallbackPanicPropagatesToOuterBoundary(t *testing.T) {
	t.Run("during initial mount", func(t *testing.T) {
		broken := kitex.FC("Broken", func(kitex.NoProps) kitex.Node {
			panic("inner crash")
		})

		inner := kitex.ErrorBoundary(
			kitex.ErrorBoundaryProps{
				Fallback: func(_ any, _ func()) kitex.Node {
					panic("fallback crash")
				},
			},
			broken(),
		)

		outer := kitex.ErrorBoundary(
			kitex.ErrorBoundaryProps{
				Fallback: func(err any, _ func()) kitex.Node {
					return kitex.Textf("outer caught: %v", err)
				},
			},
			inner,
		)

		h := tuitest.Render(t, outer)
		defer h.Unmount()

		h.Expect(h.Container).ToHaveTextContent("outer caught: fallback crash")
	})

	t.Run("during dirty child rerender", func(t *testing.T) {
		var triggerCrash kitex.StateSetter[bool]

		broken := kitex.FC("Broken", func(kitex.NoProps) kitex.Node {
			crashed, setCrashed := kitex.UseState(false)
			triggerCrash = setCrashed

			if crashed() {
				panic("inner crash")
			}
			return kitex.Text("ok")
		})

		inner := kitex.ErrorBoundary(
			kitex.ErrorBoundaryProps{
				Fallback: func(_ any, _ func()) kitex.Node {
					panic("fallback crash")
				},
			},
			broken(),
		)

		outer := kitex.ErrorBoundary(
			kitex.ErrorBoundaryProps{
				Fallback: func(err any, _ func()) kitex.Node {
					return kitex.Textf("outer caught: %v", err)
				},
			},
			inner,
		)

		h := tuitest.Render(t, outer)
		defer h.Unmount()

		triggerCrash(true)
		h.Flush()

		h.Expect(h.Container).ToHaveTextContent("outer caught: fallback crash")
	})
}

func TestErrorBoundary_CatchesParentUpdatePanicWithNilFallback(t *testing.T) {
	child := kitex.FC("Changing", func(shouldPanic bool) kitex.Node {
		if shouldPanic {
			panic("update crash")
		}
		return kitex.Text("child")
	})

	renderTree := func(shouldPanic bool) kitex.Node {
		boundary := kitex.ErrorBoundary(
			kitex.ErrorBoundaryProps{},
			kitex.Text("inside "),
			child.Props(shouldPanic),
		)
		return kitex.Fragment(kitex.Text("a-"), boundary, kitex.Text("-z"))
	}

	h := tuitest.Render(t, renderTree(false))
	defer h.Unmount()

	h.Expect(h.Container).ToHaveTextContent("a-inside child-z")

	h.Rerender(renderTree(true))
	h.Expect(h.Container).ToHaveTextContent("a--z")
}

func TestErrorBoundary_PropagatesPanicWithoutBoundary(t *testing.T) {
	h := tuitest.Render(t, kitex.Empty())
	defer h.Unmount()

	defer func() {
		if got := recover(); got != "unhandled" {
			t.Fatalf("expected panic %q, got %v", "unhandled", got)
		}
	}()

	crashing := kitex.FC("NoBoundary", func(kitex.NoProps) kitex.Node {
		panic("unhandled")
	})
	h.Rerender(crashing())
}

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
