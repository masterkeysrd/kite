package osdrive

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/masterkeysrd/kite/x/osdrive/internal/wayland"
)

const (
	xCardinal = 6  // XA_CARDINAL
	xWindow   = 33 // XA_WINDOW
	xLong     = 32 // Xlib expands format-32 values to native longs.
)

type xConnection struct {
	d, root uintptr
	failure atomic.Uint32
}

type xError struct {
	kind                      int32
	display, resource, serial uintptr
	code                      uint8
}

type xProperty struct {
	words []uintptr
	text  string
}

var (
	xlib        xLibrary
	xtest       xTestLibrary
	loadTest    = sync.OnceValue(xtest.load)
	connections sync.Map
	previous    atomic.Uintptr
	loadX       = sync.OnceValue(func() error {
		if err := xlib.load(); err != nil {
			return err
		}
		if xlib.threads() == 0 {
			return ErrUnsupported
		}
		previous.Store(xlib.handler(purego.NewCallback(onXError)))

		return nil
	})
)

// Xlib's default handler exits the process even for a stale window ID.
func onXError(d uintptr, e *xError) uintptr {
	if entry, ok := connections.Load(d); ok {
		entry.(*xConnection).failure.Store(uint32(e.code))
	} else if old := previous.Load(); old != 0 {
		purego.SyscallN(old, d, uintptr(unsafe.Pointer(e)))
	}

	return 0
}

func waylandSession() bool { return wayland.IsSession(os.Getenv) }

func connectX() (*xConnection, error) {
	if os.Getenv("DISPLAY") == "" || waylandSession() {
		return nil, fmt.Errorf("need X11 DISPLAY, not Wayland: %w", ErrUnsupported)
	}
	if err := loadX(); err != nil {
		return nil, fmt.Errorf("libX11: %w: %w", ErrUnsupported, err)
	}
	d := xlib.open(nil)
	if d == 0 {
		return nil, fmt.Errorf("cannot open X11 DISPLAY: %w", ErrUnsupported)
	}
	c := &xConnection{d: d, root: xlib.root(d)}
	connections.Store(d, c)

	return c, nil
}

func (c *xConnection) close() error {
	connections.Delete(c.d)
	xlib.close(c.d)

	return nil
}

func (c *xConnection) check() error {
	xlib.sync(c.d, 0)

	return xFailure(c.failure.Swap(0))
}

func (c *xConnection) property(w uintptr, key string, want uintptr) xProperty {
	const (
		limit      = 1 << 16 // Bound untrusted properties to 256 KiB of wire data.
		textFormat = 8       // Byte strings.
	)
	var data *byte
	var actual, count, after uintptr
	var format int32
	status := xlib.property(
		c.d,
		w,
		xlib.atom(c.d, key, 0),
		0,
		limit,
		0,
		want,
		&actual,
		&format,
		&count,
		&after,
		&data,
	)
	if data == nil {
		return xProperty{}
	}
	defer xlib.free(data)
	if status != 0 || after != 0 || want != 0 && actual != want {
		return xProperty{}
	}

	switch format {
	case xLong:
		values := unsafe.Slice((*uintptr)(unsafe.Pointer(data)), count)

		return xProperty{words: append([]uintptr(nil), values...)}
	case textFormat:
		return xProperty{text: string(unsafe.Slice(data, count))}
	}

	return xProperty{}
}

func (c *xConnection) scalar(w uintptr, key string, want uintptr) uintptr {
	words := c.property(w, key, want).words
	if len(words) != 1 {
		return 0
	}

	return words[0]
}

func (c *xConnection) owner(w uintptr) App {
	pid := c.scalar(w, "_NET_WM_PID", xCardinal)
	if pid == 0 {
		return App{}
	}
	name, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))

	return App{PID: int(pid), Name: strings.TrimSpace(string(name))}
}

func frontmost() (App, error) {
	if waylandActive() {
		return waylandFrontmost()
	}

	c, err := connectX()
	if err != nil {
		return App{}, err
	}
	defer c.close()

	return verifiedOwner(func() uintptr {
		return c.scalar(c.root, "_NET_ACTIVE_WINDOW", xWindow)
	}, func(w uintptr) (App, error) {
		app := c.owner(w)
		if app.Name == "" {
			return App{}, ErrNotFound
		}

		return app, c.check()
	})
}

// Frontmost checks the EWMH active client and its declared PID.
func (g ProcessGuard) Frontmost() (bool, error) {
	app, err := frontmost()

	return err == nil && g > 0 && app.PID == int(g), err
}

func (c *xConnection) requireTest() error {
	var event, failure, major, minor int32
	if loadTest() != nil || xtest.query(c.d, &event, &failure, &major, &minor) == 0 {
		return fmt.Errorf("missing libXtst or XTEST extension: %w", ErrUnsupported)
	}

	return c.check()
}

// Request checks X11 connectivity and the XTEST extension without prompting.
// On Wayland it also starts the portal session, which asks the user once.
func Request() (Permissions, error) {
	if waylandActive() {
		return waylandRequest()
	}

	c, err := connectX()
	if err != nil {
		return Permissions{}, err
	}
	defer c.close()
	if err := c.requireTest(); err != nil {
		return Permissions{}, err
	}

	return Permissions{Accessibility: true, ScreenRecording: true, Unlocked: true}, nil
}

// Check reports X11 and XTEST availability, or on Wayland the portal, capture
// and AT-SPI2 readiness without prompting.
func Check() Permissions {
	if waylandActive() {
		return waylandCheck()
	}
	p, _ := Request()

	return p
}
