package osdrive

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"slices"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/x/osdrive/internal/atspi"
	"github.com/masterkeysrd/kite/x/osdrive/internal/wayland"
)

// Linux input-event-codes.h button numbers.
const (
	evdevButtonLeft   int32 = 0x110 // BTN_LEFT
	evdevButtonRight  int32 = 0x111 // BTN_RIGHT
	evdevButtonMiddle int32 = 0x112 // BTN_MIDDLE
)

// sharedPortal is the process-wide RemoteDesktop and ScreenCast session. It
// opens on first use, so the permission dialog and the compositor's
// screen-sharing indicator appear once, and stays until the process exits or
// the user revokes it.
var sharedPortal = wayland.NewHolder(wayland.OpenDefault)

var errWaylandSources = fmt.Errorf("no input source API on Wayland: %w", ErrUnsupported)

var errWaylandFocus = fmt.Errorf("focus stealing is forbidden on Wayland: %w", ErrUnsupported)

// portalInput is the part of a portal session that input events drive.
type portalInput interface {
	MovePointer(x, y float64) error
	PointerButton(linuxCode int32, down bool) error
	PointerAxis(dx, dy float64) error
	KeySym(keysym int32, down bool) error
	KeyCode(evdevCode int32, down bool) error
}

var _ portalInput = (*wayland.Session)(nil)

// evdevExtended maps the Set-1 E0-prefixed scan codes used by positions to
// their evdev key codes. Unprefixed Set-1 codes equal their evdev codes.
var evdevExtended = map[uint16]int32{
	0x11d: 97,  // KEY_RIGHTCTRL
	0x138: 100, // KEY_RIGHTALT
	0x147: 102, // KEY_HOME
	0x148: 103, // KEY_UP
	0x149: 104, // KEY_PAGEUP
	0x14b: 105, // KEY_LEFT
	0x14d: 106, // KEY_RIGHT
	0x14f: 107, // KEY_END
	0x150: 108, // KEY_DOWN
	0x151: 109, // KEY_PAGEDOWN
	0x153: 111, // KEY_DELETE
	0x15b: 125, // KEY_LEFTMETA
	0x15c: 126, // KEY_RIGHTMETA
}

// waylandActive reports whether the Wayland portal driver serves this process.
func waylandActive() bool { return wayland.Active(os.Getenv) }

// waylandDesktop lays out the portal's monitor streams. The first call may
// show the portal's permission dialog.
func waylandDesktop() (desktop, error) {
	var d desktop
	err := sharedPortal.With(func(s *wayland.Session) error {
		var err error
		d, err = portalDesktop(s.Streams())

		return err
	})

	return d, liftError(err)
}

// portalDesktop lays the sized streams out as monitors in logical pixels. The
// stream at the origin is the main display, else the first one.
func portalDesktop(streams []wayland.Stream) (desktop, error) {
	var monitors []monitor
	mainSet := false
	for _, stream := range streams {
		if stream.W == 0 || stream.H == 0 {
			continue
		}
		pixels := image.Rect(
			int(stream.X),
			int(stream.Y),
			int(stream.X)+int(stream.W),
			int(stream.Y)+int(stream.H),
		)
		atOrigin := stream.X == 0 && stream.Y == 0
		monitors = append(monitors, monitor{
			id:     DisplayID(stream.ID),
			pixels: pixels,
			scale:  1,
			main:   atOrigin && !mainSet,
		})
		mainSet = mainSet || atOrigin
	}

	return newDesktop(monitors)
}

// portalDisplays reports the streams as displays, main first. Bounds are the
// compositor's logical coordinates, so Scale is 1; Capture measures the real
// pixel scale from the frame it receives.
func portalDisplays(streams []wayland.Stream) ([]Display, error) {
	d, err := portalDesktop(streams)
	if err != nil {
		return nil, err
	}

	return d.displays(), nil
}

func waylandDisplays() ([]Display, error) {
	d, err := waylandDesktop()
	if err != nil {
		return nil, err
	}

	return d.displays(), nil
}

// waylandWindows lists AT-SPI2 frames on the portal's desktop.
func waylandWindows(opts WindowOptions) ([]Window, error) {
	d, err := waylandDesktop()
	if err != nil {
		return nil, err
	}
	conn, err := dialAccessibility()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	frames, err := atspi.ListFrames(conn)
	if err != nil {
		return nil, liftError(err)
	}

	return atspiWindows(d, frames, opts), nil
}

