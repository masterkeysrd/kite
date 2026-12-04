package frames

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestWorkload(t *testing.T) {
	if Rows != 10_000 || ScrollSpeed != 3_000 || Meters != 100 {
		t.Fatal("unexpected workload size")
	}
	if Label(0) != "Sensor 1" || Label(Rows-1) != "Sensor 10000" {
		t.Fatal("unexpected first or last sensor label")
	}
}

func TestFlags(t *testing.T) {
	got, err := Parse(nil)
	if err != nil || got != (Flags{Scenario: "scroll", Duration: 10 * time.Second}) {
		t.Fatal(got, err)
	}
	for _, name := range []string{"idle", "animate", "startup", "resize", "scroll"} {
		got, err := Parse([]string{"--scenario", name, "-duration=200ms", "-out", "file", "-autoscroll"})
		if err != nil || got != (Flags{Scenario: name, Duration: 200 * time.Millisecond, Out: "file", AutoScroll: true}) {
			t.Fatal(got, err)
		}
	}
	for _, args := range [][]string{{"-scenario=no"}, {"-duration=no"}, {"-duration=0"}, {"-duration=-1ns"}, {"extra"}, {"-unknown"}} {
		if _, err := Parse(args); err == nil {
			t.Error(args)
		}
	}
}

func TestOutput(t *testing.T) {
	t.Setenv("BENCH_PROFILE", "")
	for _, tc := range []struct {
		scenario string
		count    int
		want     string
	}{{"idle", 0, "[]"}, {"startup", 1, ""}, {"animate", 2, "[1000000001,1000000002]"}} {
		t.Run(tc.scenario, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "frames.json")
			r, err := New(Flags{Scenario: tc.scenario, Out: path})
			if err != nil {
				t.Fatal(err)
			}
			var stdout bytes.Buffer
			r.stdout = &stdout
			for i := 1; i <= tc.count; i++ {
				if err := r.Record(time.Unix(1, int64(i))); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("early output", err)
			}
			if (tc.count > 0 && stdout.String() != "READY\n") || (tc.count == 0 && stdout.Len() != 0) {
				t.Fatal(stdout.String())
			}
			for range 2 {
				if err := r.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if err := r.Record(time.Now()); !errors.Is(err, os.ErrClosed) {
				t.Fatal(err)
			}
			b, err := os.ReadFile(path)
			if tc.want == "" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatal(err)
				}
			} else if err != nil || string(b) != tc.want {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestBoundAndConcurrentRecord(t *testing.T) {
	var stdout bytes.Buffer
	r := &Recorder{opts: Flags{Out: "enabled"}, stdout: &stdout, samples: make([]int64, maxSamples-1, maxSamples)}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := r.Record(time.Unix(0, 42)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(r.samples) != maxSamples || r.samples[maxSamples-1] != 42 || stdout.String() != "READY\n" {
		t.Fatal("unexpected samples or readiness")
	}
}

func TestErrors(t *testing.T) {
	r := &Recorder{opts: Flags{Out: t.TempDir()}}
	for range 2 {
		if err := r.Close(); err == nil {
			t.Fatal("lost output error")
		}
	}
	rd, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	rd.Close()
	wr.Close()
	r = &Recorder{stdout: wr}
	if err := r.Record(time.Now()); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	if err := r.Close(); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
}
