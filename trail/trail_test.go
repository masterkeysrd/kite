package trail_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"weak"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/kites"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/mock"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/trail"
)

func TestTrail_New_DynamicFrames(t *testing.T) {
	var updateCount func(int)

	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		count, setCount := kitex.UseState(2)
		updateCount = setCount

		c := count()
		boxes := make([]kitex.Node, c)
		for i := range c {
			boxes[i] = term.Box(term.BoxProps{
				Style: style.S().Height(style.Cells(1)),
			}, kitex.Text("Line"))
		}
		return term.Box(term.BoxProps{}, boxes...)
	})

	b := mock.New(80, 24)
	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}

	inst.Frame()

	frame1 := b.LastFrame().Surface
	if frame1 == nil {
		t.Fatalf("expected a rendered frame")
	}
	if frame1.Height != 2 {
		t.Errorf("expected 2-row initial frame, got %d", frame1.Height)
	}

	// Dynamically grow to 4 rows
	updateCount(4)
	inst.Frame()

	frame2 := b.LastFrame().Surface
	if frame2.Height != 4 {
		t.Errorf("expected 4-row frame after growing, got %d", frame2.Height)
	}

	// Dynamically shrink to 1 row
	updateCount(1)
	inst.Frame()

	frame3 := b.LastFrame().Surface
	if frame3.Height != 1 {
		t.Errorf("expected 1-row frame after shrinking, got %d", frame3.Height)
	}
}

func TestTrailStaticReleasesBox(t *testing.T) {
	for _, items := range [][]string{{"one"}, {"one", "two"}} {
		t.Run(fmt.Sprint(len(items)), func(t *testing.T) {
			var box weak.Pointer[element.BoxElement]
			probe := kitex.FC("StaticProbe", func(value string) kitex.Node {
				ref := kitex.UseRef[dom.Element](nil)
				kitex.UseLayoutEffect(func() {
					if ref.Current == nil || ref.Current.Parent() == nil {
						return
					}
					if parent := ref.Current.Parent().Parent(); parent != nil {
						outer, _ := parent.EventTarget().(*element.BoxElement)
						box = weak.Make(outer)
					}
				})
				return term.Box(term.BoxProps{Ref: ref}, kitex.Text(value))
			})
			app := trail.Static(items, func(value string, _ int) kitex.Node {
				return probe.Props(value)
			})
			b := mock.New(80, 24)
			inst, err := trail.New(app, trail.WithBackend(b))
			if err != nil {
				t.Fatal(err)
			}
			inst.Frame()
			if box == (weak.Pointer[element.BoxElement]{}) || len(b.InsertedAbove) != len(items) {
				t.Fatal("Static box did not mount and flush")
			}
			for range 5 {
				runtime.GC()
			}
			if box.Value() != nil {
				t.Error("flushed Static box retained")
			}
			runtime.KeepAlive(inst)
		})
	}
}

func TestStaticFlushHeapIsBounded(t *testing.T) {
	const warmup, measured = 200, 2000
	// Allow room for text scrollback lines counted by trail and GC noise,
	// not a DOM or render object tree per flushed item.
	const maxBytesPerItem = 256

	label := style.S().Bold(true)
	message := style.S().Italic(true)
	plain := kitex.FC("PlainRow", func(text string) kitex.Node {
		return term.Box(term.BoxProps{},
			term.Box(term.BoxProps{},
				term.Span.Style(label,
					kitex.Text("worker: "),
				),
				term.Span.Style(message,
					kitex.Text(text),
				),
			),
		)
	})
	nested := kitex.FC("NestedRow", func(text string) kitex.Node {
		return term.Box(term.BoxProps{},
			term.Box(term.BoxProps{},
				term.Span.Style(label,
					kitex.Text("worker: "),
					term.Span.Style(message,
						kitex.Text(text),
					),
				),
			),
		)
	})
	for _, tc := range []struct {
		name  string
		row   kitex.Component[string]
		batch int
		live  bool
	}{
		{"plain/1", plain, 1, false},
		{"plain/20", plain, 20, false},
		{"nested/1", nested, 1, false},
		{"nested/20", nested, 20, false},
		{"live/1", nested, 1, true},
		{"live/20", nested, 20, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := make([]int, warmup+measured)
			var advance func(int)
			var displayed int
			status := kitex.FC("Status", func(n int) kitex.Node {
				displayed = n
				return nested.Props(fmt.Sprintf("processed %d", n))
			})
			app := kitex.FC("Log", func(_ kitex.NoProps) kitex.Node {
				count, setCount := kitex.UseState(0)
				advance = setCount
				n := count()
				logRows := trail.Static(items[:n], func(_ int, index int) kitex.Node {
					return tc.row.Props(fmt.Sprintf("completed job %d", index))
				})
				if !tc.live {
					return logRows
				}
				return kitex.Fragment(logRows, status.Props(n))
			})
			b := mock.New(48, 8)
			inst, err := trail.New(app(), trail.WithBackend(b))
			if err != nil {
				t.Fatal(err)
			}
			defer inst.Unmount()
			inst.Frame()
			flush := func(start, end int) {
				for n := start + tc.batch; n <= end; n += tc.batch {
					advance(n)
					inst.Frame()
					if got := len(b.InsertedAbove); got != tc.batch {
						t.Fatalf("at %d: flushed %d, want %d", n, got, tc.batch)
					}
					if tc.live && displayed != n {
						t.Fatalf("status shows %d, want %d", displayed, n)
					}
					b.InsertedAbove = nil
					b.Frames = nil
				}
			}
			flush(0, warmup)
			before := staticLiveHeap()
			flush(warmup, warmup+measured)
			after := staticLiveHeap()
			runtime.KeepAlive(inst)
			growth := float64(after-before) / measured
			t.Logf("heap %d -> %d: %.2f bytes/item", before, after, growth)
			if growth >= maxBytesPerItem {
				t.Errorf("growth %.2f bytes/item, want < %d", growth, maxBytesPerItem)
			}
		})
	}
}

