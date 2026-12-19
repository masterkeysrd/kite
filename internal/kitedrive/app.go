package kitedrive

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/x/osdrive"
)

const (
	startupTimeout = 15 * time.Second
	requestTimeout = 2 * time.Second
	quitTimeout    = 3 * time.Second
)

// ErrDesktopUnavailable distinguishes an unusable desktop from a broken example.
var ErrDesktopUnavailable = errors.New("desktop unavailable")

// App names a repository-relative example. Launch returns a live copy.
type App struct {
	// Example is the Go package to build.
	Example string
	// InputSource is selected before startup because live switches are asynchronous.
	InputSource osdrive.InputSource
	*desktop
}

type desktop struct {
	session *osdrive.Session
	guard   osdrive.ProcessGuard
	dir     string
	process *os.Process
	exited  chan struct{}
	exitErr error
	client  *kdp.Client
	log     eventLog
}

// Launch builds the example and waits for a focused idle window and active
// event listeners. The returned app outlives the caller's startup context.
func Launch(ctx context.Context, app App) (*App, error) {
	p := osdrive.Check()
	if !p.Accessibility || !p.ScreenRecording || !p.Unlocked {
		return nil, fmt.Errorf("%w: %+v", ErrDesktopUnavailable, p)
	}

	d := &desktop{exited: make(chan struct{})}
	app.desktop = d
	session, err := osdrive.Open(osdrive.Config{Guard: &d.guard})
	if errors.Is(err, osdrive.ErrUnsupported) {
		return nil, fmt.Errorf("%w: %w", ErrDesktopUnavailable, err)
	}
	if err != nil {
		return nil, err
	}

	d.session = session
	if err := app.start(ctx); err != nil {
		return nil, errors.Join(err, app.Close())
	}

	return &app, nil
}

func (a *App) start(ctx context.Context) error {
	dir, err := os.MkdirTemp("", "kitedrive-")
	if err != nil {
		return err
	}
	a.dir = dir
	binary := executable(dir, "example")
	root, err := buildBinary(ctx, binary, a.Example)
	if err != nil {
		return err
	}

	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		if err := a.session.SelectInputSource(a.InputSource); err != nil {
			return err
		}
	}

	cmd := exec.Command(binary, "-devtools", addr)
	cmd.Dir, cmd.Stderr = root, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	a.process = cmd.Process
	a.guard = osdrive.ProcessGuard(cmd.Process.Pid)
	go func() {
		a.exitErr = cmd.Wait()
		close(a.exited)
	}()

	return a.waitFocused(ctx, "http://"+addr)
}

func (a *App) waitFocused(ctx context.Context, base string) error {
	ctx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()

	for {
		select {
		case <-a.exited:
			return fmt.Errorf("example exited during startup: %v", a.exitErr)
		case <-ctx.Done():
			return fmt.Errorf("waiting for focused example: %w", ctx.Err())
		default:
		}

		if a.client == nil {
			client, err := connect(ctx, base)
			if err != nil {
				continue
			}
			a.client = client
		}

		if err := a.WaitIdle(ctx, 0); err != nil {
			if errors.Is(err, net.ErrClosed) {
				return err
			}

			continue
		}
		win, err := a.window(ctx)
		if err != nil || !win.Focused {
			continue
		}

		front, err := a.guard.Frontmost()
		if err != nil {
			return err
		}
		if front {
			return a.attach(ctx)
		}
	}
}

// Windows layouts belong to the receiving window's thread, not the launcher.
func (a *App) attach(ctx context.Context) error {
	if runtime.GOOS == "windows" {
		if err := a.session.Close(); err != nil {
			return err
		}
		session, err := osdrive.Open(osdrive.Config{Guard: &a.guard})
		if err != nil {
			return err
		}
		a.session = session
		if err := session.SelectInputSource(a.InputSource); err != nil {
			return err
		}
	}

	return a.subscribe(ctx)
}

func terminate(p *os.Process) error {
	err := p.Kill()
	if errors.Is(err, os.ErrProcessDone) {
		return nil
	}

	return err
}

// Close quits the example and restores the original input source once.
func (a *App) Close() error {
	if a.desktop == nil || a.session == nil {
		return nil
	}
	if a.client != nil {
		a.client.Close()
	}

	var err error
	if a.process != nil {
		if runtime.GOOS == "windows" {
			err = errors.Join(a.session.Close(), terminate(a.process))
		} else {
			_ = a.process.Signal(os.Interrupt)
		}
		select {
		case <-a.exited:
		case <-time.After(quitTimeout):
			err = errors.Join(errors.New("example failed to quit"), a.process.Kill())
		}
	}
	err = errors.Join(err, a.session.Close())
	a.session = nil
	if a.dir != "" {
		err = errors.Join(err, os.RemoveAll(a.dir))
	}

	return err
}

func (a *App) window(ctx context.Context) (kdp.WindowGetResult, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	return a.client.WindowGet(ctx, kdp.WindowGetParams{})
}

// WaitIdle waits for an idle document and a new committed frame.
// Zero uses the DevTools default.
func (a *App) WaitIdle(ctx context.Context, timeout time.Duration) error {
	if timeout < 0 {
		return errors.New("expected positive duration")
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	var params kdp.DocumentWaitIdleParams
	if timeout > 0 {
		params.TimeoutMs = int((min(timeout, time.Second)-1)/time.Millisecond) + 1
	}
	status, err := a.client.DocumentWaitIdle(ctx, params)
	if err != nil {
		return err
	}
	if !status.Idle {
		return errors.New("not idle")
	}

	return nil
}

func connect(ctx context.Context, base string) (*kdp.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	targets, err := kdp.List(ctx, base)
	if err != nil {
		return nil, err
	}
	for _, target := range targets {
		if target.Type == "window" {
			return kdp.Dial(ctx, target.URL)
		}
	}

	return nil, errors.New("no example window")
}

func executable(dir, name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}

	return filepath.Join(dir, name)
}

func buildBinary(ctx context.Context, binary, pkg string) (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", errors.New("cannot locate Kite root")
	}

	root := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	build := exec.CommandContext(ctx, "go", "build", "-o", binary, pkg)
	build.Dir = root
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=-modcacherw")
	if out, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("build: %w\n%s", err, out)
	}

	return root, nil
}
