package frames

import (
	"fmt"
	"runtime"
	"runtime/metrics"
)

// HeapEnv, set to "1" in the environment, makes the app report its Go heap
// when the harness sends SIGUSR1. The app announces support on its readiness
// line, so a harness never signals a binary that cannot answer.
const HeapEnv = "BENCH_HEAP"

const (
	readyLine     = "READY\n"
	readyHeapLine = "READY heap\n"
	heapMetric    = "/memory/classes/heap/objects:bytes"
)

func heapObjectBytes() uint64 {
	sample := []metrics.Sample{{Name: heapMetric}}
	metrics.Read(sample)
	return sample[0].Value.Uint64()
}

// reportHeap writes one "HEAP live=<bytes> gc=<bytes>" line: the heap object
// bytes as they stand, then after a forced collection.
func (r *Recorder) reportHeap() {
	live := heapObjectBytes()
	runtime.GC()
	collected := heapObjectBytes()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	_, _ = fmt.Fprintf(r.stdout, "HEAP live=%d gc=%d\n", live, collected)
}