func staticLiveHeap() int64 {
	runtime.GC()
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return int64(stats.HeapAlloc)
}

func TestTrail_Static(t *testing.T) {
	var addItems func(...string)
	var updateProgress func(string)

	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		items, setItems := kitex.UseState([]string{"task 1", "task 2"})
		addItems = func(newItems ...string) {
			prev := items()
			cp := make([]string, len(prev)+len(newItems))
			copy(cp, prev)
			copy(cp[len(prev):], newItems)
			setItems(cp)
		}
		progress, setProgress := kitex.UseState("Progress: 50%")
		updateProgress = func(p string) {
			setProgress(p)
		}

		return kitex.Fragment(
			trail.Static(items(), func(item string, index int) kitex.Node {
				return term.Box(term.BoxProps{
					Style: style.S().Height(style.Cells(1)),
				}, kitex.Text(item))
			}),
			term.Box(term.BoxProps{
				Style: style.S().Height(style.Cells(1)),
			}, kitex.Text(progress())),
		)
	})

	b := mock.New(80, 24)
	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}

	inst.Frame()

	// Static initial items (2) must have been flushed to InsertedAbove
	if len(b.InsertedAbove) != 2 {
		t.Fatalf("expected 2 items flushed to InsertedAbove, got %d", len(b.InsertedAbove))
	}
	if b.InsertedAbove[0].Height != 1 {
		t.Errorf("expected first inserted buffer height 1, got %d", b.InsertedAbove[0].Height)
	}
	if b.InsertedAbove[0].CellAt(0, 0).Content != "t" {
		t.Errorf("expected 't' in first inserted buffer, got %q", b.InsertedAbove[0].CellAt(0, 0).Content)
	}

	// Live inline frame only contains the progress box (height 1)
	frame1 := b.LastFrame().Surface
	if frame1.Height != 1 {
		t.Errorf("expected live frame height 1, got %d", frame1.Height)
	}
	if frame1.CellAt(0, 0).Content != "P" {
		t.Errorf("expected live frame to show 'Progress...', got %q", frame1.CellAt(0, 0).Content)
	}

	// Append a new item "task 3"
	addItems("task 3")
	updateProgress("Progress: 75%")
	inst.Frame()

	// Only task 3 should have been appended (total 3 in InsertedAbove)
	if len(b.InsertedAbove) != 3 {
		t.Fatalf("expected 3 items flushed to InsertedAbove after adding task 3, got %d", len(b.InsertedAbove))
	}
	if b.InsertedAbove[2].CellAt(0, 0).Content != "t" {
		t.Errorf("expected 't' in third inserted buffer, got %q", b.InsertedAbove[2].CellAt(0, 0).Content)
	}

	// Live frame still occupies only its own height (1 row)
	frame2 := b.LastFrame().Surface
	if frame2.Height != 1 {
		t.Errorf("expected live frame height to remain 1, got %d", frame2.Height)
	}

	// Update progress only (no new static items)
	updateProgress("Progress: 100%")
	inst.Frame()

	// No additional items flushed
	if len(b.InsertedAbove) != 3 {
		t.Fatalf("expected InsertedAbove count to remain 3, got %d", len(b.InsertedAbove))
	}
	frame3 := b.LastFrame().Surface
	if frame3.Height != 1 {
		t.Errorf("expected live frame height to remain 1, got %d", frame3.Height)
	}
}

func TestTrail_UseApp_Exit(t *testing.T) {
	expectedErr := errors.New("custom exit error")

	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		app := trail.UseApp()
		trail.UseInput(func(input string, k event.KeyEvent) {
			if input == "x" {
				app.Exit(expectedErr)
			}
		})
		return term.Box(term.BoxProps{}, kitex.Text("running"))
	})

	b := mock.New(80, 24)
	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}

	ctx := t.Context()

	errCh := make(chan error, 1)
	go func() {
		errCh <- inst.Run(ctx)
	}()

	time.Sleep(20 * time.Millisecond)

	b.PostEvent(&backend.RawKeyEvent{
		Key: key.Key{Text: "x", Code: 'x'},
	})

	select {
	case runErr := <-errCh:
		if !errors.Is(runErr, expectedErr) {
			t.Errorf("expected error %v, got %v", expectedErr, runErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for app to exit")
	}
}

func TestTrail_Spacer_And_Newline(t *testing.T) {
	doc := dom.NewDocument()

	container := element.NewBox(doc)
	root := term.CreateRootIn(container)
	defer root.Unmount()
	root.Render(trail.Newline())
	nodes1 := slices.Collect(container.ChildNodes())
	if len(nodes1) != 1 {
		t.Fatalf("expected 1 DOM node for Newline(), got %d", len(nodes1))
	}

	// Newline with count (3)
	root.Render(trail.Newline(3))
	nodes3 := slices.Collect(container.ChildNodes())
	if len(nodes3) != 1 {
		t.Fatalf("expected 1 DOM node for Newline(3), got %d", len(nodes3))
	}

	root.Render(trail.Spacer())
	nodesSp := slices.Collect(container.ChildNodes())
	if len(nodesSp) != 1 {
		t.Fatalf("expected 1 DOM node for Spacer(), got %d", len(nodesSp))
	}
}

func TestTrail_WithCtrlCExit(t *testing.T) {
	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		return term.Box(term.BoxProps{}, kitex.Text("app"))
	})

	b := mock.New(80, 24)
	inst, err := trail.New(App(), trail.WithBackend(b), trail.WithCtrlCExit(true))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}

	ctx := t.Context()

	errCh := make(chan error, 1)
	go func() {
		errCh <- inst.Run(ctx)
	}()

	time.Sleep(20 * time.Millisecond)

	// Send Ctrl+C
	b.PostEvent(&backend.RawKeyEvent{
		Key: key.Key{Code: 'c', Mod: key.ModCtrl},
	})

	select {
	case runErr := <-errCh:
		if runErr != nil {
			t.Errorf("expected clean exit on Ctrl+C, got error %v", runErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for app to exit on Ctrl+C")
	}
}

func TestTrail_UseInput_And_Println(t *testing.T) {
	var receivedInput string
	var receivedKey event.KeyEvent

	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		app := trail.UseApp()
		trail.UseInput(func(input string, k event.KeyEvent) {
			receivedInput = input
			receivedKey = k
			if input == "p" {
				app.Println("printed log line")
			}
		})
		return term.Box(term.BoxProps{}, kitex.Text("interactive"))
	})

	b := mock.New(80, 24)
	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}

	inst.Frame()

	// Send key 'p'
	inst.Engine().ProcessRawEvent(&backend.RawKeyEvent{
		Key: key.Key{Text: "p", Code: 'p'},
	})

	if receivedInput != "p" {
		t.Errorf("expected received input 'p', got %q", receivedInput)
	}
	if receivedKey.Code != 'p' {
		t.Errorf("expected key code 'p', got %v", receivedKey.Code)
	}

	// Verify Println wrote to InsertedAbove
	if len(b.InsertedAbove) != 1 {
		t.Fatalf("expected 1 buffer inserted above from Println, got %d", len(b.InsertedAbove))
	}
	if b.InsertedAbove[0].CellAt(0, 0).Content != "p" {
		t.Errorf("expected 'p' in inserted buffer, got %q", b.InsertedAbove[0].CellAt(0, 0).Content)
	}
}

