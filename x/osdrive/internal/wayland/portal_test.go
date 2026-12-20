package wayland

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/x/osdrive/internal/dbus"
)

const (
	testTimeout = 2 * time.Second

	buttonLeft  int32 = 0x110 // BTN_LEFT
	buttonRight int32 = 0x111 // BTN_RIGHT
)

// newFake connects a client to a scripted daemon.
func newFake(t *testing.T, handler func(dbus.Message) dbus.FakeReply) (*dbus.Conn, *dbus.FakeBus) {
	t.Helper()

	conn, bus, closeAll, err := dbus.NewFake(handler)
	if err != nil {
		t.Fatalf("NewFake: %v", err)
	}
	t.Cleanup(closeAll)

	return conn, bus
}

func newFixture(t *testing.T) *FakePortal {
	t.Helper()

	tokenPath := filepath.Join(t.TempDir(), "osdrive", restoreTokenName)
	f := NewFakePortal(tokenPath, testTimeout)
	t.Cleanup(f.Close)

	return f
}

func openSession(t *testing.T, f *FakePortal) *Session {
	t.Helper()

	s, err := Open(f.Cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	return s
}

func mustValues(t *testing.T, msg dbus.Message) []any {
	t.Helper()

	values, err := msg.Values()
	if err != nil {
		t.Fatalf("decoding %s: %v", msg.Member, err)
	}

	return values
}

func TestPortalSessionLifecycle(t *testing.T) {
	f := newFixture(t)
	s := openSession(t, f)

	wantCalls := []string{"CreateSession", "SelectSources", "SelectDevices", "Start"}
	if got := f.Bus().Members(); !reflect.DeepEqual(got, wantCalls) {
		t.Errorf("calls %v, want %v", got, wantCalls)
	}
	if got := f.Bus().Called("AddMatch"); got != len(wantCalls) {
		t.Errorf("AddMatch calls %d, want %d", got, len(wantCalls))
	}
	if string(s.handle) != FakeSessionHandle {
		t.Errorf("handle %q", s.handle)
	}

	wantSources := map[string]any{
		"handle_token": "tok3",
		"types":        portalSourceMonitor,
		"multiple":     true,
		"cursor_mode":  portalCursorEmbedded,
	}
	if got := f.OptionsOf("SelectSources"); !reflect.DeepEqual(got, wantSources) {
		t.Errorf("SelectSources options %#v, want %#v", got, wantSources)
	}
	wantDevices := map[string]any{
		"handle_token": "tok4",
		"types":        bothDevices,
		"persist_mode": portalPersistUntilRevoked,
	}
	if got := f.OptionsOf("SelectDevices"); !reflect.DeepEqual(got, wantDevices) {
		t.Errorf("SelectDevices options %#v, want %#v", got, wantDevices)
	}

	wantStreams := []Stream{
		{ID: 42, X: 0, Y: 0, W: 1920, H: 1080},
		{ID: 43, X: 1920, Y: 0, W: 1280, H: 720},
	}
	if !reflect.DeepEqual(s.streams, wantStreams) {
		t.Errorf("streams %+v, want %+v", s.streams, wantStreams)
	}
}

func TestPortalSessionHandleArguments(t *testing.T) {
	f := newFixture(t)
	openSession(t, f)

	for _, member := range []string{"SelectSources", "SelectDevices"} {
		call := f.Bus().Messages(member)[0]
		if call.Sig != "oa{sv}" || mustValues(t, call)[0] != FakeSessionHandle {
			t.Errorf("%s: signature %q args %v", member, call.Sig, mustValues(t, call))
		}
	}

	start := f.Bus().Messages("Start")[0]
	values := mustValues(t, start)
	if start.Sig != "osa{sv}" || values[0] != FakeSessionHandle || values[1] != "" {
		t.Errorf("Start: signature %q args %v", start.Sig, values)
	}
}

func TestPortalPersistsRotatedRestoreToken(t *testing.T) {
	f := newFixture(t)
	openSession(t, f)

	data, err := os.ReadFile(f.Cfg.TokenPath)
	if err != nil || string(data) != "rotated-token\n" {
		t.Fatalf("token file %q, %v", data, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(f.Cfg.TokenPath)
		if err != nil || info.Mode().Perm() != restoreTokenFileMode {
			t.Errorf("token mode %v, %v", info.Mode(), err)
		}
	}
}

func TestPortalSendsSavedRestoreTokenAndRotatesIt(t *testing.T) {
	f := newFixture(t)
	if err := WriteRestoreToken(f.Cfg.TokenPath, "old-token"); err != nil {
		t.Fatal(err)
	}
	f.Restore = "new-token"
	s := openSession(t, f)

	if got := f.OptionsOf("SelectDevices")["restore_token"]; got != "old-token" {
		t.Errorf("restore_token sent %v, want old-token", got)
	}
	if data, _ := os.ReadFile(f.Cfg.TokenPath); string(data) != "new-token\n" {
		t.Errorf("token file %q, want the rotated token", data)
	}
	if s.tokenErr != nil {
		t.Errorf("tokenErr %v", s.tokenErr)
	}
}

func TestPortalKeepsTokenWhenNoneReturned(t *testing.T) {
	f := newFixture(t)
	if err := WriteRestoreToken(f.Cfg.TokenPath, "kept"); err != nil {
		t.Fatal(err)
	}
	f.Restore = ""
	openSession(t, f)

	if data, _ := os.ReadFile(f.Cfg.TokenPath); string(data) != "kept\n" {
		t.Errorf("token file %q, want it untouched", data)
	}
}

func TestPortalReportsTokenWriteFailure(t *testing.T) {
	f := newFixture(t)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, restoreTokenFileMode); err != nil {
		t.Fatal(err)
	}
	f.Cfg.TokenPath = filepath.Join(blocker, "osdrive", restoreTokenName)

	s := openSession(t, f)
	if s.tokenErr == nil {
		t.Error("tokenErr is nil though the token directory cannot be created")
	}
}

func TestPortalAcceptsResponseBeforeReply(t *testing.T) {
	f := newFixture(t)
	f.SignalFirst = true
	s := openSession(t, f)

	if len(s.streams) != 2 {
		t.Errorf("streams %+v", s.streams)
	}
}

func TestPortalFailures(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*FakePortal)
		want  error
	}{
		{
			name: "user declines the session",
			setup: func(f *FakePortal) {
				f.Responses["CreateSession"] = portalResponseCancelled
			},
			want: ErrPermission,
		},
		{
			name:  "user declines the start prompt",
			setup: func(f *FakePortal) { f.Responses["Start"] = portalResponseCancelled },
			want:  ErrPermission,
		},
		{
			name:  "portal fails a request",
			setup: func(f *FakePortal) { f.Responses["SelectSources"] = 2 },
			want:  errPortalResponse,
		},
		{
			name:  "no input devices granted",
			setup: func(f *FakePortal) { f.Devices = 0 },
			want:  ErrPermission,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			tt.setup(f)

			if _, err := Open(f.Cfg); !errors.Is(err, tt.want) {
				t.Errorf("error %v, want %v", err, tt.want)
			}
		})
	}
}

