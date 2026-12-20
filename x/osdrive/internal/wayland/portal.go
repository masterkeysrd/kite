package wayland

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/x/osdrive/internal/dbus"
)

// A client for the xdg-desktop-portal RemoteDesktop and ScreenCast
// interfaces, the only sanctioned way to capture the screen and inject input
// on a Wayland desktop. One combined session carries both: ScreenCast supplies
// monitor streams and RemoteDesktop supplies keyboard and pointer injection.
// The session persists its grant through a single-use restore_token that the
// portal rotates on every Start, so later runs skip the permission dialog.
// It carries no Linux imports; tests run it against an in-memory portal.

const (
	callTimeout   = 5 * time.Second // Bounds each D-Bus call.
	promptTimeout = 2 * time.Minute // Bounds the user's permission dialog.
)

const (
	portalBus          = "org.freedesktop.portal.Desktop"
	portalPath         = "/org/freedesktop/portal/desktop"
	portalRemote       = "org.freedesktop.portal.RemoteDesktop"
	portalCast         = "org.freedesktop.portal.ScreenCast"
	portalRequest      = "org.freedesktop.portal.Request"
	portalSessionIface = "org.freedesktop.portal.Session"
	portalErrNotFound  = "org.freedesktop.portal.Error.NotFound"

	portalSourceMonitor       uint32 = 1 // ScreenCast source type: monitor.
	portalDeviceKeyboard      uint32 = 1 // RemoteDesktop device type: keyboard.
	portalDevicePointer       uint32 = 2 // RemoteDesktop device type: pointer.
	portalCursorEmbedded      uint32 = 2 // Cursor drawn into the stream.
	portalPersistUntilRevoked uint32 = 2 // The grant lasts until the user revokes it.
	portalResponseCancelled   uint32 = 1 // The user closed the dialog.
	portalButtonPressed       uint32 = 1
	portalButtonReleased      uint32 = 0

	portalTokenBytes     = 8 // Random bytes in a handle token.
	restoreTokenName     = "wayland_restore_token"
	restoreTokenDirMode  = 0o700
	restoreTokenFileMode = 0o600
)

// The sentinel errors keep the text of the osdrive errors they stand for;
// the top-level package maps them back.
var (
	ErrNotFound    = errors.New("osdrive: not found")
	ErrUnsupported = errors.New("osdrive: unsupported platform")
	ErrPermission  = errors.New("osdrive: permission denied")
	ErrTimeout     = dbus.ErrTimeout
)

var errPortalResponse = errors.New("osdrive: portal request failed")

// Stream is one ScreenCast stream: its PipeWire node and its place in
// the compositor's logical coordinate space.
type Stream struct {
	ID   uint32
	X, Y int32
	W, H uint32
}

// Config carries the portal's environment so tests can replace it.
type Config struct {
	Dial       func() (*dbus.Conn, error)
	TokenPath  string
	PromptWait time.Duration
	NewToken   func() string
}

// Session is one live RemoteDesktop and ScreenCast session on its own
// D-Bus connection. It is not safe for concurrent use.
type Session struct {
	conn     *dbus.Conn
	cfg      Config
	handle   dbus.ObjectPath
	streams  []Stream
	remote   *os.File // Most recent PipeWire descriptor; replaced on reopen.
	tokenErr error    // Why the rotated restore_token was not saved, if so.
}

// Holder shares one session across Displays, Capture and input so the
// permission dialog and the screen-sharing indicator appear once per process.
type Holder struct {
	mu      sync.Mutex
	open    func() (*Session, error)
	session *Session
}

// NewHolder returns a holder that opens its session with open on first use.
func NewHolder(open func() (*Session, error)) *Holder {
	return &Holder{open: open}
}

// IsSession reports whether the login session is Wayland.
func IsSession(getenv func(string) string) bool {
	session := getenv("XDG_SESSION_TYPE")

	return session == "wayland" || session == "" && getenv("WAYLAND_DISPLAY") != ""
}

// Active selects the portal driver when a Wayland compositor is reachable
// and the X11 driver would refuse: no DISPLAY, or a Wayland session where
// DISPLAY only names XWayland.
func Active(getenv func(string) string) bool {
	if getenv("WAYLAND_DISPLAY") == "" {
		return false
	}

	return getenv("DISPLAY") == "" || IsSession(getenv)
}

// RestoreTokenPath is where the rotating restore_token lives.
func RestoreTokenPath(getenv func(string) string) string {
	base := getenv("XDG_CONFIG_HOME")
	if base == "" {
		home := getenv("HOME")
		if home == "" {
			return ""
		}
		base = filepath.Join(home, ".config")
	}

	return filepath.Join(base, "osdrive", restoreTokenName)
}

