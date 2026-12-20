package osdrive

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testUID     = 1000
	testTimeout = 2 * time.Second
)

// fakeReply is a scripted answer; skip leaves the call unanswered and before
// lists unrelated messages sent ahead of the reply.
type fakeReply struct {
	sig     string
	body    []byte
	errName string
	errText string
	skip    bool
	before  []dbusMessage
}

// fakeBus is an in-memory D-Bus daemon speaking SASL EXTERNAL.
type fakeBus struct {
	handler func(dbusMessage) fakeReply
	reject  bool

	mu    sync.Mutex
	auth  string
	calls []dbusMessage
}

func (b *fakeBus) record(msg dbusMessage) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.calls = append(b.calls, msg)
}

func (b *fakeBus) called(member string) int {
	b.mu.Lock()
	defer b.mu.Unlock()

	count := 0
	for _, call := range b.calls {
		if call.member == member {
			count++
		}
	}

	return count
}

func (b *fakeBus) authLine() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.auth
}

// serve runs the daemon side of one connection until it closes.
func (b *fakeBus) serve(nc net.Conn) {
	defer nc.Close()

	br := bufio.NewReader(nc)
	if nul, err := br.ReadByte(); err != nil || nul != 0 {
		return
	}
	line, err := br.ReadString('\n')
	if err != nil {
		return
	}
	b.mu.Lock()
	b.auth = strings.TrimSpace(line)
	b.mu.Unlock()

	if b.reject {
		io.WriteString(nc, "REJECTED EXTERNAL\r\n")

		return
	}
	io.WriteString(nc, "OK 00112233445566778899aabbccddeeff\r\n")
	if begin, err := br.ReadString('\n'); err != nil || begin != "BEGIN\r\n" {
		return
	}

	for {
		msg, err := readDBusMessage(br)
		if err != nil {
			return
		}
		b.record(msg)
		if !b.answer(nc, msg) {
			return
		}
	}
}

func (b *fakeBus) answer(nc net.Conn, msg dbusMessage) bool {
	reply := b.handler(msg)
	if msg.member == "Hello" && msg.iface == dbusDaemonName {
		body := &dbusEncoder{}
		body.putString(":1.1")
		reply = fakeReply{sig: "s", body: body.buf}
	}
	if reply.skip {
		return true
	}

	for _, extra := range reply.before {
		if _, err := nc.Write(extra.marshal()); err != nil {
			return false
		}
	}
	out := dbusMessage{
		kind:        dbusMethodReturn,
		serial:      msg.serial + 1000,
		replySerial: msg.serial,
		sig:         reply.sig,
		body:        reply.body,
	}
	if reply.errName != "" {
		text := &dbusEncoder{}
		text.putString(reply.errText)
		out.kind, out.errorName, out.sig, out.body = dbusErrorReply, reply.errName, "s", text.buf
	}
	_, err := nc.Write(out.marshal())

	return err == nil
}

// newFakeBus connects a client to a scripted daemon over net.Pipe.
func newFakeBus(t *testing.T, handler func(dbusMessage) fakeReply) (*dbusConn, *fakeBus) {
	t.Helper()

	bus := &fakeBus{handler: handler}
	client, server := net.Pipe()
	go bus.serve(server)
	t.Cleanup(func() { server.Close() })

	conn, err := newDBusConn(client, testUID, testTimeout)
	if err != nil {
		t.Fatalf("newDBusConn: %v", err)
	}
	t.Cleanup(func() { conn.close() })

	return conn, bus
}

func noReply(dbusMessage) fakeReply { return fakeReply{skip: true} }

// putArray appends an array whose elements start on elemAlign.
func (e *dbusEncoder) putArray(elemAlign int, fill func()) {
	e.putUint32(0)
	lengthAt := len(e.buf) - 4
	e.align(elemAlign)
	start := len(e.buf)
	fill()
	binary.LittleEndian.PutUint32(e.buf[lengthAt:], uint32(len(e.buf)-start))
}

func (e *dbusEncoder) putRefs(refs []atspiRef) {
	e.putArray(8, func() {
		for _, ref := range refs {
			e.align(8)
			e.putString(ref.bus)
			e.putString(ref.path)
		}
	})
}

func (e *dbusEncoder) putStrings(items []string) {
	e.putArray(4, func() {
		for _, item := range items {
			e.putString(item)
		}
	})
}

func (e *dbusEncoder) putWords(words []uint32) {
	e.putArray(4, func() {
		for _, word := range words {
			e.putUint32(word)
		}
	})
}

func (e *dbusEncoder) putActions(names []string) {
	e.putArray(8, func() {
		for _, name := range names {
			e.align(8)
			e.putString(name)
			e.putString("")
			e.putString("")
		}
	})
}

