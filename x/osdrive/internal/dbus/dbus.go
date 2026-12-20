package dbus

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
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A minimal synchronous D-Bus client for the AT-SPI2 accessibility bus and
// the xdg-desktop-portal. It carries no Linux imports so every platform
// exercises the wire format in tests. It sends little-endian messages,
// accepts both byte orders, and supports only the SASL EXTERNAL mechanism
// over Unix sockets. Signals that arrive while a call waits for its reply are
// queued for waitSignal, and Unix file descriptors travel with their message
// when NEGOTIATE_UNIX_FD succeeds.

const (
	littleEndian = 'l'
	bigEndian    = 'B'
	protocol     = 1
	fixedHeader  = 16 // Endianness, type, flags, version, lengths and serial.
	bodyAlign    = 8  // The body starts on an 8-byte boundary.
	maxMessage   = 1 << 26
	maxNesting   = 16 // Container depth the D-Bus specification allows is 64.
	noFlags      = 0
	maxQueued    = 256 // Signals kept for waitSignal before the oldest is dropped.
	maxFDs       = 16  // Descriptors accepted with one read.

	daemonName = "org.freedesktop.DBus"
	daemonPath = "/org/freedesktop/DBus"
	properties = "org.freedesktop.DBus.Properties"
)

// Message types from the D-Bus specification.
const (
	methodCall   byte = 1
	methodReturn byte = 2
	errorReply   byte = 3
	signal       byte = 4
)

// Header field codes from the D-Bus specification.
const (
	fieldPath        byte = 1
	fieldInterface   byte = 2
	fieldMember      byte = 3
	fieldErrorName   byte = 4
	fieldReplySerial byte = 5
	fieldDestination byte = 6
	fieldSender      byte = 7
	fieldSignature   byte = 8
	fieldUnixFDs     byte = 9
)

var ErrTimeout = errors.New("osdrive: capture timed out")

var (
	errSignature = errors.New("osdrive: malformed D-Bus signature")
	ErrMessage   = errors.New("osdrive: malformed D-Bus message")
	errAuth      = errors.New("osdrive: D-Bus authentication rejected")
)

// Message is one decoded or outgoing message.
type Message struct {
	kind        byte
	flags       byte
	serial      uint32
	replySerial uint32
	Path        string
	Iface       string
	Member      string
	errorName   string
	Dest        string
	sender      string
	Sig         string
	Body        []byte
	order       binary.ByteOrder
	unixFDs     uint32
	Files       []*os.File
}

// Method names one method call and its encoded arguments.
type Method struct {
	Dest   string
	Path   string
	Iface  string
	Member string
	Sig    string
	Body   []byte
}

// Error is an error reply from the remote peer.
type Error struct {
	Name    string
	message string
}

// NewError returns the error a peer replies with for the error name and text.
func NewError(name, text string) *Error { return &Error{Name: name, message: text} }

func (e *Error) Error() string {
	return "osdrive: D-Bus error " + e.Name + ": " + e.message
}

// Conn is a synchronous connection. Calls are never pipelined, so replies
// are matched by serial and unrelated traffic is skipped.
type Conn struct {
	nc      net.Conn
	br      *bufio.Reader
	serial  uint32
	timeout time.Duration
	limit   time.Time // Zero means no overall deadline.
	failure error
	name    string    // Unique name the daemon assigned in Hello.
	fds     FDs       // Descriptors received and not yet claimed.
	pending []Message // Signals read while waiting for something else.
}

// FDs queues Unix file descriptors received with D-Bus messages, in the
// order the messages carrying them arrive.
type FDs struct {
	mu    sync.Mutex
	Files []*os.File
}

// Transport wraps nc in a reader that collects SCM_RIGHTS descriptors
// into queue. It reports false when nc cannot pass descriptors.
type Transport func(nc net.Conn, queue *FDs) (io.Reader, bool)

// ObjectPath marks a string that travels as the D-Bus type "o".
type ObjectPath string

// UnixFD is an index into the descriptors that accompany a message.
type UnixFD uint32

