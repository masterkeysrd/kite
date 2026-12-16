package kitex_test

import (
	"fmt"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

func TestUseLayoutEffect_ReentrancyCap(t *testing.T) {
	root := newTestRoot(t)

	renderCount := 0
	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		renderCount++
		_, setVal := kitex.UseState(0)

		kitex.UseLayoutEffectEveryRender(func() {
			setVal(renderCount) // Infinite loop trigger
		})

		return testBox()
	})

	root.Render(comp())

	// Initial render + 10 re-renders = 11 total renders (cap at 10 iterations)
	if renderCount != 11 {
		t.Errorf("expected renderCount to be capped at 11, got %d", renderCount)
	}
}

func TestFlushBeforeRender_Guarantee(t *testing.T) {
	root := newTestRoot(t)
	root.host.Loop = new(kitextest.Scheduler)

	var setTrigger func(int)
	effectRan := false
	renderedVal := -1

	comp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		val, set := kitex.UseState(0)
		setTrigger = set

		kitex.UseEffect(func() {
			effectRan = true
		})

		renderedVal = val()
		if val() > 0 {
			if !effectRan {
				t.Error("expected effect from mount to run before the second render")
			}
		}

		return testBox()
	})

	root.Render(comp())
	// Do NOT call scheduler.Flush().
	// Trigger state update
	setTrigger(1)

	if renderedVal != 1 {
		t.Errorf("expected to have rendered val 1, got %d", renderedVal)
	}
	if !effectRan {
		t.Error("expected effect to have run")
	}
}

func TestHostWindowsHaveIndependentDirtyQueues(t *testing.T) {
	newWindow := func() (*kitextest.HostHarness, kitex.StateSetter[int]) {
		var increment kitex.StateSetter[int]
		counter := kitex.FC("Counter", func(kitex.NoProps) kitex.Node {
			value, set := kitex.UseState(0)
			increment = set
			return label(labelProps{Value: strconv.Itoa(value())})
		})
		h := kitextest.Render(t, counter())
		return h, increment
	}
	left, setLeft := newWindow()
	right, setRight := newWindow()
	var workers sync.WaitGroup
	for range 50 {
		workers.Go(func() { setLeft.Update(func(n int) int { return n + 1 }) })
		workers.Go(func() { setRight.Update(func(n int) int { return n + 2 }) })
	}
	workers.Wait()
	left.Flush()
	if got := left.Container.Children[0].Value; got != "50" {
		t.Fatalf("left window = %s, want 50", got)
	}
	if got := right.Container.Children[0].Value; got != "0" {
		t.Fatalf("flushing left also updated right: %s", got)
	}
	right.Flush()
	if got := right.Container.Children[0].Value; got != "100" {
		t.Fatalf("right window = %s, want 100", got)
	}
}

func TestHostUpdatesDuringRender(t *testing.T) {
	entered, resume := make(chan struct{}), make(chan struct{})
	var leftSetter, rightSetter kitex.StateSetter[int]

	leftApp := kitex.FC("Left", func(kitex.NoProps) kitex.Node {
		get, set := kitex.UseState(0)
		leftSetter = set
		value := get()
		if value == 1 {
			close(entered)
			<-resume
		}
		return label(labelProps{Value: strconv.Itoa(value)})
	})
	rightApp := kitex.FC("Right", func(kitex.NoProps) kitex.Node {
		get, set := kitex.UseState(0)
		rightSetter = set
		return label(labelProps{Value: strconv.Itoa(get())})
	})

	left := kitextest.Render(t, leftApp())
	right := kitextest.Render(t, rightApp())
	setLeft, setRight := leftSetter, rightSetter
	setLeft(1)
	done := make(chan struct{})
	go func() {
		left.Flush()
		close(done)
	}()

	<-entered
	setLeft(2)
	setRight(3)
	close(resume)
	<-done

	if got := left.Container.Children[0].Value; got != "2" {
		t.Fatalf("lost mid-render update: left = %s", got)
	}
	if got := right.Container.Children[0].Value; got != "0" {
		t.Fatalf("left flush consumed right update: right = %s", got)
	}

	right.Flush()
	if got := right.Container.Children[0].Value; got != "3" {
		t.Fatalf("right update was stranded: right = %s", got)
	}
}

func TestRootScheduledRender(t *testing.T) {
	for _, mode := range []string{"flush", "unmount"} {
		t.Run(mode, func(t *testing.T) {
			h := new(kitextest.MemoryHost)
			container := new(kitextest.MemoryNode)
			root := kitex.CreateRoot(h, container)
			defer root.Unmount()
			var order []string
			app := kitex.FC("Scheduled", func(kitex.NoProps) kitex.Node {
				order = append(order, "render")
				kitex.UseLayoutEffectEveryRender(func() {
					order = append(order, container.Text(), "layout")
				})
				return kitex.Text("committed")
			})
			root.Render(app())
			root.Render(app())
			if len(order) != 0 || len(container.Children) != 0 {
				t.Fatal("render ran before host task")
			}
			want := []string{"render", "committed", "layout"}
			if mode == "unmount" {
				root.Unmount()
				want = nil
			}
			h.Flush()
			if !slices.Equal(order, want) {
				t.Errorf("order %v, want %v", order, want)
			}
		})
	}
}