func (e *dbusEncoder) putExtents(values [4]int32) {
	e.align(8)
	for _, value := range values {
		e.putInt32(value)
	}
}

func (e *dbusEncoder) putFloat(v float64) {
	e.align(8)
	e.buf = binary.LittleEndian.AppendUint64(e.buf, math.Float64bits(v))
}

func (e *dbusEncoder) putVariantString(s string) {
	e.putSignature("s")
	e.putString(s)
}

func (e *dbusEncoder) putVariantFloat(v float64) {
	e.putSignature("d")
	e.putFloat(v)
}

func TestDBusMarshalRoundTrip(t *testing.T) {
	body := &dbusEncoder{}
	body.putString("hello")
	want := dbusMessage{
		kind:        dbusMethodCall,
		serial:      7,
		replySerial: 3,
		path:        "/org/a11y/bus",
		iface:       "org.a11y.Bus",
		member:      "GetAddress",
		errorName:   "org.example.Error",
		dest:        "org.a11y.Bus",
		sig:         "s",
		body:        body.buf,
	}

	wire := want.marshal()
	if wire[0] != dbusLittleEndian || wire[3] != dbusProtocol {
		t.Fatalf("header prefix % x", wire[:4])
	}
	if (len(wire)-len(want.body))%dbusBodyAlign != 0 {
		t.Errorf("body starts at %d, not 8-aligned", len(wire)-len(want.body))
	}

	got, err := readDBusMessage(strings.NewReader(string(wire)))
	if err != nil {
		t.Fatal(err)
	}
	got.order = nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip:\n got %+v\nwant %+v", got, want)
	}
}

func TestDBusEmptyBodyMessage(t *testing.T) {
	want := dbusMessage{kind: dbusMethodCall, serial: 1, path: "/", member: "Hello"}
	wire := want.marshal()
	if len(wire)%dbusBodyAlign != 0 {
		t.Errorf("length %d is not 8-aligned", len(wire))
	}

	got, err := readDBusMessage(strings.NewReader(string(wire)))
	if err != nil || got.member != "Hello" || len(got.body) != 0 {
		t.Errorf("decoded %+v, %v", got, err)
	}
}

func TestDBusReadBigEndian(t *testing.T) {
	wire := []byte{
		'B', dbusMethodReturn, 0, dbusProtocol, 0, 0, 0, 4, 0, 0, 0, 9, 0, 0, 0, 15,
		5, 1, 'u', 0, 0, 0, 0, 7,
		8, 1, 'g', 0, 1, 'u', 0,
		0,
		1, 2, 3, 4,
	}

	msg, err := readDBusMessage(strings.NewReader(string(wire)))
	if err != nil {
		t.Fatal(err)
	}
	if msg.serial != 9 || msg.replySerial != 7 || msg.sig != "u" {
		t.Errorf("fields: %+v", msg)
	}

	values, err := msg.values()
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
		{name: "byte order", wire: make([]byte, dbusFixedHeader)},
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
			if _, err := readDBusMessage(strings.NewReader(string(tt.wire))); err == nil {
				t.Error("accepted malformed message")
			}
		})
	}
}

func TestDBusDecodeMixedBody(t *testing.T) {
	e := &dbusEncoder{}
	e.putInt32(-5)
	e.putRefs([]atspiRef{{bus: ":1.2", path: "/a"}, {bus: ":1.3", path: "/b"}})
	e.putSignature("s")
	e.putString("variant")
	e.putByte(0xfe)
	e.putFloat(2.5)
	e.putUint32(1)

	m := dbusMessage{sig: "ia(so)vydb", body: e.buf}
	got, err := m.values()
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
	dict := &dbusEncoder{}
	dict.putArray(8, func() {
		dict.align(8)
		dict.putString("key")
		dict.putSignature("u")
		dict.putUint32(42)
	})
	bytes := &dbusEncoder{}
	bytes.putArray(1, func() { bytes.putByte(1); bytes.putByte(2) })
	empty := &dbusEncoder{}
	empty.putArray(8, func() {})
	extents := &dbusEncoder{}
	extents.putExtents([4]int32{1, -2, 3, 4})

	tests := []struct {
		name string
		sig  string
		body []byte
		want any
	}{
		{
			name: "dict",
			sig:  "a{sv}",
			body: dict.buf,
			want: []any{[]any{"key", uint32(42)}},
		},
		{name: "bytes", sig: "ay", body: bytes.buf, want: []byte{1, 2}},
		{name: "empty struct array", sig: "a(so)", body: empty.buf, want: []any{}},
		{
			name: "extents",
			sig:  "(iiii)",
			body: extents.buf,
			want: []any{int32(1), int32(-2), int32(3), int32(4)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dbusMessage{sig: tt.sig, body: tt.body}.values()
			if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], tt.want) {
				t.Errorf("values %#v, %v; want %#v", got, err, tt.want)
			}
		})
	}
}