func TestTrail_Exit_FlushesFinalStateAndStatic(t *testing.T) {
	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		app := trail.UseApp()
		status, setStatus := kitex.UseState("in progress")
		items, setItems := kitex.UseState([]string{"step 1"})

		trail.UseInput(func(input string, k event.KeyEvent) {
			if input == "done" {
				setItems([]string{"step 1", "step 2"})
				setStatus("complete")
				app.Exit(nil)
			}
		})

		return kitex.Fragment(
			trail.Static(items(), func(item string, index int) kitex.Node {
				return term.Box(term.BoxProps{
					Style: style.S().Height(style.Cells(1)),
				}, kitex.Text(item))
			}),
			term.Box(term.BoxProps{
				Style: style.S().Height(style.Cells(1)),
			}, kitex.Text(status())),
		)
	})

	b := mock.New(80, 24)
	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}

	ctx := t.Context()

	ready := make(chan struct{}, 1)
	inst.Engine().OnFrameRendered(func() {
		if !inst.Engine().HasPendingTasks() {
			select {
			case ready <- struct{}{}:
			default:
			}
		}
	})

	errCh := make(chan error, 1)
	go func() {
		errCh <- inst.Run(ctx)
	}()

	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial trail frame")
	}

	// Send key 'done' (matching input "done")
	b.PostEvent(&backend.RawKeyEvent{
		Key: key.Key{Text: "done"},
	})

	select {
	case runErr := <-errCh:
		if runErr != nil {
			t.Fatalf("expected nil error on exit, got %v", runErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Run to exit")
	}

	// Verify step 2 was flushed to InsertedAbove
	if len(b.InsertedAbove) != 2 {
		t.Fatalf("expected 2 items flushed to InsertedAbove, got %d", len(b.InsertedAbove))
	}
	if b.InsertedAbove[1].CellAt(5, 0).Content != "2" {
		t.Errorf("expected '2' in second inserted buffer, got %q", b.InsertedAbove[1].CellAt(5, 0).Content)
	}

	// Verify final live frame has "complete"
	frame := b.LastFrame().Surface
	if frame == nil {
		t.Fatalf("expected last frame to exist")
	}
	if frame.CellAt(0, 0).Content != "c" {
		t.Errorf("expected final frame to display 'complete', got %q", frame.CellAt(0, 0).Content)
	}
}

func TestTrail_Render_WaitUntilExit(t *testing.T) {
	b := mock.New(80, 24)
	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		app := trail.UseApp()
		trail.UseInput(func(input string, k event.KeyEvent) {
			if input == "x" {
				app.Exit(nil)
			}
		})
		return term.Box(term.BoxProps{}, kitex.Text("Running..."))
	})

	inst, err := trail.Render(context.Background(), App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to render trail: %v", err)
	}

	time.Sleep(20 * time.Millisecond)

	b.PostEvent(&backend.RawKeyEvent{
		Key: key.Key{Text: "x", Code: 'x'},
	})

	errCh := make(chan error, 1)
	go func() {
		errCh <- inst.WaitUntilExit()
	}()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("expected nil error from WaitUntilExit, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for WaitUntilExit")
	}
}

func TestTrail_Rerender(t *testing.T) {
	b := mock.New(80, 24)
	App1 := term.Box(term.BoxProps{Style: style.S().Height(style.Cells(1))}, kitex.Text("Hello"))
	inst, err := trail.New(App1, trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}
	inst.Frame()

	frame1 := b.LastFrame().Surface
	if frame1.CellAt(0, 0).Content != "H" {
		t.Errorf("expected 'H', got %q", frame1.CellAt(0, 0).Content)
	}

	App2 := term.Box(term.BoxProps{Style: style.S().Height(style.Cells(1))}, kitex.Text("World"))
	inst.Rerender(App2)
	inst.Frame()

	frame2 := b.LastFrame().Surface
	if frame2.CellAt(0, 0).Content != "W" {
		t.Errorf("expected 'W' after Rerender, got %q", frame2.CellAt(0, 0).Content)
	}
}

