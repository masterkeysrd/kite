package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestNativeProcessSampling(t *testing.T) {
	read, err := newSampler()
	if err != nil {
		t.Fatal(err)
	}
	r, err := measure(t.Context(), child(t, "printf 'READY\\n'; printf '[]' > \"$4\"; sleep .35"), "idle", 50*time.Millisecond, 0, time.Second, read)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{
		"steady_rss_bytes", "steady_footprint_bytes",
		"sampled_peak_rss_bytes", "sampled_peak_footprint_bytes", "lifetime_peak_rss_bytes",
	}
	for _, k := range keys {
		if v := r.Metrics[k]; v == nil || *v <= 0 {
			t.Fatalf("invalid %s: %v", k, v)
		}
	}
}

func TestTimeoutReapsChild(t *testing.T) {
	pidfile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("BENCH_PID_FILE", pidfile)
	_, err := measure(t.Context(), child(t, "printf %s $$ > \"$BENCH_PID_FILE\"; exec sleep 10"), "startup", time.Second, 0, 200*time.Millisecond, nil)
	if err == nil {
		t.Fatal("expected timeout")
	}
	data, err := os.ReadFile(pidfile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	if err = syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("child not reaped: %v", err)
	}
}
