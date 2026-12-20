package osdrive

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/x/osdrive/internal/atspi"
	"github.com/masterkeysrd/kite/x/osdrive/internal/dbus"
	"github.com/masterkeysrd/kite/x/osdrive/internal/wayland"
)

// guardFunc adapts a function to Guard.
type guardFunc func() (bool, error)

func (g guardFunc) Frontmost() (bool, error) { return g() }

// setWaylandEnv selects the portal driver with no reachable buses.
func setWaylandEnv(t *testing.T) {
	t.Helper()

	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent/osdrive-session")
	t.Setenv("AT_SPI_BUS_ADDRESS", "unix:path=/nonexistent/osdrive-atspi")
}

// serveFakeBus listens on a Unix socket and answers every client with
// handler. It returns the bus address.
func serveFakeBus(t *testing.T, handler func(dbus.Message) dbus.FakeReply) string {
	t.Helper()

	address, stop, err := dbus.ServeFake(handler)
	if err != nil {
		t.Skipf("unix sockets unavailable: %v", err)
	}
	t.Cleanup(stop)

	return address
}

// newPortalFixture returns a mock portal whose restore token lives in a
// temporary directory.
func newPortalFixture(t *testing.T) *wayland.FakePortal {
	t.Helper()

	tokenPath := filepath.Join(t.TempDir(), "osdrive", "wayland_restore_token")
	f := wayland.NewFakePortal(tokenPath, testTimeout)
	t.Cleanup(f.Close)

	return f
}

// useSharedPortal replaces the process-wide session with the fixture's.
func useSharedPortal(t *testing.T, f *wayland.FakePortal) {
	t.Helper()

	previous := sharedPortal
	holder := wayland.NewHolder(func() (*wayland.Session, error) { return wayland.Open(f.Cfg) })
	sharedPortal = holder
	t.Cleanup(func() {
		holder.Close()
		sharedPortal = previous
	})
}

func TestWaylandActive(t *testing.T) {
	setWaylandEnv(t)
	if !waylandActive() {
		t.Error("pure Wayland not detected")
	}

	t.Setenv("WAYLAND_DISPLAY", "")
	if waylandActive() {
		t.Error("detected Wayland without a compositor socket")
	}

	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("DISPLAY", ":0")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	if waylandActive() {
		t.Error("an X11 session with DISPLAY must stay on the X11 driver")
	}
}

func TestWaylandWithoutBusesReportsUnsupported(t *testing.T) {
	setWaylandEnv(t)
	holder := wayland.NewHolder(wayland.OpenDefault)
	previous := sharedPortal
	sharedPortal = holder
	t.Cleanup(func() { sharedPortal = previous })

	if _, err := Request(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Request error %v, want ErrUnsupported", err)
	}
	if got := Check(); got != (Permissions{Unlocked: true}) {
		t.Errorf("Check %+v, want only Unlocked", got)
	}
	if _, err := Displays(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Displays error %v, want ErrUnsupported", err)
	}
	if _, err := Windows(WindowOptions{}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Windows error %v, want ErrUnsupported", err)
	}
	if _, err := Frontmost(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Frontmost error %v, want ErrUnsupported", err)
	}
	if _, err := Open(Config{Guard: ProcessGuard(1)}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Open error %v, want ErrUnsupported", err)
	}

	ok, err := ProcessGuard(1).Frontmost()
	if ok || err == nil {
		t.Errorf("guard without AT-SPI2 allowed input: %v, %v", ok, err)
	}
}

func TestWaylandRefusesFocusAndInputSources(t *testing.T) {
	setWaylandEnv(t)

	if err := (Window{ID: 1}).Focus(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Focus error %v, want ErrUnsupported", err)
	}
	if _, err := InputSources(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("InputSources error %v, want ErrUnsupported", err)
	}
}

// setupWaylandDesktop wires the mock portal and a scripted accessibility bus.
func setupWaylandDesktop(t *testing.T) *wayland.FakePortal {
	t.Helper()

	setWaylandEnv(t)
	f := newPortalFixture(t)
	useSharedPortal(t, f)

	t.Setenv("AT_SPI_BUS_ADDRESS", serveFakeBus(t, atspi.NewWaylandApps().Handle))

	return f
}

func TestWaylandDisplaysWindowsAndFrontmost(t *testing.T) {
	setupWaylandDesktop(t)

	displays, err := Displays()
	if err != nil || len(displays) != 2 || displays[0].ID != 42 || !displays[0].Main {
		t.Fatalf("displays %+v, %v", displays, err)
	}
	if got, err := DisplayByID(43); err != nil || got.Bounds.Origin.X != 1920 {
		t.Errorf("DisplayByID(43) = %+v, %v", got, err)
	}

	windows, err := Windows(WindowOptions{})
	if err != nil || len(windows) != 3 {
		t.Fatalf("windows %+v, %v", windows, err)
	}
	if windows[0].Owner.PID != atspi.OtherPID || !windows[0].OnScreen {
		t.Errorf("first window %+v, want the active frame", windows[0])
	}

	app, err := Frontmost()
	if err != nil || app != (App{PID: atspi.OtherPID, Name: "viewer"}) {
		t.Errorf("Frontmost = %+v, %v", app, err)
	}
	if ok, err := ProcessGuard(atspi.OtherPID).Frontmost(); !ok || err != nil {
		t.Errorf("guard for the active process: %v, %v", ok, err)
	}
	if ok, err := ProcessGuard(atspi.TestPID).Frontmost(); ok || err != nil {
		t.Errorf("guard for a background process: %v, %v", ok, err)
	}
}