func TestPortalClosesSessionAfterFailedStart(t *testing.T) {
	f := newFixture(t)
	f.Responses["Start"] = portalResponseCancelled

	if _, err := Open(f.Cfg); err == nil {
		t.Fatal("start unexpectedly succeeded")
	}
	if got := f.Bus().Called("Close"); got != 1 {
		t.Errorf("Session.Close calls %d, want 1", got)
	}
}

func TestPortalDialFailureIsUnsupported(t *testing.T) {
	f := newFixture(t)
	f.Cfg.Dial = func() (*dbus.Conn, error) { return nil, errors.New("no bus") }

	if _, err := Open(f.Cfg); !errors.Is(err, ErrUnsupported) {
		t.Errorf("error %v, want ErrUnsupported", err)
	}
}

func TestPortalPromptTimesOut(t *testing.T) {
	f := newFixture(t)
	f.Cfg.PromptWait = 30 * time.Millisecond

	conn, _ := newFake(t, func(msg dbus.Message) dbus.FakeReply {
		if msg.Member != "CreateSession" {
			return dbus.FakeReply{}
		}
		body := &dbus.Encoder{}
		body.PutString("/unused")

		return dbus.FakeReply{Sig: "o", Body: body.Buf}
	})
	f.Cfg.Dial = func() (*dbus.Conn, error) { return conn, nil }

	if _, err := Open(f.Cfg); !errors.Is(err, ErrTimeout) {
		t.Errorf("error %v, want ErrTimeout", err)
	}
}

