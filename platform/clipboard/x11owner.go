package clipboard

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// X11 protocol constants used by the selection owner. Requests are sent in
// little-endian byte order.
const (
	x11ProtocolMajor = 11

	x11OpCreateWindow           = 1
	x11OpChangeWindowAttributes = 2
	x11OpChangeProperty         = 18
	x11OpGetProperty            = 20
	x11OpInternAtom             = 16
	x11OpSetSelectionOwner      = 22
	x11OpGetSelectionOwner      = 23
	x11OpSendEvent              = 25

	x11EventError            = 0
	x11EventReply            = 1
	x11EventPropertyNotify   = 28
	x11EventSelectionClear   = 29
	x11EventSelectionRequest = 30
	x11EventSelectionNotify  = 31

	x11AtomATOM    = 4
	x11AtomINTEGER = 19
	x11AtomSTRING  = 31
	x11AtomWMName  = 39

	x11ClassInputOnly   = 2
	x11CWEventMask      = 0x800
	x11PropertyChange   = 0x400000
	x11PropertyDeleted  = 1
	x11PropModeReplace  = 0
	x11PropModeAppend   = 2
	x11PacketSize       = 32
	x11RequestOverhead  = 24
	x11IncrChunkMax     = 1 << 16
	x11MaxTransfers     = 32
	x11DialTimeout      = 5 * time.Second
	x11SetupTimeout     = 5 * time.Second
	x11AuthCookieName   = "MIT-MAGIC-COOKIE-1"
	x11FamilyLocal      = 256
	x11FamilyWild       = 65535
	x11UnixSocketFormat = "/tmp/.X11-unix/X%d"
)

// x11Endpoint says where and how to connect to an X server.
type x11Endpoint struct {
	network  string
	address  string
	authName string
	authData []byte
}

// resolveX11Endpoint turns a DISPLAY value and an Xauthority file path into
// a connection target. Only local displays are supported.
func resolveX11Endpoint(display, authority string) (x11Endpoint, error) {
	number, ok := parseX11Display(display)
	if !ok {
		return x11Endpoint{}, fmt.Errorf("clipboard: unsupported DISPLAY %q", display)
	}

	endpoint := x11Endpoint{
		network: "unix",
		address: fmt.Sprintf(x11UnixSocketFormat, number),
	}

	if authority == "" {
		return endpoint, nil
	}

	if raw, err := os.ReadFile(authority); err == nil {
		endpoint.authName, endpoint.authData = cookieFor(raw, number)
	}

	return endpoint, nil
}

// cookieFor picks the MIT-MAGIC-COOKIE-1 entry of an Xauthority file that
// authorizes display number n. It returns nothing when there is none.
func cookieFor(raw []byte, n int) (name string, data []byte) {
	for _, entry := range parseXauthority(raw) {
		if entry.name == x11AuthCookieName && entry.matches(n) {
			return entry.name, entry.data
		}
	}

	return "", nil
}

// parseX11Display extracts the display number of a local DISPLAY value such as
// ":0" or ":1.0". Remote displays and malformed values are rejected.
func parseX11Display(display string) (int, bool) {
	rest, ok := strings.CutPrefix(display, ":")
	if !ok {
		return 0, false
	}

	number, _, _ := strings.Cut(rest, ".")

	value, err := strconv.Atoi(number)
	if err != nil || value < 0 {
		return 0, false
	}

	return value, true
}

// xauthEntry is one record of an Xauthority file.
type xauthEntry struct {
	family  uint16
	address string
	number  string
	name    string
	data    []byte
}

// matches reports whether the entry authorizes display number n on this host.
func (e xauthEntry) matches(n int) bool {
	if e.number != "" && e.number != strconv.Itoa(n) {
		return false
	}

	return e.family == x11FamilyLocal || e.family == x11FamilyWild
}