func TestWaylandWindowRead(t *testing.T) {
	setupWaylandDesktop(t)

	windows, err := Windows(WindowOptions{PID: atspi.TestPID})
	if err != nil {
		t.Fatal(err)
	}
	var editor Window
	for _, w := range windows {
		if w.Title == "Editor" {
			editor = w
		}
	}

	tree, err := editor.Read(ReadOptions{})
	if err != nil || tree.Root.Title != "Editor" || len(tree.Root.Children) == 0 {
		t.Fatalf("Read: %+v, %v", tree, err)
	}
}

func TestWaylandSessionDrivesPortal(t *testing.T) {
	f := setupWaylandDesktop(t)

	s, err := Open(Config{Guard: ProcessGuard(atspi.OtherPID)})
	if err != nil {
		t.Fatal(err)
	}

	if err := s.Key(Key{Code: 'a'}, Press); err != nil {
		t.Fatal(err)
	}
	move := MouseEvent{Position: Point{X: 10, Y: 20}, Action: Move}
	if err := s.Mouse(move); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("é", Unicode); err != nil {
		t.Fatal(err)
	}

	keycodes := f.Bus().Messages("NotifyKeyboardKeycode")
	if len(keycodes) != 2 || mustValues(t, keycodes[0])[2] != int32(30) {
		t.Errorf("keycode calls %+v", keycodes)
	}
	if got := f.Bus().Called("NotifyPointerMotionAbsolute"); got != 1 {
		t.Errorf("motion calls %d, want 1", got)
	}
	if got := f.Bus().Called("NotifyKeyboardKeysym"); got != 2 {
		t.Errorf("keysym calls %d, want 2", got)
	}

	if _, err := s.InputSources(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("InputSources error %v, want ErrUnsupported", err)
	}
	if err := s.SelectInputSource(InputSource{Kind: Japanese}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("SelectInputSource error %v, want ErrUnsupported", err)
	}
	if err := s.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	if err := s.Key(Key{Code: 'a'}, Press); err == nil {
		t.Error("closed session accepted input")
	}
	if got := f.Bus().Called("Close"); got != 0 {
		t.Errorf("closing an input session ended the shared portal session (%d)", got)
	}
}

func TestWaylandGuardBlocksInput(t *testing.T) {
	f := setupWaylandDesktop(t)

	s, err := Open(Config{Guard: ProcessGuard(atspi.TestPID)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })

	err = s.Key(Key{Code: 'a'}, Press)
	if err == nil || !strings.Contains(err.Error(), "frontmost") {
		t.Errorf("error %v, want a frontmost refusal", err)
	}
	if got := f.Bus().Called("NotifyKeyboardKeycode"); got != 0 {
		t.Errorf("%d key events reached the portal despite the guard", got)
	}
}

func TestWaylandOpenRunsPortalOnce(t *testing.T) {
	setWaylandEnv(t)
	f := newPortalFixture(t)
	var opens atomic.Int32
	holder := wayland.NewHolder(func() (*wayland.Session, error) {
		opens.Add(1)

		return wayland.Open(f.Cfg)
	})
	previous := sharedPortal
	sharedPortal = holder
	t.Cleanup(func() {
		holder.Close()
		sharedPortal = previous
	})

	allow := guardFunc(func() (bool, error) { return true, nil })
	for range 2 {
		s, err := Open(Config{Guard: allow})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Displays(); err != nil {
		t.Fatal(err)
	}
	if opens.Load() != 1 {
		t.Errorf("portal session opened %d times, want 1", opens.Load())
	}
}

func TestWaylandRequestAndCheck(t *testing.T) {
	setWaylandEnv(t)
	f := newPortalFixture(t)
	useSharedPortal(t, f)
	installFakeGst(t, "exit 0\n", "")

	t.Setenv("DBUS_SESSION_BUS_ADDRESS", serveFakeBus(t, f.Handle))
	t.Setenv("AT_SPI_BUS_ADDRESS", serveFakeBus(t, atspi.NewWaylandApps().Handle))

	before := Check()
	if want := (Permissions{Accessibility: true, Unlocked: true}); before != want {
		t.Errorf("Check before any grant %+v, want %+v", before, want)
	}

	got, err := Request()
	want := Permissions{Accessibility: true, ScreenRecording: true, Unlocked: true}
	if err != nil || got != want {
		t.Fatalf("Request = %+v, %v; want %+v", got, err, want)
	}

	token := wayland.RestoreTokenPath(os.Getenv)
	if err := wayland.WriteRestoreToken(token, "saved"); err != nil {
		t.Fatal(err)
	}
	if got := Check(); got != want {
		t.Errorf("Check with a saved token %+v, want %+v", got, want)
	}
}

func TestWaylandRequestNeedsGStreamer(t *testing.T) {
	setWaylandEnv(t)
	f := newPortalFixture(t)
	useSharedPortal(t, f)

	previous := wayland.LookGst
	wayland.LookGst = func(string) (string, error) { return "", errors.New("missing") }
	t.Cleanup(func() { wayland.LookGst = previous })
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", serveFakeBus(t, f.Handle))

	got, err := Request()
	if !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), wayland.GstLaunchName) {
		t.Errorf("error %v, want ErrUnsupported naming %s", err, wayland.GstLaunchName)
	}
	if got.ScreenRecording {
		t.Errorf("permissions %+v claim screen recording without capture support", got)
	}
}

