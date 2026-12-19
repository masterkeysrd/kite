package runtime

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/clipboard"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/internal/collections"
	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/term/backend"
)

var _ terminal.Terminal = (*Terminal)(nil)
var _ animation.FrameScheduler = (*Terminal)(nil)

// ErrExecUnsupported is returned by ExecProcess when the active backend does
// not implement backend.Suspender.
var ErrExecUnsupported = errors.New("terminal backend does not support process suspension")

// ErrExecBusy is returned by ExecProcess when another subprocess already owns
// the terminal.
var ErrExecBusy = errors.New("terminal already has an active subprocess")

// ExecProcess suspends the terminal backend, runs cmd to completion (inheriting
// unset stdio streams from the backend), and resumes rendering with a full
// repaint. Safe to call from event handlers or background goroutines.
func (e *Terminal) ExecProcess(ctx context.Context, cmd *exec.Cmd) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	s, ok := e.backend.(backend.Suspender)
	if !ok {
		return ErrExecUnsupported
	}
	if cmd == nil {
		return errors.New("nil subprocess command")
	}
	if !e.executing.CompareAndSwap(false, true) {
		return ErrExecBusy
	}
	e.loop.Wake()
	defer func() {
		e.executing.Store(false)
		e.loop.Wake()
	}()

	e.backendLifecycleMu.Lock()
	defer e.backendLifecycleMu.Unlock()
	e.terminalGate.Lock()
	defer e.terminalGate.Unlock()
	select {
	case <-e.closeCh:
		return errors.New("terminal is closed")
	default:
	}
	if err := s.Suspend(); err != nil {
		return err
	}
	defer func() {
		select {
		case <-e.closeCh:
			return
		default:
		}
		if resumeErr := s.Resume(); resumeErr != nil {
			err = errors.Join(err, resumeErr)
		}
		e.repaintAfterExec.Store(true)
		e.RequestFrame()
	}()

	if streams, ok := e.backend.(backend.ProcessStreams); ok {
		in, out, stderr := streams.ExecIO()
		if cmd.Stdin == nil {
			cmd.Stdin = in
		}
		if cmd.Stdout == nil {
			cmd.Stdout = out
		}
		if cmd.Stderr == nil {
			cmd.Stderr = stderr
		}
	}
	if cmd.Stdin == nil {
		cmd.Stdin = os.Stdin
	}
	if cmd.Stdout == nil {
		cmd.Stdout = os.Stdout
	}
	if cmd.Stderr == nil {
		cmd.Stderr = os.Stderr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	process := cmd.Process
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
		case <-e.closeCh:
		case <-done:
			return
		}
		_ = process.Kill()
	}()
	err = cmd.Wait()
	close(done)
	if ctx.Err() != nil {
		return errors.Join(ctx.Err(), err)
	}
	return err
}

// Clipboard returns the provider selected during terminal construction.
func (e *Terminal) Clipboard() terminal.Clipboard {
	return e.clipboard.provider
}

// IsClosed reports whether shutdown has been requested.
func (e *Terminal) IsClosed() bool {
	select {
	case <-e.Done():
		return true
	default:
		return false
	}
}

type pendingRead struct {
	mime string
	ch   chan []byte
}

type clipboardState struct {
	provider terminal.Clipboard
	mu       sync.Mutex
	pending  []pendingRead
}

func (s *clipboardState) resolvePending(items map[string][]byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	resolved := false
	var stillPending []pendingRead
	for _, p := range s.pending {
		if data, ok := items[p.mime]; ok {
			resolved = true
			select {
			case p.ch <- data:
			default:
			}
		} else {
			stillPending = append(stillPending, p)
		}
	}
	s.pending = stillPending
	return resolved
}

type ClipboardProxy struct {
	e *Terminal
}

var _ terminal.Clipboard = (*ClipboardProxy)(nil)

// ReadText requests plain text from the terminal.
func (c *ClipboardProxy) ReadText(ctx context.Context) *promise.Promise[string] {
	return promise.New(ctx, func(ctx context.Context) (string, error) {
		data, err := c.read(ctx, "text/plain")
		return string(data), err
	})
}

// WriteText submits plain text to the terminal.
func (c *ClipboardProxy) WriteText(
	ctx context.Context,
	text string,
) *promise.Void {
	p, done := promise.Deferred[promise.None](ctx)
	_, err := c.submit(ctx, clipboard.Item{"text/plain": []byte(text)})
	done(promise.None{}, err)

	return p
}

// ListFormats reports terminal text support.
func (c *ClipboardProxy) ListFormats(ctx context.Context) *promise.Promise[[]string] {
	p, done := promise.Deferred[[]string](ctx)
	done([]string{"text/plain"}, nil)
	return p
}

// Read requests the MIME payload and returns the result to the caller's loop.
func (c *ClipboardProxy) Read(ctx context.Context, mime string) *promise.Promise[[]byte] {
	return promise.New(ctx, func(ctx context.Context) ([]byte, error) {
		return c.read(ctx, mime)
	})
}

func (c *ClipboardProxy) read(ctx context.Context, mime string) ([]byte, error) {
	ch := make(chan []byte, 1)

	c.e.clipboard.mu.Lock()
	c.e.clipboard.pending = append(c.e.clipboard.pending, pendingRead{mime: mime, ch: ch})
	firstForMime := true
	for _, p := range c.e.clipboard.pending[:len(c.e.clipboard.pending)-1] {
		if p.mime == mime {
			firstForMime = false
			break
		}
	}
	c.e.clipboard.mu.Unlock()

	if firstForMime {
		c.e.backend.Clipboard().Request(mime)
	}

	select {
	case data := <-ch:
		return data, nil
	case <-time.After(500 * time.Millisecond):
	case <-ctx.Done():
	}
	c.e.clipboard.mu.Lock()
	for i, p := range c.e.clipboard.pending {
		if p.ch == ch {
			c.e.clipboard.pending = collections.DeleteAt(c.e.clipboard.pending, i)
			break
		}
	}
	c.e.clipboard.mu.Unlock()
	return nil, ctx.Err()
}

// Write submits only text/plain. Set acknowledges submission, not OS storage.
func (c *ClipboardProxy) Write(
	ctx context.Context,
	item clipboard.Item,
) *promise.Promise[[]string] {
	p, done := promise.Deferred[[]string](ctx)
	done(c.submit(ctx, item))

	return p
}

func (c *ClipboardProxy) submit(ctx context.Context, item clipboard.Item) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	text, ok := item["text/plain"]
	if !ok {
		return nil, errors.ErrUnsupported
	}

	c.e.backend.Clipboard().Set("text/plain", slices.Clone(text))

	return []string{"text/plain"}, nil
}