func TestTrail_Clear(t *testing.T) {
	b := mock.New(80, 24)
	var setCount func(int)
	var setHeader func(bool)
	mounts, cleanups := 0, 0
	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		count, updateCount := kitex.UseState(0)
		header, updateHeader := kitex.UseState(false)
		setCount, setHeader = updateCount, updateHeader
		kitex.UseEffectCleanup(func() func() {
			mounts++
			return func() { cleanups++ }
		})
		trail.UseInput(func(input string, _ event.KeyEvent) {
			if input == "x" {
				updateCount(count() + 1)
			}
		})
		var static kitex.Node
		if header() {
			static = trail.Static([]string{"New header"}, func(item string, _ int) kitex.Node {
				return kitex.Text(item)
			})
		}
		return term.Box(term.BoxProps{}, static,
			term.Box(term.BoxProps{}, kitex.Text(fmt.Sprintf("Composer %d", count()))),
			term.Box(term.BoxProps{}, kitex.Text("StatusBar")),
		)
	})
	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}
	defer inst.Unmount()
	defer inst.Engine().Stop()
	inst.Frame()
	setCount(7)
	inst.Frame()

	inst.Clear()
	inst.Frame()

	if b.ClearCalls != 1 {
		t.Fatalf("expected one backend clear, got %d", b.ClearCalls)
	}
	if mounts != 1 || cleanups != 0 {
		t.Fatalf("Clear remounted or unmounted App: mounts=%d cleanups=%d", mounts, cleanups)
	}
	frame := b.LastFrame().Surface
	if frame.Height != 2 || frame.CellAt(9, 0).Content != "7" || frame.CellAt(0, 1).Content != "S" {
		t.Fatalf("expected preserved Composer state and StatusBar at rows 0 and 1, got %#v", frame)
	}

	setHeader(true)
	inst.Engine().ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Text: "x", Code: 'x'}})
	for range 3 {
		inst.Frame()
	}
	if len(b.InsertedAbove) != 1 || b.InsertedAbove[0].CellAt(0, 0).Content != "N" {
		t.Fatalf("expected new Static header after clear, got %v", b.InsertedAbove)
	}
	frame = b.LastFrame().Surface
	if frame.Height != 2 || frame.CellAt(9, 0).Content != "8" || frame.CellAt(0, 1).Content != "S" {
		t.Fatalf("expected live input and active UI after new header, got %#v", frame)
	}
}

func TestTrail_Clear_Running(t *testing.T) {
	b := mock.New(80, 24)
	cleanups := 0
	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		app := trail.UseApp()
		kitex.UseEffectCleanup(func() func() {
			return func() { cleanups++ }
		})
		trail.UseInput(func(input string, _ event.KeyEvent) {
			if input == "c" {
				app.Clear()
			}
		})
		return term.Box(term.BoxProps{}, kitex.Text("Composer"))
	})
	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatal(err)
	}
	inst.Frame()
	repainted := false
	mountedAtRepaint := false
	inst.Engine().OnFrameRendered(func() {
		if b.ClearCalls > 0 && !repainted {
			repainted = b.LastFrame().Surface.CellAt(0, 0).Content == "C"
			mountedAtRepaint = cleanups == 0
			inst.Exit(nil)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	go b.PostEvent(&backend.RawKeyEvent{Key: key.Key{Text: "c", Code: 'c'}})

	if err := inst.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if !repainted || b.ClearCalls != 1 {
		t.Fatalf("expected clear to schedule a live repaint, got repainted=%t clears=%d", repainted, b.ClearCalls)
	}
	if !mountedAtRepaint {
		t.Fatal("Clear unmounted App before repaint")
	}
}

func TestTrail_Unmount(t *testing.T) {
	b := mock.New(80, 24)
	var cleanupRan atomic.Bool

	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() {
				cleanupRan.Store(true)
			}
		})
		return term.Box(term.BoxProps{}, kitex.Text("Active"))
	})

	inst, err := trail.Render(context.Background(), App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to render trail: %v", err)
	}

	time.Sleep(20 * time.Millisecond)

	inst.Unmount()

	errCh := make(chan error, 1)
	go func() {
		errCh <- inst.WaitUntilExit()
	}()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("expected nil error on Unmount, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for WaitUntilExit after Unmount")
	}

	if !cleanupRan.Load() {
		t.Errorf("expected UseEffectCleanup to execute on Unmount")
	}
}

func TestTrail_UseInput_IsActive(t *testing.T) {
	b := mock.New(80, 24)
	var receivedInput string

	type AppProps struct {
		Active bool
	}

	Comp := kitex.FC("Comp", func(props AppProps) kitex.Node {
		trail.UseInput(func(input string, k event.KeyEvent) {
			receivedInput = input
		}, trail.InputOptions{IsActive: props.Active})
		return term.Box(term.BoxProps{}, kitex.Text("InputComp"))
	})

	inst, err := trail.New(Comp.Props(AppProps{Active: false}), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}
	inst.Frame()

	// Post key 'a' while inactive
	inst.Engine().ProcessRawEvent(&backend.RawKeyEvent{
		Key: key.Key{Text: "a", Code: 'a'},
	})

	if receivedInput != "" {
		t.Errorf("expected no input when IsActive is false, got %q", receivedInput)
	}

	// Rerender with Active = true
	inst.Rerender(Comp.Props(AppProps{Active: true}))
	inst.Frame()

	// Post key 'b' while active
	inst.Engine().ProcessRawEvent(&backend.RawKeyEvent{
		Key: key.Key{Text: "b", Code: 'b'},
	})

	if receivedInput != "b" {
		t.Errorf("expected input 'b' when IsActive is true, got %q", receivedInput)
	}
}

