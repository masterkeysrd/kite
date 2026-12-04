package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"time"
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
	scenario := flag.String("scenario", "all", "all, startup, scroll, animate or idle; resize is manual only")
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
	names := []string{"startup", "scroll", "animate", "idle"}
	if *scenario != "all" {
		if *scenario == "resize" {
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
			r, err := measure(ctx, binary, name, window, *warmup, *timeout, read)
			if err != nil {
				return fmt.Errorf("%s run %d: %w", name, i+1, err)
			}
			s.Runs = append(s.Runs, r)
		}
		s.Medians = medians(s.Runs)
		scenarios[name] = s
	}
	data, err := json.MarshalIndent(map[string]any{"binary": binary, "platform": runtime.GOOS + "/" + runtime.GOARCH, "warmup_ns": *warmup, "scenarios": scenarios}, "", "  ")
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
