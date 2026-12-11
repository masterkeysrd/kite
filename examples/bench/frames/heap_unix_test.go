//go:build unix

package frames

import (
	"bytes"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestHeapSignalReportsHeap(t *testing.T) {
	t.Setenv("BENCH_PROFILE", "")
	t.Setenv(HeapEnv, "1")
	r, err := New(Flags{Scenario: "idle"})
	if err != nil {
		t.Fatal(err)
	}
	var out syncBuffer
	r.stdout = &out
	if !r.heap {
		t.Fatal("heap reporting not enabled by " + HeapEnv)
	}
	if err := r.Record(time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGUSR1); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "HEAP live=") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(out.String(), "\n")
	if lines[0] != "READY heap\n" || !heapLine.MatchString(lines[1]) {
		t.Fatalf("got %q, want READY heap then a HEAP line", out.String())
	}
}

func TestHeapDisabledByDefault(t *testing.T) {
	t.Setenv("BENCH_PROFILE", "")
	t.Setenv(HeapEnv, "")
	r, err := New(Flags{Scenario: "idle"})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if r.heap || r.stopHeap != nil {
		t.Fatal("heap reporting enabled without " + HeapEnv)
	}
}