func TestWaylandRequestWithoutInputDevices(t *testing.T) {
	setWaylandEnv(t)
	f := newPortalFixture(t)
	f.Devices = portalDeviceKeyboard
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", serveFakeBus(t, f.Handle))

	if _, err := Request(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("error %v, want ErrUnsupported", err)
	}
}

func TestWaylandPortalDeclined(t *testing.T) {
	setWaylandEnv(t)
	f := newPortalFixture(t)
	f.Responses["Start"] = portalResponseCancelled
	useSharedPortal(t, f)

	if _, err := Displays(); !errors.Is(err, ErrPermission) {
		t.Errorf("error %v, want ErrPermission", err)
	}
	if members := f.Bus().Members(); members[len(members)-1] != "Close" {
		t.Errorf("declined session was not closed: %v", members)
	}
}

// recordedInput logs the portal calls an event produces.
type recordedInput struct {
	calls   []string
	failAt  string
	failErr error
}

var _ portalInput = (*recordedInput)(nil)

func (r *recordedInput) record(call string) error {
	r.calls = append(r.calls, call)
	if r.failAt == call {
		return r.failErr
	}

	return nil
}

func (r *recordedInput) MovePointer(x, y float64) error {
	return r.record("move " + formatFloats(x, y))
}

func (r *recordedInput) PointerButton(code int32, down bool) error {
	return r.record("button " + formatInt(code) + " " + formatDown(down))
}

func (r *recordedInput) PointerAxis(dx, dy float64) error {
	return r.record("axis " + formatFloats(dx, dy))
}

func (r *recordedInput) KeySym(sym int32, down bool) error {
	return r.record("sym " + formatInt(sym) + " " + formatDown(down))
}

func (r *recordedInput) KeyCode(code int32, down bool) error {
	return r.record("key " + formatInt(code) + " " + formatDown(down))
}

func formatFloats(a, b float64) string { return fmt.Sprintf("%g,%g", a, b) }

func formatInt(v int32) string { return strconv.Itoa(int(v)) }

func formatDown(down bool) string {
	if down {
		return "down"
	}

	return "up"
}

// keyIndex returns the physical key index Session.Key would produce.
func keyIndex(t *testing.T, code Code) (uint16, Mod) {
	t.Helper()

	index, mod, ok := physical(code)
	if !ok {
		t.Fatalf("no physical key for %q", code)
	}

	return index, mod
}

func TestEvdevCode(t *testing.T) {
	tests := []struct {
		scan uint16
		want int32
		ok   bool
	}{
		{scan: 0x01, want: 1, ok: true},
		{scan: 0x1e, want: 30, ok: true},
		{scan: 0x58, want: 88, ok: true},
		{scan: 0x11d, want: 97, ok: true},
		{scan: 0x138, want: 100, ok: true},
		{scan: 0x147, want: 102, ok: true},
		{scan: 0x153, want: 111, ok: true},
		{scan: 0x15b, want: 125, ok: true},
		{scan: 0x15c, want: 126, ok: true},
		{scan: 0},
		{scan: 0x1ff},
	}

	for _, tt := range tests {
		got, ok := evdevCode(tt.scan)
		if got != tt.want || ok != tt.ok {
			t.Errorf("evdevCode(%#x) = %d, %v; want %d, %v", tt.scan, got, ok, tt.want, tt.ok)
		}
	}
}

func TestEveryPositionHasAnEvdevCode(t *testing.T) {
	for index, p := range positions {
		if _, ok := evdevCode(p.scan); !ok {
			t.Errorf("position %d (%s, scan %#x) has no evdev code", index, p.name, p.scan)
		}
	}
}

func TestEvdevButton(t *testing.T) {
	tests := map[Button]int32{Left: 0x110, Right: 0x111, Middle: 0x112}
	for button, want := range tests {
		if got := evdevButton(button); got != want {
			t.Errorf("evdevButton(%d) = %#x, want %#x", button, got, want)
		}
	}
}

func TestSendPortalEventMouse(t *testing.T) {
	at := Point{X: 12, Y: 34}
	tests := []struct {
		name string
		e    MouseEvent
		want []string
	}{
		{name: "move", e: MouseEvent{Position: at, Action: Move}, want: []string{"move 12,34"}},
		{name: "drag", e: MouseEvent{Position: at, Action: Drag}, want: []string{"move 12,34"}},
		{
			name: "button down",
			e:    MouseEvent{Position: at, Action: MouseDown, Button: Right},
			want: []string{"move 12,34", "button 273 down"},
		},
		{
			name: "button up",
			e:    MouseEvent{Position: at, Action: MouseUp, Button: Middle},
			want: []string{"move 12,34", "button 274 up"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var in recordedInput
			if err := sendPortalEvent(&in, event{mouse: &tt.e}); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(in.calls, tt.want) {
				t.Errorf("calls %v, want %v", in.calls, tt.want)
			}
		})
	}
}