// atspiWindows converts frames to windows on d: the active frame first, then
// the bus order. Frames without extents have no display and are dropped
// unless IncludeAll is set.
func atspiWindows(d desktop, frames []atspi.Frame, opts WindowOptions) []Window {
	var out []Window
	for _, f := range frames {
		if opts.PID != 0 && opts.PID != f.Owner.PID {
			continue
		}
		w := d.window(nativeWindow{
			id:     WindowID(f.Ref.WindowID()),
			owner:  App{PID: f.Owner.PID, Name: f.Owner.Name},
			title:  f.Title,
			pixels: f.Pixels,
			hidden: !f.Showing,
		})
		if opts.IncludeAll || w.OnScreen {
			out = append(out, w)
		}
	}

	activeFirst := func(a, b Window) int {
		return boolRank(isActive(frames, b.ID)) - boolRank(isActive(frames, a.ID))
	}
	slices.SortStableFunc(out, activeFirst)

	return out
}

func isActive(frames []atspi.Frame, id WindowID) bool {
	return slices.ContainsFunc(frames, func(f atspi.Frame) bool {
		return f.Active && WindowID(f.Ref.WindowID()) == id
	})
}

func boolRank(v bool) int {
	if v {
		return 1
	}

	return 0
}

// waylandFrontmost finds the application whose frame AT-SPI2 reports active.
func waylandFrontmost() (App, error) {
	conn, err := dialAccessibility()
	if err != nil {
		return App{}, err
	}
	defer conn.Close()

	app, err := atspi.ActiveApp(conn)
	if err != nil {
		return App{}, liftError(err)
	}

	return App{PID: app.PID, Name: app.Name}, nil
}

// waylandOpen starts the portal session and routes guarded input through it.
func waylandOpen(g Guard) (*Session, error) {
	err := sharedPortal.With(func(*wayland.Session) error { return nil })
	if err != nil {
		return nil, liftError(err)
	}

	return &Session{
		guard:   g,
		send:    portalSender(sharedPortal),
		restore: func() error { return nil },
		choose:  func(InputSource) error { return errWaylandSources },
	}, nil
}

// waylandCheck reports readiness without prompting. Screen access counts as
// granted only when a restore_token from an earlier grant is saved.
func waylandCheck() Permissions {
	p, _ := waylandPermissions(false)

	return p
}

// waylandRequest also starts the portal session, which shows the permission
// dialog unless a saved restore_token is still valid.
func waylandRequest() (Permissions, error) { return waylandPermissions(true) }

func waylandPermissions(prompt bool) (Permissions, error) {
	p := Permissions{Unlocked: true}
	if conn, err := dialAccessibility(); err == nil {
		conn.Close()
		p.Accessibility = true
	}

	if err := wayland.ProbeSession(); err != nil {
		return p, liftError(err)
	}
	if err := wayland.Available(); err != nil {
		return p, liftError(err)
	}
	if prompt {
		err := sharedPortal.With(func(*wayland.Session) error { return nil })
		if err != nil {
			return p, liftError(err)
		}
	}
	token := wayland.ReadRestoreToken(wayland.RestoreTokenPath(os.Getenv))
	p.ScreenRecording = prompt || token != ""

	return p, nil
}

// captureWayland grabs the plan's area through the shared portal session.
// Each monitor frame uses a fresh PipeWire connection, because a PipeWire
// client owns its connection for life.
func captureWayland(p capturePlan) (Capture, error) {
	var shot Capture
	err := sharedPortal.With(func(s *wayland.Session) error {
		d, err := portalDesktop(s.Streams())
		if err != nil {
			return err
		}
		shot, err = captureStreams(p, d, s.Grabber())

		return err
	})

	return shot, liftError(err)
}

