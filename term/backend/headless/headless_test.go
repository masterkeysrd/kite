package headless_test

import (
	"context"
	"fmt"
	"image/color"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestBackend(t *testing.T) {
	termtest.TestBackend(t, func(t *testing.T, cfg termtest.BackendConfig) backend.Backend {
		b := headless.New(12, 6)
		b.SetInline(cfg.Inline)
		return b
	})
}

// TestBackend_Mock_RecordsBeginEndFrame verifies that the mock backend
// records BeginFrame / EndFrame call counts and stores completed frames.
func TestBackend_Mock_RecordsBeginEndFrame(t *testing.T) {
	t.Parallel()

	b := headless.New(80, 24)

	if b.BeginFrameCalls != 0 {
		t.Fatalf("initial BeginFrameCalls = %d, want 0", b.BeginFrameCalls)
	}
	if b.EndFrameCalls != 0 {
		t.Fatalf("initial EndFrameCalls = %d, want 0", b.EndFrameCalls)
	}

	// First frame.
	surface := b.BeginFrame()
	if surface == nil {
		t.Fatal("BeginFrame returned nil surface")
	}
	if b.BeginFrameCalls != 1 {
		t.Errorf("BeginFrameCalls = %d, want 1", b.BeginFrameCalls)
	}

	// Write a cell to confirm the surface is a usable Buffer.
	surface.Set(5, 3, backend.Cell{Content: "X", Width: 1})

	if err := b.EndFrame(); err != nil {
		t.Fatalf("EndFrame returned error: %v", err)
	}
	if b.EndFrameCalls != 1 {
		t.Errorf("EndFrameCalls = %d, want 1", b.EndFrameCalls)
	}
	if len(b.Frames) != 1 {
		t.Fatalf("Frames length = %d, want 1", len(b.Frames))
	}

	// The stored frame's surface must contain the cell we wrote.
	fr := b.LastFrame()
	got := fr.Surface.CellAt(5, 3)
	if got.Content != "X" {
		t.Errorf("stored frame cell at (5,3) = %q, want \"X\"", got.Content)
	}

	// Second frame.
	b.BeginFrame()
	if err := b.EndFrame(); err != nil {
		t.Fatalf("second EndFrame returned error: %v", err)
	}
	if b.BeginFrameCalls != 2 {
		t.Errorf("after 2 frames, BeginFrameCalls = %d, want 2", b.BeginFrameCalls)
	}
	if b.EndFrameCalls != 2 {
		t.Errorf("after 2 frames, EndFrameCalls = %d, want 2", b.EndFrameCalls)
	}
	if len(b.Frames) != 2 {
		t.Errorf("after 2 frames, len(Frames) = %d, want 2", len(b.Frames))
	}
}

// TestBackend_Mock_ThreadSafety verifies that concurrent access to Backend
// does not trigger race conditions or panic.
func TestBackend_Mock_ThreadSafety(t *testing.T) {
	t.Parallel()

	b := headless.New(80, 24)
	const iterations = 100

	var wg sync.WaitGroup

	// Goroutine 1: Frame loop (renderer)
	wg.Go(func() {
		for i := range iterations {
			s := b.BeginFrame()
			s.Set(i%80, 0, backend.Cell{Content: "A", Width: 1})
			_ = b.EndFrame()
		}
	})

	// Goroutine 2: Event poster
	wg.Go(func() {
		for i := range iterations {
			b.PostEvent(&backend.RawKeyEvent{
				Key: key.Key{Code: rune('a' + (i % 26))},
			})
		}
	})

	// Goroutine 3: Event consumer (simulates engine select)
	wg.Go(func() {
		events := b.Events()
		count := 0
		for count < iterations {
			select {
			case <-events:
				count++
			case <-time.After(2 * time.Second):
				return
			}
		}
	})

	// Goroutine 4: Frame reader / assertion checker
	wg.Go(func() {
		for i := range iterations {
			_ = b.LastFrame()
			_ = b.FrameCount()
			_ = b.AllFrames()
			_, _ = b.Frame(i)
		}
	})

	// Goroutine 5: Cursor updater and reader
	wg.Go(func() {
		for i := range iterations {
			b.ShowCursor(i%2 == 0)
			b.SetCursorPos(i%80, (i*2)%24)
			b.SetCursorShape(backend.CursorBar)
			b.SetCursorColor(color.RGBA{R: 255, A: 255})
			_ = b.CursorState()
		}
	})

	// Goroutine 6: Output / terminal writes & reads
	wg.Go(func() {
		for i := range iterations {
			b.SetTitle(fmt.Sprintf("Title %d", i))
			_ = b.Title()
			b.Bell()
			b.Clear()
			_ = b.Output.String()
			_ = b.Output.Bytes()
		}
	})

	// Goroutine 7: InsertAbove calls & readers
	wg.Go(func() {
		for range iterations {
			buf := backend.NewBuffer(20, 1)
			buf.Set(0, 0, backend.Cell{Content: "S"})
			b.InsertAbove(buf)
			_ = b.InsertedAboveCount()
			_ = b.AllInsertedAbove()
			_ = b.InsertedAboveSinceClearCount()
			_ = b.InsertedAboveSinceClear()
		}
	})

	// Goroutine 8: Resizes and status updates
	wg.Go(func() {
		for i := range iterations {
			b.Resize(geom.CellSize{Width: 80 + (i % 20), Height: 24 + (i % 10)})
			_ = b.Size()
			b.SetProgramStatus(&backend.ProgramStatus{State: backend.ProgramStateWorking})
			_ = b.CurrentProgramStatus()
			if i%2 == 0 {
				b.SetProgramResume(&backend.ProgramResume{Args: []string{"app", fmt.Sprintf("%d", i)}, Dir: "/tmp"})
			} else {
				b.SetProgramResume(nil)
			}
			_ = b.CurrentProgramResume()
			b.SetInline(i%2 == 0)
			_ = b.IsInline()
		}
	})

	wg.Wait()

	if b.FrameCount() != iterations {
		t.Errorf("FrameCount = %d, want %d", b.FrameCount(), iterations)
	}
}

// TestBackend_Mock_WaitForFrame verifies notification on frame completion.
func TestBackend_Mock_WaitForFrame(t *testing.T) {
	t.Parallel()

	b := headless.New(80, 24)

	// Waiting when a frame arrives
	done := make(chan struct{})
	go func() {
		fr, err := b.WaitForFrame(1 * time.Second)
		if err != nil {
			t.Errorf("WaitForFrame returned error: %v", err)
		}
		if fr.Surface == nil {
			t.Errorf("WaitForFrame returned nil surface")
		}
		close(done)
	}()

	time.Sleep(20 * time.Millisecond)
	b.BeginFrame()
	_ = b.EndFrame()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for frame notification")
	}

	// Timeout test
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := b.WaitForNextFrame(ctx)
	if err == nil {
		t.Error("expected error on timeout, got nil")
	}
}