func TestSendPortalEventScroll(t *testing.T) {
	tests := []struct {
		name string
		e    ScrollEvent
		want string
	}{
		{name: "lines down", e: ScrollEvent{DeltaY: 3, Unit: Lines}, want: "axis 0,-120"},
		{name: "lines right", e: ScrollEvent{DeltaX: 1, Unit: Lines}, want: "axis -40,0"},
		{name: "pixels up", e: ScrollEvent{DeltaY: -25, Unit: Pixels}, want: "axis 0,25"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var in recordedInput
			if err := sendPortalEvent(&in, event{scroll: &tt.e}); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(in.calls, []string{tt.want}) {
				t.Errorf("calls %v, want %v", in.calls, tt.want)
			}
		})
	}
}

func TestSendPortalEventKeys(t *testing.T) {
	a, _ := keyIndex(t, 'a')
	home, _ := keyIndex(t, Home)

	tests := []struct {
		name string
		e    event
		want []string
	}{
		{name: "key down", e: event{code: a, action: Down}, want: []string{"key 30 down"}},
		{name: "key up", e: event{code: a, action: Up}, want: []string{"key 30 up"}},
		{name: "extended key", e: event{code: home, action: Down}, want: []string{"key 102 down"}},
		{
			name: "modifiers wrap a press",
			e:    event{code: a, action: Down, mod: Shift | Control},
			want: []string{"key 42 down", "key 29 down", "key 30 down"},
		},
		{
			name: "modifiers release after key up",
			e:    event{code: a, action: Up, mod: Shift | Control},
			want: []string{"key 30 up", "key 29 up", "key 42 up"},
		},
		{
			name: "literal text uses a keysym",
			e:    event{literal: "é", action: Down},
			want: []string{"sym 233 down"},
		},
		{
			name: "literal outside Latin-1 uses a Unicode keysym",
			e:    event{literal: "あ", action: Up},
			want: []string{"sym 16789570 up"},
		},
		{
			name: "literal newline is Return",
			e:    event{literal: "\n", action: Down},
			want: []string{"sym 65293 down"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var in recordedInput
			if err := sendPortalEvent(&in, tt.e); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(in.calls, tt.want) {
				t.Errorf("calls %v, want %v", in.calls, tt.want)
			}
		})
	}
}

func TestSendPortalKeyPressReleasesModifiersOnFailure(t *testing.T) {
	a, _ := keyIndex(t, 'a')
	boom := errors.New("portal gone")
	in := recordedInput{failAt: "key 30 down", failErr: boom}

	err := sendPortalEvent(&in, event{code: a, action: Down, mod: Shift})
	if !errors.Is(err, boom) {
		t.Fatalf("error %v, want %v", err, boom)
	}
	want := []string{"key 42 down", "key 30 down", "key 42 up"}
	if !reflect.DeepEqual(in.calls, want) {
		t.Errorf("calls %v, want %v", in.calls, want)
	}
}

func TestSendPortalKeyStopsWhenModifierFails(t *testing.T) {
	a, _ := keyIndex(t, 'a')
	boom := errors.New("portal gone")
	in := recordedInput{failAt: "key 42 down", failErr: boom}

	err := sendPortalEvent(&in, event{code: a, action: Down, mod: Shift})
	if !errors.Is(err, boom) {
		t.Fatalf("error %v, want %v", err, boom)
	}
	if want := []string{"key 42 down"}; !reflect.DeepEqual(in.calls, want) {
		t.Errorf("calls %v, want %v", in.calls, want)
	}
}

func TestSendPortalKeyUnknownKey(t *testing.T) {
	var in recordedInput

	err := sendPortalEvent(&in, event{code: 0xffff, action: Down})
	if !errors.Is(err, ErrUnsupported) || len(in.calls) != 0 {
		t.Errorf("error %v with calls %v, want ErrUnsupported and none", err, in.calls)
	}
}

func TestSendPortalMousePropagatesMoveFailure(t *testing.T) {
	boom := errors.New("off stream")
	in := recordedInput{failAt: "move 1,2", failErr: boom}

	e := MouseEvent{Position: Point{X: 1, Y: 2}, Action: MouseDown}
	if err := sendPortalEvent(&in, event{mouse: &e}); !errors.Is(err, boom) {
		t.Errorf("error %v, want %v", err, boom)
	}
	if len(in.calls) != 1 {
		t.Errorf("button sent after a failed move: %v", in.calls)
	}
}

func TestPortalSenderDrivesSharedSession(t *testing.T) {
	f := newPortalFixture(t)
	holder := wayland.NewHolder(func() (*wayland.Session, error) { return wayland.Open(f.Cfg) })
	t.Cleanup(holder.Close)

	a, _ := keyIndex(t, 'a')
	send := portalSender(holder)
	if err := send(event{code: a, action: Down}); err != nil {
		t.Fatal(err)
	}
	e := MouseEvent{Position: Point{X: 5, Y: 6}, Action: Move}
	if err := send(event{mouse: &e}); err != nil {
		t.Fatal(err)
	}

	if got := f.Bus().Called("NotifyKeyboardKeycode"); got != 1 {
		t.Errorf("keycode calls %d, want 1", got)
	}
	if got := f.Bus().Called("NotifyPointerMotionAbsolute"); got != 1 {
		t.Errorf("motion calls %d, want 1", got)
	}
}

