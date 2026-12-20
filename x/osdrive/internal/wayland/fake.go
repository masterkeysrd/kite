package wayland

import (
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/x/osdrive/internal/dbus"
)

const (
	// FakeSessionHandle is the session object path the fake portal creates.
	FakeSessionHandle = "/org/freedesktop/portal/desktop/session/1_1/s1"

	bothDevices = portalDeviceKeyboard | portalDevicePointer
)

// FakeStream is one monitor stream the mock portal reports.
type FakeStream struct {
	ID   uint32
	X, Y int32
	W, H int32
}

// FakePortal is an in-memory xdg-desktop-portal on a fake D-Bus daemon.
type FakePortal struct {
	Cfg Config

	SignalFirst bool
	Devices     uint32
	Restore     string
	Streams     []FakeStream
	Responses   map[string]uint32
	Remotes     []*os.File

	mu      sync.Mutex
	buses   []*dbus.FakeBus
	closers []func()
	options map[string]map[string]any
}

// NewFakePortal returns a portal with two monitors that keeps its restore
// token at tokenPath and waits up to timeout for responses.
func NewFakePortal(tokenPath string, timeout time.Duration) *FakePortal {
	f := &FakePortal{
		Devices: bothDevices,
		Restore: "rotated-token",
		Streams: []FakeStream{
			{ID: 42, X: 0, Y: 0, W: 1920, H: 1080},
			{ID: 43, X: 1920, Y: 0, W: 1280, H: 720},
		},
		Responses: map[string]uint32{},
		options:   map[string]map[string]any{},
	}

	counter := 0
	f.Cfg = Config{
		Dial:       f.dial,
		TokenPath:  tokenPath,
		PromptWait: timeout,
		NewToken: func() string {
			counter++

			return "tok" + strconv.Itoa(counter)
		},
	}

	return f
}

func (f *FakePortal) dial() (*dbus.Conn, error) {
	conn, bus, closeAll, err := dbus.NewFake(f.Handle)
	if err != nil {
		return nil, err
	}
	for _, file := range f.Remotes {
		conn.PushFD(file)
	}

	f.mu.Lock()
	f.buses = append(f.buses, bus)
	f.closers = append(f.closers, closeAll)
	f.mu.Unlock()

	return conn, nil
}

// Bus returns the most recently dialed daemon.
func (f *FakePortal) Bus() *dbus.FakeBus {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.buses[len(f.buses)-1]
}

func (f *FakePortal) OptionsOf(member string) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.options[member]
}

// Close closes every connection the fixture handed out.
func (f *FakePortal) Close() {
	f.mu.Lock()
	closers := f.closers
	f.closers = nil
	f.mu.Unlock()

	for _, closeAll := range closers {
		closeAll()
	}
}

func (f *FakePortal) Handle(msg dbus.Message) dbus.FakeReply {
	args, _ := msg.Values()

	switch msg.Member {
	case "Get":
		return f.property(args)
	case "CreateSession", "SelectSources", "SelectDevices", "Start":
		return f.request(msg.Member, args)
	case "OpenPipeWireRemote":
		body := &dbus.Encoder{}
		body.PutUint32(0)

		return dbus.FakeReply{Sig: "h", Body: body.Buf, FDs: 1}
	}

	return dbus.FakeReply{}
}

func (f *FakePortal) property(args []any) dbus.FakeReply {
	name, _ := args[1].(string)
	values := map[string]uint32{
		"AvailableDeviceTypes": f.Devices,
		"AvailableSourceTypes": portalSourceMonitor,
	}
	value, ok := values[name]
	if !ok {
		return dbus.FakeReply{ErrName: "org.freedesktop.DBus.Error.UnknownProperty"}
	}

	body := &dbus.Encoder{}
	body.PutVariant(dbus.Var(value))

	return dbus.FakeReply{Sig: "v", Body: body.Buf}
}

// request answers a portal method with a request path and a Response signal.
func (f *FakePortal) request(member string, args []any) dbus.FakeReply {
	options := dbus.Dict(args[len(args)-1])
	token, _ := options["handle_token"].(string)

	f.mu.Lock()
	f.options[member] = options
	code := f.Responses[member]
	f.mu.Unlock()

	path := portalRequestPath(":1.1", token)
	signal := responseSignal(path, code, f.results(member))
	body := &dbus.Encoder{}
	body.PutString(path)

	reply := dbus.FakeReply{Sig: "o", Body: body.Buf}
	if f.SignalFirst {
		reply.Before = []dbus.Message{signal}
	} else {
		reply.After = []dbus.Message{signal}
	}

	return reply
}

func (f *FakePortal) results(member string) map[string]dbus.Variant {
	switch member {
	case "CreateSession":
		return map[string]dbus.Variant{"session_handle": dbus.Var(FakeSessionHandle)}
	case "Start":
		results := map[string]dbus.Variant{
			"devices": dbus.Var(f.Devices),
			"streams": dbus.VariantOf("a(ua{sv})", putStreams(f.Streams)),
		}
		if f.Restore != "" {
			results["restore_token"] = dbus.Var(f.Restore)
		}

		return results
	}

	return nil
}

func responseSignal(path string, code uint32, results map[string]dbus.Variant) dbus.Message {
	body := &dbus.Encoder{}
	body.PutUint32(code)
	body.PutDict(results)

	return dbus.SignalMessage(path, portalRequest, "Response", body, "ua{sv}")
}

func putStreams(streams []FakeStream) func(*dbus.Encoder) {
	pair := func(first, second int32) dbus.Variant {
		return dbus.VariantOf("(ii)", func(e *dbus.Encoder) {
			e.Align(8)
			e.PutInt32(first)
			e.PutInt32(second)
		})
	}

	return func(e *dbus.Encoder) {
		e.PutArray(8, func() {
			for _, s := range streams {
				e.Align(8)
				e.PutUint32(s.ID)
				e.PutDict(map[string]dbus.Variant{
					"position": pair(s.X, s.Y),
					"size":     pair(s.W, s.H),
				})
			}
		})
	}
}
