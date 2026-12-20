package osdrive

import (
	"errors"
	"fmt"
	"image"
	"os"
	"time"

	"github.com/masterkeysrd/kite/x/osdrive/internal/atspi"
	"github.com/masterkeysrd/kite/x/osdrive/internal/dbus"
	"github.com/masterkeysrd/kite/x/osdrive/internal/wayland"
)

const (
	atspiCallTimeout = 2 * time.Second  // Bounds each call so a hung app cannot block.
	atspiReadLimit   = 20 * time.Second // Bounds one whole Window.Read.
)

// liftedError carries an internal package's error and the exported sentinel
// it stands for, keeping the original message.
type liftedError struct {
	err    error
	target error
}

func (e *liftedError) Error() string { return e.err.Error() }

func (e *liftedError) Unwrap() []error { return []error{e.target, e.err} }

// liftError maps the sentinel errors of the internal packages onto the
// exported ones so errors.Is keeps working across the package boundary.
func liftError(err error) error {
	sentinels := []struct {
		from error
		to   error
	}{
		{from: dbus.ErrTimeout, to: ErrTimeout},
		{from: atspi.ErrNotFound, to: ErrNotFound},
		{from: wayland.ErrNotFound, to: ErrNotFound},
		{from: wayland.ErrUnsupported, to: ErrUnsupported},
		{from: wayland.ErrPermission, to: ErrPermission},
	}
	for _, sentinel := range sentinels {
		if errors.Is(err, sentinel.from) && !errors.Is(err, sentinel.to) {
			return &liftedError{err: err, target: sentinel.to}
		}
	}

	return err
}

// read copies the window's accessibility tree through AT-SPI2. It reports
// ErrUnsupported when the accessibility bus is not running.
func read(w Window, opts ReadOptions) (*Tree, error) {
	live, err := w.refresh()
	if err != nil {
		return nil, err
	}
	d, err := readDesktop()
	if err != nil {
		return nil, err
	}

	conn, err := dialAccessibility()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	return readAtspi(conn, live, d, opts)
}

// readAtspi finds the live window among the applications on the accessibility
// bus and copies its tree.
func readAtspi(conn *dbus.Conn, live Window, d desktop, opts ReadOptions) (*Tree, error) {
	reader := atspi.NewReader(conn)
	frame, err := findFrame(reader, live, d)
	if err != nil {
		return nil, err
	}

	source := func(id uintptr, visit func(uintptr) bool) Node {
		return toNode(d, reader.Node(id, visit))
	}
	tree := snapshot(reader.Adopt(frame), opts, source)
	if err := reader.Err(); err != nil {
		return nil, liftError(err)
	}

	return tree, nil
}

// findFrame matches the live window against the frames of every application
// owned by the same process.
func findFrame(reader *atspi.Reader, live Window, d desktop) (atspi.Ref, error) {
	candidates, err := reader.Candidates(live.Owner.PID)
	if err != nil {
		return atspi.Ref{}, liftError(err)
	}

	windows := make([]Window, len(candidates))
	for i, candidate := range candidates {
		windows[i] = Window{
			Owner:  live.Owner,
			Title:  candidate.Title,
			Bounds: atspiBounds(d, candidate.Pixels),
		}
	}

	index := matchAX(live, windows)
	if index < 0 {
		return atspi.Ref{}, fmt.Errorf("window %d: %w", live.ID, ErrNotFound)
	}

	return candidates[index].Ref, nil
}

// toNode converts a copied accessible, mapping screen pixels to global points.
func toNode(d desktop, n atspi.Node) Node {
	node := Node{
		Role:        n.Role,
		Title:       n.Title,
		Description: n.Description,
		Value:       n.Value,
		Bounds:      atspiBounds(d, n.Pixels),
		Actions:     n.Actions,
		Enabled:     n.Enabled,
		Focused:     n.Focused,
	}
	if n.Secure {
		node.Subrole = uiaSecureSubrole
	}

	return node
}

// atspiBounds converts screen pixels to global points. Hidden objects report
// empty extents and map to the zero Rect.
func atspiBounds(d desktop, pixels image.Rectangle) Rect {
	if pixels.Empty() {
		return Rect{}
	}

	return uiaBounds(d, pixels)
}

// readDesktop returns the monitor layout that converts AT-SPI2 pixels.
func readDesktop() (desktop, error) {
	if waylandActive() {
		return waylandDesktop()
	}

	return x11Desktop()
}

func x11Desktop() (desktop, error) {
	c, err := connectX()
	if err != nil {
		return desktop{}, err
	}
	defer c.close()

	return c.desktop()
}

// dialAccessibility connects to the AT-SPI2 bus with an overall deadline.
func dialAccessibility() (*dbus.Conn, error) {
	conn, err := dbus.ConnectAccessibility(os.Getenv, dialSocket)
	if err != nil {
		return nil, fmt.Errorf("AT-SPI2 bus: %w: %w", ErrUnsupported, err)
	}
	conn.SetLimit(time.Now().Add(atspiReadLimit))

	return conn, nil
}

func dialSocket(address string) (*dbus.Conn, error) {
	return dbus.Dial(address, os.Getuid(), atspiCallTimeout)
}