var (
	frameRed  = color.RGBA{R: 255, A: 255}
	frameBlue = color.RGBA{B: 255, A: 255}
)

// monitorGrabber serves solid frames per node and records the requests.
type monitorGrabber struct {
	mu     sync.Mutex
	sizes  map[uint32]image.Point
	colors map[uint32]color.RGBA
	nodes  []uint32
	err    error
}

// newGrabber returns frames of each monitor scaled by its ratio: node 42 is
// 1920x1080 red and node 43 is 1280x720 blue, as in the portal fixture.
func newGrabber(ratio42, ratio43 int) *monitorGrabber {
	return &monitorGrabber{
		sizes: map[uint32]image.Point{
			42: image.Pt(1920*ratio42, 1080*ratio42),
			43: image.Pt(1280*ratio43, 720*ratio43),
		},
		colors: map[uint32]color.RGBA{42: frameRed, 43: frameBlue},
	}
}

func (g *monitorGrabber) grab(_ context.Context, node uint32) (image.Image, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.nodes = append(g.nodes, node)
	if g.err != nil {
		return nil, g.err
	}

	img := image.NewRGBA(image.Rectangle{Max: g.sizes[node]})
	fill(img, img.Bounds(), g.colors[node])

	return img, nil
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func twoMonitors(t *testing.T) desktop {
	t.Helper()

	d, err := portalDesktop([]wayland.Stream{
		{ID: 42, X: 0, Y: 0, W: 1920, H: 1080},
		{ID: 43, X: 1920, Y: 0, W: 1280, H: 720},
	})
	if err != nil {
		t.Fatal(err)
	}

	return d
}

// colorAt reads one pixel as RGBA.
func colorAt(img image.Image, x, y int) color.RGBA {
	return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
}

func displayPlan(t *testing.T, d desktop, id DisplayID, region Rect) capturePlan {
	t.Helper()

	for _, display := range d.displays() {
		if display.ID == id {
			return display.plan(region)
		}
	}
	t.Fatalf("no display %d", id)

	return capturePlan{}
}

func windowPlan(t *testing.T, bounds Rect, mode CaptureMode) capturePlan {
	t.Helper()

	w := Window{ID: 7, Bounds: bounds, OnScreen: true, Display: 42}
	p, err := w.plan(CaptureOptions{Mode: mode})
	if err != nil {
		t.Fatal(err)
	}

	return p
}

func TestCaptureStreamsDisplay(t *testing.T) {
	d := twoMonitors(t)

	tests := []struct {
		name       string
		ratio      int
		region     Rect
		wantSize   image.Point
		wantBounds Rect
		wantScale  float64
	}{
		{
			name:       "whole display",
			ratio:      1,
			wantSize:   image.Pt(1920, 1080),
			wantBounds: Rect{Size: Size{Width: 1920, Height: 1080}},
			wantScale:  1,
		},
		{
			name:  "cropped region",
			ratio: 1,
			region: Rect{
				Origin: Point{X: 100, Y: 50},
				Size:   Size{Width: 200, Height: 100},
			},
			wantSize: image.Pt(200, 100),
			wantBounds: Rect{
				Origin: Point{X: 100, Y: 50},
				Size:   Size{Width: 200, Height: 100},
			},
			wantScale: 1,
		},
		{
			name:  "hidpi frame doubles the pixels",
			ratio: 2,
			region: Rect{
				Origin: Point{X: 100, Y: 50},
				Size:   Size{Width: 200, Height: 100},
			},
			wantSize: image.Pt(400, 200),
			wantBounds: Rect{
				Origin: Point{X: 100, Y: 50},
				Size:   Size{Width: 200, Height: 100},
			},
			wantScale: 2,
		},
		{
			name:  "region clipped to the display",
			ratio: 1,
			region: Rect{
				Origin: Point{X: 1900, Y: 1000},
				Size:   Size{Width: 500, Height: 500},
			},
			wantSize: image.Pt(20, 80),
			wantBounds: Rect{
				Origin: Point{X: 1900, Y: 1000},
				Size:   Size{Width: 20, Height: 80},
			},
			wantScale: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newGrabber(tt.ratio, 1)

			shot, err := captureStreams(displayPlan(t, d, 42, tt.region), d, g.grab)
			if err != nil {
				t.Fatal(err)
			}
			if got := shot.Image.Bounds().Size(); got != tt.wantSize {
				t.Errorf("image size %v, want %v", got, tt.wantSize)
			}
			if shot.Bounds != tt.wantBounds || shot.Scale != tt.wantScale {
				t.Errorf("bounds %+v scale %v, want %+v scale %v",
					shot.Bounds, shot.Scale, tt.wantBounds, tt.wantScale)
			}
			if got := colorAt(shot.Image, 0, 0); got != frameRed {
				t.Errorf("pixel %v, want red", got)
			}
			if !reflect.DeepEqual(g.nodes, []uint32{42}) {
				t.Errorf("grabbed nodes %v, want only 42", g.nodes)
			}
		})
	}
}