// parseXauthority decodes an Xauthority file. A truncated or corrupt tail is
// ignored.
func parseXauthority(raw []byte) []xauthEntry {
	var entries []xauthEntry

	for len(raw) >= 2 {
		var entry xauthEntry
		var ok bool

		entry.family = binary.BigEndian.Uint16(raw)
		raw = raw[2:]

		var address, number, name []byte

		if address, raw, ok = readXauthString(raw); !ok {
			break
		}

		if number, raw, ok = readXauthString(raw); !ok {
			break
		}

		if name, raw, ok = readXauthString(raw); !ok {
			break
		}

		if entry.data, raw, ok = readXauthString(raw); !ok {
			break
		}

		entry.address = string(address)
		entry.number = string(number)
		entry.name = string(name)
		entries = append(entries, entry)
	}

	return entries
}

// readXauthString reads one length-prefixed field of an Xauthority record.
func readXauthString(raw []byte) (field, rest []byte, ok bool) {
	if len(raw) < 2 {
		return nil, nil, false
	}

	size := int(binary.BigEndian.Uint16(raw))
	raw = raw[2:]

	if len(raw) < size {
		return nil, nil, false
	}

	return raw[:size], raw[size:], true
}

// x11Packet is one 32-byte unit read from the server and, for replies, the
// extra data that follows it.
type x11Packet struct {
	head  [x11PacketSize]byte
	extra []byte
}

// code returns the packet kind: error, reply or event code.
func (p x11Packet) code() byte { return p.head[0] & 0x7f }

// u32 reads a little-endian word of the 32-byte head.
func (p x11Packet) u32(offset int) uint32 {
	return binary.LittleEndian.Uint32(p.head[offset:])
}

// x11Conn is a minimal X11 client connection.
type x11Conn struct {
	conn    net.Conn
	writeMu sync.Mutex
	pending []x11Packet

	idBase   uint32
	idShift  int
	nextID   uint32
	root     uint32
	maxBytes int
}

// dialX11 connects to the server and completes the setup handshake.
func dialX11(endpoint x11Endpoint) (*x11Conn, error) {
	raw, err := net.DialTimeout(endpoint.network, endpoint.address, x11DialTimeout)
	if err != nil {
		return nil, err
	}

	c := &x11Conn{conn: raw, nextID: 1}

	if err := raw.SetDeadline(time.Now().Add(x11SetupTimeout)); err != nil {
		_ = raw.Close()

		return nil, err
	}

	if err := c.handshake(endpoint); err != nil {
		_ = raw.Close()

		return nil, err
	}

	if err := raw.SetDeadline(time.Time{}); err != nil {
		_ = raw.Close()

		return nil, err
	}

	return c, nil
}

// handshake sends the setup request and reads the server answer.
func (c *x11Conn) handshake(endpoint x11Endpoint) error {
	name := []byte(endpoint.authName)

	var request bytes.Buffer

	request.Write([]byte{'l', 0})
	_ = binary.Write(&request, binary.LittleEndian, uint16(x11ProtocolMajor))
	_ = binary.Write(&request, binary.LittleEndian, uint16(0))
	_ = binary.Write(&request, binary.LittleEndian, uint16(len(name)))
	_ = binary.Write(&request, binary.LittleEndian, uint16(len(endpoint.authData)))
	request.Write([]byte{0, 0})
	request.Write(padded(name))
	request.Write(padded(endpoint.authData))

	if _, err := c.conn.Write(request.Bytes()); err != nil {
		return err
	}

	var head [8]byte
	if _, err := io.ReadFull(c.conn, head[:]); err != nil {
		return err
	}

	body := make([]byte, int(binary.LittleEndian.Uint16(head[6:]))*4)
	if _, err := io.ReadFull(c.conn, body); err != nil {
		return err
	}

	if head[0] != 1 {
		reason := body[:min(int(head[1]), len(body))]

		return fmt.Errorf("clipboard: X11 setup refused: %s", reason)
	}

	return c.parseSetup(body)
}

