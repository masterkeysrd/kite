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
			if got, ok := in.next(); !ok || got != i {
				t.Fatalf("event %d = %d, present %v", i, got, ok)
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
