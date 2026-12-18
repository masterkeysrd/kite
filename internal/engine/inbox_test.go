package engine

import (
	"slices"
	"testing"
	"time"
)

func TestHostInboxPostWakesAndNeverBlocks(t *testing.T) {
	for _, count := range []int{1, 1000} {
		in := NewInbox(func(int) InputKey { return InputKey{} })
		done := make(chan struct{})
		go func() {
			defer close(done)
			for i := range count {
				in.Post(i)
			}
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("Post blocked with nobody receiving")
		}
		select {
		case <-in.signal:
		default:
			t.Fatal("Post did not signal the loop")
		}
		for i := range count {
			if got, ok := in.next(); !ok || got.raw != i {
				t.Fatalf("event %d = %d, present %v", i, got.raw, ok)
			}
		}
		if _, ok := in.next(); ok {
			t.Fatal("extra event after final take")
		}
	}
}

func TestHostInboxTakeSwapsBuffers(t *testing.T) {
	for _, kind := range []InputKind{Motion, Wheel, Resize} {
		in := NewInbox(func(int) InputKey { return InputKey{Kind: kind} })
		in.Post(1)
		in.dispatchContinuous(func(_ InputKey, got []int) {
			in.Post(2)
			if !slices.Equal(got, []int{1}) {
				t.Fatalf("first batch overwritten: %v", got)
			}
		})
		var next []int
		in.dispatchContinuous(func(_ InputKey, got []int) { next = slices.Clone(got) })
		if !slices.Equal(next, []int{2}) {
			t.Fatalf("second batch: %v", next)
		}
	}
}

func TestInboxGestureAllocations(t *testing.T) {
	for _, mode := range []string{"post", "batch"} {
		t.Run(mode, func(t *testing.T) {
			in := benchInbox()
			events := []int{benchMotion, benchButton, benchMotion, benchMotion, benchButton}
			gesture := func() {
				if mode == "batch" {
					in.PostBatch(events)
				} else {
					for _, raw := range events {
						in.Post(raw)
					}
				}
				drain(in)
			}

			gesture()
			if got := testing.AllocsPerRun(100, gesture); got != 0 {
				t.Fatalf("steady-state allocations per gesture = %v, want 0", got)
			}
		})
	}
}

func TestInboxRecycledMotion(t *testing.T) {
	in := benchInbox()
	for range maxMotionBatches + 1 {
		in.PostBatch([]int{2, 3, benchButton})
	}
	drain(in)

	if got := len(in.freeMotion); got != maxMotionBatches {
		t.Fatalf("cached %d batches, want %d", got, maxMotionBatches)
	}
	for _, groups := range in.freeMotion {
		if len(groups) != 0 || cap(groups) == 0 {
			t.Fatalf("recycled batch len=%d cap=%d", len(groups), cap(groups))
		}
		raw := groups[:1][0].raw
		if len(raw) != 0 || cap(raw) < 2 || raw[:2][0] != 0 || raw[:2][1] != 0 {
			t.Fatalf("recycled samples len=%d storage=%v", len(raw), raw[:cap(raw)])
		}
	}

	in.Post(4)
	if len(in.motion) != 1 || len(in.motion[0].raw) != 1 || in.motion[0].raw[0] != 4 {
		t.Fatalf("unexpected next batch: %v", in.motion)
	}

	in.Post(benchButton)
	task, ok := in.next()
	if !ok || len(task.before) != 1 {
		t.Fatal("missing motion before button")
	}
	in.recycleMotion(task.before)

	loop := Loop[int]{Inbox: in}
	loop.ResetInput()
	if in.motion != nil || in.freeMotion != nil || in.returnedMotion != nil {
		t.Fatal("reset retained motion storage")
	}
}

func BenchmarkInboxHover(b *testing.B) {
	in := benchInbox()
	b.ReportAllocs()
	for b.Loop() {
		for range 8 {
			in.Post(benchMotion)
		}
		drain(in)
	}
}

func BenchmarkInboxDragGesture(b *testing.B) {
	in := benchInbox()
	b.ReportAllocs()
	for b.Loop() {
		for range 3 {
			in.Post(benchMotion)
		}
		in.Post(benchButton)
		for range 8 {
			in.Post(benchMotion)
		}
		in.Post(benchButton)
		drain(in)
	}
}

func BenchmarkInboxPostOnly(b *testing.B) {
	in := benchInbox()
	b.ReportAllocs()
	for b.Loop() {
		in.Post(benchMotion)
		in.Post(benchMotion)
		in.Post(benchMotion)
		in.Post(benchMotion)
		drain(in)
	}
}

const (
	benchMotion = 0
	benchButton = 1
)

func benchInbox() *Inbox[int] {
	return NewInbox(func(raw int) InputKey {
		if raw == benchButton {
			return InputKey{Kind: ButtonChange}
		}

		return InputKey{Kind: Motion}
	})
}

func drain(in *Inbox[int]) {
	in.dispatchContinuous(func(InputKey, []int) {})
	for {
		task, ok := in.next()
		if !ok {
			return
		}
		in.recycleMotion(task.before)
	}
}