// parseSetup reads the resource id range, request limit and root window out
// of the setup reply body.
func (c *x11Conn) parseSetup(body []byte) error {
	const (
		fixedSize    = 32
		formatSize   = 8
		minRootBytes = 4
	)

	if len(body) < fixedSize {
		return errors.New("clipboard: short X11 setup reply")
	}

	c.idBase = binary.LittleEndian.Uint32(body[4:])
	mask := binary.LittleEndian.Uint32(body[8:])
	vendor := int(binary.LittleEndian.Uint16(body[16:]))
	maxWords := int(binary.LittleEndian.Uint16(body[18:]))
	formats := int(body[21])

	if mask == 0 {
		return errors.New("clipboard: empty X11 resource id mask")
	}

	c.idShift = bits.TrailingZeros32(mask)
	c.maxBytes = maxWords * 4

	rootAt := fixedSize + len(padded(make([]byte, vendor))) + formats*formatSize
	if len(body) < rootAt+minRootBytes {
		return errors.New("clipboard: X11 setup reply has no screen")
	}

	c.root = binary.LittleEndian.Uint32(body[rootAt:])

	return nil
}

// newID allocates a resource id.
func (c *x11Conn) newID() uint32 {
	id := c.idBase | c.nextID<<c.idShift
	c.nextID++

	return id
}

// send writes a request.
func (c *x11Conn) send(request []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	_, err := c.conn.Write(request)

	return err
}

// readPacket reads the next error, reply or event from the server.
func (c *x11Conn) readPacket() (x11Packet, error) {
	var packet x11Packet

	if _, err := io.ReadFull(c.conn, packet.head[:]); err != nil {
		return packet, err
	}

	if packet.code() != x11EventReply {
		return packet, nil
	}

	extra := int(packet.u32(4)) * 4
	if extra == 0 {
		return packet, nil
	}

	packet.extra = make([]byte, extra)
	_, err := io.ReadFull(c.conn, packet.extra)

	return packet, err
}

// nextPacket returns the next event, using events set aside by readReply
// first.
func (c *x11Conn) nextPacket() (x11Packet, error) {
	if len(c.pending) > 0 {
		packet := c.pending[0]
		c.pending = c.pending[1:]

		return packet, nil
	}

	return c.readPacket()
}

// readReply waits for a reply and keeps events that arrive first.
func (c *x11Conn) readReply() (x11Packet, error) {
	for {
		packet, err := c.readPacket()
		if err != nil {
			return packet, err
		}

		switch packet.code() {
		case x11EventReply:
			return packet, nil
		case x11EventError:
			return packet, fmt.Errorf("clipboard: X11 error %d", packet.head[1])
		default:
			c.pending = append(c.pending, packet)
		}
	}
}

// internAtoms resolves atom names in one round trip.
func (c *x11Conn) internAtoms(names []string) (map[string]uint32, error) {
	var request bytes.Buffer

	for _, name := range names {
		size := len(name)
		request.Write([]byte{x11OpInternAtom, 0})
		_ = binary.Write(&request, binary.LittleEndian, uint16(2+len(padded([]byte(name)))/4))
		_ = binary.Write(&request, binary.LittleEndian, uint16(size))
		request.Write([]byte{0, 0})
		request.Write(padded([]byte(name)))
	}

	if err := c.send(request.Bytes()); err != nil {
		return nil, err
	}

	atoms := make(map[string]uint32, len(names))

	for _, name := range names {
		reply, err := c.readReply()
		if err != nil {
			return nil, err
		}

		atoms[name] = reply.u32(8)
	}

	return atoms, nil
}

// createWindow creates an input-only window that listens for property
// changes, which is how the owner learns the server time.
func (c *x11Conn) createWindow() (uint32, error) {
	window := c.newID()

	request := make([]byte, 36)
	request[0] = x11OpCreateWindow
	binary.LittleEndian.PutUint16(request[2:], uint16(len(request)/4))
	binary.LittleEndian.PutUint32(request[4:], window)
	binary.LittleEndian.PutUint32(request[8:], c.root)
	binary.LittleEndian.PutUint16(request[16:], 1)
	binary.LittleEndian.PutUint16(request[18:], 1)
	binary.LittleEndian.PutUint16(request[22:], x11ClassInputOnly)
	binary.LittleEndian.PutUint32(request[28:], x11CWEventMask)
	binary.LittleEndian.PutUint32(request[32:], x11PropertyChange)

	return window, c.send(request)
}

