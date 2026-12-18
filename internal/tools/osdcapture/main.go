package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/masterkeysrd/kite/x/osdrive"
)

const (
	exitOther = iota + 1
	exitUsage
	exitPermission
	exitNotFound
	exitTimeout
	exitUnsupported
)

type request struct {
	window  osdrive.WindowID
	display osdrive.DisplayID
	opts    osdrive.CaptureOptions
	out     string
	lock    string
}

type command struct {
	take func(request) (osdrive.Capture, error)
	wait time.Duration
	file *os.File
}

type bounds struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type result struct {
	Bounds bounds  `json:"bounds"`
	Scale  float64 `json:"scale"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
}

var acquire = func(string, time.Duration) (*os.File, error) {
	return nil, osdrive.ErrUnsupported
}

// A global reference keeps the descriptor alive until the OS closes it at exit.
var process = command{take: capture, wait: lockWait}

const lockWait = 60 * time.Second // Allow queued tools to finish several slow captures.

func main() {
	os.Exit(process.run(os.Args[1:], os.Stdout))
}

func (c *command) run(args []string, stdout io.Writer) int {
	enc := json.NewEncoder(stdout)
	r, err := parse(args)
	if err != nil {
		return failure(enc, err, "usage", exitUsage)
	}

	shot, err := c.execute(r)
	if err != nil {
		kind, code := classify(err)

		return failure(enc, err, kind, code)
	}

	p, s := shot.Bounds.Origin, shot.Bounds.Size
	pixels := shot.Image.Bounds().Size()
	err = enc.Encode(result{
		Bounds: bounds{X: p.X, Y: p.Y, Width: s.Width, Height: s.Height},
		Scale:  shot.Scale,
		Width:  pixels.X,
		Height: pixels.Y,
	})
	if err != nil {
		return exitOther
	}

	return 0
}

func (c *command) execute(r request) (osdrive.Capture, error) {
	file, err := acquire(r.lock, c.wait)
	if err != nil {
		return osdrive.Capture{}, err
	}
	c.file = file
	shot, err := c.take(r)
	if err != nil {
		return osdrive.Capture{}, err
	}

	out, err := os.OpenFile(r.out, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return osdrive.Capture{}, err
	}
	encodeErr := png.Encode(out, shot.Image)

	return shot, errors.Join(encodeErr, out.Close())
}

func parse(args []string) (request, error) {
	var r request
	flags := flag.NewFlagSet("osdcapture", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&r.out, "out", "", "PNG path")
	path := filepath.Join(os.TempDir(), "kite-osdcapture.lock")
	flags.StringVar(&r.lock, "lock", path, "lock path")
	flags.Func("window", "window ID", targetID(&r.window))
	flags.Func("display", "display ID", targetID(&r.display))
	flags.Func("region", "x,y,w,h", func(value string) error {
		region, err := parseRegion(value)
		r.opts.Region = region

		return err
	})
	mode := flags.String("mode", "", "window, frame or screen")
	if err := flags.Parse(args); err != nil {
		return r, err
	}
	if flags.NArg() != 0 || r.out == "" || r.lock == "" {
		return r, errors.New("expected -out file.png and no positional arguments")
	}
	if r.window != 0 && r.display != 0 {
		return r, errors.New("choose either -window or -display")
	}

	var explicitMode bool
	flags.Visit(func(f *flag.Flag) {
		explicitMode = explicitMode || f.Name == "mode"
	})
	if explicitMode {
		modes := map[string]osdrive.CaptureMode{
			"window": osdrive.WindowOnly,
			"frame":  osdrive.WithFrame,
			"screen": osdrive.OnScreen,
		}
		m, ok := modes[*mode]
		if !ok || r.window == 0 {
			return r, errors.New("-mode requires -window and window, frame or screen")
		}
		r.opts.Mode = m
	}

	return r, nil
}

func targetID[T ~uint32](id *T) func(string) error {
	return func(value string) error {
		const bits = 32 // Both desktop identifiers are unsigned 32-bit values.
		n, err := strconv.ParseUint(value, 10, bits)
		if err != nil || n == 0 || *id != 0 {
			return errors.New("expected one positive 32-bit ID")
		}
		*id = T(n)

		return nil
	}
}

func parseRegion(value string) (osdrive.Rect, error) {
	var r osdrive.Rect
	coords := []*float64{&r.Origin.X, &r.Origin.Y, &r.Size.Width, &r.Size.Height}
	parts := strings.Split(value, ",")
	if len(parts) != len(coords) {
		return r, errors.New("expected x,y,w,h")
	}
	for i, part := range parts {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return r, fmt.Errorf("invalid coordinate %q", part)
		}
		*coords[i] = n
	}
	if r.Size.Width <= 0 || r.Size.Height <= 0 {
		return r, errors.New("region dimensions must be positive")
	}

	return r, nil
}

func capture(r request) (osdrive.Capture, error) {
	if r.window != 0 {
		w, err := osdrive.WindowByID(r.window)
		if err != nil {
			return osdrive.Capture{}, err
		}

		return w.Capture(r.opts)
	}

	displays, err := osdrive.Displays()
	if err != nil {
		return osdrive.Capture{}, err
	}
	for _, d := range displays {
		if d.ID == r.display || (r.display == 0 && d.Main) {
			return d.Capture(r.opts)
		}
	}

	return osdrive.Capture{}, osdrive.ErrNotFound
}

func classify(err error) (string, int) {
	switch {
	case errors.Is(err, osdrive.ErrPermission):
		return "permission", exitPermission
	case errors.Is(err, osdrive.ErrNotFound):
		return "not_found", exitNotFound
	case errors.Is(err, osdrive.ErrTimeout):
		return "timeout", exitTimeout
	case errors.Is(err, osdrive.ErrUnsupported):
		return "unsupported", exitUnsupported
	default:
		return "other", exitOther
	}
}

func failure(enc *json.Encoder, err error, kind string, code int) int {
	_ = enc.Encode(map[string]string{"error": err.Error(), "kind": kind})

	return code
}
