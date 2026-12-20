package dbus

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testUID     = 1000
	testTimeout = 2 * time.Second
)

func (e *Encoder) PutPairs(pairs [][2]string) {
	e.PutArray(8, func() {
		for _, pair := range pairs {
			e.Align(8)
			e.PutString(pair[0])
			e.PutString(pair[1])
		}
	})
}

func (e *Encoder) PutStrings(items []string) {
	e.PutArray(4, func() {
		for _, item := range items {
			e.PutString(item)
		}
	})
}

func (e *Encoder) PutWords(words []uint32) {
	e.PutArray(4, func() {
		for _, word := range words {
			e.PutUint32(word)
		}
	})
}

func (e *Encoder) PutActions(names []string) {
	e.PutArray(8, func() {
		for _, name := range names {
			e.Align(8)
			e.PutString(name)
			e.PutString("")
			e.PutString("")
		}
	})
}

func (e *Encoder) PutExtents(values [4]int32) {
	e.Align(8)
	for _, value := range values {
		e.PutInt32(value)
	}
}

func (e *Encoder) PutFloat(v float64) {
	e.Align(8)
	e.Buf = binary.LittleEndian.AppendUint64(e.Buf, math.Float64bits(v))
}

func (e *Encoder) PutVariantString(s string) {
	e.PutSignature("s")
	e.PutString(s)
}

func (e *Encoder) PutVariantFloat(v float64) {
	e.PutSignature("d")
	e.PutFloat(v)
}

func TestDBusMarshalRoundTrip(t *testing.T) {
	body := &Encoder{}
	body.PutString("hello")
	want := Message{
		kind:        methodCall,
		serial:      7,
		replySerial: 3,
		Path:        "/org/a11y/bus",
		Iface:       "org.a11y.Bus",
		Member:      "GetAddress",
		errorName:   "org.example.Error",
		Dest:        "org.a11y.Bus",
		Sig:         "s",
		Body:        body.Buf,
	}

	wire := want.marshal()
	if wire[0] != littleEndian || wire[3] != protocol {
		t.Fatalf("header prefix % x", wire[:4])
	}
	if (len(wire)-len(want.Body))%bodyAlign != 0 {
		t.Errorf("body starts at %d, not 8-aligned", len(wire)-len(want.Body))
	}

	got, err := readMessage(strings.NewReader(string(wire)))
	if err != nil {
		t.Fatal(err)
	}
	got.order = nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip:\n got %+v\nwant %+v", got, want)
	}
}

func TestDBusEmptyBodyMessage(t *testing.T) {
	want := Message{kind: methodCall, serial: 1, Path: "/", Member: "Hello"}
	wire := want.marshal()
	if len(wire)%bodyAlign != 0 {
		t.Errorf("length %d is not 8-aligned", len(wire))
	}

	got, err := readMessage(strings.NewReader(string(wire)))
	if err != nil || got.Member != "Hello" || len(got.Body) != 0 {
		t.Errorf("decoded %+v, %v", got, err)
	}
}

func TestDBusReadBigEndian(t *testing.T) {
	wire := []byte{
		'B', methodReturn, 0, protocol, 0, 0, 0, 4, 0, 0, 0, 9, 0, 0, 0, 15,
		5, 1, 'u', 0, 0, 0, 0, 7,
		8, 1, 'g', 0, 1, 'u', 0,
		0,
		1, 2, 3, 4,
	}

	msg, err := readMessage(strings.NewReader(string(wire)))
	if err != nil {
		t.Fatal(err)
	}
	if msg.serial != 9 || msg.replySerial != 7 || msg.Sig != "u" {
		t.Errorf("fields: %+v", msg)
	}

	values, err := msg.Values()
	if err != nil || !reflect.DeepEqual(values, []any{uint32(0x01020304)}) {
		t.Errorf("values %#v, %v", values, err)
	}
}

func TestDBusReadRejectsBadHeaders(t *testing.T) {
	tests := []struct {
		name string
		wire []byte
	}{
		{name: "empty"},
		{name: "byte order", wire: make([]byte, fixedHeader)},
		{
			name: "protocol",
			wire: []byte{'l', 1, 0, 2, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0},
		},
		{
			name: "oversized body",
			wire: []byte{'l', 1, 0, 1, 0, 0, 0, 0x7f, 1, 0, 0, 0, 0, 0, 0, 0},
		},
		{
			name: "truncated fields",
			wire: []byte{'l', 1, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 8, 0, 0, 0},
		},
		{
			name: "truncated body",
			wire: []byte{'l', 1, 0, 1, 4, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := readMessage(strings.NewReader(string(tt.wire))); err == nil {
				t.Error("accepted malformed message")
			}
		})
	}
}

