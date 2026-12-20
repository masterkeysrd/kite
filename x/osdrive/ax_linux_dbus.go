package osdrive

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// A minimal synchronous D-Bus client for the AT-SPI2 accessibility bus. It
// carries no Linux imports so every platform exercises the wire format in
// tests. It sends little-endian messages, accepts both byte orders, and
// supports only the SASL EXTERNAL mechanism over Unix sockets.

const (
	dbusLittleEndian = 'l'
	dbusBigEndian    = 'B'
	dbusProtocol     = 1
	dbusFixedHeader  = 16 // Endianness, type, flags, version, lengths and serial.
	dbusBodyAlign    = 8  // The body starts on an 8-byte boundary.
	dbusMaxMessage   = 1 << 26
	dbusMaxNesting   = 16 // Container depth the D-Bus specification allows is 64.
	dbusNoFlags      = 0

	dbusDaemonName = "org.freedesktop.DBus"
	dbusDaemonPath = "/org/freedesktop/DBus"
	dbusProperties = "org.freedesktop.DBus.Properties"
)

// Message types from the D-Bus specification.
const (
	dbusMethodCall   byte = 1
	dbusMethodReturn byte = 2
	dbusErrorReply   byte = 3
)

// Header field codes from the D-Bus specification.
const (
	dbusFieldPath        byte = 1
	dbusFieldInterface   byte = 2
	dbusFieldMember      byte = 3
	dbusFieldErrorName   byte = 4
	dbusFieldReplySerial byte = 5
	dbusFieldDestination byte = 6
	dbusFieldSender      byte = 7
	dbusFieldSignature   byte = 8
)

var (
	errDBusSignature = errors.New("osdrive: malformed D-Bus signature")
	errDBusMessage   = errors.New("osdrive: malformed D-Bus message")
	errDBusAuth      = errors.New("osdrive: D-Bus authentication rejected")
)

// dbusMessage is one decoded or outgoing message.
type dbusMessage struct {
	kind        byte
	flags       byte
	serial      uint32
	replySerial uint32
	path        string
	iface       string
	member      string
	errorName   string
	dest        string
	sender      string
	sig         string
	body        []byte
	order       binary.ByteOrder
}

// dbusMethod names one method call and its encoded arguments.
type dbusMethod struct {
	dest   string
	path   string
	iface  string
	member string
	sig    string
	body   []byte
}

// dbusError is an error reply from the remote peer.
type dbusError struct {
	name    string
	message string
}

func (e *dbusError) Error() string {
	return "osdrive: D-Bus error " + e.name + ": " + e.message
}

// dbusConn is a synchronous connection. Calls are never pipelined, so replies
// are matched by serial and unrelated traffic is skipped.
type dbusConn struct {
	nc      net.Conn
	br      *bufio.Reader
	serial  uint32
	timeout time.Duration
	limit   time.Time // Zero means no overall deadline.
	failure error
}

// dbusEncoder appends little-endian values with D-Bus alignment.
type dbusEncoder struct {
	buf []byte
}

func (e *dbusEncoder) align(n int) {
	for len(e.buf)%n != 0 {
		e.buf = append(e.buf, 0)
	}
}

func (e *dbusEncoder) putByte(v byte) { e.buf = append(e.buf, v) }

func (e *dbusEncoder) putUint32(v uint32) {
	e.align(4)
	e.buf = binary.LittleEndian.AppendUint32(e.buf, v)
}

func (e *dbusEncoder) putInt32(v int32) { e.putUint32(uint32(v)) }

func (e *dbusEncoder) putString(s string) {
	e.putUint32(uint32(len(s)))
	e.buf = append(e.buf, s...)
	e.putByte(0)
}

func (e *dbusEncoder) putSignature(s string) {
	e.putByte(byte(len(s)))
	e.buf = append(e.buf, s...)
	e.putByte(0)
}