// TestBackend_Mock_OutputBuffer verifies the thread-safe OutputBuffer methods.
func TestBackend_Mock_OutputBuffer(t *testing.T) {
	t.Parallel()

	var buf headless.OutputBuffer

	var wg sync.WaitGroup
	for i := range 10 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			_, _ = fmt.Fprintf(&buf, "msg%d\n", id)
			_ = buf.String()
			_ = buf.Bytes()
			_ = buf.Len()
		}(i)
	}
	wg.Wait()

	if buf.Len() == 0 {
		t.Fatal("expected non-empty buffer")
	}

	buf.Reset()
	if buf.Len() != 0 {
		t.Fatalf("expected 0 length after reset, got %d", buf.Len())
	}
}

func TestRawInputDelivery(t *testing.T) {
	b := headless.New(80, 24)
	for _, want := range []backend.RawEvent{
		&backend.RawMouseEvent{Action: mouse.ActionMove, X: 2},
		&backend.RawMouseEvent{Action: mouse.ActionWheel, DeltaY: -1},
		&backend.RawFocusEvent{Focused: true},
		&backend.RawPasteEvent{Text: "pasted"},
		&backend.RawFocusEvent{Focused: false},
	} {
		if !b.TryPostEvent(want) {
			t.Fatalf("could not post %T", want)
		}
		select {
		case got := <-b.Events():
			if got != want {
				t.Errorf("received %+v, want %+v", got, want)
			}
		default:
			t.Fatalf("missing %T", want)
		}
	}
}

