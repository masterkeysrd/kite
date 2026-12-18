package kdpws

import (
	"bufio"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net"
	"sync"
	"time"
	"unicode/utf8"
)

// side determines which direction requires masking.
type side uint8

const (
	server side = iota
	client
)

const (
	// Bound memory and shutdown time even when a peer stops reading.
	// MaxMessage bounds a complete UTF-8 KDP envelope in bytes.
	MaxMessage   = 16 << 20
	queueSize    = 64
	writeTimeout = time.Second
	closeTimeout = time.Second

	// RFC 6455 frame fields and extended payload length selectors.
	finalBit       = 0x80
	reservedBits   = 0x70
	opcodeMask     = 0x0f
	maskBit        = 0x80
	lengthMask     = 0x7f
	length16       = 126
	length64       = 127
	maskBytes      = 4
	headerBytes    = 2
	length16Bytes  = 2
	length64Bytes  = 8
	closeCodeBytes = 2

	opContinuation = 0
	opText         = 1
	opBinary       = 2
	opClose        = 8
	opPing         = 9
	opPong         = 10

	// Close codes distinguish protocol errors from unsupported payloads.
	closeNormal      = 1000
	closeProtocol    = 1002
	closeUnsupported = 1003
	closeInvalidText = 1007
	closeTooLarge    = 1009

	// Reserved and application ranges bound the codes allowed on the wire.
	closeReserved        = 1004
	closeNoStatus        = 1005
	closeAbnormal        = 1006
	lastStandardCode     = 1014
	firstApplicationCode = 3000
	lastApplicationCode  = 4999
)

// Conn has one reader and a bounded asynchronous writer.
type Conn struct {
	socket  net.Conn
	reader  *bufio.Reader
	side    side
	queue   chan *outbound
	latest  chan *outbound
	done    chan struct{}
	abort   chan struct{}
	once    sync.Once
	mu      sync.Mutex
	closing bool
}

// A nil outbound pointer queues a close after all preceding messages.
type outbound struct{ data []byte }

// frame holds one unmasked fragment or control message.
type frame struct {
	op    byte
	final bool
	data  []byte
}

// start retains bytes buffered during the HTTP upgrade.
func start(socket net.Conn, reader *bufio.Reader, role side) *Conn {
	_ = socket.SetDeadline(time.Time{})

	conn := &Conn{
		socket: socket,
		reader: reader,
		side:   role,
		queue:  make(chan *outbound, queueSize),
		latest: make(chan *outbound, 1),
		done:   make(chan struct{}),
		abort:  make(chan struct{}, 1),
	}
	go conn.pump()

	return conn
}

// Done closes when the transport stops.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Close queues normal closure behind pending replies. Read processes the
// peer acknowledgement.
func (c *Conn) Close() {
	select {
	case <-c.done:
	case c.queue <- nil:
		time.AfterFunc(closeTimeout, c.stop)
	default:
		c.stop()
	}
}

// stop releases both sides of the connection exactly once.
func (c *Conn) stop() {
	c.once.Do(func() {
		close(c.done)
		_ = c.socket.Close()
	})
}

// Send queues immutable UTF-8 without blocking. Overflow disconnects.
func (c *Conn) Send(data []byte) bool {
	if len(data) <= MaxMessage && utf8.Valid(data) {
		select {
		case <-c.done:
			return false
		case c.queue <- &outbound{data: data}:
			return true
		default:
		}
	}

	select {
	case c.abort <- struct{}{}:
	default:
	}

	return false
}

// ReplaceLatest replaces unread state independently of ordered messages.
// The publisher serializes calls. Nil discards any pending notification.
func (c *Conn) ReplaceLatest(data []byte) {
	select {
	case <-c.latest:
	default:
	}

	if data != nil && len(data) <= MaxMessage && utf8.Valid(data) {
		c.latest <- &outbound{data: data}
	}
}

// pump keeps socket writes off the document loop.
func (c *Conn) pump() {
	defer c.stop()

	for {
		var msg *outbound
		select {
		case <-c.abort:
			return
		case <-c.done:
			return
		case msg = <-c.queue:
		case msg = <-c.latest:
		}

		if msg == nil {
			if c.write(opClose, binary.BigEndian.AppendUint16(nil, closeNormal)) == nil {
				<-c.done
			}

			return
		}

		if c.write(opText, msg.data) != nil {
			return
		}
	}
}

// write serializes queued messages with control replies from the reader.
func (c *Conn) write(op byte, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closing {
		return net.ErrClosed
	}
	c.closing = op == opClose

	header := frameHeader(op, len(data))
	if c.side == client {
		header[1] |= maskBit
		var key [maskBytes]byte
		rand.Read(key[:])
		header = append(header, key[:]...)
		data = append([]byte(nil), data...)
		mask(data, key[:])
	}

	_ = c.socket.SetWriteDeadline(time.Now().Add(writeTimeout))
	buffers := net.Buffers{header, data}
	_, err := buffers.WriteTo(c.socket)

	return err
}