// textField appends one header field holding a string-like value.
func (e *dbusEncoder) textField(code byte, sig, value string) {
	if value == "" {
		return
	}
	e.align(8)
	e.putByte(code)
	e.putSignature(sig)
	if sig == "g" {
		e.putSignature(value)

		return
	}
	e.putString(value)
}

func (e *dbusEncoder) numberField(code byte, value uint32) {
	if value == 0 {
		return
	}
	e.align(8)
	e.putByte(code)
	e.putSignature("u")
	e.putUint32(value)
}

// marshal encodes the message in little-endian wire format.
func (m dbusMessage) marshal() []byte {
	e := &dbusEncoder{}
	e.putByte(dbusLittleEndian)
	e.putByte(m.kind)
	e.putByte(m.flags)
	e.putByte(dbusProtocol)
	e.putUint32(uint32(len(m.body)))
	e.putUint32(m.serial)

	e.putUint32(0)
	lengthAt := len(e.buf) - 4
	e.align(8)
	start := len(e.buf)
	e.textField(dbusFieldPath, "o", m.path)
	e.textField(dbusFieldInterface, "s", m.iface)
	e.textField(dbusFieldMember, "s", m.member)
	e.textField(dbusFieldErrorName, "s", m.errorName)
	e.numberField(dbusFieldReplySerial, m.replySerial)
	e.textField(dbusFieldDestination, "s", m.dest)
	e.textField(dbusFieldSignature, "g", m.sig)
	binary.LittleEndian.PutUint32(e.buf[lengthAt:], uint32(len(e.buf)-start))
	e.align(dbusBodyAlign)

	return append(e.buf, m.body...)
}

// readDBusMessage reads and decodes exactly one message.
func readDBusMessage(r io.Reader) (dbusMessage, error) {
	var fixed [dbusFixedHeader]byte
	if _, err := io.ReadFull(r, fixed[:]); err != nil {
		return dbusMessage{}, err
	}
	order, err := dbusOrder(fixed[0])
	if err != nil {
		return dbusMessage{}, err
	}
	if fixed[3] != dbusProtocol {
		return dbusMessage{}, fmt.Errorf("%w: protocol %d", errDBusMessage, fixed[3])
	}

	bodyLen := uint64(order.Uint32(fixed[4:]))
	fieldsLen := uint64(order.Uint32(fixed[12:]))
	headerLen := dbusFixedHeader + fieldsLen
	padded := (headerLen + dbusBodyAlign - 1) &^ (dbusBodyAlign - 1)
	if padded+bodyLen > dbusMaxMessage {
		return dbusMessage{}, fmt.Errorf("%w: %d bytes", errDBusMessage, padded+bodyLen)
	}

	header := make([]byte, padded)
	copy(header, fixed[:])
	if _, err := io.ReadFull(r, header[dbusFixedHeader:]); err != nil {
		return dbusMessage{}, err
	}
	body := make([]byte, bodyLen)
	if _, err := io.ReadFull(r, body); err != nil {
		return dbusMessage{}, err
	}

	msg := dbusMessage{
		kind:   fixed[1],
		flags:  fixed[2],
		serial: order.Uint32(fixed[8:]),
		body:   body,
		order:  order,
	}
	if err := msg.parseFields(header[:headerLen], order); err != nil {
		return dbusMessage{}, err
	}

	return msg, nil
}

func dbusOrder(marker byte) (binary.ByteOrder, error) {
	switch marker {
	case dbusLittleEndian:
		return binary.LittleEndian, nil
	case dbusBigEndian:
		return binary.BigEndian, nil
	}

	return nil, fmt.Errorf("%w: byte order %q", errDBusMessage, marker)
}

// parseFields decodes the header field array that follows the fixed header.
func (m *dbusMessage) parseFields(header []byte, order binary.ByteOrder) error {
	d := &dbusDecoder{data: header, pos: dbusFixedHeader, order: order}
	for d.pos < len(header) {
		if err := d.align(8); err != nil {
			return err
		}
		code, err := d.readByte()
		if err != nil {
			return err
		}
		sig, err := d.readSignature()
		if err != nil {
			return err
		}
		value, err := d.value(sig, 0)
		if err != nil {
			return err
		}
		m.setField(code, value)
	}

	return nil
}