// TestBackend_Mock_TryPostEvent verifies non-blocking event posting.
func TestBackend_Mock_TryPostEvent(t *testing.T) {
	t.Parallel()

	b := headless.New(80, 24)

	ev := &backend.RawKeyEvent{Key: key.Key{Code: 'x'}}
	if !b.TryPostEvent(ev) {
		t.Fatal("expected TryPostEvent to succeed on buffered channel")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := b.PostEventContext(ctx, ev); err != nil {
		t.Fatalf("PostEventContext failed: %v", err)
	}
}

func TestBackend_Mock_SetProgressBarStates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		state      backend.ProgressBarState
		percentage int
		want       string
	}{
		{name: "hide", state: backend.ProgressBarHide, percentage: 0, want: ansi.ResetProgressBar},
		{name: "normal", state: backend.ProgressBarNormal, percentage: 42, want: ansi.SetProgressBar(42)},
		{name: "error", state: backend.ProgressBarError, percentage: 80, want: ansi.SetErrorProgressBar(80)},
		{name: "indeterminate", state: backend.ProgressBarIndeterminate, percentage: 0, want: ansi.SetIndeterminateProgressBar},
		{name: "paused_maps_to_warning", state: backend.ProgressBarPaused, percentage: 65, want: ansi.SetWarningProgressBar(65)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := headless.New(80, 24)
			b.SetProgressBar(tc.state, tc.percentage)
			if got := b.Output.String(); got != tc.want {
				t.Fatalf("SetProgressBar(%v, %d) = %q; want %q", tc.state, tc.percentage, got, tc.want)
			}
		})
	}
}

func makeLabelledBuffer(label string) *backend.Buffer {
	buf := backend.NewBuffer(10, 1)
	buf.Set(0, 0, backend.Cell{Content: label, Width: 1})
	return buf
}

func bufferLabels(bufs []*backend.Buffer) []string {
	labels := make([]string, len(bufs))
	for i, buf := range bufs {
		labels[i] = buf.CellAt(0, 0).Content
	}
	return labels
}

