package uv

import (
	"errors"
	"io"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/term"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/muesli/cancelreader"
)

// Option configures a single UV backend.
type Option func(*consoleOptions)

type consoleOptions struct {
	input   io.Reader
	output  io.Writer
	environ []string
	size    geom.CellSize
}

// WithInput uses r instead of standard input.
func WithInput(r io.Reader) Option { return func(o *consoleOptions) { o.input = r } }

// WithOutput uses w instead of standard output.
func WithOutput(w io.Writer) Option { return func(o *consoleOptions) { o.output = w } }

// WithEnviron replaces the process environment, including when environ is empty.
func WithEnviron(environ []string) Option {
	env := append([]string{}, environ...)
	return func(o *consoleOptions) { o.environ = slices.Clone(env) }
}

// WithSize sets the initial terminal size in cells.
func WithSize(width, height int) Option {
	return func(o *consoleOptions) { o.size = geom.CellSize{Width: width, Height: height} }
}

type customConsole struct {
	consoleOptions
	inTTY            *os.File
	outTTY           *os.File
	tty              uv.Console
	initialSize      geom.CellSize
	overrideSize     atomic.Pointer[geom.CellSize]
	fileReader       cancelreader.CancelReader
	relayInput       *os.File
	relayDone        chan struct{}
	rawMu            sync.Mutex
	rawState         *term.State
	writeMu          sync.Mutex
	inputDone        chan struct{}
	pendingReadError error
	inputEndOnce     sync.Once
}

var _ uv.Console = (*customConsole)(nil)

func newCustomConsole(o consoleOptions) *customConsole {
	if o.input == nil {
		o.input = os.Stdin
	}
	if o.output == nil {
		o.output = os.Stdout
	}
	if o.environ == nil {
		o.environ = os.Environ()
	}

	c := &customConsole{
		consoleOptions: o,
		initialSize:    o.size,
		inputDone:      make(chan struct{}),
	}

	if f, ok := o.input.(*os.File); ok && term.IsTerminal(f.Fd()) {
		c.inTTY = f
	}
	if f, ok := o.output.(*os.File); ok && term.IsTerminal(f.Fd()) {
		c.outTTY = f
	}
	if c.inTTY != nil && c.outTTY != nil {
		c.tty = uv.NewConsole(c.inTTY, c.outTTY, o.environ)
	}

	return c
}

func (c *customConsole) interruptInput() {
	if c.fileReader != nil && c.fileReader.Cancel() && c.relayInput == nil {
		return
	}
	if closer, ok := c.input.(io.Closer); ok && c.input != os.Stdin {
		_ = closer.Close()
	}
}

func (c *customConsole) startSession() error {
	c.inputDone = make(chan struct{})
	c.inputEndOnce = sync.Once{}
	c.pendingReadError = nil
	if c.relayInput != nil {
		return c.prepareInput(c.relayInput)
	}
	if f, ok := c.input.(*os.File); ok {
		return c.prepareInput(f)
	}
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	c.relayInput = r
	c.relayDone = make(chan struct{})
	go func() {
		defer close(c.relayDone)
		defer w.Close()
		_, _ = io.Copy(w, c.input)
	}()
	return c.prepareInput(r)
}

func (c *customConsole) pauseInput() error {
	if c.fileReader != nil {
		if !c.fileReader.Cancel() {
			return errors.New("uv: input reader cannot be interrupted")
		}
		return nil
	}
	if c.relayInput != nil {
		return c.relayInput.SetReadDeadline(time.Now())
	}
	if c.inTTY == nil {
		if f, ok := c.input.(*os.File); ok {
			if info, err := f.Stat(); err == nil && info.Mode().IsRegular() {
				return nil
			}
			return f.SetReadDeadline(time.Now())
		}
	}
	return nil
}

func (c *customConsole) endSession() {
	if c.fileReader != nil {
		_ = c.fileReader.Close()
		c.fileReader = nil
	}
	if c.relayInput != nil {
		_ = c.relayInput.SetReadDeadline(time.Time{})
	} else if f, ok := c.input.(*os.File); ok {
		_ = f.SetReadDeadline(time.Time{})
	}
}

func (c *customConsole) Read(p []byte) (int, error) {
	r := c.input
	if c.relayInput != nil {
		r = c.relayInput
	}
	if c.fileReader != nil {
		r = c.fileReader
	}
	var n int
	err := c.pendingReadError
	if err == nil {
		n, err = r.Read(p)
	}
	if err != nil {
		c.pendingReadError = err
		if n > 0 {
			return n, nil
		}
		if c.inTTY != nil {
			c.inputEndOnce.Do(func() { close(c.inputDone) })
		}
	}
	return n, err
}

func (c *customConsole) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.output.Write(p)
}

func (c *customConsole) Reader() io.Reader {
	if c.tty != nil && c.fileReader == nil {
		return c.tty.Reader()
	}
	return c
}

func (c *customConsole) Writer() io.Writer { return c }

func (c *customConsole) Environ() []string { return c.environ }

func (c *customConsole) Getenv(key string) string { return uv.Environ(c.environ).Getenv(key) }

func (c *customConsole) LookupEnv(key string) (string, bool) {
	return uv.Environ(c.environ).LookupEnv(key)
}

func (c *customConsole) MakeRaw() (*term.State, error) {
	if c.tty != nil {
		return c.tty.MakeRaw()
	}
	if c.inTTY != nil {
		c.rawMu.Lock()
		defer c.rawMu.Unlock()
		state, err := term.MakeRaw(c.inTTY.Fd())
		if err == nil {
			c.rawState = state
		}
		return state, err
	}
	return nil, nil
}

func (c *customConsole) Restore() error {
	if c.tty != nil {
		return c.tty.Restore()
	}
	if c.inTTY != nil {
		c.rawMu.Lock()
		state := c.rawState
		c.rawState = nil
		c.rawMu.Unlock()
		if state != nil {
			return term.Restore(c.inTTY.Fd(), state)
		}
	}
	return nil
}

func (c *customConsole) Close() error { return c.Restore() }

func (c *customConsole) GetSize() (int, int, error) {
	if s := c.overrideSize.Load(); s != nil {
		return s.Width, s.Height, nil
	}
	if c.tty != nil {
		if w, h, err := c.tty.GetSize(); err == nil && w > 0 && h > 0 {
			return w, h, nil
		}
	}
	if c.outTTY != nil {
		if w, h, err := term.GetSize(c.outTTY.Fd()); err == nil && w > 0 && h > 0 {
			return w, h, nil
		}
	}
	if c.inTTY != nil {
		if w, h, err := term.GetSize(c.inTTY.Fd()); err == nil && w > 0 && h > 0 {
			return w, h, nil
		}
	}
	if c.initialSize.Width > 0 && c.initialSize.Height > 0 {
		return c.initialSize.Width, c.initialSize.Height, nil
	}
	return 80, 24, nil
}

func (c *customConsole) GetWinsize() (*uv.Winsize, error) {
	if c.overrideSize.Load() == nil && c.tty != nil {
		return c.tty.GetWinsize()
	}
	w, h, err := c.GetSize()
	return &uv.Winsize{Col: uint16(w), Row: uint16(h)}, err
}
