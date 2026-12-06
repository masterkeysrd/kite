package wake

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestBatchCoalescesConcurrentRequests(t *testing.T) {
	var batch Batch
	for range 3 {
		var workers sync.WaitGroup
		var posts atomic.Int32
		for range 100 {
			workers.Go(func() {
				if batch.Request() {
					posts.Add(1)
				}
			})
		}
		workers.Wait()
		if n := posts.Load(); n != 1 {
			t.Fatalf("posted %d wakes for one batch, want 1", n)
		}
		if !batch.Pending() {
			t.Fatal("batch not pending after Request")
		}
		batch.Consume()
		if batch.Pending() {
			t.Fatal("batch still pending after Consume")
		}
	}
}

func BenchmarkBatchRequestConsume(b *testing.B) {
	var batch Batch
	b.ReportAllocs()
	for b.Loop() {
		if batch.Request() {
			batch.Consume()
		}
	}
}

func BenchmarkBatchCoalescedRequest(b *testing.B) {
	var batch Batch
	batch.Request()
	b.ReportAllocs()
	for b.Loop() {
		_ = batch.Request()
	}
}
