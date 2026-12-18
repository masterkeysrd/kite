package kitedrive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/x/osdrive"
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
	base    string
	client  http.Client
	cancel  context.CancelFunc
	log     eventLog
}

type window struct {
	Origin  *geom.Point
	Size    geom.Size
	Focused bool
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

func (a *App) start(ctx context.Context) error {
	dir, err := os.MkdirTemp("", "kitedrive-")
	if err != nil {
		return err
	}
	a.dir = dir
	binary := filepath.Join(dir, "example")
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
	if err := a.session.SelectInputSource(a.InputSource); err != nil {
		return err
	}
	cmd := exec.Command(binary, "-devtools", addr)
	cmd.Dir, cmd.Stderr = root, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	a.process = cmd.Process
	a.guard = osdrive.ProcessGuard(cmd.Process.Pid)
	go func() { a.exitErr = cmd.Wait(); close(a.exited) }()
	a.base = "http://" + addr + "/debug/"
	a.client.Transport = &http.Transport{ResponseHeaderTimeout: 2 * time.Second}
	a.client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for {
		select {
		case <-a.exited:
			return fmt.Errorf("example exited during startup: %v", a.exitErr)
		case <-ctx.Done():
			return fmt.Errorf("waiting for focused example: %w", ctx.Err())
		default:
		}
		var win window
		if a.WaitIdle(ctx, 0) != nil || a.get(ctx, "window", &win) != nil || !win.Focused {
			continue
		}
		front, err := a.guard.Frontmost()
		if err != nil {
			return err
		}
		if front {
			return a.subscribe(ctx)
		}
	}
}

// Close quits the example and restores the original input source once.
func (a *App) Close() error {
	if a.desktop == nil || a.session == nil {
		return nil
	}
	if a.cancel != nil {
		a.cancel()
	}
	var err error
	if a.process != nil {
		a.client.CloseIdleConnections()
		_ = a.process.Signal(os.Interrupt)
		select {
		case <-a.exited:
		case <-time.After(3 * time.Second):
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

func (a *App) get(ctx context.Context, path string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.base+path, nil)
	if err != nil {
		return err
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", path, resp.Status)
	}

	return json.NewDecoder(resp.Body).Decode(out)
}

// WaitIdle waits for a presented idle frame. Zero uses the DevTools default.
func (a *App) WaitIdle(ctx context.Context, timeout time.Duration) error {
	path := "idle"
	if timeout != 0 {
		path += "?timeout=" + timeout.String()
	}
	var status struct{ Idle bool }
	if err := a.get(ctx, path, &status); err != nil {
		return err
	}
	if !status.Idle {
		return errors.New("not idle")
	}

	return nil
}