func TestDBusDecodeMixedBody(t *testing.T) {
	e := &Encoder{}
	e.PutInt32(-5)
	e.PutPairs([][2]string{{":1.2", "/a"}, {":1.3", "/b"}})
	e.PutSignature("s")
	e.PutString("variant")
	e.PutByte(0xfe)
	e.PutFloat(2.5)
	e.PutUint32(1)

	m := Message{Sig: "ia(so)vydb", Body: e.Buf}
	got, err := m.Values()
	if err != nil {
		t.Fatal(err)
	}
	want := []any{
		int32(-5),
		[]any{[]any{":1.2", "/a"}, []any{":1.3", "/b"}},
		"variant",
		byte(0xfe),
		2.5,
		true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("values:\n got %#v\nwant %#v", got, want)
	}
}

func TestDBusDecodeContainers(t *testing.T) {
	dict := &Encoder{}
	dict.PutArray(8, func() {
		dict.Align(8)
		dict.PutString("key")
		dict.PutSignature("u")
		dict.PutUint32(42)
	})
	bytes := &Encoder{}
	bytes.PutArray(1, func() { bytes.PutByte(1); bytes.PutByte(2) })
	empty := &Encoder{}
	empty.PutArray(8, func() {})
	extents := &Encoder{}
	extents.PutExtents([4]int32{1, -2, 3, 4})

	tests := []struct {
		name string
		Sig  string
		Body []byte
		want any
	}{
		{
			name: "dict",
			Sig:  "a{sv}",
			Body: dict.Buf,
			want: []any{[]any{"key", uint32(42)}},
		},
		{name: "bytes", Sig: "ay", Body: bytes.Buf, want: []byte{1, 2}},
		{name: "empty struct array", Sig: "a(so)", Body: empty.Buf, want: []any{}},
		{
			name: "extents",
			Sig:  "(iiii)",
			Body: extents.Buf,
			want: []any{int32(1), int32(-2), int32(3), int32(4)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Message{Sig: tt.Sig, Body: tt.Body}.Values()
			if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], tt.want) {
				t.Errorf("values %#v, %v; want %#v", got, err, tt.want)
			}
		})
	}
}

func TestDBusDecodeFixedWidths(t *testing.T) {
	e := &Encoder{}
	e.PutByte(1)
	e.Align(2)
	e.Buf = binary.LittleEndian.AppendUint16(e.Buf, 0xfffe)
	e.Align(2)
	e.Buf = binary.LittleEndian.AppendUint16(e.Buf, 7)
	e.Align(8)
	e.Buf = binary.LittleEndian.AppendUint64(e.Buf, uint64(1)<<63)
	e.Align(8)
	e.Buf = binary.LittleEndian.AppendUint64(e.Buf, 99)

	got, err := Message{Sig: "ynqxt", Body: e.Buf}.Values()
	if err != nil {
		t.Fatal(err)
	}
	want := []any{byte(1), int16(-2), uint16(7), int64(math.MinInt64), uint64(99)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("values %#v, want %#v", got, want)
	}
}

func TestDBusDecodeErrors(t *testing.T) {
	oversized := &Encoder{}
	oversized.PutUint32(1 << 30)
	unterminated := &Encoder{}
	unterminated.PutUint32(1)
	unterminated.Buf = append(unterminated.Buf, 'x', 'y')
	overrun := &Encoder{}
	overrun.PutUint32(3)
	overrun.Buf = append(overrun.Buf, 1, 2, 3, 4, 5)
	deep := strings.Repeat("a", maxNesting+2) + "y"

	tests := []struct {
		name string
		Sig  string
		Body []byte
	}{
		{name: "truncated", Sig: "u", Body: []byte{1, 2}},
		{name: "oversized array", Sig: "ai", Body: oversized.Buf},
		{name: "unterminated string", Sig: "s", Body: unterminated.Buf},
		{name: "array overrun", Sig: "au", Body: overrun.Buf},
		{name: "unknown type", Sig: "z"},
		{name: "empty struct", Sig: "()"},
		{name: "open struct", Sig: "(ii"},
		{name: "too deep", Sig: deep},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := (Message{Sig: tt.Sig, Body: tt.Body}).Values(); err == nil {
				t.Errorf("decoded %#v from malformed input", got)
			}
		})
	}
}

