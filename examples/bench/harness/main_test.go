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

func TestMedianBytes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		samples []uint64
		want    float64
	}{
		{"empty", nil, 0},
		{"single", []uint64{7}, 7},
		{"odd ignores spike", []uint64{100, 900, 100}, 100},
		{"even averages middle", []uint64{400, 100, 300, 200}, 250},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := medianBytes(tc.samples); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSteadyMemoryIgnoresSpike(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("requires /bin/sh")
	}
	const steady, spike = 100 << 20, 900 << 20
	calls := 0
	read := func(int) (sample, error) {
		calls++
		mem := uint64(steady)
		if calls == 3 {
			mem = spike
		}
		return sample{at: time.Now(), rss: mem, footprint: mem}, nil
	}
	script := "printf 'READY\\n'; printf '[]' > \"$4\"; sleep .6"
	r, err := measure(t.Context(), child(t, script), "idle", 400*time.Millisecond, 0, time.Second, read)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"steady_rss_bytes", "steady_footprint_bytes"} {
		if v := r.Metrics[k]; v == nil || *v != steady {
			t.Fatalf("%s = %v, want %d", k, v, steady)
		}
	}
	for _, k := range []string{"sampled_peak_rss_bytes", "sampled_peak_footprint_bytes"} {
		if v := r.Metrics[k]; v == nil || *v != spike {
			t.Fatalf("%s = %v, want %d", k, v, spike)
		}
	}
}

func TestParseHeapLine(t *testing.T) {
	for _, tc := range []struct {
		line string
		want heapSample
		ok   bool
	}{
		{"HEAP live=1048576 gc=524288", heapSample{1048576, 524288}, true},
		{"HEAP live=1", heapSample{}, false},
		{"HEAP live=x gc=2", heapSample{}, false},
		{"READY heap", heapSample{}, false},
		{"", heapSample{}, false},
	} {
		got, ok := parseHeapLine(tc.line)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("parseHeapLine(%q) = %+v, %v; want %+v, %v", tc.line, got, ok, tc.want, tc.ok)
		}
	}
}

func TestWatchReady(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		heap        bool
		sample      *heapSample
		noReady     bool
	}{
		{name: "plain ready", input: "READY\n"},
		{name: "ready with heap support", input: "READY heap\n", heap: true},
		{
			name:   "heap report after ready",
			input:  "noise\nREADY heap\nHEAP live=10 gc=4\n",
			heap:   true,
			sample: &heapSample{10, 4},
		},
		{name: "heap before ready is ignored", input: "HEAP live=1 gc=1\nREADY\n"},
		{name: "no ready", input: "HEAP live=1 gc=1\n", noReady: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ready := make(chan readyEvent, 1)
			heaps := make(chan heapSample, 1)
			watchReady(strings.NewReader(tc.input), ready, heaps)
			ev := <-ready
			if tc.noReady != ev.at.IsZero() || ev.heap != tc.heap {
				t.Fatalf("ready event = %+v", ev)
			}
			select {
			case got := <-heaps:
				if tc.sample == nil || got != *tc.sample {
					t.Fatalf("heap sample = %+v, want %v", got, tc.sample)
				}
			default:
				if tc.sample != nil {
					t.Fatal("missing heap sample")
				}
			}
		})
	}
}

func TestHeapMetricsRequireChildSupport(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("requires /bin/sh")
	}
	read := func(int) (sample, error) { return sample{at: time.Now(), rss: 1, footprint: 1}, nil }
	const reports = "trap 'printf \"HEAP live=3145728 gc=1048576\\n\"' USR1; " +
		"printf 'READY heap\\n'; printf '[]' > \"$4\"; sleep 1 & wait; wait"
	for _, tc := range []struct {
		name, script string
		want         bool
	}{
		{"reports heap", reports, true},
		{"plain ready is never signalled", "printf 'READY\\n'; printf '[]' > \"$4\"; sleep .6", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := measure(t.Context(), child(t, tc.script), "idle", 300*time.Millisecond, 0, 2*time.Second, read)
			if err != nil {
				t.Fatal(err)
			}
			live, gc := r.Metrics["heap_live_bytes"], r.Metrics["heap_after_gc_bytes"]
			if !tc.want {
				if live != nil || gc != nil {
					t.Fatalf("unexpected heap metrics: %v %v", live, gc)
				}
				return
			}
			if live == nil || *live != 3<<20 || gc == nil || *gc != 1<<20 {
				t.Fatalf("heap metrics = %v %v, want 3 MiB and 1 MiB", live, gc)
			}
		})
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
			r, err := measure(
				t.Context(),
				child(t, tc.script),
				tc.scenario,
				50*time.Millisecond,
				20*time.Millisecond,
				2*time.Second,
				read,
			)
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