// captureStreams grabs and composes the monitors under the plan's area. The
// area is the display, or the window's bounds across every monitor it spans;
// the output uses the finest frame scale when monitors differ. Wayland cannot
// isolate a window from windows covering it, so window captures are crops of
// the composite.
func captureStreams(p capturePlan, d desktop, grab wayland.GrabFunc) (Capture, error) {
	m, err := d.monitor(p.display)
	if err != nil {
		return Capture{}, err
	}
	shot, area, err := d.region(p, d.rectangle(p.bounds, m.scale))
	if err != nil {
		return Capture{}, err
	}
	area = d.covered(area)
	if area.Empty() {
		return Capture{}, ErrNotFound
	}

	ctx, cancel := context.WithTimeout(context.Background(), p.deadline())
	defer cancel()

	frames, err := wayland.GrabFrames(ctx, d.streams(), area, grab)
	if err != nil {
		return Capture{}, liftError(err)
	}
	shot.Image, shot.Scale = wayland.Compose(area, frames)
	shot.Bounds = d.points(area, m.scale)

	return shot, nil
}

// covered clips r to the monitors, returning the bounding box of the parts.
func (d desktop) covered(r image.Rectangle) image.Rectangle {
	var out image.Rectangle
	for _, m := range d.monitors {
		out = out.Union(r.Intersect(m.pixels))
	}

	return out
}

// streams lists the monitors as the frames the portal can grab.
func (d desktop) streams() []wayland.Monitor {
	out := make([]wayland.Monitor, len(d.monitors))
	for i, m := range d.monitors {
		out[i] = wayland.Monitor{ID: uint32(m.id), Pixels: m.pixels}
	}

	return out
}

// evdevCode converts a Set-1 scan code to an evdev key code.
func evdevCode(scan uint16) (int32, bool) {
	if scan == 0 {
		return 0, false
	}
	if scan < extendedScan {
		return int32(scan), true
	}
	code, ok := evdevExtended[scan]

	return code, ok
}

// evdevButton maps a Button to its Linux button code.
func evdevButton(b Button) int32 {
	switch b {
	case Right:
		return evdevButtonRight
	case Middle:
		return evdevButtonMiddle
	}

	return evdevButtonLeft
}

// sendPortalEvent delivers one guarded event through the portal. Modifiers go
// down before a key and up after it, like the X11 driver.
func sendPortalEvent(in portalInput, e event) error {
	switch {
	case e.mouse != nil:
		return sendPortalMouse(in, *e.mouse)
	case e.scroll != nil:
		return sendPortalScroll(in, *e.scroll)
	}

	return sendPortalKey(in, e)
}

func sendPortalMouse(in portalInput, e MouseEvent) error {
	if err := in.MovePointer(e.Position.X, e.Position.Y); err != nil {
		return err
	}
	if e.Action == Move || e.Action == Drag {
		return nil
	}

	return in.PointerButton(evdevButton(e.Button), e.Action == MouseDown)
}

func sendPortalScroll(in portalInput, e ScrollEvent) error {
	unit := 1
	if e.Unit == Lines {
		unit = wheelPixels
	}

	return in.PointerAxis(float64(-e.DeltaX*unit), float64(-e.DeltaY*unit))
}

func sendPortalKey(in portalInput, e event) error {
	mods, err := modifierCodes(e.mod)
	if err != nil {
		return err
	}
	if e.action != Up {
		for _, code := range mods {
			if err := in.KeyCode(code, true); err != nil {
				return err
			}
		}
	}

	keyErr := pressPortalKey(in, e)
	if e.action != Down || keyErr != nil {
		for _, code := range slices.Backward(mods) {
			keyErr = errors.Join(keyErr, in.KeyCode(code, false))
		}
	}

	return keyErr
}

// pressPortalKey sends the key itself: a keysym for literal text, an evdev
// code for physical keys.
func pressPortalKey(in portalInput, e event) error {
	down := e.action != Up
	if e.literal != "" {
		r, _ := utf8.DecodeRuneInString(e.literal)

		return in.KeySym(int32(unicodeSymbol(r)), down)
	}

	code, ok := evdevCode(positions[e.code].scan)
	if !ok {
		return ErrUnsupported
	}

	return in.KeyCode(code, down)
}

func modifierCodes(mod Mod) ([]int32, error) {
	var codes []int32
	for _, p := range modifierPositions(mod) {
		code, ok := evdevCode(p.scan)
		if !ok {
			return nil, ErrUnsupported
		}
		codes = append(codes, code)
	}

	return codes, nil
}

// portalSender adapts the shared portal session to Session.send.
func portalSender(h *wayland.Holder) func(event) error {
	return func(e event) error {
		err := h.With(func(s *wayland.Session) error { return sendPortalEvent(s, e) })

		return liftError(err)
	}
}
