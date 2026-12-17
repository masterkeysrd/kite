//go:build e2e

package e2e

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/internal/osdrive"
)

// App names a Go example relative to the Kite module root.
type App struct {
	Example string
	// InputSource is selected before the example starts, so its text input
	// context starts on it. The zero value keeps the current source.
	InputSource osdrive.InputSource
}

// deliveryTimeout bounds how long posted OS input may take to reach the app.
const deliveryTimeout = 5 * time.Second

// Client owns one launched example and its desktop session until test cleanup.
type Client struct {
	base    string
	http    http.Client
	session *osdrive.Session
	// dispatched receives the type of each keydown and mouseup the app
	// dispatches, so input helpers wait for delivery, not only for idle.
	dispatched chan string
}

// Node is a detached snapshot. Selection and caret use UTF-8 byte offsets.
type Node struct {
	Role, Name, ID    string
	Rect              geom.Rect
	Screen            *geom.Rect
	Focused, Disabled bool
	Value             string
	Selection         [2]int
	Caret             int
	Preedit           *Preedit
}

// Preedit describes the provisional text and conversion targets in display bytes.
type Preedit struct {
	Text        string
	Start, End  int
	Targets     [][2]int
	CaretHidden bool
}

// Launch builds and opens the example and waits for a focused idle window.
func Launch(t testing.TB, app App) *Client {
	t.Helper()
	p := osdrive.Check()
	var guard osdrive.ProcessGuard
	session, err := osdrive.Open(osdrive.Config{Guard: &guard})
	if errors.Is(err, osdrive.ErrUnsupported) {
		t.Skipf("%v: %+v", err, p)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	})
	if !p.Accessibility || !p.ScreenRecording || !p.Unlocked {
		t.Skipf("desktop unavailable: %+v", p)
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate Kite root")
	}
	root := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	binary := filepath.Join(t.TempDir(), "example")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, app.Example)
	build.Dir = root
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=-modcacherw")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if err := session.SelectInputSource(app.InputSource); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-devtools", addr)
	cmd.Dir = root
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	guard = osdrive.ProcessGuard(cmd.Process.Pid)
	exited := make(chan struct{})
	var exitErr error
	go func() { exitErr = cmd.Wait(); close(exited) }()
	c := &Client{base: "http://" + addr + "/debug/", session: session}
	c.http.Timeout = 2 * time.Second
	c.http.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	t.Cleanup(func() {
		c.http.CloseIdleConnections()
		_ = cmd.Process.Signal(os.Interrupt)
		select {
		case <-exited:
		case <-time.After(3 * time.Second):
			_ = cmd.Process.Kill()
			t.Error("example failed to quit")
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	for {
		select {
		case <-exited:
			t.Fatalf("example exited during startup: %v", exitErr)
		case <-ctx.Done():
			t.Fatalf("waiting for focused example: %v", err)
		default:
		}
		if err = c.get(ctx, "idle", nil); err != nil {
			continue
		}
		var win struct{ Focused bool }
		if err = c.get(ctx, "window", &win); err != nil || !win.Focused {
			continue
		}
		if front, e := guard.Frontmost(); e != nil {
			t.Fatal(e)
		} else if front {
			c.subscribe(t)
			return c
		}
	}
}

// subscribe streams dispatched input events until test cleanup. It returns
// once the app has registered its listeners, so no later input is missed.
func (c *Client) subscribe(t testing.TB) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.base+"events?types=keydown,mouseup", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("events: %s", resp.Status)
	}
	c.dispatched = make(chan string, 256)
	go func() {
		defer resp.Body.Close()
		defer close(c.dispatched)
		lines := bufio.NewScanner(resp.Body)
		for lines.Scan() {
			data, ok := strings.CutPrefix(lines.Text(), "data: ")
			if !ok {
				continue
			}
			var e struct{ Type string }
			if json.Unmarshal([]byte(data), &e) == nil {
				c.dispatched <- e.Type
			}
		}
	}()
}

// deliver sends input, then waits until the app has dispatched n events of
// typ, and finally for an idle presented frame. Posted OS input and input
// methods are asynchronous, so idle alone can pass before the input arrives.
func (c *Client) deliver(t testing.TB, typ string, n int, send func() error) {
	t.Helper()
	for drained := false; !drained; {
		select {
		case <-c.dispatched:
		default:
			drained = true
		}
	}
	if err := send(); err != nil {
		t.Fatal(err)
	}
	timeout := time.NewTimer(deliveryTimeout)
	defer timeout.Stop()
	for n > 0 {
		select {
		case got, ok := <-c.dispatched:
			if !ok {
				t.Fatal("events stream closed")
			}
			if got == typ {
				n--
			}
		case <-timeout.C:
			t.Fatalf("%d %s events not delivered within %v", n, typ, deliveryTimeout)
		}
	}
	c.settle(t, nil)
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", path, resp.Status)
	}
	if out == nil {
		var status struct{ Idle bool }
		if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
			return err
		}
		if !status.Idle {
			return errors.New("not idle")
		}
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *Client) settle(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.get(t.Context(), "idle", nil); err != nil {
		t.Fatal(err)
	}
}

// Query requires exactly one public element matching a domtest query.
func (c *Client) Query(t testing.TB, q string) Node {
	t.Helper()
	var nodes []Node
	if err := c.get(t.Context(), "query?q="+url.QueryEscape(q), &nodes); err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Fatalf("%q: expected one node, got %d", q, len(nodes))
	}
	return nodes[0]
}

// Click activates the center of the matching element.
func (c *Client) Click(t testing.TB, q string) {
	t.Helper()
	r := c.Query(t, q).Screen
	if r == nil || r.Size.Width <= 0 || r.Size.Height <= 0 {
		t.Fatalf("%q: no screen bounds", q)
	}
	p := geom.Point{X: r.Origin.X + r.Size.Width/2, Y: r.Origin.Y + r.Size.Height/2}
	c.deliver(t, "mouseup", 1, func() error {
		return c.session.Mouse(osdrive.MouseEvent{Position: p})
	})
}

// Type sends physical keystrokes through the selected input source and waits
// until the app has dispatched one keydown per character.
func (c *Client) Type(t testing.TB, s string) {
	t.Helper()
	c.deliver(t, "keydown", utf8.RuneCountInString(s), func() error {
		return c.session.Type(s, osdrive.Keys)
	})
}

// Press sends a character or named key, optionally prefixed with cmd+.
func (c *Client) Press(t testing.TB, name string) {
	t.Helper()
	var k key.Key
	name, cmd := strings.CutPrefix(strings.ToLower(name), "cmd+")
	if cmd {
		k.Mod = key.ModSuper
	}
	switch name {
	case "enter":
		k.Code = key.KeyEnter
	case "space":
		k.Code = key.KeySpace
	case "tab":
		k.Code = key.KeyTab
	case "escape":
		k.Code = key.KeyEscape
	case "backspace":
		k.Code = key.KeyBackspace
	default:
		if len(name) != 1 {
			t.Fatalf("unknown key %q", name)
		}
		k.Code = rune(name[0])
	}
	c.deliver(t, "keydown", 1, func() error {
		return c.session.Key(k, osdrive.Press)
	})
}

// SelectInputSource switches the keyboard layout or IME while the app runs.
// macOS applies the switch to the app asynchronously; prefer App.InputSource
// when a test needs a source from its first keystroke.
func (c *Client) SelectInputSource(t testing.TB, src osdrive.InputSource) {
	t.Helper()
	c.settle(t, c.session.SelectInputSource(src))
}
