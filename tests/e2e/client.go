//go:build e2e

package e2e

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/internal/kitedrive"
	"github.com/masterkeysrd/kite/internal/osdrive"
)

// App names a Go example relative to the Kite module root.
type App struct {
	Example string
	// InputSource is selected before the example starts, so its text input
	// context starts on it. The zero value keeps the current source.
	InputSource osdrive.InputSource
}

// Client owns one launched example and its desktop session until test cleanup.
type Client struct{ app *kitedrive.App }

// Node is a detached snapshot. Selection and caret use UTF-8 byte offsets.
type Node = kitedrive.Node

// Preedit describes the provisional text and conversion targets in display bytes.
type Preedit = kitedrive.Preedit

// Launch builds and opens the example and waits for a focused idle window.
func Launch(t testing.TB, app App) *Client {
	t.Helper()
	a, err := kitedrive.Launch(t.Context(), kitedrive.App{
		Example: app.Example, InputSource: app.InputSource,
	})
	if errors.Is(err, kitedrive.ErrDesktopUnavailable) {
		t.Skip(err)
	}
	check(t, err)
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	return &Client{app: a}
}

func check(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Query requires exactly one public element matching a domtest query.
func (c *Client) Query(t testing.TB, q string) Node {
	t.Helper()
	n, err := c.app.Query(t.Context(), q)
	check(t, err)
	return n
}

// Click activates the center of the matching element.
func (c *Client) Click(t testing.TB, q string) {
	t.Helper()
	check(t, c.app.Click(t.Context(), q))
}

// Type sends physical keystrokes through the selected input source.
func (c *Client) Type(t testing.TB, s string) {
	t.Helper()
	check(t, c.app.Type(t.Context(), s))
}

// Press sends a character or named key, optionally prefixed with cmd+.
func (c *Client) Press(t testing.TB, name string) {
	t.Helper()
	check(t, c.app.Press(t.Context(), name))
}

// SelectInputSource switches the keyboard layout or IME while the app runs.
// macOS applies the switch to the app asynchronously; prefer App.InputSource
// when a test needs a source from its first keystroke.
func (c *Client) SelectInputSource(t testing.TB, src osdrive.InputSource) {
	t.Helper()
	check(t, c.app.SelectInputSource(t.Context(), src))
}