func TestDBusDecodeFixedWidths(t *testing.T) {
	e := &dbusEncoder{}
	e.putByte(1)
	e.align(2)
	e.buf = binary.LittleEndian.AppendUint16(e.buf, 0xfffe)
	e.align(2)
	e.buf = binary.LittleEndian.AppendUint16(e.buf, 7)
	e.align(8)
	e.buf = binary.LittleEndian.AppendUint64(e.buf, uint64(1)<<63)
	e.align(8)
	e.buf = binary.LittleEndian.AppendUint64(e.buf, 99)

	got, err := dbusMessage{sig: "ynqxt", body: e.buf}.values()
	if err != nil {
		t.Fatal(err)
	}
	want := []any{byte(1), int16(-2), uint16(7), int64(math.MinInt64), uint64(99)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("values %#v, want %#v", got, want)
	}
}

func TestDBusDecodeErrors(t *testing.T) {
	oversized := &dbusEncoder{}
	oversized.putUint32(1 << 30)
	unterminated := &dbusEncoder{}
	unterminated.putUint32(1)
	unterminated.buf = append(unterminated.buf, 'x', 'y')
	overrun := &dbusEncoder{}
	overrun.putUint32(3)
	overrun.buf = append(overrun.buf, 1, 2, 3, 4, 5)
	deep := strings.Repeat("a", dbusMaxNesting+2) + "y"

	tests := []struct {
		name string
		sig  string
		body []byte
	}{
		{name: "truncated", sig: "u", body: []byte{1, 2}},
		{name: "oversized array", sig: "ai", body: oversized.buf},
		{name: "unterminated string", sig: "s", body: unterminated.buf},
		{name: "array overrun", sig: "au", body: overrun.buf},
		{name: "unknown type", sig: "z"},
		{name: "empty struct", sig: "()"},
		{name: "open struct", sig: "(ii"},
		{name: "too deep", sig: deep},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := (dbusMessage{sig: tt.sig, body: tt.body}).values(); err == nil {
				t.Errorf("decoded %#v from malformed input", got)
			}
		})
	}
}

