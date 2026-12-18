package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type sample struct {
	at                  time.Time
	cpu, rss, footprint uint64
}
type sampler func(int) (sample, error)
type metrics map[string]*float64
type result struct {
	pid     int
	Metrics metrics       `json:"metrics"`
	Window  []int64       `json:"window_unix_ns,omitempty"`
	Elapsed time.Duration `json:"elapsed_ns,omitempty"`
	CPU     uint64        `json:"cpu_ns"`
	Marks   []int64       `json:"frame_marks_unix_ns"`
	Term    *termResult   `json:"term,omitempty"`
}

func frameStats(r *result) error {
	if r.Marks == nil {
		return errors.New("expected JSON array of frame timestamps")
	}
	var previous, count int64
	var gaps []int64
	for _, t := range r.Marks {
		if t <= 0 || t < previous {
			return errors.New("invalid or unordered frame timestamp")
		}
		if t >= r.Window[0] && t < r.Window[1] {
			if count > 0 {
				gaps = append(gaps, t-previous)
			}
			count++
		}
		previous = t
	}
	r.Metrics["frames"] = new(float64(count))
	r.Metrics["fps"] = new(float64(count) / r.Elapsed.Seconds())
	r.Metrics["p99_ms"] = nil
	if len(gaps) > 0 {
		slices.Sort(gaps)
		r.Metrics["p99_ms"] = new(float64(gaps[(99*len(gaps)-1)/100]) / 1e6)
	}
	return nil
}

func medianBytes(samples []uint64) float64 {
	sorted := slices.Clone(samples)
	slices.Sort(sorted)
	n := len(sorted)
	if n == 0 {
		return 0
	}
	return (float64(sorted[(n-1)/2]) + float64(sorted[n/2])) / 2
}

const (
	heapEnv        = "BENCH_HEAP"
	readyLine      = "READY"
	readyHeapLine  = "READY heap"
	heapLinePrefix = "HEAP "
)

type readyEvent struct {
	at   time.Time
	heap bool
}

type heapSample struct {
	live, afterGC uint64
}

func parseHeapLine(line string) (heapSample, bool) {
	var h heapSample
	rest, ok := strings.CutPrefix(line, heapLinePrefix)
	if !ok {
		return h, false
	}
	n, err := fmt.Sscanf(rest, "live=%d gc=%d", &h.live, &h.afterGC)
	return h, err == nil && n == 2
}

func watchReady(rd io.Reader, ready chan<- readyEvent, heap chan<- heapSample) {
	defer close(ready)
	scan := bufio.NewScanner(rd)
	seen := false
	for scan.Scan() {
		line := scan.Text()
		switch {
		case !seen && (line == readyLine || line == readyHeapLine):
			seen = true
			ready <- readyEvent{at: time.Now(), heap: line == readyHeapLine}
		case seen:
			if h, ok := parseHeapLine(line); ok {
				select {
				case heap <- h:
				default:
				}
			}
		}
	}
	if seen {
		io.Copy(io.Discard, rd)
	}
}

func readHeap(
	ctx context.Context,
	p *os.Process,
	done <-chan struct{},
	heap <-chan heapSample,
	timeout time.Duration,
) (heapSample, error) {
	if err := requestHeap(p); err != nil {
		return heapSample{}, fmt.Errorf("heap request: %w", err)
	}
	select {
	case h := <-heap:
		return h, nil
	case <-ctx.Done():
		return heapSample{}, ctx.Err()
	case <-done:
		return heapSample{}, errors.New("child exited before reporting its heap")
	case <-time.After(timeout):
		return heapSample{}, errors.New("timed out waiting for the child's heap report")
	}
}

func liveUntil(ctx context.Context, done <-chan struct{}, t time.Time) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		return errors.New("child exited before measurement ended")
	case <-time.After(time.Until(t)):
		return nil
	}
}

type termSpec struct {
	cols, rows int
}

type runSpec struct {
	bin, scenario             string
	duration, warmup, timeout time.Duration
	read                      sampler
	term                      *termSpec
}

func measure(ctx context.Context, bin, scenario string, duration, warmup, timeout time.Duration, read sampler) (result, error) {
	return measureRun(ctx, runSpec{
		bin: bin, scenario: scenario, duration: duration,
		warmup: warmup, timeout: timeout, read: read,
	})
}

