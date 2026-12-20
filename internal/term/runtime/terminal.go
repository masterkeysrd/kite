package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	internalclip "github.com/masterkeysrd/kite/internal/clipboard"
	"github.com/masterkeysrd/kite/internal/collections"
	"github.com/masterkeysrd/kite/internal/engine"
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

// Clipboard returns the W3C clipboard bound to the terminal's loop. It wraps
// the provider selected during terminal construction.
func (e *Terminal) Clipboard() terminal.Clipboard {
	return e.clipboard.host
}

// ClipboardProvider returns the raw provider selected during terminal
// construction.
func (e *Terminal) ClipboardProvider() clipboard.Provider {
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
	provider clipboard.Provider
	host     *internalclip.Host
	changes  atomic.Uint64
	mu       sync.Mutex
	pending  []pendingRead
	queue    engine.ClipboardQueue
}

// received counts a clipboard change this terminal did not make.
func (s *clipboardState) received() { s.changes.Add(1) }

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

// ClipboardProxy is the terminal's OSC 52 [clipboard.Provider]. It holds one
// text/plain item, rejects every other format with [dom.NotAllowedError] and
// counts a change for each write and each clipboard report the terminal
// pushes unasked.
type ClipboardProxy struct {
	e *Terminal
}

var _ clipboard.Provider = (*ClipboardProxy)(nil)

// ChangeCount returns the number of clipboard changes seen so far.
func (c *ClipboardProxy) ChangeCount() uint64 { return c.e.clipboard.changes.Load() }

// Snapshot reports the one text/plain item the terminal can offer. The
// terminal cannot say whether its clipboard is empty.
func (c *ClipboardProxy) Snapshot(
	ctx context.Context,
) (uint64, []clipboard.ProviderItem, error) {
	if err := ctx.Err(); err != nil {
		return 0, nil, err
	}

	item := clipboard.ProviderItem{
		Types: []clipboard.Representation{{MIME: "text/plain"}},
	}

	return c.ChangeCount(), []clipboard.ProviderItem{item}, nil
}

// ReadRepresentation requests the text/plain payload from the terminal and
// returns the result to the caller. It fails with [dom.NotFoundError] for
// any other format.
func (c *ClipboardProxy) ReadRepresentation(
	ctx context.Context,
	itemIndex int,
	mime string,
	isCustom bool,
) ([]byte, error) {
	if itemIndex != 0 || isCustom || mime != "text/plain" {
		return nil, fmt.Errorf("%w: the terminal clipboard has no %q", dom.NotFoundError, mime)
	}

	return c.read(ctx, mime)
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

// Write submits the text/plain payload of the first item that has one. It
// rejects any other representation with [dom.NotAllowedError]. The result
// acknowledges submission because the backend cannot report delivery.
func (c *ClipboardProxy) Write(ctx context.Context, items []clipboard.WriteItem) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if len(items) == 0 {
		return c.Clear(ctx)
	}

	var text []byte
	found := false

	for _, item := range items {
		for _, rep := range item.Representations {
			if rep.IsCustom || rep.MIME != "text/plain" {
				return fmt.Errorf(
					"%w: the terminal clipboard keeps text/plain only",
					dom.NotAllowedError,
				)
			}

			if !found {
				text, found = rep.Data, true
			}
		}
	}

	if !found {
		return fmt.Errorf("%w: nothing to write", dom.NotAllowedError)
	}

	c.e.backend.Clipboard().Set("text/plain", slices.Clone(text))
	c.e.clipboard.changes.Add(1)

	return nil
}

// Clear asks the terminal to empty its clipboard.
func (c *ClipboardProxy) Clear(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	c.e.backend.Clipboard().Set("text/plain", nil)
	c.e.clipboard.changes.Add(1)

	return nil
}