func TestReconcilerStateUpdateDirtyReRender(t *testing.T) {
	root := newTestRoot(t)

	var setCounter func(int)

	CounterComponent := kitex.FC("CounterComponent", func(props kitex.NoProps) kitex.Node {
		getVal, setVal := kitex.UseState(0)
		setCounter = setVal
		return testSpan(testProps{ID: "count-span"},
			kitex.Text(fmt.Sprintf("Count: %d", getVal())),
		)
	})

	// Initial render
	root.Render(CounterComponent())

	spanReal := root.container.First()
	if spanReal.First().Value != "Count: 0" {
		t.Errorf("expected 'Count: 0', got %s", spanReal.First().Value)
	}

	// Trigger state update
	setCounter(5)

	// Since state update is reactive (it schedules reconciliation in OnComponentDirty),
	// it should have updated the DOM automatically!
	if spanReal.First().Value != "Count: 5" {
		t.Errorf("expected reactive update to 'Count: 5', got %s", spanReal.First().Value)
	}
}

func TestReconcilerDirtyBufferSharing(t *testing.T) {
	root := newTestRoot(t)

	var runCountA int
	var runCountB int
	var runCountC int
	var runCountD int
	var runCountE int

	var setA func(int)
	var setB func(int)
	var setC func(int)
	var setD func(int)
	var setE func(int)

	CompE := kitex.FC("CompE", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(0)
		setE = set
		runCountE++
		return testSpan(testProps{ID: fmt.Sprintf("e-%d", state())})
	})

	CompD := kitex.FC("CompD", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(0)
		setD = set
		runCountD++
		return testSpan(testProps{ID: fmt.Sprintf("d-%d", state())})
	})

	CompC := kitex.FC("CompC", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(0)
		setC = set
		runCountC++
		return testSpan(testProps{ID: fmt.Sprintf("c-%d", state())})
	})

	CompB := kitex.FC("CompB", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(0)
		setB = set
		runCountB++
		if state() > 0 {
			// Trigger two state updates to overwrite index 1 (CompA)
			setC(1)
			setE(1)
		}
		return testSpan(testProps{ID: fmt.Sprintf("b-%d", state())})
	})

	CompA := kitex.FC("CompA", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(0)
		setA = set
		runCountA++
		return testSpan(testProps{ID: fmt.Sprintf("a-%d", state())})
	})

	// Root triggers queueing
	var setTrigger func(bool)

	Root := kitex.FC("Root", func(props kitex.NoProps) kitex.Node {
		state, set := kitex.UseState(false)
		setTrigger = set
		kitex.UseLayoutEffect(func() {
			if state() {
				// Queue B, A, D
				setB(1)
				setA(1)
				setD(1)
			}
		}, state())
		return testBox(CompB(),
			CompA(),
			CompD(),
			CompC(),
			CompE(),
		)
	})

	root.Render(Root())

	// Reset counters
	runCountA = 0
	runCountB = 0
	runCountC = 0
	runCountD = 0
	runCountE = 0

	// Trigger layout effect to queue B, A, D
	setTrigger(true)

	// Kick off the dirty loop
	setB(2)

	if runCountA == 0 {
		t.Errorf("CompA was skipped during dirty component processing (likely due to dirty queue buffer sharing corruption)!")
	}
	if runCountB == 0 {
		t.Errorf("CompB was not processed!")
	}
	if runCountD == 0 {
		t.Errorf("CompD was not processed!")
	}
}

// A component flagged dirty while it is being rendered must still be re-rendered.
//
// This reproduces the interleaving a worker goroutine produces: a state change
// starts a flush, the flush swaps the component out of the dirty queue and
// renders it, and a second state change lands while that render is running. The
// dirty flag used to be cleared after ReRender, which erased the second flag;
// the re-queued component was then skipped as clean and the update was dropped
// silently.

func TestDirtyDuringRenderIsNotLost(t *testing.T) {
	root := newTestRoot(t)

	renderCount := 0
	var setVal func(int)

	comp := kitex.FC("FlagDuringRender", func(_ kitex.NoProps) kitex.Node {
		val, setter := kitex.UseState(0)
		setVal = setter
		renderCount++

		// Re-flag exactly once, from inside a flush-driven render.
		if val() == 1 {
			setter(7)
		}

		return testBox(kitex.Text(strconv.Itoa(val())))
	})

	root.Render(comp())
	if renderCount != 1 {
		t.Fatalf("expected 1 render on mount, got %d", renderCount)
	}

	// External state change drives the flush during which the component
	// re-flags itself.
	setVal(1)

	if renderCount < 3 {
		t.Fatalf("expected the flag raised during the flush render to trigger another pass, got %d render(s)", renderCount)
	}

	box := root.container.First()
	if got := collectChildText(box); got != "7" {
		t.Errorf("expected the value flagged during render to reach the DOM, got %q", got)
	}
}