func TestBackend_Mock_InsertedAboveSinceClear(t *testing.T) {
	t.Parallel()

	t.Run("before any clear", func(t *testing.T) {
		t.Parallel()
		b := headless.New(80, 24)

		if got := b.InsertedAboveSinceClearCount(); got != 0 {
			t.Fatalf("initial InsertedAboveSinceClearCount = %d, want 0", got)
		}
		if got := b.InsertedAboveSinceClear(); len(got) != 0 {
			t.Fatalf("initial len(InsertedAboveSinceClear) = %d, want 0", len(got))
		}

		b.InsertAbove(makeLabelledBuffer("A"))
		b.InsertAbove(makeLabelledBuffer("B"))

		if got := b.InsertedAboveSinceClearCount(); got != 2 {
			t.Fatalf("InsertedAboveSinceClearCount = %d, want 2", got)
		}
		if got := bufferLabels(b.InsertedAboveSinceClear()); len(got) != 2 || got[0] != "A" || got[1] != "B" {
			t.Fatalf("InsertedAboveSinceClear labels = %v, want [A B]", got)
		}
		if got := b.InsertedAboveCount(); got != 2 {
			t.Fatalf("InsertedAboveCount = %d, want 2", got)
		}
	})

	t.Run("after clear with no new insertions", func(t *testing.T) {
		t.Parallel()
		b := headless.New(80, 24)

		b.InsertAbove(makeLabelledBuffer("A"))
		b.InsertAbove(makeLabelledBuffer("B"))
		b.Clear()

		if got := b.InsertedAboveSinceClearCount(); got != 0 {
			t.Fatalf("after Clear, InsertedAboveSinceClearCount = %d, want 0", got)
		}
		if got := b.InsertedAboveSinceClear(); len(got) != 0 {
			t.Fatalf("after Clear, len(InsertedAboveSinceClear) = %d, want 0", len(got))
		}
		if got := b.InsertedAboveCount(); got != 2 {
			t.Fatalf("after Clear, InsertedAboveCount = %d, want 2", got)
		}
		if got := bufferLabels(b.AllInsertedAbove()); len(got) != 2 || got[0] != "A" || got[1] != "B" {
			t.Fatalf("after Clear, AllInsertedAbove labels = %v, want [A B]", got)
		}
	})

	t.Run("after clear with new insertions", func(t *testing.T) {
		t.Parallel()
		b := headless.New(80, 24)

		b.InsertAbove(makeLabelledBuffer("A"))
		b.InsertAbove(makeLabelledBuffer("B"))
		b.Clear()
		b.InsertAbove(makeLabelledBuffer("C"))
		b.InsertAboveForFrame(makeLabelledBuffer("D"))

		if got := b.InsertedAboveSinceClearCount(); got != 2 {
			t.Fatalf("InsertedAboveSinceClearCount = %d, want 2", got)
		}
		if got := bufferLabels(b.InsertedAboveSinceClear()); len(got) != 2 || got[0] != "C" || got[1] != "D" {
			t.Fatalf("InsertedAboveSinceClear labels = %v, want [C D]", got)
		}
		if got := b.InsertedAboveCount(); got != 4 {
			t.Fatalf("InsertedAboveCount = %d, want 4", got)
		}
		if got := bufferLabels(b.AllInsertedAbove()); len(got) != 4 || got[0] != "A" || got[1] != "B" || got[2] != "C" || got[3] != "D" {
			t.Fatalf("AllInsertedAbove labels = %v, want [A B C D]", got)
		}
	})

	t.Run("multiple clears", func(t *testing.T) {
		t.Parallel()
		b := headless.New(80, 24)

		b.Clear()
		if got := b.InsertedAboveSinceClearCount(); got != 0 {
			t.Fatalf("after initial Clear, InsertedAboveSinceClearCount = %d, want 0", got)
		}

		b.InsertAbove(makeLabelledBuffer("A"))
		b.Clear()
		b.Clear()
		if got := b.InsertedAboveSinceClearCount(); got != 0 {
			t.Fatalf("after consecutive Clears, InsertedAboveSinceClearCount = %d, want 0", got)
		}

		b.InsertAbove(makeLabelledBuffer("B"))
		b.InsertAbove(makeLabelledBuffer("C"))
		b.Clear()
		b.InsertAbove(makeLabelledBuffer("D"))

		if got := b.InsertedAboveSinceClearCount(); got != 1 {
			t.Fatalf("InsertedAboveSinceClearCount = %d, want 1", got)
		}
		if got := bufferLabels(b.InsertedAboveSinceClear()); len(got) != 1 || got[0] != "D" {
			t.Fatalf("InsertedAboveSinceClear labels = %v, want [D]", got)
		}
		if got := b.InsertedAboveCount(); got != 4 {
			t.Fatalf("InsertedAboveCount = %d, want 4", got)
		}
	})

	t.Run("returns fresh slice copy", func(t *testing.T) {
		t.Parallel()
		b := headless.New(80, 24)

		b.InsertAbove(makeLabelledBuffer("A"))
		b.Clear()
		b.InsertAbove(makeLabelledBuffer("B"))

		got := b.InsertedAboveSinceClear()
		if len(got) != 1 {
			t.Fatalf("len(got) = %d, want 1", len(got))
		}
		got[0] = nil

		again := b.InsertedAboveSinceClear()
		if len(again) != 1 || again[0] == nil || again[0].CellAt(0, 0).Content != "B" {
			t.Fatalf("mutating returned slice affected internal state: %+v", again)
		}
	})

	t.Run("concurrent clear and insert safety", func(t *testing.T) {
		t.Parallel()
		b := headless.New(80, 24)

		var wg sync.WaitGroup
		const iterations = 100

		wg.Go(func() {
			for range iterations {
				b.InsertAbove(makeLabelledBuffer("X"))
			}
		})
		wg.Go(func() {
			for range iterations {
				b.Clear()
			}
		})
		wg.Go(func() {
			for range iterations {
				since := b.InsertedAboveSinceClear()
				sinceCount := b.InsertedAboveSinceClearCount()
				all := b.AllInsertedAbove()
				if len(since) > len(all) {
					t.Errorf("len(since)=%d > len(all)=%d", len(since), len(all))
				}
				if sinceCount < 0 {
					t.Errorf("negative sinceCount=%d", sinceCount)
				}
			}
		})

		wg.Wait()
		if got := b.InsertedAboveCount(); got != iterations {
			t.Fatalf("InsertedAboveCount = %d, want %d", got, iterations)
		}
	})
}