func (m *dbusMessage) setField(code byte, value any) {
	text, _ := value.(string)
	switch code {
	case dbusFieldPath:
		m.path = text
	case dbusFieldInterface:
		m.iface = text
	case dbusFieldMember:
		m.member = text
	case dbusFieldErrorName:
		m.errorName = text
	case dbusFieldDestination:
		m.dest = text
	case dbusFieldSender:
		m.sender = text
	case dbusFieldSignature:
		m.sig = text
	case dbusFieldReplySerial:
		m.replySerial, _ = value.(uint32)
	}
}

// values decodes the message body according to its signature.
func (m dbusMessage) values() ([]any, error) {
	order := m.order
	if order == nil {
		order = binary.LittleEndian
	}
	d := &dbusDecoder{data: m.body, order: order}

	return d.sequence(m.sig, 0)
}

// dbusDecoder reads aligned values; alignment is relative to data[0].
type dbusDecoder struct {
	data  []byte
	pos   int
	order binary.ByteOrder
}

func (d *dbusDecoder) align(n int) error {
	for d.pos%n != 0 {
		if d.pos >= len(d.data) {
			return io.ErrUnexpectedEOF
		}
		d.pos++
	}

	return nil
}

func (d *dbusDecoder) take(size, alignment int) ([]byte, error) {
	if err := d.align(alignment); err != nil {
		return nil, err
	}
	if size < 0 || size > len(d.data)-d.pos {
		return nil, io.ErrUnexpectedEOF
	}
	out := d.data[d.pos : d.pos+size]
	d.pos += size

	return out, nil
}

func (d *dbusDecoder) readByte() (byte, error) {
	b, err := d.take(1, 1)
	if err != nil {
		return 0, err
	}

	return b[0], nil
}

func (d *dbusDecoder) readUint32() (uint32, error) {
	b, err := d.take(4, 4)
	if err != nil {
		return 0, err
	}

	return d.order.Uint32(b), nil
}

func (d *dbusDecoder) readString() (string, error) {
	size, err := d.readUint32()
	if err != nil {
		return "", err
	}
	if size > dbusMaxMessage {
		return "", io.ErrUnexpectedEOF
	}
	text, err := d.take(int(size), 1)
	if err != nil {
		return "", err
	}
	end, err := d.readByte()
	if err != nil {
		return "", err
	}
	if end != 0 {
		return "", fmt.Errorf("%w: unterminated string", errDBusMessage)
	}

	return string(text), nil
}

func (d *dbusDecoder) readSignature() (string, error) {
	size, err := d.readByte()
	if err != nil {
		return "", err
	}
	text, err := d.take(int(size), 1)
	if err != nil {
		return "", err
	}
	end, err := d.readByte()
	if err != nil {
		return "", err
	}
	if end != 0 {
		return "", fmt.Errorf("%w: unterminated signature", errDBusMessage)
	}

	return string(text), nil
}

// sequence decodes consecutive complete types.
func (d *dbusDecoder) sequence(sig string, depth int) ([]any, error) {
	var out []any
	for sig != "" {
		size, err := dbusTypeLen(sig, depth)
		if err != nil {
			return nil, err
		}
		item, err := d.value(sig[:size], depth)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
		sig = sig[size:]
	}

	return out, nil
}