// selectProperty starts or stops property change notifications on a window
// that another client owns.
func (c *x11Conn) selectProperty(window uint32, listen bool) error {
	request := make([]byte, 16)
	request[0] = x11OpChangeWindowAttributes
	binary.LittleEndian.PutUint16(request[2:], uint16(len(request)/4))
	binary.LittleEndian.PutUint32(request[4:], window)
	binary.LittleEndian.PutUint32(request[8:], x11CWEventMask)

	if listen {
		binary.LittleEndian.PutUint32(request[12:], x11PropertyChange)
	}

	return c.send(request)
}

// changeProperty sets a property. units counts items of the given format.
func (c *x11Conn) changeProperty(
	mode byte,
	window, property, kind uint32,
	format byte,
	units uint32,
	data []byte,
) error {
	body := padded(data)

	request := make([]byte, x11RequestOverhead, x11RequestOverhead+len(body))
	request[0] = x11OpChangeProperty
	request[1] = mode
	binary.LittleEndian.PutUint16(request[2:], uint16((x11RequestOverhead+len(body))/4))
	binary.LittleEndian.PutUint32(request[4:], window)
	binary.LittleEndian.PutUint32(request[8:], property)
	binary.LittleEndian.PutUint32(request[12:], kind)
	request[16] = format
	binary.LittleEndian.PutUint32(request[20:], units)

	return c.send(append(request, body...))
}

// getProperty reads a whole property of a foreign window.
func (c *x11Conn) getProperty(window, property uint32) (format byte, data []byte, err error) {
	const maxWords = 1 << 16

	request := make([]byte, 24)
	request[0] = x11OpGetProperty
	binary.LittleEndian.PutUint16(request[2:], uint16(len(request)/4))
	binary.LittleEndian.PutUint32(request[4:], window)
	binary.LittleEndian.PutUint32(request[8:], property)
	binary.LittleEndian.PutUint32(request[20:], maxWords)

	if err := c.send(request); err != nil {
		return 0, nil, err
	}

	reply, err := c.readReply()
	if err != nil {
		return 0, nil, err
	}

	format = reply.head[1]
	size := int(reply.u32(16)) * int(format) / 8

	return format, reply.extra[:min(size, len(reply.extra))], nil
}

// setSelectionOwner claims or releases a selection.
func (c *x11Conn) setSelectionOwner(owner, selection, stamp uint32) error {
	request := make([]byte, 16)
	request[0] = x11OpSetSelectionOwner
	binary.LittleEndian.PutUint16(request[2:], uint16(len(request)/4))
	binary.LittleEndian.PutUint32(request[4:], owner)
	binary.LittleEndian.PutUint32(request[8:], selection)
	binary.LittleEndian.PutUint32(request[12:], stamp)

	return c.send(request)
}

// selectionOwner asks which window owns a selection.
func (c *x11Conn) selectionOwner(selection uint32) (uint32, error) {
	request := make([]byte, 8)
	request[0] = x11OpGetSelectionOwner
	binary.LittleEndian.PutUint16(request[2:], uint16(len(request)/4))
	binary.LittleEndian.PutUint32(request[4:], selection)

	if err := c.send(request); err != nil {
		return 0, err
	}

	reply, err := c.readReply()
	if err != nil {
		return 0, err
	}

	return reply.u32(8), nil
}

// serverTime provokes a property notification on window and returns its
// timestamp.
func (c *x11Conn) serverTime(window uint32) (uint32, error) {
	err := c.changeProperty(x11PropModeAppend, window, x11AtomWMName, x11AtomSTRING, 8, 0, nil)
	if err != nil {
		return 0, err
	}

	for {
		packet, err := c.readPacket()
		if err != nil {
			return 0, err
		}

		if packet.code() == x11EventPropertyNotify && packet.u32(4) == window {
			return packet.u32(12), nil
		}

		if packet.code() == x11EventError {
			return 0, fmt.Errorf("clipboard: X11 error %d", packet.head[1])
		}
	}
}