// Variant is a typed value that travels as the D-Bus type "v".
type Variant struct {
	sig string
	put func(*Encoder)
}

func (q *FDs) Push(f *os.File) {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.Files = append(q.Files, f)
}

// take removes up to count descriptors from the front of the queue.
func (q *FDs) take(count int) []*os.File {
	q.mu.Lock()
	defer q.mu.Unlock()

	count = min(count, maxFDs, len(q.Files))
	if count <= 0 {
		return nil
	}
	out := slices.Clone(q.Files[:count])
	q.Files = q.Files[count:]

	return out
}

func (q *FDs) closeAll() {
	q.mu.Lock()
	files := q.Files
	q.Files = nil
	q.mu.Unlock()

	closeFiles(files)
}

func closeFiles(files []*os.File) {
	for _, f := range files {
		f.Close()
	}
}

// Var wraps bool, byte, int32, uint32, float64, string, ObjectPath,
// UnixFD and map[string]Variant (a{sv}); other types encode as "".
func Var(value any) Variant {
	switch v := value.(type) {
	case bool:
		return Variant{sig: "b", put: func(e *Encoder) { e.PutBool(v) }}
	case byte:
		return Variant{sig: "y", put: func(e *Encoder) { e.PutByte(v) }}
	case int32:
		return Variant{sig: "i", put: func(e *Encoder) { e.PutInt32(v) }}
	case uint32:
		return Variant{sig: "u", put: func(e *Encoder) { e.PutUint32(v) }}
	case float64:
		return Variant{sig: "d", put: func(e *Encoder) { e.PutDouble(v) }}
	case ObjectPath:
		return Variant{sig: "o", put: func(e *Encoder) { e.PutString(string(v)) }}
	case UnixFD:
		return Variant{sig: "h", put: func(e *Encoder) { e.PutUint32(uint32(v)) }}
	case map[string]Variant:
		return Variant{sig: "a{sv}", put: func(e *Encoder) { e.PutDict(v) }}
	case string:
		return Variant{sig: "s", put: func(e *Encoder) { e.PutString(v) }}
	}

	return Variant{sig: "s", put: func(e *Encoder) { e.PutString("") }}
}

// Encoder appends little-endian values with D-Bus alignment.
type Encoder struct {
	Buf []byte
}

func (e *Encoder) Align(n int) {
	for len(e.Buf)%n != 0 {
		e.Buf = append(e.Buf, 0)
	}
}

func (e *Encoder) PutByte(v byte) { e.Buf = append(e.Buf, v) }

func (e *Encoder) PutUint32(v uint32) {
	e.Align(4)
	e.Buf = binary.LittleEndian.AppendUint32(e.Buf, v)
}

func (e *Encoder) PutInt32(v int32) { e.PutUint32(uint32(v)) }

func (e *Encoder) PutString(s string) {
	e.PutUint32(uint32(len(s)))
	e.Buf = append(e.Buf, s...)
	e.PutByte(0)
}

func (e *Encoder) PutSignature(s string) {
	e.PutByte(byte(len(s)))
	e.Buf = append(e.Buf, s...)
	e.PutByte(0)
}

func (e *Encoder) PutBool(v bool) {
	if v {
		e.PutUint32(1)

		return
	}
	e.PutUint32(0)
}

func (e *Encoder) PutDouble(v float64) {
	e.Align(8)
	e.Buf = binary.LittleEndian.AppendUint64(e.Buf, math.Float64bits(v))
}

// putArray appends an array whose elements start on elemAlign.
func (e *Encoder) PutArray(elemAlign int, fill func()) {
	e.PutUint32(0)
	lengthAt := len(e.Buf) - 4
	e.Align(elemAlign)
	start := len(e.Buf)
	fill()
	binary.LittleEndian.PutUint32(e.Buf[lengthAt:], uint32(len(e.Buf)-start))
}

func (e *Encoder) PutVariant(v Variant) {
	e.PutSignature(v.sig)
	v.put(e)
}

