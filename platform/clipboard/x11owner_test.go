package clipboard

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

const (
	fakeRequestor = 0x00400001
	fakeStamp     = 777
	fakeWait      = 5 * time.Second
)

// fakeRequest is one request the fake server received.
type fakeRequest struct {
	op  byte
	raw []byte
}

// fakeProperty is a property stored on a window of the fake server.
type fakeProperty struct {
	kind   uint32
	format byte
	data   []byte
}

// fakeX11 is a tiny X server: it accepts the setup handshake and answers just
// the requests the selection owner makes.
type fakeX11 struct {
	t        *testing.T
	listener net.Listener
	endpoint x11Endpoint
	log      chan fakeRequest

	mu     sync.Mutex
	conn   net.Conn
	atoms  map[string]uint32
	names  map[uint32]string
	props  map[[2]uint32]fakeProperty
	owner  uint32
	window uint32
}

func newFakeX11(t *testing.T) *fakeX11 {
	t.Helper()

	dir, err := os.MkdirTemp("", "x11")
	if err != nil {
		t.Skipf("no temporary directory: %v", err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	path := filepath.Join(dir, "s")

	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("cannot listen on a unix socket: %v", err)
	}

	server := &fakeX11{
		t:        t,
		listener: listener,
		endpoint: x11Endpoint{network: "unix", address: path},
		log:      make(chan fakeRequest, 256),
		atoms:    make(map[string]uint32),
		names:    make(map[uint32]string),
		props:    make(map[[2]uint32]fakeProperty),
	}

	t.Cleanup(func() { _ = listener.Close() })

	go server.accept()

	return server
}

func (f *fakeX11) accept() {
	conn, err := f.listener.Accept()
	if err != nil {
		return
	}

	f.mu.Lock()
	f.conn = conn
	f.mu.Unlock()

	defer conn.Close()

	if f.handshake(conn) != nil {
		return
	}

	for f.serveRequest(conn) == nil {
	}
}

func (f *fakeX11) handshake(conn net.Conn) error {
	var head [12]byte
	if _, err := io.ReadFull(conn, head[:]); err != nil {
		return err
	}

	nameLen := int(binary.LittleEndian.Uint16(head[6:]))
	dataLen := int(binary.LittleEndian.Uint16(head[8:]))

	rest := make([]byte, len(padded(make([]byte, nameLen)))+len(padded(make([]byte, dataLen))))
	if _, err := io.ReadFull(conn, rest); err != nil {
		return err
	}

	const vendor = "fake"

	body := make([]byte, 32+len(vendor)+4)
	binary.LittleEndian.PutUint32(body[4:], 0x200000)
	binary.LittleEndian.PutUint32(body[8:], 0x1fffff)
	binary.LittleEndian.PutUint16(body[16:], uint16(len(vendor)))
	binary.LittleEndian.PutUint16(body[18:], 0xffff)
	body[20] = 1
	copy(body[32:], vendor)
	binary.LittleEndian.PutUint32(body[32+len(vendor):], 0x123)

	reply := make([]byte, 8)
	reply[0] = 1
	binary.LittleEndian.PutUint16(reply[2:], x11ProtocolMajor)
	binary.LittleEndian.PutUint16(reply[6:], uint16(len(body)/4))

	_, err := conn.Write(append(reply, body...))

	return err
}

func (f *fakeX11) serveRequest(conn net.Conn) error {
	var head [4]byte
	if _, err := io.ReadFull(conn, head[:]); err != nil {
		return err
	}

	raw := make([]byte, int(binary.LittleEndian.Uint16(head[2:]))*4)
	copy(raw, head[:])

	if _, err := io.ReadFull(conn, raw[4:]); err != nil {
		return err
	}

	f.handle(raw[0], raw)

	select {
	case f.log <- fakeRequest{op: raw[0], raw: raw}:
	default:
		f.t.Error("fake X server log overflow")
	}

	return nil
}

func (f *fakeX11) handle(op byte, raw []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()

	switch op {
	case x11OpInternAtom:
		f.internAtom(raw)
	case x11OpCreateWindow:
		f.window = binary.LittleEndian.Uint32(raw[4:])
	case x11OpChangeProperty:
		f.changeProperty(raw)
	case x11OpSetSelectionOwner:
		f.owner = binary.LittleEndian.Uint32(raw[4:])
	case x11OpGetSelectionOwner:
		f.reply(func(reply []byte) { binary.LittleEndian.PutUint32(reply[8:], f.owner) }, nil)
	case x11OpGetProperty:
		f.getProperty(raw)
	}
}

func (f *fakeX11) internAtom(raw []byte) {
	name := string(raw[8 : 8+int(binary.LittleEndian.Uint16(raw[4:]))])

	atom, ok := f.atoms[name]
	if !ok {
		atom = uint32(100 + len(f.atoms))
		f.atoms[name] = atom
		f.names[atom] = name
	}

	f.reply(func(reply []byte) { binary.LittleEndian.PutUint32(reply[8:], atom) }, nil)
}

func (f *fakeX11) changeProperty(raw []byte) {
	window := binary.LittleEndian.Uint32(raw[4:])
	property := binary.LittleEndian.Uint32(raw[8:])
	format := raw[16]
	units := int(binary.LittleEndian.Uint32(raw[20:]))

	if window == f.window {
		event := make([]byte, x11PacketSize)
		event[0] = x11EventPropertyNotify
		binary.LittleEndian.PutUint32(event[4:], window)
		binary.LittleEndian.PutUint32(event[8:], property)
		binary.LittleEndian.PutUint32(event[12:], fakeStamp)
		_, _ = f.conn.Write(event)

		return
	}

	f.props[[2]uint32{window, property}] = fakeProperty{
		kind:   binary.LittleEndian.Uint32(raw[12:]),
		format: format,
		data:   slices.Clone(raw[24 : 24+units*int(format)/8]),
	}
}

func (f *fakeX11) getProperty(raw []byte) {
	key := [2]uint32{binary.LittleEndian.Uint32(raw[4:]), binary.LittleEndian.Uint32(raw[8:])}
	prop := f.props[key]

	f.reply(func(reply []byte) {
		reply[1] = prop.format
		binary.LittleEndian.PutUint32(reply[8:], prop.kind)
		units := uint32(len(prop.data)) * 8 / uint32(max(prop.format, 8))
		binary.LittleEndian.PutUint32(reply[16:], units)
	}, padded(prop.data))
}

// reply writes a reply packet. The caller holds f.mu.
func (f *fakeX11) reply(fill func([]byte), extra []byte) {
	packet := make([]byte, x11PacketSize, x11PacketSize+len(extra))
	packet[0] = x11EventReply
	binary.LittleEndian.PutUint32(packet[4:], uint32(len(extra)/4))
	fill(packet)

	_, _ = f.conn.Write(append(packet, extra...))
}

// send writes an event to the client.
func (f *fakeX11) send(event []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()

	_, _ = f.conn.Write(event)
}

// setProperty stores a property on a foreign window.
func (f *fakeX11) setProperty(window, property uint32, format byte, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.props[[2]uint32{window, property}] = fakeProperty{format: format, data: data}
}

// property returns a stored property.
func (f *fakeX11) property(window, property uint32) fakeProperty {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.props[[2]uint32{window, property}]
}

// atom returns an interned atom.
func (f *fakeX11) atom(name string) uint32 {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.atoms[name]
}

// requestConversion sends a SelectionRequest event for the clipboard.
func (f *fakeX11) requestConversion(target string, property uint32) {
	f.mu.Lock()
	window := f.window
	clipboard := f.atoms["CLIPBOARD"]
	targetAtom := f.atoms[target]
	f.mu.Unlock()

	f.sendSelectionRequest(window, clipboard, targetAtom, property)
}

func (f *fakeX11) sendSelectionRequest(owner, selection, target, property uint32) {
	event := make([]byte, x11PacketSize)
	event[0] = x11EventSelectionRequest
	binary.LittleEndian.PutUint32(event[8:], owner)
	binary.LittleEndian.PutUint32(event[12:], fakeRequestor)
	binary.LittleEndian.PutUint32(event[16:], selection)
	binary.LittleEndian.PutUint32(event[20:], target)
	binary.LittleEndian.PutUint32(event[24:], property)

	f.send(event)
}

// waitRequest returns the next logged request with the given opcode.
func (f *fakeX11) waitRequest(op byte) fakeRequest {
	f.t.Helper()

	timeout := time.After(fakeWait)

	for {
		select {
		case request := <-f.log:
			if request.op == op {
				return request
			}
		case <-timeout:
			f.t.Fatalf("timed out waiting for X11 request %d", op)
		}
	}
}

// waitNotify waits for the SelectionNotify the owner sends and returns the
// property it reports.
func (f *fakeX11) waitNotify() uint32 {
	f.t.Helper()

	request := f.waitRequest(x11OpSendEvent)

	if request.raw[12] != x11EventSelectionNotify {
		f.t.Fatalf("SendEvent carried event %d", request.raw[12])
	}

	return binary.LittleEndian.Uint32(request.raw[12+20:])
}

func startTestOwner(t *testing.T, item payloads) (*fakeX11, *x11Owner) {
	t.Helper()

	server := newFakeX11(t)

	owner, err := startX11Owner(server.endpoint, newSelectionItem(item))
	if err != nil {
		t.Fatalf("startX11Owner: %v", err)
	}

	t.Cleanup(func() { _ = owner.Close() })

	return server, owner
}

func TestX11OwnerClaimsSelection(t *testing.T) {
	t.Parallel()

	server, _ := startTestOwner(t, payloads{"text/plain": []byte("hi")})

	server.mu.Lock()
	defer server.mu.Unlock()

	if server.owner == 0 || server.owner != server.window {
		t.Fatalf("owner = %#x, window = %#x", server.owner, server.window)
	}
}

func TestX11OwnerServesTargetsAndData(t *testing.T) {
	t.Parallel()

	item := payloads{
		"text/plain": []byte("héllo"),
		"text/html":  []byte("<b>h</b>"),
		"image/png":  {0x89, 'P', 'N', 'G'},
	}
	server, _ := startTestOwner(t, item)
	property := server.atom("TARGETS") + 1000

	server.requestConversion("TARGETS", property)

	if got := server.waitNotify(); got != property {
		t.Fatalf("TARGETS notify property = %d, want %d", got, property)
	}

	list := server.property(fakeRequestor, property)
	if list.format != 32 || list.kind != x11AtomATOM {
		t.Fatalf("TARGETS property = %+v", list)
	}

	var advertised []uint32
	for offset := 0; offset < len(list.data); offset += 4 {
		advertised = append(advertised, binary.LittleEndian.Uint32(list.data[offset:]))
	}

	for _, name := range []string{
		"TARGETS", "TIMESTAMP", "MULTIPLE", "UTF8_STRING", "text/plain",
		"text/plain;charset=utf-8", "text/html", "image/png",
	} {
		if !slices.Contains(advertised, server.atom(name)) {
			t.Errorf("TARGETS does not list %s", name)
		}
	}

	for _, tc := range []struct {
		target string
		want   []byte
	}{
		{target: "UTF8_STRING", want: []byte("héllo")},
		{target: "text/plain", want: []byte("héllo")},
		{target: "text/plain;charset=utf-8", want: []byte("héllo")},
		{target: "text/html", want: []byte("<b>h</b>")},
		{target: "image/png", want: []byte{0x89, 'P', 'N', 'G'}},
	} {
		server.requestConversion(tc.target, property)

		if got := server.waitNotify(); got != property {
			t.Fatalf("%s notify property = %d, want %d", tc.target, got, property)
		}

		stored := server.property(fakeRequestor, property)
		if !bytes.Equal(stored.data, tc.want) || stored.format != 8 ||
			stored.kind != server.atom(tc.target) {
			t.Errorf("%s property = %+v, want data %q", tc.target, stored, tc.want)
		}
	}
}

func TestX11OwnerServesTimestamp(t *testing.T) {
	t.Parallel()

	server, _ := startTestOwner(t, payloads{"text/plain": []byte("x")})
	property := uint32(5000)

	server.requestConversion("TIMESTAMP", property)

	if got := server.waitNotify(); got != property {
		t.Fatalf("notify property = %d, want %d", got, property)
	}

	stored := server.property(fakeRequestor, property)
	if stored.kind != x11AtomINTEGER || binary.LittleEndian.Uint32(stored.data) != fakeStamp {
		t.Fatalf("TIMESTAMP property = %+v", stored)
	}
}

func TestX11OwnerRefusesUnknownAndForeignRequests(t *testing.T) {
	t.Parallel()

	server, _ := startTestOwner(t, payloads{"text/plain": []byte("x")})

	server.requestConversion("TARGETS", 4000)
	server.waitNotify()

	unknown := uint32(9999)
	server.sendSelectionRequest(server.window, server.atom("CLIPBOARD"), unknown, 4001)

	if got := server.waitNotify(); got != 0 {
		t.Fatalf("unknown target notify property = %d, want 0", got)
	}

	server.sendSelectionRequest(server.window, server.atom("TARGETS"), server.atom("TARGETS"), 4002)

	if got := server.waitNotify(); got != 0 {
		t.Fatalf("foreign selection notify property = %d, want 0", got)
	}
}

func TestX11OwnerServesCustomFormats(t *testing.T) {
	t.Parallel()

	server, _ := startTestOwner(t, payloads{
		"text/plain":           []byte("x"),
		"web application/json": []byte(`{"a":1}`),
	})
	property := uint32(6000)

	server.requestConversion(linuxCustomFormats.mapName, property)
	server.waitNotify()

	entries := linuxCustomFormats.parseMap(server.property(fakeRequestor, property).data)
	slot, ok := slotFor(entries, "application/json")
	if !ok {
		t.Fatalf("format map entries = %v", entries)
	}

	server.requestConversion(slot, property)
	server.waitNotify()

	if got := server.property(fakeRequestor, property).data; string(got) != `{"a":1}` {
		t.Fatalf("custom slot data = %q", got)
	}
}

func TestX11OwnerMultiple(t *testing.T) {
	t.Parallel()

	server, _ := startTestOwner(t, payloads{"text/plain": []byte("multi")})
	server.requestConversion("TARGETS", 7000)
	server.waitNotify()

	pairs := make([]byte, 0, 16)
	pairs = binary.LittleEndian.AppendUint32(pairs, server.atom("text/plain"))
	pairs = binary.LittleEndian.AppendUint32(pairs, 7001)
	pairs = binary.LittleEndian.AppendUint32(pairs, 424242)
	pairs = binary.LittleEndian.AppendUint32(pairs, 7002)

	server.setProperty(fakeRequestor, 7003, 32, pairs)
	server.requestConversion("MULTIPLE", 7003)

	if got := server.waitNotify(); got != 7003 {
		t.Fatalf("MULTIPLE notify property = %d, want 7003", got)
	}

	if got := server.property(fakeRequestor, 7001).data; string(got) != "multi" {
		t.Fatalf("served pair data = %q", got)
	}

	result := server.property(fakeRequestor, 7003).data
	if binary.LittleEndian.Uint32(result[4:]) != 7001 ||
		binary.LittleEndian.Uint32(result[12:]) != 0 {
		t.Fatalf("MULTIPLE result pairs = %v", result)
	}
}

func TestX11OwnerIncrTransfer(t *testing.T) {
	t.Parallel()

	data := bytes.Repeat([]byte("0123456789"), 30000)
	server, _ := startTestOwner(t, payloads{"image/png": data})
	property := uint32(8000)

	server.requestConversion("image/png", property)

	if got := server.waitNotify(); got != property {
		t.Fatalf("notify property = %d, want %d", got, property)
	}

	announce := server.property(fakeRequestor, property)
	if announce.kind != server.atom("INCR") ||
		binary.LittleEndian.Uint32(announce.data) != uint32(len(data)) {
		t.Fatalf("INCR announcement = %+v", announce)
	}

	var received []byte

	for {
		event := make([]byte, x11PacketSize)
		event[0] = x11EventPropertyNotify
		binary.LittleEndian.PutUint32(event[4:], fakeRequestor)
		binary.LittleEndian.PutUint32(event[8:], property)
		event[16] = x11PropertyDeleted
		server.send(event)

		request := server.waitRequest(x11OpChangeProperty)
		units := int(binary.LittleEndian.Uint32(request.raw[20:]))

		if units == 0 {
			break
		}

		received = append(received, request.raw[24:24+units]...)
	}

	if !bytes.Equal(received, data) {
		t.Fatalf("received %d bytes, want %d", len(received), len(data))
	}
}

func TestX11OwnerStopsWhenSelectionIsLost(t *testing.T) {
	t.Parallel()

	server, owner := startTestOwner(t, payloads{"text/plain": []byte("x")})

	event := make([]byte, x11PacketSize)
	event[0] = x11EventSelectionClear
	server.send(event)

	select {
	case <-owner.Done():
	case <-time.After(fakeWait):
		t.Fatal("owner kept running after SelectionClear")
	}
}

func TestX11OwnerCloseReleasesSelection(t *testing.T) {
	t.Parallel()

	server, owner := startTestOwner(t, payloads{"text/plain": []byte("x")})

	if err := owner.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := owner.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	select {
	case <-owner.Done():
	default:
		t.Fatal("Close returned before the owner stopped")
	}

	for {
		request := server.waitRequest(x11OpSetSelectionOwner)
		if binary.LittleEndian.Uint32(request.raw[4:]) == 0 {
			return
		}
	}
}

func TestX11OwnerRejectsRefusedSetup(t *testing.T) {
	t.Parallel()

	dir, err := os.MkdirTemp("", "x11")
	if err != nil {
		t.Skip(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	path := filepath.Join(dir, "s")

	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Skip(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		defer conn.Close()

		var head [12]byte
		_, _ = io.ReadFull(conn, head[:])

		reply := []byte{0, 4, 0, 0, 0, 0, 1, 0, 'n', 'o', 'p', 'e'}
		_, _ = conn.Write(reply)
	}()

	_, err = startX11Owner(
		x11Endpoint{network: "unix", address: path},
		newSelectionItem(payloads{"text/plain": []byte("x")}),
	)
	if err == nil {
		t.Fatal("startX11Owner succeeded against a refusing server")
	}
}

func TestParseX11Display(t *testing.T) {
	t.Parallel()

	tests := []struct {
		display string
		want    int
		ok      bool
	}{
		{display: ":0", want: 0, ok: true},
		{display: ":12.1", want: 12, ok: true},
		{display: "", ok: false},
		{display: "host:0", ok: false},
		{display: ":x", ok: false},
		{display: ":-1", ok: false},
	}
	for _, tc := range tests {
		got, ok := parseX11Display(tc.display)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseX11Display(%q) = %d, %v; want %d, %v",
				tc.display, got, ok, tc.want, tc.ok)
		}
	}
}

func authRecord(family uint16, fields ...[]byte) []byte {
	out := binary.BigEndian.AppendUint16(nil, family)

	for _, field := range fields {
		out = binary.BigEndian.AppendUint16(out, uint16(len(field)))
		out = append(out, field...)
	}

	return out
}

func TestParseXauthority(t *testing.T) {
	t.Parallel()

	cookie := []byte{1, 2, 3, 4}

	raw := slices.Concat(
		authRecord(
			0, []byte{127, 0, 0, 1}, []byte("0"), []byte("MIT-MAGIC-COOKIE-1"), []byte("no"),
		),
		authRecord(
			x11FamilyLocal, []byte("host"), []byte("1"), []byte("MIT-MAGIC-COOKIE-1"), []byte("x"),
		),
		authRecord(
			x11FamilyLocal, []byte("host"), []byte("0"), []byte("MIT-MAGIC-COOKIE-1"), cookie,
		),
		[]byte{0, 1, 0},
	)

	if got := parseXauthority(raw); len(got) != 3 {
		t.Fatalf("parseXauthority found %d entries, want 3", len(got))
	}

	name, data := cookieFor(raw, 0)
	if name != x11AuthCookieName || !bytes.Equal(data, cookie) {
		t.Fatalf("cookieFor(0) = %q, %v", name, data)
	}

	if name, _ := cookieFor(raw, 7); name != "" {
		t.Fatalf("cookieFor(7) = %q, want none", name)
	}
}

func TestResolveX11Endpoint(t *testing.T) {
	t.Parallel()

	endpoint, err := resolveX11Endpoint(":3", "")
	if err != nil || endpoint.network != "unix" || endpoint.address != "/tmp/.X11-unix/X3" {
		t.Fatalf("resolveX11Endpoint = %+v, %v", endpoint, err)
	}

	if _, err := resolveX11Endpoint("remote:0", ""); err == nil {
		t.Fatal("remote display accepted")
	}

	authority := filepath.Join(t.TempDir(), "Xauthority")
	cookie := []byte{9, 9}
	raw := authRecord(
		x11FamilyLocal, []byte("h"), []byte("3"), []byte("MIT-MAGIC-COOKIE-1"), cookie,
	)

	if err := os.WriteFile(authority, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	endpoint, err = resolveX11Endpoint(":3", authority)
	if err != nil || !bytes.Equal(endpoint.authData, cookie) {
		t.Fatalf("resolveX11Endpoint with cookie = %+v, %v", endpoint, err)
	}
}

func TestPadded(t *testing.T) {
	t.Parallel()

	for size, want := range map[int]int{0: 0, 1: 4, 3: 4, 4: 4, 5: 8} {
		if got := len(padded(make([]byte, size))); got != want {
			t.Errorf("len(padded(%d bytes)) = %d, want %d", size, got, want)
		}
	}
}