func TestDBusTypeLen(t *testing.T) {
	tests := []struct {
		sig  string
		want int
		fail bool
	}{
		{sig: "s", want: 1},
		{sig: "ai", want: 2},
		{sig: "a(so)i", want: 5},
		{sig: "a{sv}", want: 5},
		{sig: "(i(ii))x", want: 7},
		{sig: "", fail: true},
		{sig: "a", fail: true},
		{sig: "(", fail: true},
		{sig: "{}", fail: true},
		{sig: "!", fail: true},
	}

	for _, tt := range tests {
		got, err := dbusTypeLen(tt.sig, 0)
		if (err != nil) != tt.fail || got != tt.want {
			t.Errorf(
				"dbusTypeLen(%q) = %d, %v; want %d, fail=%v",
				tt.sig, got, err, tt.want, tt.fail,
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
		if got := dbusSocketAddresses(tt.address); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("dbusSocketAddresses(%q) = %v, want %v", tt.address, got, tt.want)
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
			if got := sessionBusAddress(env); got != tt.want {
				t.Errorf("address %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDBusAuthenticatesWithExternal(t *testing.T) {
	_, bus := newFakeBus(t, noReply)

	if got, want := bus.authLine(), "AUTH EXTERNAL 31303030"; got != want {
		t.Errorf("auth line %q, want %q", got, want)
	}
}

func TestDBusAuthRejected(t *testing.T) {
	bus := &fakeBus{handler: noReply, reject: true}
	client, server := net.Pipe()
	go bus.serve(server)

	_, err := newDBusConn(client, testUID, testTimeout)
	if !errors.Is(err, errDBusAuth) {
		t.Errorf("error %v, want %v", err, errDBusAuth)
	}
}

func TestDBusRemoteError(t *testing.T) {
	conn, _ := newFakeBus(t, func(dbusMessage) fakeReply {
		return fakeReply{errName: "org.example.Failed", errText: "nope"}
	})

	_, err := conn.call(dbusMethod{dest: "x", path: "/", iface: "i", member: "m"})
	var remote *dbusError
	if !errors.As(err, &remote) || remote.name != "org.example.Failed" || remote.message != "nope" {
		t.Fatalf("error %v, want remote error", err)
	}
	if conn.failure != nil {
		t.Errorf("remote error poisoned the connection: %v", conn.failure)
	}
}

func TestDBusSkipsUnrelatedMessages(t *testing.T) {
	body := &dbusEncoder{}
	body.putString("done")
	conn, _ := newFakeBus(t, func(msg dbusMessage) fakeReply {
		return fakeReply{
			sig:  "s",
			body: body.buf,
			before: []dbusMessage{
				{kind: dbusMethodCall, serial: 50, path: "/", member: "Ping"},
				{kind: dbusMethodReturn, serial: 51, replySerial: 999},
			},
		}
	})

	values, err := conn.values(dbusMethod{dest: "x", path: "/", iface: "i", member: "m"})
	if err != nil || !reflect.DeepEqual(values, []any{"done"}) {
		t.Errorf("values %#v, %v", values, err)
	}
}

func TestDBusTimeoutIsSticky(t *testing.T) {
	bus := &fakeBus{handler: noReply}
	client, server := net.Pipe()
	go bus.serve(server)
	t.Cleanup(func() { server.Close() })

	conn, err := newDBusConn(client, testUID, testTimeout)
	if err != nil {
		t.Fatal(err)
	}
	conn.timeout = 30 * time.Millisecond

	method := dbusMethod{dest: "x", path: "/", iface: "i", member: "stuck"}
	if _, err := conn.call(method); !errors.Is(err, ErrTimeout) {
		t.Fatalf("first call: %v, want ErrTimeout", err)
	}

	start := time.Now()
	if _, err := conn.call(method); !errors.Is(err, ErrTimeout) {
		t.Errorf("second call: %v, want ErrTimeout", err)
	}
	if time.Since(start) > 20*time.Millisecond {
		t.Error("failed connection waited again instead of failing fast")
	}
	if calls := bus.called("stuck"); calls != 1 {
		t.Errorf("server saw %d calls, want 1", calls)
	}
}

func TestDBusOverallLimit(t *testing.T) {
	conn, _ := newFakeBus(t, noReply)
	conn.timeout = time.Hour
	conn.limit = time.Now().Add(30 * time.Millisecond)

	_, err := conn.call(dbusMethod{dest: "x", path: "/", iface: "i", member: "m"})
	if !errors.Is(err, ErrTimeout) {
		t.Errorf("error %v, want ErrTimeout", err)
	}
}

func TestDBusPropertyAndProcessID(t *testing.T) {
	conn, bus := newFakeBus(t, func(msg dbusMessage) fakeReply {
		args, _ := msg.values()
		out := &dbusEncoder{}
		switch msg.member {
		case "Get":
			if !reflect.DeepEqual(args, []any{"org.a11y.atspi.Accessible", "Name"}) {
				return fakeReply{errName: "org.example.BadArgs"}
			}
			out.putVariantString("Title")

			return fakeReply{sig: "v", body: out.buf}
		case "GetConnectionUnixProcessID":
			out.putUint32(4242)

			return fakeReply{sig: "u", body: out.buf}
		}

		return fakeReply{errName: "org.example.Unknown"}
	})

	name, err := conn.property(":1.5", "/obj", atspiAccessible, "Name")
	if err != nil || name != "Title" {
		t.Errorf("property %v, %v", name, err)
	}
	pid, err := conn.processID(":1.5")
	if err != nil || pid != 4242 {
		t.Errorf("processID %d, %v", pid, err)
	}
	if bus.called("Get") != 1 {
		t.Errorf("Get calls: %d", bus.called("Get"))
	}
}

func TestConnectAccessibility(t *testing.T) {
	address := &dbusEncoder{}
	address.putString("unix:path=/atspi")
	empty := &dbusEncoder{}
	empty.putString("")

	dialer := func(answer *dbusEncoder, dialed *[]string) func(string) (*dbusConn, error) {
		return func(addr string) (*dbusConn, error) {
			*dialed = append(*dialed, addr)
			conn, _ := newFakeBus(t, func(dbusMessage) fakeReply {
				return fakeReply{sig: "s", body: answer.buf}
			})

			return conn, nil
		}
	}

	t.Run("env override", func(t *testing.T) {
		var dialed []string
		env := map[string]string{"AT_SPI_BUS_ADDRESS": "unix:path=/direct"}
		_, err := connectAccessibility(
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
		_, err := connectAccessibility(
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
		_, err := connectAccessibility(
			func(k string) string { return env[k] },
			dialer(empty, &dialed),
		)
		if err == nil {
			t.Error("accepted empty accessibility address")
		}
	})

	t.Run("no session bus", func(t *testing.T) {
		var dialed []string
		_, err := connectAccessibility(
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

	bus := &fakeBus{handler: noReply}
	go func() {
		nc, err := listener.Accept()
		if err == nil {
			bus.serve(nc)
		}
	}()

	conn, err := dialDBus("unix:path=/missing;unix:path="+socket, testUID, testTimeout)
	if err != nil {
		t.Fatal(err)
	}
	conn.close()

	if _, err := dialDBus("tcp:host=x", testUID, testTimeout); err == nil {
		t.Error("dialed an unsupported transport")
	}
}