// ReadRestoreToken returns the saved token, or "" when none is usable.
func ReadRestoreToken(path string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(data))
}

// WriteRestoreToken replaces the saved token atomically with mode 0600.
func WriteRestoreToken(path, token string) error {
	if path == "" {
		return errors.New("osdrive: no config directory for the restore token")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, restoreTokenDirMode); err != nil {
		return err
	}

	file, err := os.CreateTemp(dir, restoreTokenName+".*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())

	if err := file.Chmod(restoreTokenFileMode); err != nil {
		file.Close()

		return err
	}
	if _, err := file.WriteString(token + "\n"); err != nil {
		file.Close()

		return err
	}
	if err := file.Close(); err != nil {
		return err
	}

	return os.Rename(file.Name(), path)
}

// newPortalToken returns a random token valid in a D-Bus object path.
func newPortalToken() string {
	raw := make([]byte, portalTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return fmt.Sprintf("osdrive%d", time.Now().UnixNano())
	}

	return "osdrive" + hex.EncodeToString(raw)
}

// portalRequestPath predicts the object path the portal gives a request, so
// the Response signal can be matched before the call returns.
func portalRequestPath(uniqueName, token string) string {
	sender := strings.ReplaceAll(strings.TrimPrefix(uniqueName, ":"), ".", "_")

	return portalPath + "/request/" + sender + "/" + token
}

func requestMatch(objectPath string) string {
	return "type='signal',interface='" + portalRequest + "',member='Response',path='" +
		objectPath + "'"
}

// Probe checks, without prompting, that the portal offers keyboard and
// pointer injection and monitor capture.
func Probe(conn *dbus.Conn) error {
	devices, err := conn.Property(portalBus, portalPath, portalRemote, "AvailableDeviceTypes")
	if err != nil {
		return fmt.Errorf("RemoteDesktop portal: %w: %w", ErrUnsupported, err)
	}
	sources, err := conn.Property(portalBus, portalPath, portalCast, "AvailableSourceTypes")
	if err != nil {
		return fmt.Errorf("ScreenCast portal: %w: %w", ErrUnsupported, err)
	}

	devicesMask, _ := devices.(uint32)
	want := portalDeviceKeyboard | portalDevicePointer
	if devicesMask&want != want {
		return fmt.Errorf("portal backend lacks keyboard or pointer injection: %w", ErrUnsupported)
	}
	if sourcesMask, _ := sources.(uint32); sourcesMask&portalSourceMonitor == 0 {
		return fmt.Errorf("portal backend cannot capture monitors: %w", ErrUnsupported)
	}

	return nil
}

// Open connects and runs CreateSession, SelectSources, SelectDevices and
// Start. It prompts the user unless the saved restore_token is still valid.
func Open(cfg Config) (*Session, error) {
	conn, err := cfg.Dial()
	if err != nil {
		return nil, fmt.Errorf("xdg-desktop-portal: %w: %w", ErrUnsupported, err)
	}

	s := &Session{conn: conn, cfg: cfg}
	if err := s.run(); err != nil {
		s.Close()

		return nil, err
	}

	return s, nil
}

func (s *Session) run() error {
	steps := []func() error{
		s.createSession,
		s.selectSources,
		s.selectDevices,
		s.start,
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

func (s *Session) createSession() error {
	token := s.cfg.NewToken()
	body := &dbus.Encoder{}
	body.PutDict(map[string]dbus.Variant{
		"handle_token":         dbus.Var(token),
		"session_handle_token": dbus.Var(s.cfg.NewToken()),
	})

	results, err := s.request(s.method(portalRemote, "CreateSession", "a{sv}", body.Buf), token)
	if err != nil {
		return err
	}
	handle, _ := results["session_handle"].(string)
	if handle == "" {
		return fmt.Errorf("%w: no session handle", errPortalResponse)
	}
	s.handle = dbus.ObjectPath(handle)

	return nil
}

func (s *Session) selectSources() error {
	token := s.cfg.NewToken()
	body := s.sessionBody(map[string]dbus.Variant{
		"handle_token": dbus.Var(token),
		"types":        dbus.Var(portalSourceMonitor),
		"multiple":     dbus.Var(true),
		"cursor_mode":  dbus.Var(portalCursorEmbedded),
	})

	_, err := s.request(s.method(portalCast, "SelectSources", "oa{sv}", body), token)

	return err
}

func (s *Session) selectDevices() error {
	token := s.cfg.NewToken()
	options := map[string]dbus.Variant{
		"handle_token": dbus.Var(token),
		"types":        dbus.Var(portalDeviceKeyboard | portalDevicePointer),
		"persist_mode": dbus.Var(portalPersistUntilRevoked),
	}
	if saved := ReadRestoreToken(s.cfg.TokenPath); saved != "" {
		options["restore_token"] = dbus.Var(saved)
	}

	body := s.sessionBody(options)
	_, err := s.request(s.method(portalRemote, "SelectDevices", "oa{sv}", body), token)

	return err
}

func (s *Session) start() error {
	token := s.cfg.NewToken()
	body := &dbus.Encoder{}
	body.PutString(string(s.handle))
	body.PutString("")
	body.PutDict(map[string]dbus.Variant{"handle_token": dbus.Var(token)})

	results, err := s.request(s.method(portalRemote, "Start", "osa{sv}", body.Buf), token)
	if err != nil {
		return err
	}

	granted, _ := results["devices"].(uint32)
	if granted&(portalDeviceKeyboard|portalDevicePointer) == 0 {
		return fmt.Errorf("%w: no input devices granted", ErrPermission)
	}
	s.streams, err = parsePortalStreams(results["streams"])
	if err != nil {
		return err
	}
	if rotated, _ := results["restore_token"].(string); rotated != "" {
		s.tokenErr = WriteRestoreToken(s.cfg.TokenPath, rotated)
	}

	return nil
}

func (s *Session) method(iface, member, sig string, body []byte) dbus.Method {
	return dbus.Method{
		Dest:   portalBus,
		Path:   portalPath,
		Iface:  iface,
		Member: member,
		Sig:    sig,
		Body:   body,
	}
}

// sessionBody encodes the (session, options) arguments most portal methods take.
func (s *Session) sessionBody(options map[string]dbus.Variant) []byte {
	body := &dbus.Encoder{}
	body.PutString(string(s.handle))
	body.PutDict(options)

	return body.Buf
}

// request runs a method that answers through Request.Response and returns the
// response's results. It subscribes before calling so the signal cannot be
// missed, then waits for the user as long as the configured prompt timeout.
func (s *Session) request(call dbus.Method, token string) (map[string]any, error) {
	objectPath := portalRequestPath(s.conn.UniqueName(), token)
	if err := s.conn.AddMatch(requestMatch(objectPath)); err != nil {
		return nil, err
	}

	values, err := s.conn.Values(call)
	if err != nil {
		return nil, err
	}
	if actual, _ := dbus.FirstValue(values).(string); actual != "" && actual != objectPath {
		objectPath = actual
		if err := s.conn.AddMatch(requestMatch(objectPath)); err != nil {
			return nil, err
		}
	}

	deadline := time.Now().Add(s.cfg.PromptWait)
	msg, err := s.conn.WaitSignal(objectPath, portalRequest, "Response", deadline)
	if err != nil {
		return nil, err
	}

	return parsePortalResponse(msg)
}

// parsePortalResponse decodes Response(u response, a{sv} results).
func parsePortalResponse(msg dbus.Message) (map[string]any, error) {
	values, err := msg.Values()
	if err != nil {
		return nil, err
	}
	if len(values) != 2 {
		return nil, fmt.Errorf("%w: response has %d values", dbus.ErrMessage, len(values))
	}

	code, _ := values[0].(uint32)
	switch code {
	case 0:
		return dbus.Dict(values[1]), nil
	case portalResponseCancelled:
		return nil, fmt.Errorf("%w: the user declined the portal request", ErrPermission)
	}

	return nil, fmt.Errorf("%w: response code %d", errPortalResponse, code)
}

// parsePortalStreams decodes a(ua{sv}) from the Start results. Streams
// without a size keep zero geometry.
func parsePortalStreams(value any) ([]Stream, error) {
	items, _ := value.([]any)
	streams := make([]Stream, 0, len(items))
	for _, item := range items {
		pair, _ := item.([]any)
		if len(pair) != 2 {
			return nil, fmt.Errorf("%w: stream entry", dbus.ErrMessage)
		}
		id, ok := pair[0].(uint32)
		if !ok {
			return nil, fmt.Errorf("%w: stream node %T", dbus.ErrMessage, pair[0])
		}

		props := dbus.Dict(pair[1])
		stream := Stream{ID: id}
		if x, y, ok := int32Pair(props["position"]); ok {
			stream.X, stream.Y = x, y
		}
		if w, h, ok := int32Pair(props["size"]); ok && w > 0 && h > 0 {
			stream.W, stream.H = uint32(w), uint32(h)
		}
		streams = append(streams, stream)
	}

	return streams, nil
}

// int32Pair converts a decoded (ii).
func int32Pair(value any) (first, second int32, ok bool) {
	fields, _ := value.([]any)
	if len(fields) != 2 {
		return 0, 0, false
	}
	first, firstOK := fields[0].(int32)
	second, secondOK := fields[1].(int32)

	return first, second, firstOK && secondOK
}

// Origin returns the top-left corner of the main stream: the sized stream at
// the origin, else the first sized stream. It reports false without sized
// streams.
func Origin(streams []Stream) (image.Point, bool) {
	var first *Stream
	for i := range streams {
		stream := &streams[i]
		if stream.W == 0 || stream.H == 0 {
			continue
		}
		if stream.X == 0 && stream.Y == 0 {
			return image.Point{}, true
		}
		if first == nil {
			first = stream
		}
	}
	if first == nil {
		return image.Point{}, false
	}

	return image.Pt(int(first.X), int(first.Y)), true
}

// locate maps a global point to the stream under it and the point's position
// relative to that stream. Without sized streams it uses the first stream
// unchanged.
func (s *Session) locate(x, y float64) (uint32, float64, float64, error) {
	if len(s.streams) == 0 {
		return 0, 0, 0, fmt.Errorf("portal granted no streams: %w", ErrNotFound)
	}
	origin, ok := Origin(s.streams)
	if !ok {
		return s.streams[0].ID, x, y, nil
	}

	gx, gy := x+float64(origin.X), y+float64(origin.Y)
	for _, stream := range s.streams {
		right, bottom := float64(stream.X)+float64(stream.W), float64(stream.Y)+float64(stream.H)
		inside := gx >= float64(stream.X) && gx < right && gy >= float64(stream.Y) && gy < bottom
		if stream.W > 0 && stream.H > 0 && inside {
			return stream.ID, gx - float64(stream.X), gy - float64(stream.Y), nil
		}
	}

	return 0, 0, 0, fmt.Errorf("point (%v, %v) is on no stream: %w", x, y, ErrNotFound)
}

// notify sends one RemoteDesktop Notify* call with the given options.
func (s *Session) notify(
	member, sig string,
	options map[string]dbus.Variant,
	args func(*dbus.Encoder),
) error {
	body := &dbus.Encoder{}
	body.PutString(string(s.handle))
	body.PutDict(options)
	args(body)

	_, err := s.conn.Call(s.method(portalRemote, member, "oa{sv}"+sig, body.Buf))

	return err
}

// MovePointer warps the pointer to a global point in main-display-relative
// logical coordinates.
func (s *Session) MovePointer(x, y float64) error {
	stream, relX, relY, err := s.locate(x, y)
	if err != nil {
		return err
	}

	return s.notify("NotifyPointerMotionAbsolute", "udd", nil, func(e *dbus.Encoder) {
		e.PutUint32(stream)
		e.PutDouble(relX)
		e.PutDouble(relY)
	})
}

// PointerButton presses or releases a Linux input button code such as BTN_LEFT.
func (s *Session) PointerButton(linuxCode int32, down bool) error {
	return s.notify("NotifyPointerButton", "iu", nil, func(e *dbus.Encoder) {
		e.PutInt32(linuxCode)
		e.PutUint32(buttonState(down))
	})
}

// PointerAxis scrolls by smooth axis units; positive moves down and right.
func (s *Session) PointerAxis(dx, dy float64) error {
	options := map[string]dbus.Variant{"finish": dbus.Var(true)}

	return s.notify("NotifyPointerAxis", "dd", options, func(e *dbus.Encoder) {
		e.PutDouble(dx)
		e.PutDouble(dy)
	})
}

// KeySym presses or releases an X11 keysym.
func (s *Session) KeySym(keysym int32, down bool) error {
	return s.notify("NotifyKeyboardKeysym", "iu", nil, func(e *dbus.Encoder) {
		e.PutInt32(keysym)
		e.PutUint32(buttonState(down))
	})
}

// KeyCode presses or releases an evdev key code.
func (s *Session) KeyCode(evdevCode int32, down bool) error {
	return s.notify("NotifyKeyboardKeycode", "iu", nil, func(e *dbus.Encoder) {
		e.PutInt32(evdevCode)
		e.PutUint32(buttonState(down))
	})
}

func buttonState(down bool) uint32 {
	if down {
		return portalButtonPressed
	}

	return portalButtonReleased
}

// OpenRemote asks the portal for a fresh PipeWire connection. Each PipeWire
// client needs its own connection, so every capture opens one; the previous
// descriptor is closed and the new one is owned by the session.
func (s *Session) OpenRemote() (*os.File, error) {
	reply, err := s.conn.Call(
		s.method(portalCast, "OpenPipeWireRemote", "oa{sv}", s.sessionBody(nil)),
	)
	if err != nil {
		return nil, err
	}

	values, err := reply.Values()
	if err != nil {
		closeFiles(reply.Files)

		return nil, err
	}
	index, ok := dbus.FirstValue(values).(dbus.UnixFD)
	if !ok || int(index) >= len(reply.Files) {
		closeFiles(reply.Files)

		return nil, fmt.Errorf("portal sent no PipeWire descriptor: %w", ErrUnsupported)
	}

	file := reply.Files[index]
	for i, extra := range reply.Files {
		if i != int(index) {
			extra.Close()
		}
	}
	if s.remote != nil {
		s.remote.Close()
	}
	s.remote = file

	return file, nil
}

// Close releases the PipeWire descriptor, ends the portal session and closes
// the D-Bus connection.
func (s *Session) Close() error {
	var failures []error
	if s.remote != nil {
		failures = append(failures, s.remote.Close())
		s.remote = nil
	}
	if s.handle != "" && s.conn.Failure() == nil {
		_, err := s.conn.Call(dbus.Method{
			Dest:   portalBus,
			Path:   string(s.handle),
			Iface:  portalSessionIface,
			Member: "Close",
		})
		failures = append(failures, err)
	}

	return errors.Join(append(failures, s.conn.Close())...)
}

// With runs fn on the shared session, opening it first when needed. A broken
// connection or a revoked session is dropped so the next call reconnects.
func (h *Holder) With(fn func(*Session) error) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.session != nil && h.session.conn.Failure() != nil {
		h.drop()
	}
	if h.session == nil {
		session, err := h.open()
		if err != nil {
			return err
		}
		h.session = session
	}

	err := fn(h.session)
	if h.session.conn.Failure() != nil || revoked(err) {
		h.drop()
	}

	return err
}

// revoked reports a portal error that means the session no longer exists.
func revoked(err error) bool {
	remote, ok := errors.AsType[*dbus.Error](err)

	return ok && remote.Name == portalErrNotFound
}

func (h *Holder) drop() {
	if h.session != nil {
		h.session.Close()
	}
	h.session = nil
}

// Close ends the shared session, if any.
func (h *Holder) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.drop()
}

// Grabber returns a GrabFunc that pulls frames through the session. Each
// frame uses a fresh PipeWire connection, because a PipeWire client owns its
// connection for life.
func (s *Session) Grabber() GrabFunc {
	return func(ctx context.Context, node uint32) (image.Image, error) {
		remote, err := s.OpenRemote()
		if err != nil {
			return nil, err
		}

		return Grab(ctx, remote, node)
	}
}

// Streams returns the monitor streams the portal granted.
func (s *Session) Streams() []Stream { return s.streams }

// TokenErr reports why the rotated restore_token could not be saved, if so.
func (s *Session) TokenErr() error { return s.tokenErr }

func closeFiles(files []*os.File) {
	for _, f := range files {
		f.Close()
	}
}

// DialBus connects to the session bus with descriptor passing, which the
// portal needs to hand over the PipeWire connection.
func DialBus() (*dbus.Conn, error) {
	address := dbus.SessionBusAddress(os.Getenv)
	if address == "" {
		return nil, errors.New("no D-Bus session bus address")
	}

	return dbus.DialWith(address, os.Getuid(), callTimeout, dbus.FDTransport)
}

// DefaultConfig reads the real environment.
func DefaultConfig() Config {
	return Config{
		Dial:       DialBus,
		TokenPath:  RestoreTokenPath(os.Getenv),
		PromptWait: promptTimeout,
		NewToken:   newPortalToken,
	}
}

// OpenDefault opens a session in the real environment.
func OpenDefault() (*Session, error) { return Open(DefaultConfig()) }

// ProbeSession checks that the portal service offers what the driver needs,
// without prompting.
func ProbeSession() error {
	conn, err := DialBus()
	if err != nil {
		return fmt.Errorf("xdg-desktop-portal: %w: %w", ErrUnsupported, err)
	}
	defer conn.Close()

	return Probe(conn)
}