func TestCaptureStreamsSecondDisplayUsesItsOwnOrigin(t *testing.T) {
	d := twoMonitors(t)
	region := Rect{Origin: Point{X: 10, Y: 20}, Size: Size{Width: 30, Height: 40}}

	shot, err := captureStreams(displayPlan(t, d, 43, region), d, newGrabber(1, 1).grab)
	if err != nil {
		t.Fatal(err)
	}

	want := Rect{Origin: Point{X: 1930, Y: 20}, Size: Size{Width: 30, Height: 40}}
	if shot.Bounds != want || colorAt(shot.Image, 5, 5) != frameBlue {
		t.Errorf("bounds %+v pixel %v, want %+v blue", shot.Bounds, colorAt(shot.Image, 5, 5), want)
	}
}

func TestCaptureStreamsWindowSpanningMonitors(t *testing.T) {
	d := twoMonitors(t)
	bounds := Rect{Origin: Point{X: 1800, Y: 100}, Size: Size{Width: 300, Height: 200}}

	tests := []struct {
		name      string
		ratios    [2]int
		wantSize  image.Point
		wantScale float64
		leftWidth int
	}{
		{
			name:      "same scale",
			ratios:    [2]int{1, 1},
			wantSize:  image.Pt(300, 200),
			wantScale: 1,
			leftWidth: 120,
		},
		{
			name:      "mixed scale uses the finest",
			ratios:    [2]int{1, 2},
			wantSize:  image.Pt(600, 400),
			wantScale: 2,
			leftWidth: 240,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newGrabber(tt.ratios[0], tt.ratios[1])

			shot, err := captureStreams(windowPlan(t, bounds, OnScreen), d, g.grab)
			if err != nil {
				t.Fatal(err)
			}
			if got := shot.Image.Bounds().Size(); got != tt.wantSize || shot.Scale != tt.wantScale {
				t.Fatalf("size %v scale %v, want %v scale %v",
					got, shot.Scale, tt.wantSize, tt.wantScale)
			}
			if shot.Bounds != bounds {
				t.Errorf("bounds %+v, want %+v", shot.Bounds, bounds)
			}

			if got := colorAt(shot.Image, tt.leftWidth-1, 10); got != frameRed {
				t.Errorf("last left pixel %v, want red", got)
			}
			if got := colorAt(shot.Image, tt.leftWidth, 10); got != frameBlue {
				t.Errorf("first right pixel %v, want blue", got)
			}
			last := shot.Image.Bounds().Max.Sub(image.Pt(1, 1))
			if got := colorAt(shot.Image, last.X, last.Y); got != frameBlue {
				t.Errorf("corner pixel %v, want blue", got)
			}

			slices.Sort(g.nodes)
			if !reflect.DeepEqual(g.nodes, []uint32{42, 43}) {
				t.Errorf("grabbed nodes %v, want both", g.nodes)
			}
		})
	}
}

func TestCaptureStreamsWindowRegionRelativeToWindow(t *testing.T) {
	d := twoMonitors(t)
	bounds := Rect{Origin: Point{X: 1800, Y: 100}, Size: Size{Width: 300, Height: 200}}
	w := Window{ID: 7, Bounds: bounds, OnScreen: true, Display: 42}
	p, err := w.plan(CaptureOptions{
		Mode:   WithFrame,
		Region: Rect{Origin: Point{X: 150, Y: 10}, Size: Size{Width: 100, Height: 50}},
	})
	if err != nil {
		t.Fatal(err)
	}

	shot, err := captureStreams(p, d, newGrabber(1, 1).grab)
	if err != nil {
		t.Fatal(err)
	}
	want := Rect{Origin: Point{X: 1950, Y: 110}, Size: Size{Width: 100, Height: 50}}
	if shot.Bounds != want || colorAt(shot.Image, 0, 0) != frameBlue {
		t.Errorf("bounds %+v, want %+v on the second monitor", shot.Bounds, want)
	}
}

func TestCaptureStreamsClipsToTheDesktop(t *testing.T) {
	d := twoMonitors(t)
	bounds := Rect{Origin: Point{X: 3100, Y: 600}, Size: Size{Width: 300, Height: 300}}
	w := Window{ID: 7, Bounds: bounds, OnScreen: true, Display: 43}
	p, err := w.plan(CaptureOptions{Mode: OnScreen})
	if err != nil {
		t.Fatal(err)
	}

	shot, err := captureStreams(p, d, newGrabber(1, 1).grab)
	if err != nil {
		t.Fatal(err)
	}
	want := Rect{Origin: Point{X: 3100, Y: 600}, Size: Size{Width: 100, Height: 120}}
	if shot.Bounds != want || shot.Image.Bounds().Size() != image.Pt(100, 120) {
		t.Errorf("bounds %+v size %v, want %+v 100x120",
			shot.Bounds, shot.Image.Bounds().Size(), want)
	}
}