func TestDBusTypeLen(t *testing.T) {
	tests := []struct {
		Sig  string
		want int
		fail bool
	}{
		{Sig: "s", want: 1},
		{Sig: "ai", want: 2},
		{Sig: "a(so)i", want: 5},
		{Sig: "a{sv}", want: 5},
		{Sig: "(i(ii))x", want: 7},
		{Sig: "", fail: true},
		{Sig: "a", fail: true},
		{Sig: "(", fail: true},
		{Sig: "{}", fail: true},
		{Sig: "!", fail: true},
	}

	for _, tt := range tests {
		got, err := typeLen(tt.Sig, 0)
		if (err != nil) != tt.fail || got != tt.want {
			t.Errorf(
				"typeLen(%q) = %d, %v; want %d, fail=%v",
				tt.Sig, got, err, tt.want, tt.fail,
			)
		}
	}
}

func TestDBusSocketAddresses(t *testing.T) {
	tests := []struct {
		address string
		want    []string
	}{
		{address: "unix:path=/run/user/1000/bus", want: []string{"/run/user/1000/bus"}},
		{address: "unix:abstract=/tmp/dbus-x,guid=ab", want: []string{"@/tmp/dbus-x"}},
		{address: "unix:path=/a%20b", want: []string{"/a b"}},
		{
			address: "tcp:host=h,port=1;unix:path=/one;unix:path=/two",
			want:    []string{"/one", "/two"},
		},
		{address: "unix:path=%zz"},
		{address: "unix:guid=ab"},
		{address: "garbage"},
		{address: ""},
	}

	for _, tt := range tests {
		if got := socketAddresses(tt.address); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("socketAddresses(%q) = %v, want %v", tt.address, got, tt.want)
		}
	}
}