func TestPortalInput(t *testing.T) {
	f := newFixture(t)
	s := openSession(t, f)

	if err := s.MovePointer(100, 50); err != nil {
		t.Fatal(err)
	}
	if err := s.MovePointer(2000, 100); err != nil {
		t.Fatal(err)
	}
	if err := s.PointerButton(buttonLeft, true); err != nil {
		t.Fatal(err)
	}
	if err := s.PointerButton(buttonRight, false); err != nil {
		t.Fatal(err)
	}
	if err := s.PointerAxis(0, -40); err != nil {
		t.Fatal(err)
	}
	if err := s.KeySym(0x61, true); err != nil {
		t.Fatal(err)
	}
	if err := s.KeyCode(30, false); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		member string
		index  int
		sig    string
		want   []any
	}{
		{"NotifyPointerMotionAbsolute", 0, "oa{sv}udd", []any{uint32(42), 100.0, 50.0}},
		{"NotifyPointerMotionAbsolute", 1, "oa{sv}udd", []any{uint32(43), 80.0, 100.0}},
		{"NotifyPointerButton", 0, "oa{sv}iu", []any{int32(0x110), portalButtonPressed}},
		{"NotifyPointerButton", 1, "oa{sv}iu", []any{int32(0x111), portalButtonReleased}},
		{"NotifyPointerAxis", 0, "oa{sv}dd", []any{0.0, -40.0}},
		{"NotifyKeyboardKeysym", 0, "oa{sv}iu", []any{int32(0x61), portalButtonPressed}},
		{"NotifyKeyboardKeycode", 0, "oa{sv}iu", []any{int32(30), portalButtonReleased}},
	}

	for _, tt := range tests {
		t.Run(tt.member+strconv.Itoa(tt.index), func(t *testing.T) {
			calls := f.Bus().Messages(tt.member)
			if len(calls) <= tt.index {
				t.Fatalf("%d %s calls", len(calls), tt.member)
			}
			call := calls[tt.index]
			values := mustValues(t, call)
			if call.Sig != tt.sig || call.Dest != portalBus || call.Iface != portalRemote {
				t.Errorf("call %+v", call)
			}
			if values[0] != FakeSessionHandle {
				t.Errorf("session %v", values[0])
			}
			if got := values[2:]; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("args %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestPortalAxisFinishesGesture(t *testing.T) {
	f := newFixture(t)
	s := openSession(t, f)

	if err := s.PointerAxis(1, 2); err != nil {
		t.Fatal(err)
	}
	values := mustValues(t, f.Bus().Messages("NotifyPointerAxis")[0])
	want := []any{[]any{"finish", true}}
	if got, _ := values[1].([]any); !reflect.DeepEqual(got, want) {
		t.Errorf("options %#v, want %#v", values[1], want)
	}
}

func TestPortalPointerLocation(t *testing.T) {
	tests := []struct {
		name    string
		streams []Stream
		x, y    float64
		node    uint32
		relX    float64
		relY    float64
		wantErr error
	}{
		{
			name:    "main stream",
			streams: []Stream{{ID: 1, W: 800, H: 600}},
			x:       10.5, y: 20.25, node: 1, relX: 10.5, relY: 20.25,
		},
		{
			name: "stream left of main origin",
			streams: []Stream{
				{ID: 1, X: 0, Y: 0, W: 800, H: 600},
				{ID: 2, X: -400, Y: 0, W: 400, H: 300},
			},
			x: -100, y: 10, node: 2, relX: 300, relY: 10,
		},
		{
			name: "main is not the first stream",
			streams: []Stream{
				{ID: 1, X: 800, Y: 0, W: 800, H: 600},
				{ID: 2, X: 0, Y: 0, W: 800, H: 600},
			},
			x: 5, y: 5, node: 2, relX: 5, relY: 5,
		},
		{
			name:    "streams without geometry use the first",
			streams: []Stream{{ID: 9}, {ID: 10}},
			x:       70, y: 80, node: 9, relX: 70, relY: 80,
		},
		{
			name:    "outside every stream",
			streams: []Stream{{ID: 1, W: 800, H: 600}},
			x:       900, y: 10, wantErr: ErrNotFound,
		},
		{name: "no streams", wantErr: ErrNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Session{streams: tt.streams}
			node, relX, relY, err := s.locate(tt.x, tt.y)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error %v, want %v", err, tt.wantErr)
			}
			if err == nil && (node != tt.node || relX != tt.relX || relY != tt.relY) {
				t.Errorf("got %d (%v, %v), want %d (%v, %v)",
					node, relX, relY, tt.node, tt.relX, tt.relY)
			}
		})
	}
}

func TestPortalInputRemoteError(t *testing.T) {
	f := newFixture(t)
	s := openSession(t, f)
	s.conn.CloseTransport()

	if err := s.KeyCode(30, true); err == nil {
		t.Error("input over a dead connection succeeded")
	}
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

func TestPortalOpenRemoteReceivesDescriptor(t *testing.T) {
	f := newFixture(t)
	f.Remotes = openTestFiles(t, 2)
	s := openSession(t, f)

	first, err := s.OpenRemote()
	if err != nil || first != f.Remotes[0] {
		t.Fatalf("first remote %v, %v", first, err)
	}
	call := f.Bus().Messages("OpenPipeWireRemote")[0]
	if call.Iface != portalCast || call.Sig != "oa{sv}" {
		t.Errorf("call %+v", call)
	}

	second, err := s.OpenRemote()
	if err != nil || second != f.Remotes[1] {
		t.Fatalf("second remote %v, %v", second, err)
	}
	if err := first.Close(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("previous descriptor was left open: %v", err)
	}
}

func TestPortalOpenRemoteWithoutDescriptor(t *testing.T) {
	f := newFixture(t)
	s := openSession(t, f)

	if _, err := s.OpenRemote(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("error %v, want ErrUnsupported", err)
	}
}

func TestPortalCloseReleasesEverything(t *testing.T) {
	f := newFixture(t)
	f.Remotes = openTestFiles(t, 1)
	s := openSession(t, f)

	remote, err := s.OpenRemote()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}

	closeCalls := f.Bus().Messages("Close")
	if len(closeCalls) != 1 {
		t.Fatalf("Session.Close calls %d, want 1", len(closeCalls))
	}
	if closeCalls[0].Path != FakeSessionHandle || closeCalls[0].Iface != portalSessionIface {
		t.Errorf("close call %+v", closeCalls[0])
	}
	if err := remote.Close(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("PipeWire descriptor still open: %v", err)
	}
}

func TestParsePortalStreams(t *testing.T) {
	position := func(x, y int32) []any { return []any{x, y} }
	entry := func(id any, props ...any) []any { return []any{id, props} }
	prop := func(key string, value any) []any { return []any{key, value} }

	tests := []struct {
		name    string
		value   any
		want    []Stream
		wantErr bool
	}{
		{
			name: "full geometry",
			value: []any{entry(uint32(7),
				prop("position", position(-10, 20)),
				prop("size", position(640, 480)),
			)},
			want: []Stream{{ID: 7, X: -10, Y: 20, W: 640, H: 480}},
		},
		{
			name:  "missing geometry keeps zero",
			value: []any{entry(uint32(8))},
			want:  []Stream{{ID: 8}},
		},
		{
			name:  "non-positive size is ignored",
			value: []any{entry(uint32(9), prop("size", position(0, -5)))},
			want:  []Stream{{ID: 9}},
		},
		{name: "no streams", value: nil, want: []Stream{}},
		{name: "node of wrong type", value: []any{entry("x")}, wantErr: true},
		{name: "malformed entry", value: []any{[]any{uint32(1)}}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parsePortalStreams(tt.value)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("streams %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestRestoreTokenPath(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "xdg config home",
			env:  map[string]string{"XDG_CONFIG_HOME": "/cfg", "HOME": "/home/u"},
			want: filepath.Join("/cfg", "osdrive", "wayland_restore_token"),
		},
		{
			name: "home fallback",
			env:  map[string]string{"HOME": "/home/u"},
			want: filepath.Join("/home/u", ".config", "osdrive", "wayland_restore_token"),
		},
		{name: "nowhere to save"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RestoreTokenPath(func(k string) string { return tt.env[k] })
			if got != tt.want {
				t.Errorf("path %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRestoreTokenFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "osdrive", restoreTokenName)

	if got := ReadRestoreToken(path); got != "" {
		t.Errorf("missing file read as %q", got)
	}
	if got := ReadRestoreToken(""); got != "" {
		t.Errorf("empty path read as %q", got)
	}
	if err := WriteRestoreToken("", "x"); err == nil {
		t.Error("wrote a token without a path")
	}

	for _, token := range []string{"first", "second"} {
		if err := WriteRestoreToken(path, token); err != nil {
			t.Fatal(err)
		}
		if got := ReadRestoreToken(path); got != token {
			t.Errorf("read %q, want %q", got, token)
		}
	}

	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Errorf("directory has %d entries (%v), want only the token", len(entries), err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Dir(path))
		if err != nil || info.Mode().Perm() != restoreTokenDirMode {
			t.Errorf("directory mode %v, %v", info.Mode(), err)
		}
	}
}

func TestPortalRequestPath(t *testing.T) {
	got := portalRequestPath(":1.42", "tok")
	if want := "/org/freedesktop/portal/desktop/request/1_42/tok"; got != want {
		t.Errorf("path %q, want %q", got, want)
	}
}

func TestNewPortalTokenIsUniqueAndPathSafe(t *testing.T) {
	seen := map[string]bool{}
	for range 16 {
		token := newPortalToken()
		if seen[token] {
			t.Fatalf("duplicate token %q", token)
		}
		seen[token] = true
		for _, r := range token {
			digit := r >= '0' && r <= '9'
			letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
			if r != '_' && !digit && !letter {
				t.Errorf("token %q has %q", token, r)
			}
		}
	}
}

func TestUseWayland(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{
			name: "pure wayland",
			env:  map[string]string{"WAYLAND_DISPLAY": "wayland-0"},
			want: true,
		},
		{
			name: "xwayland in a wayland session",
			env: map[string]string{
				"WAYLAND_DISPLAY":  "wayland-0",
				"DISPLAY":          ":0",
				"XDG_SESSION_TYPE": "wayland",
			},
			want: true,
		},
		{
			name: "x11 session with a stale wayland variable",
			env: map[string]string{
				"WAYLAND_DISPLAY":  "wayland-0",
				"DISPLAY":          ":0",
				"XDG_SESSION_TYPE": "x11",
			},
		},
		{
			name: "x11 only",
			env:  map[string]string{"DISPLAY": ":0"},
		},
		{
			name: "wayland session type but no compositor socket",
			env:  map[string]string{"XDG_SESSION_TYPE": "wayland"},
		},
		{name: "headless"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Active(func(k string) string { return tt.env[k] }); got != tt.want {
				t.Errorf("Active = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestProbePortal(t *testing.T) {
	tests := []struct {
		name    string
		devices uint32
		wantErr bool
	}{
		{name: "keyboard and pointer", devices: bothDevices},
		{name: "keyboard only", devices: portalDeviceKeyboard, wantErr: true},
		{name: "nothing", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.Devices = tt.devices
			conn, _ := f.dial()

			err := Probe(conn)
			if (err != nil) != tt.wantErr || tt.wantErr && !errors.Is(err, ErrUnsupported) {
				t.Errorf("Probe error %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestProbePortalMissingService(t *testing.T) {
	conn, _ := newFake(t, func(dbus.Message) dbus.FakeReply {
		return dbus.FakeReply{ErrName: "org.freedesktop.DBus.Error.ServiceUnknown", ErrText: "gone"}
	})

	if err := Probe(conn); !errors.Is(err, ErrUnsupported) {
		t.Errorf("error %v, want ErrUnsupported", err)
	}
}

func TestPortalHolderSharesOneSession(t *testing.T) {
	f := newFixture(t)
	opens := 0
	holder := &Holder{open: func() (*Session, error) {
		opens++

		return Open(f.Cfg)
	}}
	t.Cleanup(holder.Close)

	for range 3 {
		err := holder.With(func(s *Session) error { return s.KeyCode(30, true) })
		if err != nil {
			t.Fatal(err)
		}
	}
	if opens != 1 {
		t.Errorf("session opened %d times, want 1", opens)
	}
}

func TestPortalHolderReconnectsAfterTransportFailure(t *testing.T) {
	f := newFixture(t)
	opens := 0
	holder := &Holder{open: func() (*Session, error) {
		opens++

		return Open(f.Cfg)
	}}
	t.Cleanup(holder.Close)

	err := holder.With(func(s *Session) error {
		s.conn.Fail(errors.New("broken pipe"))

		return s.conn.Failure()
	})
	if err == nil {
		t.Fatal("failure was swallowed")
	}
	if err := holder.With(func(*Session) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if opens != 2 {
		t.Errorf("session opened %d times, want a reconnect", opens)
	}
}

func TestPortalHolderDropsRevokedSession(t *testing.T) {
	f := newFixture(t)
	opens := 0
	holder := &Holder{open: func() (*Session, error) {
		opens++

		return Open(f.Cfg)
	}}
	t.Cleanup(holder.Close)

	gone := dbus.NewError(portalErrNotFound, "no such session")
	if err := holder.With(func(*Session) error { return gone }); !errors.Is(err, gone) {
		t.Fatalf("error %v, want the portal error", err)
	}
	if got := f.Bus().Called("Close"); got != 1 {
		t.Errorf("revoked session closed %d times, want 1", got)
	}
	if err := holder.With(func(*Session) error { return nil }); err != nil || opens != 2 {
		t.Errorf("reopen: %v after %d opens", err, opens)
	}
}

func TestPortalHolderOpenError(t *testing.T) {
	boom := errors.New("portal missing")
	holder := &Holder{open: func() (*Session, error) { return nil, boom }}

	called := false
	err := holder.With(func(*Session) error {
		called = true

		return nil
	})
	if !errors.Is(err, boom) || called {
		t.Errorf("error %v, called %v", err, called)
	}
	holder.Close()
}

func TestGrabberOpensOnePipeWireConnectionPerFrame(t *testing.T) {
	f := newFixture(t)
	f.Remotes = openTestFiles(t, 2)
	s := openSession(t, f)
	g := installFakeGst(t, gstCopyScript, "")

	for range 2 {
		img, err := s.Grabber()(t.Context(), 42)
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Size() != image.Pt(4, 2) || colorAt(img, 0, 0) != frameBlue {
			t.Errorf("frame %v pixel %v", img.Bounds(), colorAt(img, 0, 0))
		}
	}

	args, err := os.ReadFile(g.log)
	if err != nil || !strings.Contains(string(args), "path=42") {
		t.Errorf("pipeline arguments %q, %v", args, err)
	}
	if got := f.Bus().Called("OpenPipeWireRemote"); got != 2 {
		t.Errorf("OpenPipeWireRemote calls %d, want one connection per frame", got)
	}
}

func TestGrabberWithoutDescriptorFails(t *testing.T) {
	f := newFixture(t)
	s := openSession(t, f)

	if _, err := s.Grabber()(t.Context(), 42); err == nil {
		t.Error("grab succeeded without a PipeWire descriptor")
	}
}