// value decodes one complete type. Variants unwrap to their contents, arrays
// of bytes become []byte, and other arrays, structs and dict entries become
// []any.
func (d *dbusDecoder) value(sig string, depth int) (any, error) {
	if depth > dbusMaxNesting || sig == "" {
		return nil, errDBusSignature
	}

	switch sig[0] {
	case 'y':
		return d.readByte()
	case 'b':
		v, err := d.readUint32()

		return v != 0, err
	case 'n', 'q', 'i', 'u', 'x', 't', 'd':
		return d.number(sig[0])
	case 's', 'o':
		return d.readString()
	case 'g':
		return d.readSignature()
	case 'v':
		inner, err := d.readSignature()
		if err != nil {
			return nil, err
		}

		return d.value(inner, depth+1)
	case 'a':
		return d.array(sig[1:], depth)
	case '(', '{':
		if err := d.align(8); err != nil {
			return nil, err
		}

		return d.sequence(sig[1:len(sig)-1], depth+1)
	}

	return nil, errDBusSignature
}

func (d *dbusDecoder) number(kind byte) (any, error) {
	size := dbusAlign(kind)
	b, err := d.take(size, size)
	if err != nil {
		return nil, err
	}

	switch kind {
	case 'n':
		return int16(d.order.Uint16(b)), nil
	case 'q':
		return d.order.Uint16(b), nil
	case 'i':
		return int32(d.order.Uint32(b)), nil
	case 'u':
		return d.order.Uint32(b), nil
	case 'x':
		return int64(d.order.Uint64(b)), nil
	case 't':
		return d.order.Uint64(b), nil
	}

	return math.Float64frombits(d.order.Uint64(b)), nil
}

