package frames

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/pprof"
	"strconv"
	"sync"
	"time"
)

const (
	Rows        = 10_000
	ScrollSpeed = 3_000
	Meters      = 100
	maxSamples  = 1 << 20
)

func Label(index int) string {
	return "Sensor " + strconv.Itoa(index+1)
}

type Flags struct {
	Scenario   string
	Out        string
	Duration   time.Duration
	AutoScroll bool
}

func Parse(args []string) (Flags, error) {
	var opts Flags
	fs := flag.NewFlagSet("frames", flag.ContinueOnError)
	fs.StringVar(&opts.Out, "out", "", "frame timestamp JSON file")
	fs.StringVar(&opts.Scenario, "scenario", "scroll", "startup, idle, scroll, animate or resize")
	fs.BoolVar(&opts.AutoScroll, "autoscroll", false, "scroll without wheel input")
	fs.DurationVar(&opts.Duration, "duration", 10*time.Second, "positive run time from first READY")
	if err := fs.Parse(args); err != nil {
		return Flags{}, err
	}
	if opts.Duration <= 0 {
		return Flags{}, fmt.Errorf("-duration must be positive, got %s", opts.Duration)
	}
	if fs.NArg() != 0 {
		return Flags{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	switch opts.Scenario {
	case "startup", "idle", "scroll", "animate", "resize":
	default:
		return Flags{}, fmt.Errorf("unknown scenario %q", opts.Scenario)
	}
	return opts, nil
}

type Recorder struct {
	mu            sync.Mutex
	opts          Flags
	stdout        io.Writer
	samples       []int64
	ready, closed bool
	err           error
	cpu           *os.File
	prefix        string
}

var _ io.Closer = (*Recorder)(nil)

func New(opts Flags) (*Recorder, error) {
	r := &Recorder{opts: opts, stdout: os.Stdout, prefix: os.Getenv("BENCH_PROFILE")}
	if r.prefix != "" {
		f, err := os.Create(r.prefix + ".cpu")
		if err != nil {
			return nil, err
		}
		if err := pprof.StartCPUProfile(f); err != nil {
			return nil, errors.Join(err, f.Close())
		}
		r.cpu = f
	}
	return r, nil
}

func (r *Recorder) Record(now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return os.ErrClosed
	}
	if !r.ready && r.err == nil {
		_, r.err = io.WriteString(r.stdout, "READY\n")
		r.ready = r.err == nil
	}
	if r.err == nil && r.opts.Out != "" && r.opts.Scenario != "startup" && len(r.samples) < maxSamples {
		r.samples = append(r.samples, now.UnixNano())
	}
	return r.err
}

func (r *Recorder) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return r.err
	}
	r.closed = true
	if r.cpu != nil {
		pprof.StopCPUProfile()
		r.err = errors.Join(r.err, r.cpu.Close())
		f, err := os.Create(r.prefix + ".heap")
		if err == nil {
			err = errors.Join(pprof.Lookup("allocs").WriteTo(f, 0), f.Close())
		}
		r.err = errors.Join(r.err, err)
	}
	if r.opts.Out != "" && !(r.opts.Scenario == "startup" && r.ready) {
		if r.samples == nil {
			r.samples = []int64{}
		}
		data, err := json.Marshal(r.samples)
		if err == nil {
			err = os.WriteFile(r.opts.Out, data, 0o644)
		}
		r.err = errors.Join(r.err, err)
	}
	r.samples = nil
	return r.err
}
