package osdrive

import (
	"image"
	"os"
	"sync"
	"unsafe"
)

type xMonitor struct {
	name                      uintptr
	primary, _, _             int32
	x, y, width, height, _, _ int32
	_                         *uintptr
}

type xAttributes struct {
	_, _, width, height, _, _ int32
	_                         [2]uintptr // Visual and root.
	_                         [4]int32   // Class, gravity and backing store.
	_                         [2]uintptr
	_                         int32
	_                         uintptr
	_, state                  int32
	_                         [3]uintptr // Event masks.
	_                         int32
	_                         uintptr
}

// XSendEvent accepts a full XEvent union even for a short client message.
type xMessage struct {
	kind                  int32
	_                     uintptr
	_                     int32
	display, window, atom uintptr
	format                int32
	data                  [5]uintptr
	_                     [12]uintptr
}

var (
	randr     randrLibrary
	loadRandr = sync.OnceValue(randr.load)
)

func (c *xConnection) desktop() (desktop, error) {
	const monitorsMinor = 5 // XRRGetMonitors requires RandR 1.5.
	var major, minor, count int32
	if loadRandr() != nil || randr.version(c.d, &major, &minor) == 0 {
		return desktop{}, ErrUnsupported
	}
	if major == 1 && minor < monitorsMinor {
		return desktop{}, ErrUnsupported
	}
	items := randr.monitors(c.d, c.root, 1, &count)
	if items == nil {
		return desktop{}, ErrNotFound
	}
	defer randr.free(items)

	scale := desktopScale(
		os.Getenv("GDK_SCALE"),
		os.Getenv("QT_SCALE_FACTOR"),
		xlib.resources(c.d),
	)
	var monitors []monitor
	for _, item := range unsafe.Slice(items, count) {
		x, y := int(item.x), int(item.y)
		monitors = append(monitors, monitor{
			id:     DisplayID(item.name),
			pixels: image.Rect(x, y, x+int(item.width), y+int(item.height)),
			scale:  scale,
			main:   item.primary != 0,
		})
	}

	return newDesktop(monitors)
}

func displays() ([]Display, error) {
	if waylandActive() {
		return waylandDisplays()
	}

	c, err := connectX()
	if err != nil {
		return nil, err
	}
	defer c.close()
	d, err := c.desktop()

	return d.displays(), err
}

func (c *xConnection) geometry(w uintptr) nativeWindow {
	const viewable = 2 // IsViewable includes covered windows.
	var a xAttributes
	if xlib.attributes(c.d, w, &a) == 0 {
		return nativeWindow{}
	}
	var x, y int32
	var child uintptr
	if xlib.translate(c.d, w, c.root, 0, 0, &x, &y, &child) == 0 {
		return nativeWindow{}
	}

	return nativeWindow{
		id:     WindowID(w),
		pixels: image.Rect(int(x), int(y), int(x+a.width), int(y+a.height)),
		hidden: a.state != viewable,
	}
}

func (c *xConnection) window(w uintptr) nativeWindow {
	n := c.geometry(w)
	n.owner = c.owner(w)
	n.title = c.property(w, "_NET_WM_NAME", 0).text
	if n.title == "" {
		n.title = c.property(w, "WM_NAME", 0).text
	}

	return n
}

func windows(opts WindowOptions) ([]Window, error) {
	if waylandActive() {
		return waylandWindows(opts)
	}

	c, err := connectX()
	if err != nil {
		return nil, err
	}
	defer c.close()
	d, err := c.desktop()
	if err != nil {
		return nil, err
	}
	ids := c.property(c.root, "_NET_CLIENT_LIST_STACKING", xWindow).words
	if err := c.check(); err != nil {
		return nil, err
	}

	return d.list(frontToBack(ids), opts, c.window), nil
}

func focus(w Window) error {
	if waylandActive() {
		return errWaylandFocus
	}
	if _, err := w.refresh(); err != nil {
		return err
	}
	c, err := connectX()
	if err != nil {
		return err
	}
	defer c.close()

	const (
		clientMessage = 33            // ClientMessage event type.
		mask          = 1<<19 | 1<<20 // SubstructureNotifyMask | SubstructureRedirectMask.
		pager         = 2             // EWMH source for explicit window switching.
	)
	message := xMessage{
		kind:    clientMessage,
		display: c.d,
		window:  uintptr(w.ID),
		atom:    xlib.atom(c.d, "_NET_ACTIVE_WINDOW", 0),
		format:  xLong,
		data:    [5]uintptr{pager},
	}
	if xlib.send(c.d, c.root, 0, mask, &message) == 0 {
		return ErrPermission
	}

	return c.check()
}