// notifyRequestor tells a requestor that its conversion finished. A zero
// property means the conversion was refused.
func (c *x11Conn) notifyRequestor(req x11SelectionRequest, property uint32) error {
	request := make([]byte, 12+x11PacketSize)
	request[0] = x11OpSendEvent
	binary.LittleEndian.PutUint16(request[2:], uint16(len(request)/4))
	binary.LittleEndian.PutUint32(request[4:], req.requestor)

	event := request[12:]
	event[0] = x11EventSelectionNotify
	binary.LittleEndian.PutUint32(event[4:], req.stamp)
	binary.LittleEndian.PutUint32(event[8:], req.requestor)
	binary.LittleEndian.PutUint32(event[12:], req.selection)
	binary.LittleEndian.PutUint32(event[16:], req.target)
	binary.LittleEndian.PutUint32(event[20:], property)

	return c.send(request)
}

// padded returns data rounded up to a multiple of four bytes.
func padded(data []byte) []byte {
	if len(data)%4 == 0 {
		return data
	}

	out := make([]byte, len(data)+4-len(data)%4)
	copy(out, data)

	return out
}

// x11SelectionRequest is a SelectionRequest event.
type x11SelectionRequest struct {
	stamp     uint32
	requestor uint32
	selection uint32
	target    uint32
	property  uint32
}

// parseSelectionRequest decodes a SelectionRequest event.
func parseSelectionRequest(packet x11Packet) x11SelectionRequest {
	return x11SelectionRequest{
		stamp:     packet.u32(4),
		requestor: packet.u32(12),
		selection: packet.u32(16),
		target:    packet.u32(20),
		property:  packet.u32(24),
	}
}

// x11Atoms holds the atoms the owner uses besides the content targets.
type x11Atoms struct {
	clipboard uint32
	targets   uint32
	timestamp uint32
	multiple  uint32
	incr      uint32
	atomPair  uint32
}

// incrTransfer is an INCR transfer in progress.
type incrTransfer struct {
	window   uint32
	property uint32
	kind     uint32
	data     []byte
}

// incrKey identifies an INCR transfer by requestor window and property.
type incrKey struct {
	window   uint32
	property uint32
}

// x11Owner owns the CLIPBOARD selection on an X server and serves one item in
// every target it holds, until it is closed or another client takes over.
type x11Owner struct {
	conn  *x11Conn
	atoms x11Atoms

	window uint32
	stamp  uint32

	item     selectionItem
	byAtom   map[uint32]string
	byTarget map[string]uint32

	transfers map[incrKey]*incrTransfer
	order     []incrKey

	closeOnce sync.Once
	done      chan struct{}
}

// startX11Owner connects to the server, claims CLIPBOARD and serves item in
// the background.
func startX11Owner(endpoint x11Endpoint, item selectionItem) (*x11Owner, error) {
	conn, err := dialX11(endpoint)
	if err != nil {
		return nil, err
	}

	owner := &x11Owner{
		conn:      conn,
		item:      item,
		transfers: make(map[incrKey]*incrTransfer),
		done:      make(chan struct{}),
	}

	if err := owner.claim(); err != nil {
		_ = conn.conn.Close()

		return nil, err
	}

	go owner.loop()

	return owner, nil
}

// claim interns atoms, creates the window and takes the selection.
func (o *x11Owner) claim() error {
	names := append([]string{"CLIPBOARD", "TARGETS", "TIMESTAMP", "MULTIPLE", "INCR", "ATOM_PAIR"},
		o.item.targets...)

	atoms, err := o.conn.internAtoms(names)
	if err != nil {
		return err
	}

	o.atoms = x11Atoms{
		clipboard: atoms["CLIPBOARD"],
		targets:   atoms["TARGETS"],
		timestamp: atoms["TIMESTAMP"],
		multiple:  atoms["MULTIPLE"],
		incr:      atoms["INCR"],
		atomPair:  atoms["ATOM_PAIR"],
	}

	o.byAtom = make(map[uint32]string, len(o.item.targets))
	o.byTarget = make(map[string]uint32, len(o.item.targets))

	for _, target := range o.item.targets {
		o.byAtom[atoms[target]] = target
		o.byTarget[target] = atoms[target]
	}

	if o.window, err = o.conn.createWindow(); err != nil {
		return err
	}

	if o.stamp, err = o.conn.serverTime(o.window); err != nil {
		return err
	}

	if err := o.conn.setSelectionOwner(o.window, o.atoms.clipboard, o.stamp); err != nil {
		return err
	}

	owner, err := o.conn.selectionOwner(o.atoms.clipboard)
	if err != nil {
		return err
	}

	if owner != o.window {
		return errors.New("clipboard: X server refused CLIPBOARD ownership")
	}

	return nil
}

