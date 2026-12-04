package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFramesAndMedians(t *testing.T) {
	r := result{Metrics: metrics{}, Marks: []int64{1, 100, 200, 400, 1100}, Window: []int64{100, 1100}, Elapsed: 1000}
	if err := frameStats(&r); err != nil {
		t.Fatal(err)
	}
	if *r.Metrics["frames"] != 3 || *r.Metrics["fps"] != 3e6 || *r.Metrics["p99_ms"] != .0002 {
		t.Fatal(r.Metrics)
	}
	idle := result{Metrics: metrics{}, Marks: []int64{}, Window: r.Window, Elapsed: r.Elapsed}
	if err := frameStats(&idle); err != nil {
		t.Fatal(err)
	}
	m := medians([]result{idle, r})
	if idle.Metrics["p99_ms"] != nil || *m["p99_ms"] != .0002 || *m["frames"] != 1.5 {
		t.Fatal(m)
	}
	for _, marks := range [][]int64{nil, {2, 1}, {0}} {
		r.Marks = marks
		if frameStats(&r) == nil {
			t.Fatal("accepted", marks)
		}
	}
}

func child(t *testing.T, script string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "child")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	return bin
}
func TestChildLifecycle(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("requires /bin/sh")
	}
	read := func(int) (sample, error) { return sample{at: time.Now()}, nil }
	for _, tc := range []struct{ name, scenario, script, err string }{
		{"startup", "startup", "printf 'READY\\n'", ""},
		{"no ready", "startup", "exit 0", "before READY"},
		{"failed startup", "startup", "printf 'READY\\n'; exit 4", "exit status 4"},
		{"early exit", "idle", "printf 'READY\\n'; exit 0", "before measurement ended"},
		{"no ready timeout", "idle", "exec sleep 10", "timed out waiting for READY"},
		{"idle", "idle", "printf 'READY\\n'; printf '[]' > \"$4\"; sleep .35", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := measure(t.Context(), child(t, tc.script), tc.scenario, 50*time.Millisecond, 20*time.Millisecond, 200*time.Millisecond, read)
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("got %v, want %s", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.scenario == "idle" && *r.Metrics["fps"] != 0 {
				t.Fatal(r)
			}
		})
	}
}