func (d *dbusDecoder) array(element string, depth int) (any, error) {
	size, err := d.readUint32()
	if err != nil {
		return nil, err
	}
	length, err := dbusTypeLen(element, depth+1)
	if err != nil || length != len(element) {
		return nil, errDBusSignature
	}
	if err := d.align(dbusAlign(element[0])); err != nil {
		return nil, err
	}
	if uint64(size) > uint64(len(d.data)-d.pos) {
		return nil, io.ErrUnexpectedEOF
	}
	if element == "y" {
		raw, err := d.take(int(size), 1)

		return append([]byte(nil), raw...), err
	}

	end := d.pos + int(size)
	items := []any{}
	for d.pos < end {
		item, err := d.value(element, depth+1)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if d.pos != end {
		return nil, fmt.Errorf("%w: array overrun", errDBusMessage)
	}

	return items, nil
}

// dbusAlign returns the wire alignment of a type code.
func dbusAlign(code byte) int {
	switch code {
	case 'n', 'q':
		return 2
	case 'b', 'i', 'u', 's', 'o', 'a':
		return 4
	case 'x', 't', 'd', '(', '{':
		return 8
	}

	return 1
}

// dbusTypeLen returns the length of the first complete type in sig.
func dbusTypeLen(sig string, depth int) (int, error) {
	if sig == "" || depth > dbusMaxNesting {
		return 0, errDBusSignature
	}

	switch sig[0] {
	case 'y', 'b', 'n', 'q', 'i', 'u', 'x', 't', 'd', 's', 'o', 'g', 'v':
		return 1, nil
	case 'a':
		size, err := dbusTypeLen(sig[1:], depth+1)
		if err != nil {
			return 0, err
		}

		return size + 1, nil
	case '(':
		return dbusContainerLen(sig, ')', depth)
	case '{':
		return dbusContainerLen(sig, '}', depth)
	}

	return 0, errDBusSignature
}

// dbusContainerLen measures a struct or dict entry through its closing byte.
func dbusContainerLen(sig string, closer byte, depth int) (int, error) {
	pos := 1
	for pos < len(sig) && sig[pos] != closer {
		size, err := dbusTypeLen(sig[pos:], depth+1)
		if err != nil {
			return 0, err
		}
		pos += size
	}
	if pos >= len(sig) || pos == 1 {
		return 0, errDBusSignature
	}

	return pos + 1, nil
}

// dialDBus connects to the first reachable Unix address, authenticates as the
// given uid and completes the Hello handshake.
func dialDBus(address string, uid int, timeout time.Duration) (*dbusConn, error) {
	var failures []error
	for _, socket := range dbusSocketAddresses(address) {
		nc, err := net.DialTimeout("unix", socket, timeout)
		if err != nil {
			failures = append(failures, err)

			continue
		}
		conn, err := newDBusConn(nc, uid, timeout)
		if err == nil {
			return conn, nil
		}
		failures = append(failures, err)
	}
	if len(failures) == 0 {
		return nil, fmt.Errorf("osdrive: no usable D-Bus address in %q", address)
	}

	return nil, errors.Join(failures...)
}

// dbusSocketAddresses extracts Go network addresses from a D-Bus address
// string; abstract sockets use Go's leading "@" form.
func dbusSocketAddresses(address string) []string {
	var out []string
	for entry := range strings.SplitSeq(address, ";") {
		transport, options, ok := strings.Cut(entry, ":")
		if !ok || transport != "unix" {
			continue
		}
		for option := range strings.SplitSeq(options, ",") {
			key, raw, _ := strings.Cut(option, "=")
			value, err := url.PathUnescape(raw)
			if err != nil || value == "" {
				continue
			}
			switch key {
			case "path":
				out = append(out, value)
			case "abstract":
				out = append(out, "@"+value)
			}
		}
	}

	return out
}

// newDBusConn authenticates over nc with SASL EXTERNAL and sends Hello. It
// closes nc on failure.
func newDBusConn(nc net.Conn, uid int, timeout time.Duration) (*dbusConn, error) {
	c := &dbusConn{nc: nc, br: bufio.NewReader(nc), timeout: timeout}
	if err := c.authenticate(uid); err != nil {
		nc.Close()

		return nil, err
	}
	_, err := c.call(dbusMethod{
		dest:   dbusDaemonName,
		path:   dbusDaemonPath,
		iface:  dbusDaemonName,
		member: "Hello",
	})
	if err != nil {
		nc.Close()

		return nil, fmt.Errorf("osdrive: D-Bus Hello: %w", err)
	}

	return c, nil
}

func (c *dbusConn) authenticate(uid int) error {
	if err := c.nc.SetDeadline(time.Now().Add(c.timeout)); err != nil {
		return err
	}
	identity := hex.EncodeToString([]byte(strconv.Itoa(uid)))
	if _, err := io.WriteString(c.nc, "\x00AUTH EXTERNAL "+identity+"\r\n"); err != nil {
		return err
	}

	line, err := c.br.ReadSlice('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(string(line), "OK") {
		return fmt.Errorf("%w: %s", errDBusAuth, strings.TrimSpace(string(line)))
	}
	_, err = io.WriteString(c.nc, "BEGIN\r\n")

	return err
}

// deadline returns the earlier of the per-call and overall limits.
func (c *dbusConn) deadline() time.Time {
	next := time.Now().Add(c.timeout)
	if !c.limit.IsZero() && c.limit.Before(next) {
		return c.limit
	}

	return next
}

// call sends one method call and waits for its reply. Remote errors return a
// *dbusError; transport failures are sticky.
func (c *dbusConn) call(m dbusMethod) (dbusMessage, error) {
	if c.failure != nil {
		return dbusMessage{}, c.failure
	}

	reply, err := c.exchange(m)
	if err == nil {
		return reply, nil
	}
	if _, remote := errors.AsType[*dbusError](err); remote {
		return dbusMessage{}, err
	}
	c.failure = transportError(err)

	return dbusMessage{}, c.failure
}

func transportError(err error) error {
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return fmt.Errorf("%w: %w", ErrTimeout, err)
	}

	return err
}

func (c *dbusConn) exchange(m dbusMethod) (dbusMessage, error) {
	if err := c.nc.SetDeadline(c.deadline()); err != nil {
		return dbusMessage{}, err
	}

	c.serial++
	out := dbusMessage{
		kind:   dbusMethodCall,
		flags:  dbusNoFlags,
		serial: c.serial,
		path:   m.path,
		iface:  m.iface,
		member: m.member,
		dest:   m.dest,
		sig:    m.sig,
		body:   m.body,
	}
	if _, err := c.nc.Write(out.marshal()); err != nil {
		return dbusMessage{}, err
	}

	for {
		reply, err := readDBusMessage(c.br)
		if err != nil {
			return dbusMessage{}, err
		}
		if reply.replySerial != c.serial {
			continue
		}
		switch reply.kind {
		case dbusMethodReturn:
			return reply, nil
		case dbusErrorReply:
			return dbusMessage{}, remoteError(reply)
		}
	}
}