// Done is closed once the owner stopped serving.
func (o *x11Owner) Done() <-chan struct{} { return o.done }

// Close releases the selection and stops serving. It is safe to call more
// than once and from any goroutine.
func (o *x11Owner) Close() error {
	o.closeOnce.Do(func() {
		_ = o.conn.setSelectionOwner(0, o.atoms.clipboard, o.stamp)
		_ = o.conn.conn.Close()
	})

	<-o.done

	return nil
}

// loop serves requests until the connection ends or the selection is lost.
func (o *x11Owner) loop() {
	defer close(o.done)
	defer o.closeOnce.Do(func() { _ = o.conn.conn.Close() })

	for {
		packet, err := o.conn.nextPacket()
		if err != nil {
			return
		}

		if !o.handle(packet) {
			return
		}
	}
}

// handle processes one event. It reports false when the owner must stop.
func (o *x11Owner) handle(packet x11Packet) bool {
	switch packet.code() {
	case x11EventSelectionClear:
		return false
	case x11EventSelectionRequest:
		o.serveRequest(parseSelectionRequest(packet))
	case x11EventPropertyNotify:
		o.continueTransfer(packet)
	}

	return true
}

// serveRequest answers one SelectionRequest.
func (o *x11Owner) serveRequest(req x11SelectionRequest) {
	property := uint32(0)

	if req.selection == o.atoms.clipboard {
		property = o.convert(req)
	}

	_ = o.conn.notifyRequestor(req, property)
}

// convert writes the converted selection to the requestor and returns the
// property that holds it, or zero when the target cannot be served.
func (o *x11Owner) convert(req x11SelectionRequest) uint32 {
	if req.property == 0 {
		req.property = req.target
	}

	if req.target == o.atoms.multiple {
		return o.convertMultiple(req)
	}

	if !o.convertOne(req.requestor, req.target, req.property, true) {
		return 0
	}

	return req.property
}

// convertOne writes one target to a property of the requestor.
func (o *x11Owner) convertOne(requestor, target, property uint32, allowIncr bool) bool {
	switch target {
	case o.atoms.targets:
		return o.writeTargets(requestor, property)
	case o.atoms.timestamp:
		return o.writeTimestamp(requestor, property)
	}

	name, ok := o.byAtom[target]
	if !ok {
		return false
	}

	data, ok := o.item.lookup(name)
	if !ok {
		return false
	}

	return o.writeData(requestor, target, property, data, allowIncr)
}

// writeTargets answers a TARGETS request.
func (o *x11Owner) writeTargets(requestor, property uint32) bool {
	atoms := []uint32{o.atoms.targets, o.atoms.timestamp, o.atoms.multiple}
	for _, target := range o.item.targets {
		atoms = append(atoms, o.byTarget[target])
	}

	data := make([]byte, 0, len(atoms)*4)
	for _, atom := range atoms {
		data = binary.LittleEndian.AppendUint32(data, atom)
	}

	return o.conn.changeProperty(
		x11PropModeReplace, requestor, property, x11AtomATOM, 32, uint32(len(atoms)), data,
	) == nil
}

// writeTimestamp answers a TIMESTAMP request.
func (o *x11Owner) writeTimestamp(requestor, property uint32) bool {
	data := binary.LittleEndian.AppendUint32(nil, o.stamp)

	return o.conn.changeProperty(
		x11PropModeReplace, requestor, property, x11AtomINTEGER, 32, 1, data,
	) == nil
}