func TestCaptureStreamsFailures(t *testing.T) {
	d := twoMonitors(t)
	boom := errors.New("pipeline failed")

	t.Run("unknown display", func(t *testing.T) {
		p := displayPlan(t, d, 42, Rect{})
		p.display = 99

		_, err := captureStreams(p, d, newGrabber(1, 1).grab)
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("error %v, want ErrNotFound", err)
		}
	})

	t.Run("window off the desktop", func(t *testing.T) {
		bounds := Rect{Origin: Point{X: 5000, Y: 5000}, Size: Size{Width: 100, Height: 100}}

		_, err := captureStreams(windowPlan(t, bounds, OnScreen), d, newGrabber(1, 1).grab)
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("error %v, want ErrNotFound", err)
		}
	})

	t.Run("grab fails", func(t *testing.T) {
		g := newGrabber(1, 1)
		g.err = boom

		_, err := captureStreams(displayPlan(t, d, 42, Rect{}), d, g.grab)
		if !errors.Is(err, boom) {
			t.Errorf("error %v, want %v", err, boom)
		}
	})

	t.Run("deadline", func(t *testing.T) {
		p := displayPlan(t, d, 42, Rect{})
		p.timeout = 20 * time.Millisecond
		blocked := func(ctx context.Context, _ uint32) (image.Image, error) {
			<-ctx.Done()

			return nil, ctx.Err()
		}

		_, err := captureStreams(p, d, blocked)
		if !errors.Is(err, ErrTimeout) {
			t.Errorf("error %v, want ErrTimeout", err)
		}
	})
}

// fakeGst installs shell scripts as the GStreamer tools. The launcher logs
// its arguments and whether fd 3 is open, then copies a PNG to location=.
type fakeGst struct {
	dir   string
	log   string
	pngIn string
}

func installFakeGst(t *testing.T, launcher, inspector string) *fakeGst {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts stand in for GStreamer")
	}

	g := &fakeGst{dir: t.TempDir()}
	g.log = filepath.Join(g.dir, "launch.log")
	g.pngIn = filepath.Join(g.dir, "frame.png")

	frame := image.NewRGBA(image.Rect(0, 0, 4, 2))
	fill(frame, frame.Bounds(), frameBlue)
	file, err := os.Create(g.pngIn)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, frame); err != nil {
		t.Fatal(err)
	}
	file.Close()

	paths := map[string]string{}
	if launcher != "" {
		paths[wayland.GstLaunchName] = g.script(t, wayland.GstLaunchName, launcher)
	}
	if inspector != "" {
		paths[wayland.GstInspectName] = g.script(t, wayland.GstInspectName, inspector)
	}

	previous := wayland.LookGst
	wayland.LookGst = func(name string) (string, error) {
		if path, ok := paths[name]; ok {
			return path, nil
		}

		return "", errors.New("not installed: " + name)
	}
	t.Cleanup(func() { wayland.LookGst = previous })

	return g
}

func (g *fakeGst) script(t *testing.T, name, body string) string {
	t.Helper()

	path := filepath.Join(g.dir, name)
	text := "#!/bin/sh\n" + strings.NewReplacer(
		"@LOG", g.log,
		"@PNG", g.pngIn,
	).Replace(body)
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}

	return path
}

const gstCopyScript = `
echo "$@" > @LOG
for arg in "$@"; do
  case "$arg" in location=*) out="${arg#location=}";; esac
done
if [ ! -e /dev/fd/3 ]; then echo "fd 3 is not open" >&2; exit 3; fi
echo "$out" >> @LOG
cp @PNG "$out"
`

