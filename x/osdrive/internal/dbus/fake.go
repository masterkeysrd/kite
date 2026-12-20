package dbus

import (
	"bufio"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	fakeUID     = 1000
	fakeTimeout = 2 * time.Second
)

// FakeReply is a scripted answer; Skip leaves the call unanswered and Before
// lists unrelated messages sent ahead of the reply.
type FakeReply struct {
	Sig     string
	Body    []byte
	ErrName string
	ErrText string
	Skip    bool
	Before  []Message
	After   []Message // Sent once the reply is out, like portal signals.
	FDs     uint32    // Value of the reply's UNIX_FDS header field.
}

// FakeBus is an in-memory D-Bus daemon speaking SASL EXTERNAL.
type FakeBus struct {
	handler func(Message) FakeReply
	reject  bool
	agreeFD bool // Answer NEGOTIATE_UNIX_FD with AGREE_UNIX_FD instead of ERROR.

	mu         sync.Mutex
	auth       string
	negotiated int
	calls      []Message
}

func (b *FakeBus) negotiations() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.negotiated
}

// answerNegotiation replies to NEGOTIATE_UNIX_FD and counts the request.
func (b *FakeBus) answerNegotiation(nc net.Conn) {
	b.mu.Lock()
	b.negotiated++
	b.mu.Unlock()

	if b.agreeFD {
		io.WriteString(nc, "AGREE_UNIX_FD\r\n")

		return
	}
	io.WriteString(nc, "ERROR \"fd passing disabled\"\r\n")
}

func (b *FakeBus) record(msg Message) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.calls = append(b.calls, msg)
}

func (b *FakeBus) Called(member string) int {
	b.mu.Lock()
	defer b.mu.Unlock()

	count := 0
	for _, call := range b.calls {
		if call.Member == member {
			count++
		}
	}

	return count
}

func (b *FakeBus) authLine() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.auth
}

// serve runs the daemon side of one connection until it closes.
func (b *FakeBus) serve(nc net.Conn) {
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
	for {
		next, err := br.ReadString('\n')
		if err != nil {
			return
		}
		if next == "BEGIN\r\n" {
			break
		}
		if next != "NEGOTIATE_UNIX_FD\r\n" {
			return
		}
		b.answerNegotiation(nc)
	}

	for {
		msg, err := readMessage(br)
		if err != nil {
			return
		}
		b.record(msg)
		if !b.answer(nc, msg) {
			return
		}
	}
}

func (b *FakeBus) answer(nc net.Conn, msg Message) bool {
	reply := b.handler(msg)
	if msg.Member == "Hello" && msg.Iface == daemonName {
		body := &Encoder{}
		body.PutString(":1.1")
		reply = FakeReply{Sig: "s", Body: body.Buf}
	}
	if reply.Skip {
		return true
	}

	for _, extra := range reply.Before {
		if _, err := nc.Write(extra.marshal()); err != nil {
			return false
		}
	}
	out := Message{
		kind:        methodReturn,
		serial:      msg.serial + 1000,
		replySerial: msg.serial,
		Sig:         reply.Sig,
		Body:        reply.Body,
		unixFDs:     reply.FDs,
	}
	if reply.ErrName != "" {
		text := &Encoder{}
		text.PutString(reply.ErrText)
		out.kind, out.errorName, out.Sig, out.Body = errorReply, reply.ErrName, "s", text.Buf
	}
	if _, err := nc.Write(out.marshal()); err != nil {
		return false
	}

	for _, extra := range reply.After {
		if _, err := nc.Write(extra.marshal()); err != nil {
			return false
		}
	}

	return true
}

// NewFake connects a client to a scripted daemon over net.Pipe. The returned
// function closes both ends.
func NewFake(handler func(Message) FakeReply) (*Conn, *FakeBus, func(), error) {
	bus := &FakeBus{handler: handler}
	client, server := net.Pipe()
	go bus.serve(server)

	conn, err := newConn(client, fakeUID, fakeTimeout)
	if err != nil {
		server.Close()

		return nil, nil, nil, err
	}
	closeAll := func() {
		server.Close()
		conn.Close()
	}

	return conn, bus, closeAll, nil
}

// NoReply leaves a call unanswered.
func NoReply(Message) FakeReply { return FakeReply{Skip: true} }

// SignalMessage builds a signal as a daemon would deliver it.
func SignalMessage(objectPath, iface, member string, body *Encoder, sig string) Message {
	msg := Message{
		kind:   signal,
		serial: 77,
		Path:   objectPath,
		Iface:  iface,
		Member: member,
		Sig:    sig,
	}
	if body != nil {
		msg.Body = body.Buf
	}

	return msg
}

// Calls returns a copy of the calls the daemon has received.
func (b *FakeBus) Calls() []Message {
	b.mu.Lock()
	defer b.mu.Unlock()

	return append([]Message(nil), b.calls...)
}

// ServeFake listens on a Unix socket and answers every client with handler.
// It returns the bus address and a function that stops the listener.
func ServeFake(handler func(Message) FakeReply) (string, func(), error) {
	dir, err := os.MkdirTemp("", "d")
	if err != nil {
		return "", nil, err
	}

	listener, err := net.Listen("unix", filepath.Join(dir, "b"))
	if err != nil {
		os.RemoveAll(dir)

		return "", nil, err
	}

	go func() {
		for {
			nc, err := listener.Accept()
			if err != nil {
				return
			}
			bus := &FakeBus{handler: handler}
			go bus.serve(nc)
		}
	}()

	stop := func() {
		listener.Close()
		os.RemoveAll(dir)
	}

	return "unix:path=" + filepath.Join(dir, "b"), stop, nil
}

// CloseTransport closes the socket under the connection, as a crash would.
func (c *Conn) CloseTransport() { c.nc.Close() }

// Fail marks the connection as broken, as a transport error would.
func (c *Conn) Fail(err error) { c.failure = err }

// Messages returns the recorded calls to member.
func (b *FakeBus) Messages(member string) []Message {
	var out []Message
	for _, call := range b.Calls() {
		if call.Member == member {
			out = append(out, call)
		}
	}

	return out
}

// Members lists the recorded call names in order, without the daemon's own.
func (b *FakeBus) Members() []string {
	var out []string
	for _, call := range b.Calls() {
		if call.Member != "Hello" && call.Member != "AddMatch" {
			out = append(out, call.Member)
		}
	}

	return out
}
