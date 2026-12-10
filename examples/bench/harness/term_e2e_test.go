//go:build darwin || linux

package main

import (
	"errors"
	"io/fs"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const termAppPackage = "github.com/masterkeysrd/kite/examples/bench/kite-term"

func buildTermApp(t *testing.T) string {
	t.Helper()
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("requires the go tool")
	}
	bin := filepath.Join(t.TempDir(), "kite-term")
	out, err := exec.Command(goTool, "build", "-o", bin, termAppPackage).CombinedOutput()
	if err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

func TestTermEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the terminal benchmark app")
	}
	bin := buildTermApp(t)
	read, err := newSampler()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		scenario string
		duration time.Duration
		warmup   time.Duration
	}{
		{"startup", 0, 0},
		{"animate", time.Second, 250 * time.Millisecond},
		{"resize", 1200 * time.Millisecond, 100 * time.Millisecond},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			r, err := measureRun(t.Context(), runSpec{
				bin:      bin,
				scenario: tc.scenario,
				duration: tc.duration,
				warmup:   tc.warmup,
				timeout:  20 * time.Second,
				read:     read,
				term:     &termSpec{cols: defaultCols, rows: defaultRows},
			})
			if errors.Is(err, fs.ErrPermission) {
				t.Skipf("pseudo-terminals are not permitted here: %v", err)
			}
			if err != nil {
				t.Fatal(err)
			}
			if r.Metrics["ready_ms"] == nil {
				t.Fatal("no READY")
			}
			if r.Term == nil || r.Term.BytesTotal <= 0 || r.Term.WritesTotal <= 0 {
				t.Fatalf("no terminal output: %+v", r.Term)
			}
			if r.Term.Escapes.Printable == 0 {
				t.Fatalf("no printable output: %+v", r.Term.Escapes)
			}
			if tc.scenario == "startup" {
				return
			}
			if frames := r.Metrics["frames"]; frames == nil || *frames <= 0 {
				t.Fatalf("no frames: %v", r.Metrics)
			}
			if len(r.Term.BytesPerFrame) == 0 {
				t.Fatal("no per-frame attribution")
			}
		})
	}
}