func TestTrail_UseFocus_And_FocusManager(t *testing.T) {
	b := mock.New(80, 24)
	var fm trail.FocusManager

	btnRef := kitex.CreateRef[dom.Element]()
	inpRef := kitex.CreateRef[dom.Element]()

	App := kitex.FC("FocusApp", func(_ kitex.NoProps) kitex.Node {
		fm = trail.UseFocusManager()
		trail.UseFocus(btnRef, trail.FocusOptions{AutoFocus: true})
		trail.UseFocus(inpRef)

		return term.Box(term.BoxProps{},
			term.Button(term.ButtonProps{ID: "btn-1", Ref: btnRef}, kitex.Text("Button 1")),
			term.Input(term.InputProps{ID: "inp-1", Ref: inpRef}),
		)
	})

	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}
	inst.Frame()

	// Verify btnRef was auto-focused
	if btnRef.Current == nil {
		t.Fatalf("expected btnRef.Current to be non-nil")
	}
	if !inst.Engine().Document().IsFocused(btnRef.Current) {
		t.Errorf("expected btnRef to be focused via AutoFocus")
	}

	// Test Focus by ID
	focused := fm.Focus("inp-1")
	if !focused {
		t.Errorf("expected fm.Focus(inp-1) to succeed")
	}
	if !inst.Engine().Document().IsFocused(inpRef.Current) {
		t.Errorf("expected inpRef to be focused")
	}

	// Test Blur
	fm.Blur()
	if inst.Engine().Document().CurrentFocus() != nil {
		t.Errorf("expected no focus after Blur, got %v", inst.Engine().Document().CurrentFocus())
	}

	// Test FocusNext
	fm.FocusNext()
	if inst.Engine().Document().CurrentFocus() == nil {
		t.Errorf("expected element to be focused after FocusNext")
	}
	inst.Frame()
}

func TestTrail_MeasureElement(t *testing.T) {
	b := mock.New(80, 24)
	boxRef := kitex.CreateRef[dom.Element]()

	App := kitex.FC("MeasureApp", func(_ kitex.NoProps) kitex.Node {
		return term.Box(term.BoxProps{
			Ref:   boxRef,
			Style: style.S().Width(style.Cells(40)).Height(style.Cells(5)),
		}, kitex.Text("Measuring box"))
	})

	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}
	inst.Frame()

	sz := trail.MeasureElement(boxRef)
	if sz.Width != 40 || sz.Height != 5 {
		t.Errorf("expected measured size 40x5, got %vx%v", sz.Width, sz.Height)
	}

	// Test with nil ref
	nilSize := trail.MeasureElement(nil)
	if nilSize != (geom.Size{}) {
		t.Errorf("expected empty size for nil ref, got %v", nilSize)
	}
}

func TestTrail_WithInterceptLog_And_LogWriter(t *testing.T) {
	b := mock.New(80, 24)

	// Test LogWriter directly
	inst, err := trail.New(term.Box(term.BoxProps{}), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}

	lw := inst.LogWriter()
	_, _ = lw.Write([]byte("log message 1\nlog message 2\n"))

	if len(b.InsertedAbove) != 2 {
		t.Fatalf("expected 2 buffers in InsertedAbove from LogWriter, got %d", len(b.InsertedAbove))
	}

	// Test WithInterceptLog option in Run
	b2 := mock.New(80, 24)
	App2 := kitex.FC("App2", func(_ kitex.NoProps) kitex.Node {
		app := trail.UseApp()
		trail.UseInput(func(input string, k event.KeyEvent) {
			if input == "q" {
				app.Exit(nil)
			}
		})
		return term.Box(term.BoxProps{}, kitex.Text("LoggingApp"))
	})

	inst2, err := trail.Render(context.Background(), App2(), trail.WithBackend(b2), trail.WithInterceptLog(true))
	if err != nil {
		t.Fatalf("failed to render trail: %v", err)
	}

	time.Sleep(20 * time.Millisecond)

	log.Println("intercepted message via log.Println")

	time.Sleep(20 * time.Millisecond)

	b2.PostEvent(&backend.RawKeyEvent{
		Key: key.Key{Text: "q", Code: 'q'},
	})

	_ = inst2.WaitUntilExit()

	if len(b2.InsertedAbove) < 1 {
		t.Fatalf("expected at least 1 intercepted buffer in InsertedAbove, got %d", len(b2.InsertedAbove))
	}
}

func TestTrail_UseStdout_And_UseStderr(t *testing.T) {
	b := mock.New(80, 24)
	var viewportSz geom.Size

	App := kitex.FC("StreamsApp", func(_ kitex.NoProps) kitex.Node {
		stdout := trail.UseStdout()
		stderr := trail.UseStderr()

		stdout.Write("stdout message line")
		stderr.Write("stderr message line\n")
		viewportSz = stdout.Size()

		return term.Box(term.BoxProps{}, kitex.Text("Streams"))
	})

	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}
	inst.Frame()

	if len(b.InsertedAbove) != 2 {
		t.Fatalf("expected 2 buffers inserted above from stdout and stderr, got %d", len(b.InsertedAbove))
	}

	if viewportSz.Width != 80 || viewportSz.Height != 24 {
		t.Errorf("expected viewport size 80x24, got %v", viewportSz)
	}
}

func TestTrail_Transform(t *testing.T) {
	node := trail.Transform(func(line string, idx int) string {
		return fmt.Sprintf("[%d] %s", idx, strings.ToUpper(line))
	}, "first\nsecond")

	doc := dom.NewDocument()
	container := element.NewBox(doc)
	root := term.CreateRootIn(container)
	defer root.Unmount()
	root.Render(node)
	nodes := slices.Collect(container.ChildNodes())
	if len(nodes) != 1 {
		t.Fatalf("expected 1 node, got %d", len(nodes))
	}
	textNode, ok := nodes[0].(dom.TextNode)
	if !ok {
		t.Fatalf("expected dom.TextNode, got %T", nodes[0])
	}

	expected := "[0] FIRST\n[1] SECOND"
	if textNode.Data() != expected {
		t.Errorf("expected %q, got %q", expected, textNode.Data())
	}
}

