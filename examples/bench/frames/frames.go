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

// Flags are the command-line options shared by the benchmark apps.
type Flags struct {
	Scenario   string
	Out        string
	Duration   time.Duration
	AutoScroll bool
	// ReadyFD is the inherited file descriptor that receives READY. Zero
	// writes READY to stdout.
	ReadyFD int
}

// Defaults selects optional flags and their default values.
type Defaults struct {
	// ReadyFD, when positive, registers -ready-fd with this default.
	ReadyFD int
}

// Parse parses the flags of apps that report READY on stdout.
func Parse(args []string) (Flags, error) {
	return ParseWith(args, Defaults{})
}

// ParseWith parses args and registers the optional flags selected by d.
func ParseWith(args []string, d Defaults) (Flags, error) {
	var opts Flags
	fs := flag.NewFlagSet("frames", flag.ContinueOnError)
	if d.ReadyFD > 0 {
		fs.IntVar(&opts.ReadyFD, "ready-fd", d.ReadyFD, "inherited descriptor that receives READY")
	}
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
	if opts.ReadyFD < 0 {
		return Flags{}, fmt.Errorf("-ready-fd must not be negative, got %d", opts.ReadyFD)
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
	readyFile     *os.File
	prefix        string
	heap          bool
	stopHeap      func()
}

var _ io.Closer = (*Recorder)(nil)

func New(opts Flags) (*Recorder, error) {
	r := &Recorder{opts: opts, stdout: os.Stdout, prefix: os.Getenv("BENCH_PROFILE")}
	if opts.ReadyFD > 0 {
		r.readyFile = os.NewFile(uintptr(opts.ReadyFD), "ready-fd")
		if r.readyFile == nil {
			return nil, fmt.Errorf("invalid -ready-fd %d", opts.ReadyFD)
		}
		r.stdout = r.readyFile
	}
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
	if os.Getenv(HeapEnv) == "1" {
		r.stopHeap, r.heap = r.serveHeap()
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
		line := readyLine
		if r.heap {
			line = readyHeapLine
		}
		_, r.err = io.WriteString(r.stdout, line)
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
	if r.stopHeap != nil {
		r.stopHeap()
	}
	if r.cpu != nil {
		pprof.StopCPUProfile()
		r.err = errors.Join(r.err, r.cpu.Close())
		f, err := os.Create(r.prefix + ".heap")
		if err == nil {
			err = errors.Join(pprof.Lookup("allocs").WriteTo(f, 0), f.Close())
		}
		r.err = errors.Join(r.err, err)
	}
	if r.opts.Out != "" && (r.opts.Scenario != "startup" || !r.ready) {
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
	if r.readyFile != nil {
		r.err = errors.Join(r.err, r.readyFile.Close())
	}
	return r.err
}
