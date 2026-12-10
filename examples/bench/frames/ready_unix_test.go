//go:build unix

package frames

import (
	"io"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestReadyDescriptor(t *testing.T) {
	t.Setenv("BENCH_PROFILE", "")
	rd, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	fd, err := syscall.Dup(int(wr.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	if err := wr.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := New(Flags{Scenario: "idle", ReadyFD: fd})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Record(time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rd)
	if err != nil || string(got) != "READY\n" {
		t.Fatalf("got %q, %v", got, err)
	}
}