func TestTrail_ResumeSession_ManyStaticItemsWithActiveBottomUI(t *testing.T) {
	totalStatic := 60
	initialItems := make([]string, totalStatic)
	for i := range totalStatic {
		initialItems[i] = fmt.Sprintf("historical log %02d", i)
	}

	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		items, _ := kitex.UseState(initialItems)

		return kitex.Fragment(
			trail.Static(items(), func(item string, index int) kitex.Node {
				return term.Box(term.BoxProps{
					Style: style.S().Height(style.Cells(1)),
				}, kitex.Text(item))
			}),
			term.Box(term.BoxProps{
				Style: style.S().Height(style.Cells(2)),
			},
				term.Box(term.BoxProps{
					Style: style.S().Height(style.Cells(1)),
				}, kitex.Text("Composer: input message")),
				term.Box(term.BoxProps{
					Style: style.S().Height(style.Cells(1)),
				}, kitex.Text("Status: Online")),
			),
		)
	})

	b := mock.New(80, 24)
	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}

	inst.Frame()

	// Verify all 60 static items are flushed into InsertedAbove.
	if len(b.InsertedAbove) != totalStatic {
		t.Fatalf("expected %d static items flushed into InsertedAbove, got %d", totalStatic, len(b.InsertedAbove))
	}
	for i := range totalStatic {
		firstChar := b.InsertedAbove[i].CellAt(0, 0).Content
		if firstChar != "h" {
			t.Errorf("item %d: expected 'h' at (0, 0), got %q", i, firstChar)
		}
	}

	// Verify the active bottom UI (composer/status bar) is rendered in the inline frame.
	frame := b.LastFrame().Surface
	if frame == nil {
		t.Fatalf("expected active frame to be rendered")
	}
	if frame.Height != 2 {
		t.Errorf("expected active inline frame height 2, got %d", frame.Height)
	}
	if frame.CellAt(0, 0).Content != "C" {
		t.Errorf("expected 'C' at (0, 0) for composer, got %q", frame.CellAt(0, 0).Content)
	}
	if frame.CellAt(0, 1).Content != "S" {
		t.Errorf("expected 'S' at (0, 1) for status, got %q", frame.CellAt(0, 1).Content)
	}
}

func TestTrail_StreamingText_BottomUIStaysVisibleThroughoutAndAfterStatic(t *testing.T) {
	var setLines func([]string)
	var finishStream func()

	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		streamLines, setStreamLines := kitex.UseState([]string{
			"stream line 0",
			"stream line 1",
			"stream line 2",
			"stream line 3",
			"stream line 4",
		})
		setLines = setStreamLines

		finishedStatic, setFinishedStatic := kitex.UseState([]string(nil))
		finishStream = func() {
			setFinishedStatic(streamLines())
			setStreamLines(nil)
		}

		currentStream := streamLines()
		var streamBoxes []kitex.Node
		for _, l := range currentStream {
			streamBoxes = append(streamBoxes, term.Box(term.BoxProps{
				Style: style.S().Height(style.Cells(1)),
			}, kitex.Text(l)))
		}

		return kitex.Fragment(
			trail.Static(finishedStatic(), func(item string, index int) kitex.Node {
				return term.Box(term.BoxProps{
					Style: style.S().Height(style.Cells(1)),
				}, kitex.Text(item))
			}),
			term.Box(term.BoxProps{},
				streamBoxes...,
			),
			term.Box(term.BoxProps{
				Style: style.S().Height(style.Cells(1)),
			}, kitex.Text("Composer: active prompt")),
			term.Box(term.BoxProps{
				Style: style.S().Height(style.Cells(1)),
			}, kitex.Text("StatusBar: streaming...")),
		)
	})

	b := mock.New(80, 20)
	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}

	bufContains := func(buf *backend.Buffer, target string) bool {
		for y := 0; y < buf.Height; y++ {
			var sb strings.Builder
			for x := 0; x < buf.Width; x++ {
				sb.WriteString(buf.CellAt(x, y).Content)
			}
			if strings.Contains(sb.String(), target) {
				return true
			}
		}
		return false
	}

	// 1. Initial 5 streaming lines + composer (1) + statusbar (1) = 7 lines.
	inst.Frame()
	f1 := b.LastFrame().Surface
	if f1.Height != 7 {
		t.Fatalf("expected initial frame height 7, got %d", f1.Height)
	}
	if !bufContains(f1, "Composer: active prompt") {
		t.Errorf("expected initial frame to contain composer prompt")
	}
	if !bufContains(f1, "StatusBar: streaming...") {
		t.Errorf("expected initial frame to contain statusbar")
	}

	// 2. Stream grows to 50 lines.
	// 50 lines + composer (1) + statusbar (1) = 52 lines (> 20 rows of viewport).
	fiftyLines := make([]string, 50)
	for i := range 50 {
		fiftyLines[i] = fmt.Sprintf("stream line %02d", i)
	}
	setLines(fiftyLines)
	inst.Frame()

	f2 := b.LastFrame().Surface
	if f2.Height != 20 {
		t.Fatalf("expected streaming frame height clamped to 20, got %d", f2.Height)
	}
	// Verify that Composer and StatusBar are still visible in the bottom rows of the active frame!
	if !bufContains(f2, "Composer: active prompt") {
		t.Errorf("expected streaming frame to retain visible composer prompt at the bottom")
	}
	if !bufContains(f2, "StatusBar: streaming...") {
		t.Errorf("expected streaming frame to retain visible statusbar at the bottom")
	}
	// Verify that the frame shows the bottom lines of the stream (e.g. stream line 49), NOT line 00.
	if !bufContains(f2, "stream line 49") {
		t.Errorf("expected streaming frame to show tail line 'stream line 49'")
	}
	if bufContains(f2, "stream line 00") {
		t.Errorf("expected streaming frame to have scrolled past 'stream line 00'")
	}

	// 3. Finish streaming into Static.
	// All 50 lines are flushed above into InsertedAbove via Static.
	// Active inline frame shrinks back to just Composer + StatusBar (height 2).
	finishStream()
	inst.Frame()

	if len(b.InsertedAbove) != 50 {
		t.Fatalf("expected 50 items inserted above in static, got %d", len(b.InsertedAbove))
	}
	f3 := b.LastFrame().Surface
	if f3.Height != 2 {
		t.Fatalf("expected final active frame height 2, got %d", f3.Height)
	}
	if !bufContains(f3, "Composer: active prompt") {
		t.Errorf("expected final active frame to contain composer prompt")
	}
	if !bufContains(f3, "StatusBar: streaming...") {
		t.Errorf("expected final active frame to contain statusbar")
	}
}