func TestSessionBusAddress(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "explicit",
			env: map[string]string{
				"DBUS_SESSION_BUS_ADDRESS": "unix:path=/x",
				"XDG_RUNTIME_DIR":          "/run/user/1",
			},
			want: "unix:path=/x",
		},
		{
			name: "runtime dir",
			env:  map[string]string{"XDG_RUNTIME_DIR": "/run/user/1"},
			want: "unix:path=/run/user/1/bus",
		},
		{name: "none"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := func(k string) string { return tt.env[k] }
			if got := SessionBusAddress(env); got != tt.want {
				t.Errorf("address %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDBusAuthenticatesWithExternal(t *testing.T) {
	_, bus := newFakeBus(t, NoReply)

	if got, want := bus.authLine(), "AUTH EXTERNAL 31303030"; got != want {
		t.Errorf("auth line %q, want %q", got, want)
	}
}

func TestDBusAuthRejected(t *testing.T) {
	bus := &FakeBus{handler: NoReply, reject: true}
	client, server := net.Pipe()
	go bus.serve(server)

	_, err := newConn(client, testUID, testTimeout)
	if !errors.Is(err, errAuth) {
		t.Errorf("error %v, want %v", err, errAuth)
	}
}

func TestDBusRemoteError(t *testing.T) {
	conn, _ := newFakeBus(t, func(Message) FakeReply {
		return FakeReply{ErrName: "org.example.Failed", ErrText: "nope"}
	})

	_, err := conn.Call(Method{Dest: "x", Path: "/", Iface: "i", Member: "m"})
	var remote *Error
	if !errors.As(err, &remote) || remote.Name != "org.example.Failed" || remote.message != "nope" {
		t.Fatalf("error %v, want remote error", err)
	}
	if conn.failure != nil {
		t.Errorf("remote error poisoned the connection: %v", conn.failure)
	}
}

func TestDBusSkipsUnrelatedMessages(t *testing.T) {
	body := &Encoder{}
	body.PutString("done")
	conn, _ := newFakeBus(t, func(msg Message) FakeReply {
		return FakeReply{
			Sig:  "s",
			Body: body.Buf,
			Before: []Message{
				{kind: methodCall, serial: 50, Path: "/", Member: "Ping"},
				{kind: methodReturn, serial: 51, replySerial: 999},
			},
		}
	})

	values, err := conn.Values(Method{Dest: "x", Path: "/", Iface: "i", Member: "m"})
	if err != nil || !reflect.DeepEqual(values, []any{"done"}) {
		t.Errorf("values %#v, %v", values, err)
	}
}

func TestDBusTimeoutIsSticky(t *testing.T) {
	bus := &FakeBus{handler: NoReply}
	client, server := net.Pipe()
	go bus.serve(server)
	t.Cleanup(func() { server.Close() })

	conn, err := newConn(client, testUID, testTimeout)
	if err != nil {
		t.Fatal(err)
	}
	conn.timeout = 30 * time.Millisecond

	method := Method{Dest: "x", Path: "/", Iface: "i", Member: "stuck"}
	if _, err := conn.Call(method); !errors.Is(err, ErrTimeout) {
		t.Fatalf("first call: %v, want ErrTimeout", err)
	}

	start := time.Now()
	if _, err := conn.Call(method); !errors.Is(err, ErrTimeout) {
		t.Errorf("second call: %v, want ErrTimeout", err)
	}
	if time.Since(start) > 20*time.Millisecond {
		t.Error("failed connection waited again instead of failing fast")
	}
	if calls := bus.Called("stuck"); calls != 1 {
		t.Errorf("server saw %d calls, want 1", calls)
	}
}

func TestDBusOverallLimit(t *testing.T) {
	conn, _ := newFakeBus(t, NoReply)
	conn.timeout = time.Hour
	conn.limit = time.Now().Add(30 * time.Millisecond)

	_, err := conn.Call(Method{Dest: "x", Path: "/", Iface: "i", Member: "m"})
	if !errors.Is(err, ErrTimeout) {
		t.Errorf("error %v, want ErrTimeout", err)
	}
}

func TestDBusPropertyAndProcessID(t *testing.T) {
	conn, bus := newFakeBus(t, func(msg Message) FakeReply {
		args, _ := msg.Values()
		out := &Encoder{}
		switch msg.Member {
		case "Get":
			if !reflect.DeepEqual(args, []any{"org.a11y.atspi.Accessible", "Name"}) {
				return FakeReply{ErrName: "org.example.BadArgs"}
			}
			out.PutVariantString("Title")

			return FakeReply{Sig: "v", Body: out.Buf}
		case "GetConnectionUnixProcessID":
			out.PutUint32(4242)

			return FakeReply{Sig: "u", Body: out.Buf}
		}

		return FakeReply{ErrName: "org.example.Unknown"}
	})

	name, err := conn.Property(":1.5", "/obj", "org.a11y.atspi.Accessible", "Name")
	if err != nil || name != "Title" {
		t.Errorf("property %v, %v", name, err)
	}
	pid, err := conn.ProcessID(":1.5")
	if err != nil || pid != 4242 {
		t.Errorf("processID %d, %v", pid, err)
	}
	if bus.Called("Get") != 1 {
		t.Errorf("Get calls: %d", bus.Called("Get"))
	}
}

func TestConnectAccessibility(t *testing.T) {
	address := &Encoder{}
	address.PutString("unix:path=/atspi")
	empty := &Encoder{}
	empty.PutString("")

	dialer := func(answer *Encoder, dialed *[]string) func(string) (*Conn, error) {
		return func(addr string) (*Conn, error) {
			*dialed = append(*dialed, addr)
			conn, _ := newFakeBus(t, func(Message) FakeReply {
				return FakeReply{Sig: "s", Body: answer.Buf}
			})

			return conn, nil
		}
	}

	t.Run("env override", func(t *testing.T) {
		var dialed []string
		env := map[string]string{"AT_SPI_BUS_ADDRESS": "unix:path=/direct"}
		_, err := ConnectAccessibility(
			func(k string) string { return env[k] },
			dialer(address, &dialed),
		)
		if err != nil || !reflect.DeepEqual(dialed, []string{"unix:path=/direct"}) {
			t.Errorf("dialed %v, %v", dialed, err)
		}
	})

	t.Run("through session bus", func(t *testing.T) {
		var dialed []string
		env := map[string]string{"DBUS_SESSION_BUS_ADDRESS": "unix:path=/session"}
		_, err := ConnectAccessibility(
			func(k string) string { return env[k] },
			dialer(address, &dialed),
		)
		want := []string{"unix:path=/session", "unix:path=/atspi"}
		if err != nil || !reflect.DeepEqual(dialed, want) {
			t.Errorf("dialed %v, %v; want %v", dialed, err, want)
		}
	})

	t.Run("empty address", func(t *testing.T) {
		var dialed []string
		env := map[string]string{"DBUS_SESSION_BUS_ADDRESS": "unix:path=/session"}
		_, err := ConnectAccessibility(
			func(k string) string { return env[k] },
			dialer(empty, &dialed),
		)
		if err == nil {
			t.Error("accepted empty accessibility address")
		}
	})

	t.Run("no session bus", func(t *testing.T) {
		var dialed []string
		_, err := ConnectAccessibility(
			func(string) string { return "" },
			dialer(address, &dialed),
		)
		if err == nil || len(dialed) != 0 {
			t.Errorf("dialed %v, %v", dialed, err)
		}
	})
}

func TestDialDBusOverUnixSocket(t *testing.T) {
	dir, err := os.MkdirTemp("", "d")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })

	socket := filepath.Join(dir, "b")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Skipf("unix sockets unavailable: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	bus := &FakeBus{handler: NoReply}
	go func() {
		nc, err := listener.Accept()
		if err == nil {
			bus.serve(nc)
		}
	}()

	conn, err := Dial("unix:path=/missing;unix:path="+socket, testUID, testTimeout)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()

	if _, err := Dial("tcp:host=x", testUID, testTimeout); err == nil {
		t.Error("dialed an unsupported transport")
	}
}

// newFakeBus connects a client to a scripted daemon over net.Pipe.
func newFakeBus(t *testing.T, handler func(Message) FakeReply) (*Conn, *FakeBus) {
	t.Helper()

	conn, bus, closeAll, err := NewFake(handler)
	if err != nil {
		t.Fatalf("NewFake: %v", err)
	}
	t.Cleanup(closeAll)

	return conn, bus
}

// newFakeBusFDs connects with descriptor negotiation through transport.
func newFakeBusFDs(
	t *testing.T,
	bus *FakeBus,
	transport Transport,
) *Conn {
	t.Helper()

	client, server := net.Pipe()
	go bus.serve(server)
	t.Cleanup(func() { server.Close() })

	conn, err := newConnFDs(client, testUID, testTimeout, transport)
	if err != nil {
		t.Fatalf("newConnFDs: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	return conn
}

func TestDBusPutDictRoundTrip(t *testing.T) {
	nested := map[string]Variant{"inner": Var(uint32(9))}
	options := map[string]Variant{
		"flag":   Var(true),
		"count":  Var(uint32(7)),
		"signed": Var(int32(-3)),
		"ratio":  Var(2.5),
		"name":   Var("kite"),
		"path":   Var(ObjectPath("/a/b")),
		"fd":     Var(UnixFD(2)),
		"byte":   Var(byte(5)),
		"nested": Var(nested),
	}

	e := &Encoder{}
	e.PutString("lead")
	e.PutDict(options)

	values, err := Message{Sig: "sa{sv}", Body: e.Buf}.Values()
	if err != nil || len(values) != 2 {
		t.Fatalf("values %#v, %v", values, err)
	}

	want := map[string]any{
		"flag":   true,
		"count":  uint32(7),
		"signed": int32(-3),
		"ratio":  2.5,
		"name":   "kite",
		"path":   "/a/b",
		"fd":     UnixFD(2),
		"byte":   byte(5),
		"nested": []any{[]any{"inner", uint32(9)}},
	}
	if got := Dict(values[1]); !reflect.DeepEqual(got, want) {
		t.Errorf("dict:\n got %#v\nwant %#v", got, want)
	}
}

func TestDBusPutDictIsSortedAndAligned(t *testing.T) {
	e := &Encoder{}
	e.PutByte(1)
	e.PutDict(map[string]Variant{"b": Var(true), "a": Var(true)})

	values, err := Message{Sig: "ya{sv}", Body: e.Buf}.Values()
	if err != nil {
		t.Fatal(err)
	}
	entries, _ := values[1].([]any)
	if len(entries) != 2 {
		t.Fatalf("entries %#v", entries)
	}
	first, _ := entries[0].([]any)
	if first[0] != "a" {
		t.Errorf("first key %v, want a", first[0])
	}
	if length := binary.LittleEndian.Uint32(e.Buf[4:]); length != uint32(len(e.Buf)-8) {
		t.Errorf("array length %d, body %d", length, len(e.Buf))
	}
}

func TestDBusEmptyDict(t *testing.T) {
	e := &Encoder{}
	e.PutDict(nil)

	values, err := Message{Sig: "a{sv}", Body: e.Buf}.Values()
	if err != nil || len(Dict(values[0])) != 0 {
		t.Errorf("empty dict: %#v, %v", values, err)
	}
	if len(e.Buf) != 8 {
		t.Errorf("empty dict is %d bytes, want length plus padding", len(e.Buf))
	}
}

func TestDBusUnixFDValue(t *testing.T) {
	e := &Encoder{}
	e.PutByte(1)
	e.PutUint32(3)

	values, err := Message{Sig: "yh", Body: e.Buf}.Values()
	if err != nil || !reflect.DeepEqual(values, []any{byte(1), UnixFD(3)}) {
		t.Errorf("values %#v, %v", values, err)
	}
}

func TestDBusUnixFDsHeaderRoundTrip(t *testing.T) {
	want := Message{kind: methodReturn, serial: 4, replySerial: 3, Sig: "h", unixFDs: 2}
	want.Body = []byte{0, 0, 0, 0}

	got, err := readMessage(strings.NewReader(string(want.marshal())))
	if err != nil || got.unixFDs != 2 {
		t.Errorf("unixFDs %d, %v", got.unixFDs, err)
	}
}

func TestDBusHelloRecordsUniqueName(t *testing.T) {
	conn, _ := newFakeBus(t, NoReply)
	if conn.name != ":1.1" {
		t.Errorf("name %q, want :1.1", conn.name)
	}
}

func TestDBusNegotiatesUnixFDs(t *testing.T) {
	passthrough := func(nc net.Conn, _ *FDs) (io.Reader, bool) { return nc, true }
	incapable := func(net.Conn, *FDs) (io.Reader, bool) { return nil, false }

	tests := []struct {
		name      string
		transport Transport
		agree     bool
		wantAsked int
	}{
		{name: "agreed", transport: passthrough, agree: true, wantAsked: 1},
		{name: "daemon answers ERROR", transport: passthrough, wantAsked: 1},
		{name: "transport cannot pass fds", transport: incapable, agree: true},
		{name: "not requested", agree: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bus := &FakeBus{handler: NoReply, agreeFD: tt.agree}
			conn := newFakeBusFDs(t, bus, tt.transport)

			if got := bus.negotiations(); got != tt.wantAsked {
				t.Errorf("negotiations %d, want %d", got, tt.wantAsked)
			}
			if conn.name != ":1.1" {
				t.Errorf("Hello did not complete after negotiation: %q", conn.name)
			}
		})
	}
}

func TestDBusReplyCarriesFiles(t *testing.T) {
	body := &Encoder{}
	body.PutUint32(0)
	bus := &FakeBus{handler: func(Message) FakeReply {
		return FakeReply{Sig: "h", Body: body.Buf, FDs: 1}
	}}
	conn := newFakeBusFDs(t, bus, nil)

	file, err := os.CreateTemp(t.TempDir(), "fd")
	if err != nil {
		t.Fatal(err)
	}
	conn.fds.Push(file)

	reply, err := conn.Call(Method{Dest: "x", Path: "/", Iface: "i", Member: "m"})
	if err != nil || len(reply.Files) != 1 || reply.Files[0] != file {
		t.Fatalf("reply files %v, %v", reply.Files, err)
	}
	if got := conn.fds.take(1); len(got) != 0 {
		t.Errorf("descriptor still queued: %v", got)
	}
}

func TestDBusFDQueue(t *testing.T) {
	var queue FDs
	var files []*os.File
	for range 3 {
		file, err := os.CreateTemp(t.TempDir(), "fd")
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
		queue.Push(file)
	}

	if got := queue.take(2); !reflect.DeepEqual(got, files[:2]) {
		t.Errorf("take(2) = %v", got)
	}
	if got := queue.take(0); got != nil {
		t.Errorf("take(0) = %v", got)
	}

	queue.closeAll()
	if err := files[2].Close(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("queued file not closed: %v", err)
	}
	if got := queue.take(1); got != nil {
		t.Errorf("take after closeAll = %v", got)
	}
}

func TestDBusQueuesSignalsDuringCall(t *testing.T) {
	const iface = "org.example.Signals"
	other := SignalMessage("/other", iface, "Changed", nil, "")
	wanted := SignalMessage("/wanted", iface, "Changed", nil, "")

	conn, _ := newFakeBus(t, func(Message) FakeReply {
		return FakeReply{Before: []Message{other, wanted}}
	})
	if _, err := conn.Call(Method{Dest: "x", Path: "/", Iface: "i", Member: "m"}); err != nil {
		t.Fatal(err)
	}
	if len(conn.pending) != 2 {
		t.Fatalf("pending %d signals, want 2", len(conn.pending))
	}

	msg, err := conn.WaitSignal("/wanted", iface, "Changed", time.Now().Add(testTimeout))
	if err != nil || msg.Path != "/wanted" {
		t.Fatalf("waitSignal: %+v, %v", msg, err)
	}
	if len(conn.pending) != 1 || conn.pending[0].Path != "/other" {
		t.Errorf("pending after wait: %+v", conn.pending)
	}
}

func TestDBusWaitSignalReadsFromWire(t *testing.T) {
	const iface = "org.freedesktop.portal.Request"
	body := &Encoder{}
	body.PutUint32(0)
	body.PutDict(nil)
	signal := SignalMessage("/req", iface, "Response", body, "ua{sv}")
	noise := SignalMessage("/noise", iface, "Response", body, "ua{sv}")

	conn, _ := newFakeBus(t, func(Message) FakeReply {
		return FakeReply{After: []Message{noise, signal}}
	})
	if _, err := conn.Call(Method{Dest: "x", Path: "/", Iface: "i", Member: "m"}); err != nil {
		t.Fatal(err)
	}

	msg, err := conn.WaitSignal("/req", iface, "Response", time.Now().Add(testTimeout))
	if err != nil {
		t.Fatal(err)
	}
	values, err := msg.Values()
	if err != nil || values[0] != uint32(0) {
		t.Errorf("signal body %#v, %v", values, err)
	}
	if len(conn.pending) != 1 || conn.pending[0].Path != "/noise" {
		t.Errorf("unmatched signal not kept: %+v", conn.pending)
	}
}

func TestDBusWaitSignalTimesOut(t *testing.T) {
	conn, _ := newFakeBus(t, NoReply)

	_, err := conn.WaitSignal("/never", "i", "m", time.Now().Add(30*time.Millisecond))
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("error %v, want ErrTimeout", err)
	}

	start := time.Now()
	if _, err := conn.WaitSignal("/never", "i", "m", time.Now().Add(time.Hour)); err == nil {
		t.Error("failed connection waited again")
	}
	if time.Since(start) > 20*time.Millisecond {
		t.Error("sticky failure should fail fast")
	}
}

func TestDBusWaitSignalHonorsOverallLimit(t *testing.T) {
	conn, _ := newFakeBus(t, NoReply)
	conn.limit = time.Now().Add(30 * time.Millisecond)

	_, err := conn.WaitSignal("/never", "i", "m", time.Now().Add(time.Hour))
	if !errors.Is(err, ErrTimeout) {
		t.Errorf("error %v, want ErrTimeout", err)
	}
}

func TestDBusSignalQueueIsBounded(t *testing.T) {
	conn, _ := newFakeBus(t, NoReply)
	for i := range maxQueued + 5 {
		conn.enqueue(SignalMessage("/s"+strconv.Itoa(i), "i", "m", nil, ""))
	}

	if len(conn.pending) != maxQueued || conn.pending[0].Path != "/s5" {
		t.Errorf("queue %d entries, first %q", len(conn.pending), conn.pending[0].Path)
	}
}

func TestDBusAddMatch(t *testing.T) {
	var rule string
	var mu sync.Mutex
	conn, bus := newFakeBus(t, func(msg Message) FakeReply {
		if msg.Member == "AddMatch" {
			args, _ := msg.Values()
			mu.Lock()
			rule, _ = args[0].(string)
			mu.Unlock()
		}

		return FakeReply{}
	})

	if err := conn.AddMatch("type='signal'"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if rule != "type='signal'" || bus.Called("AddMatch") != 1 {
		t.Errorf("rule %q, calls %d", rule, bus.Called("AddMatch"))
	}
}