// putDict appends an a{sv} with its keys in sorted order.
func (e *Encoder) PutDict(m map[string]Variant) {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	e.PutArray(8, func() {
		for _, key := range keys {
			e.Align(8)
			e.PutString(key)
			e.PutVariant(m[key])
		}
	})
}

// textField appends one header field holding a string-like value.
func (e *Encoder) textField(code byte, sig, value string) {
	if value == "" {
		return
	}
	e.Align(8)
	e.PutByte(code)
	e.PutSignature(sig)
	if sig == "g" {
		e.PutSignature(value)

		return
	}
	e.PutString(value)
}

func (e *Encoder) numberField(code byte, value uint32) {
	if value == 0 {
		return
	}
	e.Align(8)
	e.PutByte(code)
	e.PutSignature("u")
	e.PutUint32(value)
}

// marshal encodes the message in little-endian wire format.
func (m Message) marshal() []byte {
	e := &Encoder{}
	e.PutByte(littleEndian)
	e.PutByte(m.kind)
	e.PutByte(m.flags)
	e.PutByte(protocol)
	e.PutUint32(uint32(len(m.Body)))
	e.PutUint32(m.serial)

	e.PutUint32(0)
	lengthAt := len(e.Buf) - 4
	e.Align(8)
	start := len(e.Buf)
	e.textField(fieldPath, "o", m.Path)
	e.textField(fieldInterface, "s", m.Iface)
	e.textField(fieldMember, "s", m.Member)
	e.textField(fieldErrorName, "s", m.errorName)
	e.numberField(fieldReplySerial, m.replySerial)
	e.textField(fieldDestination, "s", m.Dest)
	e.textField(fieldSignature, "g", m.Sig)
	e.numberField(fieldUnixFDs, m.unixFDs)
	binary.LittleEndian.PutUint32(e.Buf[lengthAt:], uint32(len(e.Buf)-start))
	e.Align(bodyAlign)

	return append(e.Buf, m.Body...)
}

// readMessage reads and decodes exactly one message.
func readMessage(r io.Reader) (Message, error) {
	var fixed [fixedHeader]byte
	if _, err := io.ReadFull(r, fixed[:]); err != nil {
		return Message{}, err
	}
	order, err := order(fixed[0])
	if err != nil {
		return Message{}, err
	}
	if fixed[3] != protocol {
		return Message{}, fmt.Errorf("%w: protocol %d", ErrMessage, fixed[3])
	}

	bodyLen := uint64(order.Uint32(fixed[4:]))
	fieldsLen := uint64(order.Uint32(fixed[12:]))
	headerLen := fixedHeader + fieldsLen
	padded := (headerLen + bodyAlign - 1) &^ (bodyAlign - 1)
	if padded+bodyLen > maxMessage {
		return Message{}, fmt.Errorf("%w: %d bytes", ErrMessage, padded+bodyLen)
	}

	header := make([]byte, padded)
	copy(header, fixed[:])
	if _, err := io.ReadFull(r, header[fixedHeader:]); err != nil {
		return Message{}, err
	}
	body := make([]byte, bodyLen)
	if _, err := io.ReadFull(r, body); err != nil {
		return Message{}, err
	}

	msg := Message{
		kind:   fixed[1],
		flags:  fixed[2],
		serial: order.Uint32(fixed[8:]),
		Body:   body,
		order:  order,
	}
	if err := msg.parseFields(header[:headerLen], order); err != nil {
		return Message{}, err
	}

	return msg, nil
}

func order(marker byte) (binary.ByteOrder, error) {
	switch marker {
	case littleEndian:
		return binary.LittleEndian, nil
	case bigEndian:
		return binary.BigEndian, nil
	}

	return nil, fmt.Errorf("%w: byte order %q", ErrMessage, marker)
}