func TestTrail_Static_InheritsParentContext(t *testing.T) {
	themeCtx := kitex.CreateContext("default-theme")

	type staticItem struct {
		id string
	}

	var addItems func(...staticItem)

	StaticChild := kitex.FC("StaticChild", func(props staticItem) kitex.Node {
		theme := kitex.UseContext(themeCtx)
		return term.Box(term.BoxProps{
			Style: style.S().Height(style.Cells(1)),
		}, kitex.Text(fmt.Sprintf("%s: %s", props.id, theme)))
	})

	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		items, setItems := kitex.UseState([]staticItem{{id: "item 1"}})
		addItems = func(newItems ...staticItem) {
			prev := items()
			cp := make([]staticItem, len(prev)+len(newItems))
			copy(cp, prev)
			copy(cp[len(prev):], newItems)
			setItems(cp)
		}

		return themeCtx.Provider("custom-theme",
			kitex.Fragment(
				trail.Static(items(), func(item staticItem, index int) kitex.Node {
					return StaticChild.Props(item)
				}),
				term.Box(term.BoxProps{
					Style: style.S().Height(style.Cells(1)),
				}, kitex.Text("Live active bar")),
			),
		)
	})

	b := mock.New(80, 24)
	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}

	inst.Frame()

	bufContains := func(buf *backend.Buffer, target string) bool {
		for y := 0; y < buf.Height; y++ {
			var sb strings.Builder
			for x := 0; x < buf.Width; x++ {
				sb.WriteString(buf.CellAt(x, y).Content)
			}
			if strings.Contains(sb.String(), target) {
				return true
			}
		}
		return false
	}

	// 1. Initial mount: item 1 must have inherited "custom-theme"
	if len(b.InsertedAbove) != 1 {
		t.Fatalf("expected 1 item in InsertedAbove on initial mount, got %d", len(b.InsertedAbove))
	}
	if !bufContains(b.InsertedAbove[0], "item 1: custom-theme") {
		t.Errorf("expected inserted item 0 to contain 'item 1: custom-theme'")
	}

	// 2. Subsequent state update appending item 2
	addItems(staticItem{id: "item 2"})
	inst.Frame()

	if len(b.InsertedAbove) != 2 {
		t.Fatalf("expected 2 items in InsertedAbove after adding item 2, got %d", len(b.InsertedAbove))
	}
	if !bufContains(b.InsertedAbove[1], "item 2: custom-theme") {
		t.Errorf("expected inserted item 1 to contain 'item 2: custom-theme'")
	}
}

func TestTrail_LateChildKeepsItsPosition(t *testing.T) {
	var set func(bool)
	late := kitex.FC("Late", func(_ kitex.NoProps) kitex.Node {
		on, setOn := kitex.UseState(false)
		set = setOn
		if !on() {
			return nil
		}
		return kitex.Text("LATE")
	})

	b := mock.New(40, 10)
	inst, err := trail.New(term.Box(term.BoxProps{
		Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn),
	},
		kitex.Text("FIRST"),
		late(),
		kitex.Text("LAST"),
	), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("failed to create trail instance: %v", err)
	}
	inst.Frame()
	set(true)
	inst.Frame()

	surf := b.LastFrame().Surface
	var got strings.Builder
	for y := 0; y < surf.Height; y++ {
		for x := 0; x < surf.Width; x++ {
			c := surf.CellAt(x, y).Content
			if c != "" && c != " " {
				got.WriteString(c)
			}
		}
	}
	if got.String() != "FIRSTLATELAST" {
		t.Fatalf("want %q, got %q", "FIRSTLATELAST", got.String())
	}
}

func TestTrail_StoreUpdateAfterUnflushedPreviousInstance(t *testing.T) {
	type transcriptState struct {
		Epoch int
	}
	store := kites.Create(transcriptState{Epoch: 0})
	resetTranscript := func() {
		store.Set(func(s transcriptState) transcriptState {
			return transcriptState{Epoch: s.Epoch + 1}
		})
	}
	clearTranscript := func() {
		store.Set(func(transcriptState) transcriptState {
			return transcriptState{Epoch: 0}
		})
	}

	// Simulate a previous test that mounted a subscriber, updated the store,
	// and ran defer clearTranscript() after its last Frame() without Unmount().
	func() {
		defer clearTranscript()
		PrevComp := kitex.FC("PrevComp", func(_ kitex.NoProps) kitex.Node {
			_ = kites.Use(store, func(s transcriptState) int { return s.Epoch })
			return kitex.Text("prev")
		})
		b1 := mock.New(80, 24)
		inst1, err := trail.New(PrevComp(), trail.WithBackend(b1))
		if err != nil {
			t.Fatalf("trail.New failed: %v", err)
		}
		inst1.Frame()
		resetTranscript()
		inst1.Frame()
	}()

	// Now run TestUseTranscript on a fresh trail.Instance.
	clearTranscript()
	defer clearTranscript()

	var renderedEpoch int
	Comp := kitex.FC("Comp", func(_ kitex.NoProps) kitex.Node {
		renderedEpoch = kites.Use(store, func(s transcriptState) int {
			return s.Epoch
		})
		return kitex.Text("ok")
	})

	b2 := mock.New(80, 24)
	inst2, err := trail.New(Comp(), trail.WithBackend(b2))
	if err != nil {
		t.Fatalf("trail.New failed: %v", err)
	}
	inst2.Frame()

	if renderedEpoch != 0 {
		t.Fatalf("expected renderedEpoch 0, got %d", renderedEpoch)
	}

	resetTranscript()
	inst2.Frame()

	if renderedEpoch != 1 {
		t.Fatalf("expected renderedEpoch to update to 1, got %d", renderedEpoch)
	}
}