func measureRun(ctx context.Context, spec runSpec) (result, error) {
	bin, scenario, duration := spec.bin, spec.scenario, spec.duration
	warmup, timeout, read := spec.warmup, spec.timeout, spec.read
	var r result
	dir, err := os.MkdirTemp("", "kite-bench-*")
	if err != nil {
		return r, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "frames.json")
	lifetime := warmup + duration + time.Second
	if scenario == "startup" {
		lifetime = timeout
	}
	args := []string{"-scenario", scenario, "-out", path, "-duration", lifetime.String()}
	if scenario == "scroll" {
		args = append(args, "-autoscroll")
	}
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), heapEnv+"=1")
	cmd.Stderr = os.Stderr
	rd, wr, err := os.Pipe()
	if err != nil {
		return r, err
	}
	defer rd.Close()
	var pty *ptyRun
	var output *outputLog
	if spec.term == nil {
		cmd.Stdout = wr
	} else {
		cmd.ExtraFiles = []*os.File{wr}
		if pty, err = startPTY(cmd, spec.term.cols, spec.term.rows); err != nil {
			wr.Close()
			return r, err
		}
		defer pty.close()
		output = &outputLog{}
	}
	ready := make(chan readyEvent, 1)
	heaps := make(chan heapSample, 1)
	go watchReady(rd, ready, heaps)
	launch := time.Now()
	err = cmd.Start()
	wr.Close()
	if err != nil {
		return r, err
	}
	r.pid = cmd.Process.Pid
	if pty != nil {
		pty.releaseSlave()
		go io.Copy(output, pty.master)
	}
	done := make(chan struct{})
	var waitErr error
	go func() { waitErr = cmd.Wait(); close(done) }()
	defer func() { cmd.Process.Kill(); <-done }()
	var stamp time.Time
	var reportsHeap bool
	select {
	case <-ctx.Done():
		return r, ctx.Err()
	case <-time.After(timeout):
		return r, errors.New("timed out waiting for READY")
	case ev := <-ready:
		stamp, reportsHeap = ev.at, ev.heap
		if stamp.IsZero() {
			return r, errors.New("stdout ended before READY")
		}
	}
	r.Metrics = metrics{"ready_ms": new(float64(stamp.Sub(launch)) / 1e6)}
	if pty != nil && scenario == "resize" {
		resizeCtx, stopResize := context.WithCancel(ctx)
		defer stopResize()
		go resizeLoop(resizeCtx, pty, *spec.term)
	}

	measureSteadyState := func() error {
		if err := liveUntil(ctx, done, stamp.Add(warmup)); err != nil {
			return err
		}
		start, err := read(cmd.Process.Pid)
		if err != nil {
			return err
		}
		end := start
		rss, foot := start.rss, start.footprint
		rssSamples, footSamples := []uint64{start.rss}, []uint64{start.footprint}
		for end.at.Sub(start.at) < duration {
			next := end.at.Add(100 * time.Millisecond)
			if stop := start.at.Add(duration); next.After(stop) {
				next = stop
			}
			if err := liveUntil(ctx, done, next); err != nil {
				return err
			}
			end, err = read(cmd.Process.Pid)
			if err != nil {
				return err
			}
			rss = max(rss, end.rss)
			foot = max(foot, end.footprint)
			rssSamples = append(rssSamples, end.rss)
			footSamples = append(footSamples, end.footprint)
		}
		select {
		case <-done:
			return errors.New("child exited before final sample")
		default:
		}
		r.Elapsed = end.at.Sub(start.at)
		r.Window = []int64{start.at.UnixNano(), end.at.UnixNano()}
		drift := time.Duration(r.Window[1]-r.Window[0]) - r.Elapsed
		if drift.Abs() > 5*time.Millisecond || end.cpu < start.cpu {
			return errors.New("sampling clocks changed during measurement")
		}
		r.CPU = end.cpu - start.cpu
		r.Metrics["cpu_pct"] = new(100 * float64(r.CPU) / float64(r.Elapsed))
		r.Metrics["steady_rss_bytes"] = new(medianBytes(rssSamples))
		r.Metrics["steady_footprint_bytes"] = new(medianBytes(footSamples))
		r.Metrics["sampled_peak_rss_bytes"] = new(float64(rss))
		r.Metrics["sampled_peak_footprint_bytes"] = new(float64(foot))
		if reportsHeap {
			h, err := readHeap(ctx, cmd.Process, done, heaps, timeout)
			if err != nil {
				return err
			}
			r.Metrics["heap_live_bytes"] = new(float64(h.live))
			r.Metrics["heap_after_gc_bytes"] = new(float64(h.afterGC))
		}

		return nil
	}

	if scenario != "startup" {
		if err := measureSteadyState(); err != nil {
			return r, err
		}
	}
	select {
	case <-ctx.Done():
		return r, ctx.Err()
	case <-time.After(time.Until(stamp.Add(lifetime).Add(timeout))):
		return r, errors.New("timed out waiting for child exit")
	case <-done:
	}
	if waitErr != nil {
		return r, fmt.Errorf("child: %w", waitErr)
	}
	r.Metrics["lifetime_peak_rss_bytes"] = new(float64(peakRSS(cmd.ProcessState)))
	if scenario != "startup" {
		data, err := os.ReadFile(path)
		if err != nil {
			return r, err
		}
		if err = json.Unmarshal(data, &r.Marks); err != nil {
			return r, err
		}
		if err = frameStats(&r); err != nil {
			return r, err
		}
	}
	if output != nil {
		chunks, overflow := output.snapshot()
		if overflow {
			return r, errors.New("terminal output log overflowed")
		}
		lo, hi := int64(math.MinInt64), int64(math.MaxInt64)
		if r.Window != nil {
			lo, hi = r.Window[0], r.Window[1]
		}
		termStats(&r, chunks, lo, hi, spec.term.cols, spec.term.rows)
	}
	return r, nil
}

const (
	resizeInterval = 500 * time.Millisecond
	resizeShrink   = 3
	resizeShrinkOf = 4
)

func resizeLoop(ctx context.Context, pty *ptyRun, size termSpec) {
	small := termSpec{
		cols: size.cols * resizeShrink / resizeShrinkOf,
		rows: size.rows * resizeShrink / resizeShrinkOf,
	}
	sizes := [2]termSpec{small, size}
	ticker := time.NewTicker(resizeInterval)
	defer ticker.Stop()
	for i := 0; ; i++ {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			next := sizes[i%len(sizes)]
			if pty.resize(next.cols, next.rows) != nil {
				return
			}
		}
	}
}