func remoteError(reply dbusMessage) error {
	text := ""
	if values, err := reply.values(); err == nil && len(values) > 0 {
		text, _ = values[0].(string)
	}

	return &dbusError{name: reply.errorName, message: text}
}

// values calls a method and decodes the reply body.
func (c *dbusConn) values(m dbusMethod) ([]any, error) {
	reply, err := c.call(m)
	if err != nil {
		return nil, err
	}

	return reply.values()
}

// property reads one property through org.freedesktop.DBus.Properties.Get.
func (c *dbusConn) property(dest, objectPath, iface, name string) (any, error) {
	e := &dbusEncoder{}
	e.putString(iface)
	e.putString(name)

	values, err := c.values(dbusMethod{
		dest:   dest,
		path:   objectPath,
		iface:  dbusProperties,
		member: "Get",
		sig:    "ss",
		body:   e.buf,
	})
	if err != nil {
		return nil, err
	}
	if len(values) != 1 {
		return nil, fmt.Errorf("%w: property reply", errDBusMessage)
	}

	return values[0], nil
}

// processID asks the bus daemon which process owns a connection.
func (c *dbusConn) processID(name string) (int, error) {
	e := &dbusEncoder{}
	e.putString(name)

	values, err := c.values(dbusMethod{
		dest:   dbusDaemonName,
		path:   dbusDaemonPath,
		iface:  dbusDaemonName,
		member: "GetConnectionUnixProcessID",
		sig:    "s",
		body:   e.buf,
	})
	if err != nil {
		return 0, err
	}
	if len(values) != 1 {
		return 0, fmt.Errorf("%w: process ID reply", errDBusMessage)
	}
	pid, ok := values[0].(uint32)
	if !ok {
		return 0, fmt.Errorf("%w: process ID type %T", errDBusMessage, values[0])
	}

	return int(pid), nil
}

func (c *dbusConn) close() error { return c.nc.Close() }

// sessionBusAddress returns the session bus address from the environment.
func sessionBusAddress(getenv func(string) string) string {
	if address := getenv("DBUS_SESSION_BUS_ADDRESS"); address != "" {
		return address
	}
	if dir := getenv("XDG_RUNTIME_DIR"); dir != "" {
		return "unix:path=" + path.Join(dir, "bus")
	}

	return ""
}

// connectAccessibility opens the AT-SPI2 bus. AT_SPI_BUS_ADDRESS wins;
// otherwise the session bus names the accessibility bus.
func connectAccessibility(
	getenv func(string) string,
	dial func(string) (*dbusConn, error),
) (*dbusConn, error) {
	if address := getenv("AT_SPI_BUS_ADDRESS"); address != "" {
		return dial(address)
	}
	session := sessionBusAddress(getenv)
	if session == "" {
		return nil, errors.New("no D-Bus session bus address")
	}

	bus, err := dial(session)
	if err != nil {
		return nil, err
	}
	defer bus.close()

	values, err := bus.values(dbusMethod{
		dest:   "org.a11y.Bus",
		path:   "/org/a11y/bus",
		iface:  "org.a11y.Bus",
		member: "GetAddress",
	})
	if err != nil {
		return nil, err
	}
	address, ok := firstValue(values).(string)
	if !ok || address == "" {
		return nil, errors.New("accessibility bus reported no address")
	}

	return dial(address)
}

// firstValue returns the first decoded value, or nil.
func firstValue(values []any) any {
	if len(values) == 0 {
		return nil
	}

	return values[0]
}