// writeData stores payload bytes in the requestor property, switching to INCR
// when the payload does not fit in one request.
func (o *x11Owner) writeData(
	requestor, kind, property uint32,
	data []byte,
	allowIncr bool,
) bool {
	if len(data)+x11RequestOverhead <= o.conn.maxBytes {
		return o.conn.changeProperty(
			x11PropModeReplace, requestor, property, kind, 8, uint32(len(data)), data,
		) == nil
	}

	if !allowIncr {
		return false
	}

	return o.startTransfer(requestor, kind, property, data)
}

// startTransfer begins an INCR transfer: it announces the size, then sends a
// chunk each time the requestor deletes the property.
func (o *x11Owner) startTransfer(requestor, kind, property uint32, data []byte) bool {
	if err := o.conn.selectProperty(requestor, true); err != nil {
		return false
	}

	size := binary.LittleEndian.AppendUint32(nil, uint32(len(data)))

	err := o.conn.changeProperty(
		x11PropModeReplace, requestor, property, o.atoms.incr, 32, 1, size,
	)
	if err != nil {
		return false
	}

	key := incrKey{window: requestor, property: property}
	if _, exists := o.transfers[key]; !exists {
		o.order = append(o.order, key)
	}

	o.transfers[key] = &incrTransfer{window: requestor, property: property, kind: kind, data: data}
	o.trimTransfers()

	return true
}

// trimTransfers drops the oldest transfers beyond the cap so abandoned ones
// cannot pile up.
func (o *x11Owner) trimTransfers() {
	for len(o.order) > x11MaxTransfers {
		oldest := o.order[0]
		o.order = o.order[1:]

		if transfer, ok := o.transfers[oldest]; ok {
			delete(o.transfers, oldest)
			_ = o.conn.selectProperty(transfer.window, false)
		}
	}
}

// continueTransfer sends the next INCR chunk once the requestor consumed the
// previous one.
func (o *x11Owner) continueTransfer(packet x11Packet) {
	if packet.head[16] != x11PropertyDeleted {
		return
	}

	key := incrKey{window: packet.u32(4), property: packet.u32(8)}

	transfer, ok := o.transfers[key]
	if !ok {
		return
	}

	limit := min(x11IncrChunkMax, o.conn.maxBytes-x11RequestOverhead)
	chunk := transfer.data[:min(len(transfer.data), limit)]
	transfer.data = transfer.data[len(chunk):]

	err := o.conn.changeProperty(
		x11PropModeReplace, transfer.window, transfer.property,
		transfer.kind, 8, uint32(len(chunk)), chunk,
	)
	if err == nil && len(chunk) > 0 {
		return
	}

	delete(o.transfers, key)
	o.order = removeKey(o.order, key)
	_ = o.conn.selectProperty(transfer.window, false)
}

// removeKey returns keys without key.
func removeKey(keys []incrKey, key incrKey) []incrKey {
	out := keys[:0]

	for _, existing := range keys {
		if existing != key {
			out = append(out, existing)
		}
	}

	return out
}

// convertMultiple answers a MULTIPLE request. The property lists
// (target, property) pairs; pairs that cannot be served get a zero property.
func (o *x11Owner) convertMultiple(req x11SelectionRequest) uint32 {
	format, raw, err := o.conn.getProperty(req.requestor, req.property)
	if err != nil || format != 32 || len(raw)%8 != 0 {
		return 0
	}

	for offset := 0; offset+8 <= len(raw); offset += 8 {
		target := binary.LittleEndian.Uint32(raw[offset:])
		property := binary.LittleEndian.Uint32(raw[offset+4:])

		if !o.convertOne(req.requestor, target, property, false) {
			binary.LittleEndian.PutUint32(raw[offset+4:], 0)
		}
	}

	err = o.conn.changeProperty(
		x11PropModeReplace, req.requestor, req.property, o.atoms.atomPair,
		32, uint32(len(raw)/4), raw,
	)
	if err != nil {
		return 0
	}

	return req.property
}