func TestTrail_OnScrollback_And_InspectState(t *testing.T) {
	var addItem func(string)
	var setRows func(int)

	App := kitex.FC("ObserverApp", func(_ kitex.NoProps) kitex.Node {
		items, setItems := kitex.UseState([]string{"step 1"})
		rows, updateRows := kitex.UseState(2)

		addItem = func(s string) {
			prev := items()
			next := make([]string, len(prev)+1)
			copy(next, prev)
			next[len(prev)] = s
			setItems(next)
		}
		setRows = updateRows

		staticNode := trail.Static(items(), func(item string, _ int) kitex.Node {
			return term.Box.Style(style.S().FlexDirection(style.FlexRow),
				term.Span(term.SpanProps{}, kitex.Text("✔ ")),
				term.Span(term.SpanProps{}, kitex.Text(item)),
			)
		})

		liveRows := make([]kitex.Node, rows())
		for i := range liveRows {
			liveRows[i] = term.Box.Style(style.S().Height(style.Cells(1)), kitex.Textf("row %d", i))
		}
		return kitex.Fragment(staticNode, term.Box(term.BoxProps{}, liveRows...))
	})

	b := mock.New(72, 20)
	inst, err := trail.New(App(), trail.WithBackend(b), trail.WithInterceptLog(true))
	if err != nil {
		t.Fatalf("trail.New failed: %v", err)
	}
	if inst.Container() == nil {
		t.Fatal("expected non-nil Container()")
	}

	// Initial Static item ("step 1") flushed during trail.New before any observer
	// was attached; counters still track it with zero observer allocations.
	preState := inst.InspectState()
	if preState.TotalFlushes != 1 || preState.TotalLines != 1 {
		t.Fatalf("expected initial flush counted before OnScrollback, got %+v", preState)
	}

	var entries []trail.ScrollbackEntry
	unsub := inst.OnScrollback(func(e trail.ScrollbackEntry) {
		entries = append(entries, e)
	})

	inst.Frame()

	state := inst.InspectState()
	if state.ViewportWidth != 72 {
		t.Errorf("expected ViewportWidth=72, got %d", state.ViewportWidth)
	}
	if state.LiveHeight != 2 {
		t.Errorf("expected LiveHeight=2, got %d", state.LiveHeight)
	}
	if !state.InterceptLog {
		t.Errorf("expected InterceptLog=true")
	}
	if state.Running || state.Exiting {
		t.Errorf("expected Running=false, Exiting=false before Run/Exit, got %+v", state)
	}

	addItem("step 2")
	inst.Frame()

	inst.Println("hello\nworld")
	_, _ = inst.LogWriter().Write([]byte("from log writer\n"))
	inst.InsertAbove(term.Box(term.BoxProps{},
		term.Box(term.BoxProps{}, kitex.Text("inserted row 1")),
		term.Box(term.BoxProps{}, kitex.Text("inserted row 2")),
	))

	setRows(4)
	inst.Frame()

	if len(entries) != 4 {
		t.Fatalf("expected 4 observed scrollback entries, got %d (%+v)", len(entries), entries)
	}
	if entries[0].Source != "static" || entries[0].Seq != 2 || len(entries[0].Lines) != 1 || entries[0].Lines[0] != "✔ step 2" {
		t.Errorf("unexpected entry[0]: %+v", entries[0])
	}
	if entries[1].Source != "println" || entries[1].Seq != 3 || len(entries[1].Lines) != 2 || entries[1].Lines[0] != "hello" || entries[1].Lines[1] != "world" {
		t.Errorf("unexpected entry[1]: %+v", entries[1])
	}
	if entries[2].Source != "log" || entries[2].Seq != 4 || len(entries[2].Lines) != 1 || entries[2].Lines[0] != "from log writer" {
		t.Errorf("unexpected entry[2]: %+v", entries[2])
	}
	if entries[3].Source != "insert" || entries[3].Seq != 5 || len(entries[3].Lines) != 2 || entries[3].Lines[0] != "inserted row 1" || entries[3].Lines[1] != "inserted row 2" {
		t.Errorf("unexpected entry[3]: %+v", entries[3])
	}
	for i, e := range entries {
		if e.Time.IsZero() {
			t.Errorf("entry[%d] expected non-zero Time", i)
		}
	}

	state = inst.InspectState()
	if state.LiveHeight != 4 {
		t.Errorf("expected LiveHeight=4 after grow, got %d", state.LiveHeight)
	}
	if state.TotalFlushes != 5 || state.TotalLines != 7 {
		t.Errorf("expected TotalFlushes=5 TotalLines=7, got %+v", state)
	}

	// Unsubscribing stops callbacks and is idempotent.
	unsub()
	unsub()
	inst.Println("after unsubscribe")
	if len(entries) != 4 {
		t.Errorf("expected no callbacks after unsubscribe, got %d", len(entries))
	}
	state = inst.InspectState()
	if state.TotalFlushes != 6 || state.TotalLines != 8 {
		t.Errorf("expected totals to continue incrementing after unsubscribe, got %+v", state)
	}
}