func TestWaylandDisplayCapture(t *testing.T) {
	setWaylandEnv(t)
	f := newPortalFixture(t)
	f.Remotes = openTestFiles(t, 1)
	useSharedPortal(t, f)
	gst := installFakeGst(t, gstCopyScript, "")

	display, err := DisplayByID(42)
	if err != nil {
		t.Fatal(err)
	}
	shot, err := display.Capture(CaptureOptions{Timeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}

	if shot.Image.Bounds().Size() != image.Pt(4, 2) {
		t.Errorf("image %v, want the 4x2 frame from the pipeline", shot.Image.Bounds())
	}
	if colorAt(shot.Image, 0, 0) != frameBlue {
		t.Errorf("pixel %v, want the pipeline's blue", colorAt(shot.Image, 0, 0))
	}
	if shot.Bounds != display.Bounds {
		t.Errorf("bounds %+v, want the display's %+v", shot.Bounds, display.Bounds)
	}

	args, err := os.ReadFile(gst.log)
	if err != nil || !strings.Contains(string(args), "path=42") {
		t.Errorf("pipeline arguments %q, %v", args, err)
	}
	if got := f.Bus().Called("OpenPipeWireRemote"); got != 1 {
		t.Errorf("OpenPipeWireRemote calls %d, want one connection per frame", got)
	}
}

func TestWaylandCaptureReportsMissingGStreamer(t *testing.T) {
	setWaylandEnv(t)
	f := newPortalFixture(t)
	f.Remotes = openTestFiles(t, 1)
	useSharedPortal(t, f)

	previous := wayland.LookGst
	wayland.LookGst = func(string) (string, error) { return "", errors.New("missing") }
	t.Cleanup(func() { wayland.LookGst = previous })

	display, err := DisplayByID(42)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := display.Capture(CaptureOptions{}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("error %v, want ErrUnsupported", err)
	}
}

func TestPortalDisplays(t *testing.T) {
	streams := []wayland.Stream{
		{ID: 5, X: 1920, Y: 0, W: 1280, H: 720},
		{ID: 4, X: 0, Y: 0, W: 1920, H: 1080},
		{ID: 6},
	}

	got, err := portalDisplays(streams)
	if err != nil {
		t.Fatal(err)
	}

	want := []Display{
		{ID: 4, Main: true, Scale: 1, Bounds: Rect{Size: Size{Width: 1920, Height: 1080}}},
		{
			ID:     5,
			Scale:  1,
			Bounds: Rect{Origin: Point{X: 1920}, Size: Size{Width: 1280, Height: 720}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("displays %+v, want %+v", got, want)
	}
}

func TestPortalDisplaysWithoutOriginUseFirst(t *testing.T) {
	got, err := portalDisplays([]wayland.Stream{
		{ID: 1, X: 100, Y: 0, W: 800, H: 600},
		{ID: 2, X: 900, Y: 0, W: 800, H: 600},
	})
	if err != nil || len(got) != 2 || got[0].ID != 1 || !got[0].Main {
		t.Fatalf("displays %+v, %v", got, err)
	}
	if got[1].Bounds.Origin.X != 800 {
		t.Errorf("second origin %v, want 800 relative to the main display", got[1].Bounds.Origin)
	}
}

func TestPortalDesktopWithoutSizedStreams(t *testing.T) {
	if _, err := portalDesktop([]wayland.Stream{{ID: 1}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("error %v, want ErrNotFound", err)
	}
	if _, err := portalDisplays(nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("error %v, want ErrNotFound", err)
	}
}

func TestAtspiWindows(t *testing.T) {
	conn, _ := newFake(t, atspi.NewWaylandApps().Handle)
	frames, err := atspi.ListFrames(conn)
	if err != nil {
		t.Fatal(err)
	}
	d := testDesktop(t)

	t.Run("active window leads", func(t *testing.T) {
		windows := atspiWindows(d, frames, WindowOptions{})
		if len(windows) != 3 {
			t.Fatalf("%d windows, want 3: %+v", len(windows), windows)
		}
		if windows[0].Owner.PID != atspi.OtherPID || windows[0].Title != "Editor" {
			t.Errorf("first window %+v, want the active frame", windows[0])
		}
		if windows[0].ID != WindowID(frames[0].Ref.WindowID()) || !windows[0].OnScreen {
			t.Errorf("first window %+v", windows[0])
		}
		if windows[0].Display != 1 {
			t.Errorf("display %d, want 1", windows[0].Display)
		}
	})

	t.Run("owner filter", func(t *testing.T) {
		windows := atspiWindows(d, frames, WindowOptions{PID: atspi.TestPID})
		if len(windows) != 2 || windows[0].Owner.PID != atspi.TestPID {
			t.Errorf("windows %+v", windows)
		}
	})

	t.Run("hidden frames need IncludeAll", func(t *testing.T) {
		hidden := append([]atspi.Frame(nil), frames...)
		hidden[2].Pixels = image.Rectangle{}

		if got := atspiWindows(d, hidden, WindowOptions{}); len(got) != 2 {
			t.Errorf("%d windows without IncludeAll, want 2", len(got))
		}
		all := atspiWindows(d, hidden, WindowOptions{IncludeAll: true})
		if len(all) != 3 || all[2].OnScreen {
			t.Errorf("IncludeAll windows %+v", all)
		}
	})

	t.Run("not showing is off screen", func(t *testing.T) {
		covered := append([]atspi.Frame(nil), frames...)
		covered[1].Showing = false

		if got := atspiWindows(d, covered, WindowOptions{}); len(got) != 2 {
			t.Errorf("%d windows, want the unshown frame dropped", len(got))
		}
	})
}

func TestAtspiWindowsMatchReadableFrames(t *testing.T) {
	f := atspi.NewWaylandApps()
	conn, _ := newFake(t, f.Handle)
	frames, err := atspi.ListFrames(conn)
	if err != nil {
		t.Fatal(err)
	}
	d := testDesktop(t)

	for _, w := range atspiWindows(d, frames, WindowOptions{PID: atspi.TestPID}) {
		if w.Title != "Editor" {
			continue
		}
		tree, _, err := readFake(t, f, w, ReadOptions{})
		if err != nil || tree.Root.Title != "Editor" {
			t.Fatalf("Read of a Wayland window: %v, %+v", err, tree)
		}

		return
	}
	t.Fatal("editor window not listed")
}

const (
	testTimeout = 2 * time.Second

	portalDeviceKeyboard    uint32 = 1 // RemoteDesktop device type: keyboard.
	portalResponseCancelled uint32 = 1 // The user closed the dialog.
)

func mustValues(t *testing.T, msg dbus.Message) []any {
	t.Helper()

	values, err := msg.Values()
	if err != nil {
		t.Fatalf("decoding %s: %v", msg.Member, err)
	}

	return values
}

func openTestFiles(t *testing.T, count int) []*os.File {
	t.Helper()

	var files []*os.File
	for range count {
		file, err := os.CreateTemp(t.TempDir(), "pw")
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}

	return files
}
