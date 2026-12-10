package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"time"
)

const (
	portGFX     = "gfx"
	portTerm    = "term"
	defaultCols = 120
	defaultRows = 40
)

type series struct {
	Runs    []result `json:"runs"`
	Medians metrics  `json:"medians"`
}

func medians(runs []result) metrics {
	m := metrics{}
	for k := range runs[0].Metrics {
		var values []float64
		for _, r := range runs {
			if v := r.Metrics[k]; v != nil {
				values = append(values, *v)
			}
		}
		n := len(values)
		if n == 0 {
			m[k] = nil
			continue
		}
		slices.Sort(values)
		m[k] = new((values[(n-1)/2] + values[n/2]) / 2)
	}
	return m
}

func run(ctx context.Context) error {
	bin := flag.String("bin", "", "prebuilt benchmark executable (required)")
	port := flag.String("port", portGFX, "gfx or term (term runs the app on a pseudo-terminal)")
	cols := flag.Int("cols", defaultCols, "term only: pseudo-terminal columns")
	rows := flag.Int("rows", defaultRows, "term only: pseudo-terminal rows")
	scenario := flag.String(
		"scenario",
		"all",
		"all, startup, scroll, animate or idle; resize is term only (gfx: manual)",
	)
	runs := flag.Int("runs", 3, "repetitions per scenario")
	duration := flag.Duration("duration", 0, "sustained window (default 10s, idle 60s)")
	warmup := flag.Duration("warmup", 2*time.Second, "time after READY to discard")
	timeout := flag.Duration("timeout", 15*time.Second, "readiness and exit timeout")
	out := flag.String("out", "", "JSON output file (default stdout)")
	html := flag.String("html", "", "also write a self-contained HTML report to this file")
	view := flag.String("view", "", "render this existing results or frame JSON to HTML and exit (needs -html)")
	flag.Parse()
	if flag.NArg() > 0 || *runs < 1 || *duration < 0 || *warmup < 0 || *timeout <= 0 {
		return errors.New("invalid arguments; see -help")
	}
	if *view != "" {
		if *bin != "" || *html == "" {
			return errors.New("-view requires -html and no -bin")
		}
		return viewHTML(*view, *html)
	}
	if *bin == "" {
		return errors.New("-bin is required; see -help")
	}
	if *port != portGFX && *port != portTerm {
		return fmt.Errorf("unknown -port %q; want %s or %s", *port, portGFX, portTerm)
	}
	var spec *termSpec
	if *port == portTerm {
		if *cols < 1 || *rows < 1 || *cols > math.MaxUint16 || *rows > math.MaxUint16 {
			return errors.New("-cols and -rows must be between 1 and 65535")
		}
		spec = &termSpec{cols: *cols, rows: *rows}
	}
	names := []string{"startup", "scroll", "animate", "idle"}
	if spec != nil {
		names = append(names, "resize")
	}
	if *scenario != "all" {
		if *scenario == "resize" && spec == nil {
			return errors.New("automatic macOS resize is omitted; resize the standalone window manually")
		}
		if !slices.Contains(names, *scenario) {
			return fmt.Errorf("unknown scenario %q", *scenario)
		}
		names = []string{*scenario}
	}
	read, err := newSampler()
	if err != nil {
		return err
	}
	binary, err := filepath.Abs(*bin)
	if err != nil {
		return err
	}
	scenarios := map[string]series{}
	for _, name := range names {
		window := *duration
		if window == 0 {
			window = 10 * time.Second
			if name == "idle" {
				window = time.Minute
			}
		}
		var s series
		for i := range *runs {
			fmt.Fprintf(os.Stderr, "%s %d/%d\n", name, i+1, *runs)
			r, err := measureRun(ctx, runSpec{
				bin: binary, scenario: name, duration: window,
				warmup: *warmup, timeout: *timeout, read: read, term: spec,
			})
			if err != nil {
				return fmt.Errorf("%s run %d: %w", name, i+1, err)
			}
			s.Runs = append(s.Runs, r)
		}
		s.Medians = medians(s.Runs)
		scenarios[name] = s
	}
	report := map[string]any{
		"binary":    binary,
		"platform":  runtime.GOOS + "/" + runtime.GOARCH,
		"warmup_ns": *warmup,
		"scenarios": scenarios,
	}
	if spec != nil {
		report["port"] = portTerm
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if *out != "" {
		if err := os.WriteFile(*out, data, 0644); err != nil {
			return err
		}
	} else if _, err := os.Stdout.Write(data); err != nil {
		return err
	}
	if *html != "" {
		d, err := parseReport(data)
		if err != nil {
			return err
		}
		f, err := os.Create(*html)
		if err != nil {
			return err
		}
		err = errors.Join(renderHTML(f, d), f.Close())
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "report: %s\n", *html)
	}
	return nil
}

func viewHTML(in, out string) error {
	data, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	d, err := parseReport(data)
	if err != nil {
		return err
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	return errors.Join(renderHTML(f, d), f.Close())
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