// parseFields decodes the header field array that follows the fixed header.
func (m *Message) parseFields(header []byte, order binary.ByteOrder) error {
	d := &decoder{data: header, pos: fixedHeader, order: order}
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

func (m *Message) setField(code byte, value any) {
	text, _ := value.(string)
	switch code {
	case fieldPath:
		m.Path = text
	case fieldInterface:
		m.Iface = text
	case fieldMember:
		m.Member = text
	case fieldErrorName:
		m.errorName = text
	case fieldDestination:
		m.Dest = text
	case fieldSender:
		m.sender = text
	case fieldSignature:
		m.Sig = text
	case fieldReplySerial:
		m.replySerial, _ = value.(uint32)
	case fieldUnixFDs:
		m.unixFDs, _ = value.(uint32)
	}
}

// values decodes the message body according to its signature.
func (m Message) Values() ([]any, error) {
	order := m.order
	if order == nil {
		order = binary.LittleEndian
	}
	d := &decoder{data: m.Body, order: order}

	return d.sequence(m.Sig, 0)
}

// decoder reads aligned values; alignment is relative to data[0].
type decoder struct {
	data  []byte
	pos   int
	order binary.ByteOrder
}

func (d *decoder) align(n int) error {
	for d.pos%n != 0 {
		if d.pos >= len(d.data) {
			return io.ErrUnexpectedEOF
		}
		d.pos++
	}

	return nil
}

func (d *decoder) take(size, alignment int) ([]byte, error) {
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

func (d *decoder) readByte() (byte, error) {
	b, err := d.take(1, 1)
	if err != nil {
		return 0, err
	}

	return b[0], nil
}

func (d *decoder) readUint32() (uint32, error) {
	b, err := d.take(4, 4)
	if err != nil {
		return 0, err
	}

	return d.order.Uint32(b), nil
}

func (d *decoder) readString() (string, error) {
	size, err := d.readUint32()
	if err != nil {
		return "", err
	}
	if size > maxMessage {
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
		return "", fmt.Errorf("%w: unterminated string", ErrMessage)
	}

	return string(text), nil
}

func (d *decoder) readSignature() (string, error) {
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
		return "", fmt.Errorf("%w: unterminated signature", ErrMessage)
	}

	return string(text), nil
}

// sequence decodes consecutive complete types.
func (d *decoder) sequence(sig string, depth int) ([]any, error) {
	var out []any
	for sig != "" {
		size, err := typeLen(sig, depth)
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
func (d *decoder) value(sig string, depth int) (any, error) {
	if depth > maxNesting || sig == "" {
		return nil, errSignature
	}

	switch sig[0] {
	case 'y':
		return d.readByte()
	case 'b':
		v, err := d.readUint32()

		return v != 0, err
	case 'n', 'q', 'i', 'u', 'x', 't', 'd':
		return d.number(sig[0])
	case 'h':
		v, err := d.readUint32()

		return UnixFD(v), err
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

	return nil, errSignature
}

func (d *decoder) number(kind byte) (any, error) {
	size := align(kind)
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

func (d *decoder) array(element string, depth int) (any, error) {
	size, err := d.readUint32()
	if err != nil {
		return nil, err
	}
	length, err := typeLen(element, depth+1)
	if err != nil || length != len(element) {
		return nil, errSignature
	}
	if err := d.align(align(element[0])); err != nil {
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
		return nil, fmt.Errorf("%w: array overrun", ErrMessage)
	}

	return items, nil
}

// align returns the wire alignment of a type code.
func align(code byte) int {
	switch code {
	case 'n', 'q':
		return 2
	case 'b', 'i', 'u', 's', 'o', 'a', 'h':
		return 4
	case 'x', 't', 'd', '(', '{':
		return 8
	}

	return 1
}

// typeLen returns the length of the first complete type in sig.
func typeLen(sig string, depth int) (int, error) {
	if sig == "" || depth > maxNesting {
		return 0, errSignature
	}

	switch sig[0] {
	case 'y', 'b', 'n', 'q', 'i', 'u', 'x', 't', 'd', 's', 'o', 'g', 'v', 'h':
		return 1, nil
	case 'a':
		size, err := typeLen(sig[1:], depth+1)
		if err != nil {
			return 0, err
		}

		return size + 1, nil
	case '(':
		return containerLen(sig, ')', depth)
	case '{':
		return containerLen(sig, '}', depth)
	}

	return 0, errSignature
}

// containerLen measures a struct or dict entry through its closing byte.
func containerLen(sig string, closer byte, depth int) (int, error) {
	pos := 1
	for pos < len(sig) && sig[pos] != closer {
		size, err := typeLen(sig[pos:], depth+1)
		if err != nil {
			return 0, err
		}
		pos += size
	}
	if pos >= len(sig) || pos == 1 {
		return 0, errSignature
	}

	return pos + 1, nil
}

// Dial connects to the first reachable Unix address, authenticates as the
// given uid and completes the Hello handshake.
func Dial(address string, uid int, timeout time.Duration) (*Conn, error) {
	return DialWith(address, uid, timeout, nil)
}

func DialWith(
	address string,
	uid int,
	timeout time.Duration,
	transport Transport,
) (*Conn, error) {
	var failures []error
	for _, socket := range socketAddresses(address) {
		nc, err := net.DialTimeout("unix", socket, timeout)
		if err != nil {
			failures = append(failures, err)

			continue
		}
		conn, err := newConnFDs(nc, uid, timeout, transport)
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

// socketAddresses extracts Go network addresses from a D-Bus address
// string; abstract sockets use Go's leading "@" form.
func socketAddresses(address string) []string {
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

// newConn authenticates over nc with SASL EXTERNAL and sends Hello. It
// closes nc on failure.
func newConn(nc net.Conn, uid int, timeout time.Duration) (*Conn, error) {
	return newConnFDs(nc, uid, timeout, nil)
}

// newConnFDs is newConn with optional descriptor passing: a non-nil
// transport asks the daemon for NEGOTIATE_UNIX_FD. A daemon that answers
// ERROR leaves the connection working without descriptors.
func newConnFDs(
	nc net.Conn,
	uid int,
	timeout time.Duration,
	transport Transport,
) (*Conn, error) {
	c := &Conn{nc: nc, br: bufio.NewReader(nc), timeout: timeout}
	if err := c.authenticate(uid, transport); err != nil {
		nc.Close()

		return nil, err
	}
	values, err := c.Values(Method{
		Dest:   daemonName,
		Path:   daemonPath,
		Iface:  daemonName,
		Member: "Hello",
	})
	if err != nil {
		nc.Close()

		return nil, fmt.Errorf("osdrive: D-Bus Hello: %w", err)
	}
	c.name, _ = FirstValue(values).(string)

	return c, nil
}

func (c *Conn) authenticate(uid int, transport Transport) error {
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
		return fmt.Errorf("%w: %s", errAuth, strings.TrimSpace(string(line)))
	}
	if transport != nil {
		if err := c.negotiateFDs(transport); err != nil {
			return err
		}
	}
	_, err = io.WriteString(c.nc, "BEGIN\r\n")

	return err
}

// negotiateFDs asks for descriptor passing and switches to the descriptor
// reader on AGREE_UNIX_FD. Any other answer keeps the plain reader.
func (c *Conn) negotiateFDs(transport Transport) error {
	reader, ok := transport(c.nc, &c.fds)
	if !ok {
		return nil
	}
	if _, err := io.WriteString(c.nc, "NEGOTIATE_UNIX_FD\r\n"); err != nil {
		return err
	}

	line, err := c.br.ReadSlice('\n')
	if err != nil {
		return err
	}
	if strings.HasPrefix(string(line), "AGREE_UNIX_FD") {
		c.br = bufio.NewReader(reader)
	}

	return nil
}

// deadline returns the earlier of the per-call and overall limits.
func (c *Conn) deadline() time.Time {
	next := time.Now().Add(c.timeout)
	if !c.limit.IsZero() && c.limit.Before(next) {
		return c.limit
	}

	return next
}

// call sends one method call and waits for its reply. Remote errors return a
// *Error; transport failures are sticky.
func (c *Conn) Call(m Method) (Message, error) {
	if c.failure != nil {
		return Message{}, c.failure
	}

	reply, err := c.exchange(m)
	if err == nil {
		return reply, nil
	}
	if _, remote := errors.AsType[*Error](err); remote {
		return Message{}, err
	}
	c.failure = transportError(err)

	return Message{}, c.failure
}

func transportError(err error) error {
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return fmt.Errorf("%w: %w", ErrTimeout, err)
	}

	return err
}

func (c *Conn) exchange(m Method) (Message, error) {
	if err := c.nc.SetDeadline(c.deadline()); err != nil {
		return Message{}, err
	}

	c.serial++
	out := Message{
		kind:   methodCall,
		flags:  noFlags,
		serial: c.serial,
		Path:   m.Path,
		Iface:  m.Iface,
		Member: m.Member,
		Dest:   m.Dest,
		Sig:    m.Sig,
		Body:   m.Body,
	}
	if _, err := c.nc.Write(out.marshal()); err != nil {
		return Message{}, err
	}

	for {
		reply, err := c.read()
		if err != nil {
			return Message{}, err
		}
		if reply.kind == signal {
			c.enqueue(reply)

			continue
		}
		if reply.replySerial != c.serial {
			closeFiles(reply.Files)

			continue
		}
		switch reply.kind {
		case methodReturn:
			return reply, nil
		case errorReply:
			closeFiles(reply.Files)

			return Message{}, remoteError(reply)
		}
	}
}

// read decodes one message and claims the descriptors that came with it.
func (c *Conn) read() (Message, error) {
	msg, err := readMessage(c.br)
	if err != nil {
		return Message{}, err
	}
	msg.Files = c.fds.take(int(min(msg.unixFDs, maxFDs)))

	return msg, nil
}

// enqueue keeps a signal for waitSignal, dropping the oldest when full.
func (c *Conn) enqueue(msg Message) {
	if len(c.pending) >= maxQueued {
		closeFiles(c.pending[0].Files)
		c.pending = c.pending[1:]
	}
	c.pending = append(c.pending, msg)
}

// addMatch subscribes the connection to signals matching rule.
func (c *Conn) AddMatch(rule string) error {
	e := &Encoder{}
	e.PutString(rule)

	_, err := c.Call(Method{
		Dest:   daemonName,
		Path:   daemonPath,
		Iface:  daemonName,
		Member: "AddMatch",
		Sig:    "s",
		Body:   e.Buf,
	})

	return err
}

// waitSignal returns the first queued or arriving signal from the given
// object, interface and member, or ErrTimeout at deadline. Other signals are
// kept for later waits. A timeout is sticky like any transport failure.
func (c *Conn) WaitSignal(
	objectPath, iface, member string,
	deadline time.Time,
) (Message, error) {
	if c.failure != nil {
		return Message{}, c.failure
	}
	matches := func(m Message) bool {
		return m.Path == objectPath && m.Iface == iface && m.Member == member
	}
	if i := slices.IndexFunc(c.pending, matches); i >= 0 {
		msg := c.pending[i]
		c.pending = slices.Delete(c.pending, i, i+1)

		return msg, nil
	}

	if !c.limit.IsZero() && c.limit.Before(deadline) {
		deadline = c.limit
	}
	if err := c.nc.SetDeadline(deadline); err != nil {
		c.failure = transportError(err)

		return Message{}, c.failure
	}
	for {
		msg, err := c.read()
		if err != nil {
			c.failure = transportError(err)

			return Message{}, c.failure
		}
		switch {
		case msg.kind != signal:
			closeFiles(msg.Files)
		case matches(msg):
			return msg, nil
		default:
			c.enqueue(msg)
		}
	}
}

func remoteError(reply Message) error {
	text := ""
	if values, err := reply.Values(); err == nil && len(values) > 0 {
		text, _ = values[0].(string)
	}

	return &Error{Name: reply.errorName, message: text}
}

// values calls a method and decodes the reply body.
func (c *Conn) Values(m Method) ([]any, error) {
	reply, err := c.Call(m)
	if err != nil {
		return nil, err
	}

	return reply.Values()
}

// property reads one property through org.freedesktop.DBus.Properties.Get.
func (c *Conn) Property(dest, objectPath, iface, name string) (any, error) {
	e := &Encoder{}
	e.PutString(iface)
	e.PutString(name)

	values, err := c.Values(Method{
		Dest:   dest,
		Path:   objectPath,
		Iface:  properties,
		Member: "Get",
		Sig:    "ss",
		Body:   e.Buf,
	})
	if err != nil {
		return nil, err
	}
	if len(values) != 1 {
		return nil, fmt.Errorf("%w: property reply", ErrMessage)
	}

	return values[0], nil
}

// processID asks the bus daemon which process owns a connection.
func (c *Conn) ProcessID(name string) (int, error) {
	e := &Encoder{}
	e.PutString(name)

	values, err := c.Values(Method{
		Dest:   daemonName,
		Path:   daemonPath,
		Iface:  daemonName,
		Member: "GetConnectionUnixProcessID",
		Sig:    "s",
		Body:   e.Buf,
	})
	if err != nil {
		return 0, err
	}
	if len(values) != 1 {
		return 0, fmt.Errorf("%w: process ID reply", ErrMessage)
	}
	pid, ok := values[0].(uint32)
	if !ok {
		return 0, fmt.Errorf("%w: process ID type %T", ErrMessage, values[0])
	}

	return int(pid), nil
}

// PushFD queues a descriptor as if it had arrived with a message.
func (c *Conn) PushFD(f *os.File) { c.fds.Push(f) }

// UniqueName returns the name the daemon assigned to this connection.
func (c *Conn) UniqueName() string { return c.name }

// Failure returns the sticky transport error that ended the connection, or nil.
func (c *Conn) Failure() error { return c.failure }

// SetTimeout changes the bound on each call.
func (c *Conn) SetTimeout(timeout time.Duration) { c.timeout = timeout }

// SetLimit bounds every later call by one overall deadline.
func (c *Conn) SetLimit(limit time.Time) { c.limit = limit }

// Close releases queued descriptors and closes the socket.
func (c *Conn) Close() error {
	c.fds.closeAll()

	return c.nc.Close()
}

// VariantOf wraps a value that is encoded by put under the signature sig.
func VariantOf(sig string, put func(*Encoder)) Variant {
	return Variant{sig: sig, put: put}
}

// Dict converts a decoded a{sv} into a map; other values give an empty map.
func Dict(value any) map[string]any {
	items, _ := value.([]any)
	out := make(map[string]any, len(items))
	for _, item := range items {
		pair, _ := item.([]any)
		if len(pair) != 2 {
			continue
		}
		if key, ok := pair[0].(string); ok {
			out[key] = pair[1]
		}
	}

	return out
}

// SessionBusAddress returns the session bus address from the environment.
func SessionBusAddress(getenv func(string) string) string {
	if address := getenv("DBUS_SESSION_BUS_ADDRESS"); address != "" {
		return address
	}
	if dir := getenv("XDG_RUNTIME_DIR"); dir != "" {
		return "unix:path=" + path.Join(dir, "bus")
	}

	return ""
}

// ConnectAccessibility opens the AT-SPI2 bus. AT_SPI_BUS_ADDRESS wins;
// otherwise the session bus names the accessibility bus.
func ConnectAccessibility(
	getenv func(string) string,
	dial func(string) (*Conn, error),
) (*Conn, error) {
	if address := getenv("AT_SPI_BUS_ADDRESS"); address != "" {
		return dial(address)
	}
	session := SessionBusAddress(getenv)
	if session == "" {
		return nil, errors.New("no D-Bus session bus address")
	}

	bus, err := dial(session)
	if err != nil {
		return nil, err
	}
	defer bus.Close()

	values, err := bus.Values(Method{
		Dest:   "org.a11y.Bus",
		Path:   "/org/a11y/bus",
		Iface:  "org.a11y.Bus",
		Member: "GetAddress",
	})
	if err != nil {
		return nil, err
	}
	address, ok := FirstValue(values).(string)
	if !ok || address == "" {
		return nil, errors.New("accessibility bus reported no address")
	}

	return dial(address)
}

// FirstValue returns the first decoded value, or nil.
func FirstValue(values []any) any {
	if len(values) == 0 {
		return nil
	}

	return values[0]
}
