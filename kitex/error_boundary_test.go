package kitex_test

import (
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

func TestErrorBoundary_CatchesMountPanicAndRetries(t *testing.T) {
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

		return kitex.Text("retry")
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

	h := kitextest.Render(t, tree)

	// Sibling nodes render normally while the failed subtree shows its fallback.
	expectText(t, h, "before retry after")
	if errorReports != 1 || childLayoutEffects != 0 || childEffects != 0 {
		t.Fatalf(
			"unexpected counts on crash: reports=%d layouts=%d effects=%d",
			errorReports, childLayoutEffects, childEffects,
		)
	}

	shouldPanic = false
	resetFn()
	h.Flush()

	expectText(t, h, "before ready after")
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

	h := kitextest.Render(t, kitex.ErrorBoundary(props, panel()))

	expectText(t, h, "fallback")

	// Calling reset() from another goroutine must safely schedule recovery on the main loop.
	shouldPanic = false
	done := make(chan struct{})
	go func() {
		resetFn()
		close(done)
	}()
	<-done

	h.Flush()
	expectText(t, h, "recovered")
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

	h := kitextest.Render(t, renderTree(1))

	expectText(t, h, "error")

	// Re-rendering with identical ResetKeys keeps showing the fallback.
	shouldPanic = false
	h.Root.Render(renderTree(1))
	expectText(t, h, "error")

	// Changing ResetKeys automatically resets the boundary and re-mounts children.
	h.Root.Render(renderTree(2))
	expectText(t, h, "loaded")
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
		testBox(child()),
	)

	h := kitextest.Render(t, kitex.Fragment(boundary, sibling()))

	// Both the boundary's child and an outside sibling update in the same batch.
	setCrash(true)
	setSiblingDone(true)
	h.Flush()

	expectText(t, h, "failed sibling-ok")

	h.Root.Unmount()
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

		h := kitextest.Render(t, outer)

		expectText(t, h, "outer caught: fallback crash")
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

		h := kitextest.Render(t, outer)

		triggerCrash(true)
		h.Flush()

		expectText(t, h, "outer caught: fallback crash")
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

	h := kitextest.Render(t, renderTree(false))

	expectText(t, h, "a-inside child-z")

	h.Root.Render(renderTree(true))
	expectText(t, h, "a--z")
}

func TestErrorBoundary_PropagatesPanicWithoutBoundary(t *testing.T) {
	h := kitextest.Render(t, kitex.Empty())

	defer func() {
		if got := recover(); got != "unhandled" {
			t.Fatalf("expected panic %q, got %v", "unhandled", got)
		}
	}()

	crashing := kitex.FC("NoBoundary", func(kitex.NoProps) kitex.Node {
		panic("unhandled")
	})
	h.Root.Render(crashing())
	h.Flush()
}

func expectText(t *testing.T, h *kitextest.HostHarness, want string) {
	t.Helper()
	h.Flush()
	if got := h.Container.Text(); got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestHostBoundaryRetry(t *testing.T) {
	broken := true
	var retry func()
	child := kitex.FC("Child", func(kitex.NoProps) kitex.Node {
		if broken {
			panic("offline")
		}
		return label(labelProps{Value: "ready"})
	})
	boundary := kitex.ErrorBoundary(kitex.ErrorBoundaryProps{Fallback: func(err any, reset func()) kitex.Node {
		retry = reset
		return label(labelProps{Value: err.(string)})
	}}, child())
	h := kitextest.Render(t, boundary)
	if got := h.Container.Children[0].Value; got != "offline" {
		t.Fatalf("fallback = %q", got)
	}
	broken = false
	retry()
	h.Flush()
	if got := h.Container.Children[0].Value; got != "ready" {
		t.Fatalf("retry = %q", got)
	}
}