// Read assembles one text message, handling interleaved control frames.
func (c *Conn) Read() (message []byte, err error) {
	defer func() {
		if err != nil {
			c.stop()
		}
	}()

	started := false
	for {
		fragment, err := c.frame(MaxMessage - len(message))
		if err != nil {
			return nil, err
		}

		switch fragment.op {
		case opClose:
			return nil, c.peerClose(fragment.data)
		case opPing:
			if err := c.write(opPong, fragment.data); err != nil {
				return nil, err
			}

			continue
		case opPong:
			continue
		case opBinary:
			return nil, c.fail(closeUnsupported)
		case opContinuation, opText:
			if started != (fragment.op == opContinuation) {
				return nil, c.fail(closeProtocol)
			}
		default:
			return nil, c.fail(closeProtocol)
		}

		started = true
		message = append(message, fragment.data...)
		if !fragment.final {
			continue
		}
		if !utf8.Valid(message) {
			return nil, c.fail(closeInvalidText)
		}

		return message, nil
	}
}

// frame validates the header and remaining message budget before allocating.
func (c *Conn) frame(space int) (frame, error) {
	var header [headerBytes]byte
	if _, err := io.ReadFull(c.reader, header[:]); err != nil {
		return frame{}, err
	}

	fragment := frame{op: header[0] & opcodeMask, final: header[0]&finalBit != 0}
	masked := header[1]&maskBit != 0
	length := header[1] & lengthMask
	badControl := fragment.op >= opClose && (!fragment.final || length >= length16)
	if masked != (c.side == server) || header[0]&reservedBits != 0 || badControl {
		return fragment, c.fail(closeProtocol)
	}

	size, err := c.frameSize(length)
	if err != nil {
		return fragment, err
	}
	if fragment.op < opClose && size > uint64(space) {
		return fragment, c.fail(closeTooLarge)
	}

	var key [maskBytes]byte
	if masked {
		if _, err := io.ReadFull(c.reader, key[:]); err != nil {
			return fragment, err
		}
	}

	fragment.data = make([]byte, int(size))
	if _, err := io.ReadFull(c.reader, fragment.data); err != nil {
		return fragment, err
	}
	if masked {
		mask(fragment.data, key[:])
	}

	return fragment, nil
}

// frameSize rejects non-minimal lengths and the reserved high bit.
func (c *Conn) frameSize(length byte) (uint64, error) {
	switch length {
	case length16:
		var encoded [length16Bytes]byte
		if _, err := io.ReadFull(c.reader, encoded[:]); err != nil {
			return 0, err
		}

		size := binary.BigEndian.Uint16(encoded[:])
		if size < length16 {
			return 0, c.fail(closeProtocol)
		}

		return uint64(size), nil

	case length64:
		var encoded [length64Bytes]byte
		if _, err := io.ReadFull(c.reader, encoded[:]); err != nil {
			return 0, err
		}

		size := binary.BigEndian.Uint64(encoded[:])
		if size <= math.MaxUint16 || size > math.MaxInt64 {
			return 0, c.fail(closeProtocol)
		}

		return size, nil
	}

	return uint64(length), nil
}

// peerClose echoes a valid close payload unless we already sent a close.
func (c *Conn) peerClose(payload []byte) error {
	if len(payload) == 1 {
		return c.fail(closeProtocol)
	}

	if len(payload) >= closeCodeBytes {
		code := binary.BigEndian.Uint16(payload)
		reserved := code == closeReserved || code == closeNoStatus || code == closeAbnormal
		unassigned := code > lastStandardCode && code < firstApplicationCode
		if code < closeNormal || reserved || unassigned || code > lastApplicationCode {
			return c.fail(closeProtocol)
		}
		if !utf8.Valid(payload[closeCodeBytes:]) {
			return c.fail(closeInvalidText)
		}
	}

	_ = c.write(opClose, payload)

	return io.EOF
}

// fail sends the specific protocol failure before Read stops the socket.
func (c *Conn) fail(code uint16) error {
	_ = c.write(opClose, binary.BigEndian.AppendUint16(nil, code))

	return errors.New("invalid websocket frame")
}

// frameHeader uses the shortest legal encoding of the payload length.
func frameHeader(op byte, size int) []byte {
	header := []byte{finalBit | op}
	switch {
	case size < length16:
		return append(header, byte(size))
	case size <= math.MaxUint16:
		return binary.BigEndian.AppendUint16(append(header, length16), uint16(size))
	default:
		return binary.BigEndian.AppendUint64(append(header, length64), uint64(size))
	}
}

// mask applies or removes the per-frame masking key in place.
func mask(data, key []byte) {
	for i := range data {
		data[i] ^= key[i%maskBytes]
	}
}
