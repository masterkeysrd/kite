package dbus

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// ErrUnsupportedPlatform is returned when dialing the Linux session bus on non-Linux systems.
var ErrUnsupportedPlatform = errors.New("dbus: unsupported platform")

// Standard D-Bus service, interface, and error constants.
const (
	Service             = "org.freedesktop.DBus"
	Path                = ObjectPath("/org/freedesktop/DBus")
	Interface           = "org.freedesktop.DBus"
	PropsInterface      = "org.freedesktop.DBus.Properties"
	IntrospectInterface = "org.freedesktop.DBus.Introspectable"

	ErrUnknownMethod    = "org.freedesktop.DBus.Error.UnknownMethod"
	ErrUnknownProperty  = "org.freedesktop.DBus.Error.UnknownProperty"
	ErrInvalidArgs      = "org.freedesktop.DBus.Error.InvalidArgs"
	ErrPropertyReadOnly = "org.freedesktop.DBus.Error.PropertyReadOnly"
	ErrFailed           = "org.freedesktop.DBus.Error.Failed"

	DefaultCallTimeout = 5 * time.Second
)

// MethodHandler handles an incoming D-Bus method call and returns either a
// reply signature/body or a D-Bus error name/message.
type MethodHandler func(msg Message) (replySig Signature, replyBody []byte, errName, errMsg string)

// SignalHandler handles an incoming D-Bus signal message.
type SignalHandler func(msg Message)

// Conn is a multiplexed pure-Go D-Bus client/service connection.
type Conn struct {
	conn       net.Conn
	reader     *bufio.Reader
	uniqueName string

	writeMu sync.Mutex
	serial  atomic.Uint32

	pendingMu sync.Mutex
	pending   map[uint32]chan Message

	handlerMu  sync.RWMutex
	onMethod   MethodHandler
	onSignal   SignalHandler

	closed atomic.Bool
	done   chan struct{}
}

// NewConn wraps an authenticated D-Bus stream, starts its reader goroutine,
// and completes the org.freedesktop.DBus.Hello handshake.
func NewConn(nc net.Conn, br *bufio.Reader) (*Conn, error) {
	c := &Conn{
		conn:    nc,
		reader:  br,
		pending: make(map[uint32]chan Message),
		done:    make(chan struct{}),
	}
	go c.readLoop()

	reply, err := c.Call(Service, Path, Interface, "Hello", "", nil)
	if err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("dbus: Hello: %w", err)
	}
	if reply.Type == TypeError {
		_ = c.Close()
		return nil, fmt.Errorf("dbus: Hello error %s", reply.ErrorName)
	}
	unique, err := NewDecoder(reply.Body).ReadString()
	if err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("dbus: Hello reply: %w", err)
	}
	c.uniqueName = unique
	return c, nil
}

// UniqueName returns the unique bus name assigned by org.freedesktop.DBus.Hello.
func (c *Conn) UniqueName() string {
	return c.uniqueName
}

// Closed reports whether Close has been called.
func (c *Conn) Closed() bool {
	return c.closed.Load()
}

// SetMethodHandler installs the handler invoked for incoming method calls.
func (c *Conn) SetMethodHandler(fn MethodHandler) {
	c.handlerMu.Lock()
	c.onMethod = fn
	c.handlerMu.Unlock()
}

// SetSignalHandler installs the handler invoked for incoming signal messages.
func (c *Conn) SetSignalHandler(fn SignalHandler) {
	c.handlerMu.Lock()
	c.onSignal = fn
	c.handlerMu.Unlock()
}

// Call invokes a D-Bus method using DefaultCallTimeout.
func (c *Conn) Call(dest string, path ObjectPath, iface, member string, sig Signature, body []byte) (Message, error) {
	return c.CallWithTimeout(dest, path, iface, member, sig, body, DefaultCallTimeout)
}

// CallWithTimeout invokes a D-Bus method and waits up to timeout for a reply.
func (c *Conn) CallWithTimeout(dest string, path ObjectPath, iface, member string, sig Signature, body []byte, timeout time.Duration) (Message, error) {
	serial := c.nextSerial()
	ch := make(chan Message, 1)
	c.pendingMu.Lock()
	if c.closed.Load() {
		c.pendingMu.Unlock()
		return Message{}, net.ErrClosed
	}
	c.pending[serial] = ch
	c.pendingMu.Unlock()

	err := c.WriteMessage(Message{
		Type:        TypeMethodCall,
		Serial:      serial,
		Destination: dest,
		Path:        path,
		Interface:   iface,
		Member:      member,
		Signature:   sig,
		Body:        body,
	})
	if err != nil {
		c.pendingMu.Lock()
		delete(c.pending, serial)
		c.pendingMu.Unlock()
		return Message{}, err
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case reply, ok := <-ch:
		if !ok {
			return Message{}, net.ErrClosed
		}
		return reply, nil
	case <-timer.C:
		c.pendingMu.Lock()
		delete(c.pending, serial)
		c.pendingMu.Unlock()
		return Message{}, fmt.Errorf("dbus: timeout waiting for %s.%s", iface, member)
	case <-c.done:
		return Message{}, net.ErrClosed
	}
}

// AddMatch registers a D-Bus signal match rule with the bus daemon.
func (c *Conn) AddMatch(rule string, timeout time.Duration) error {
	e := NewEncoder()
	e.WriteString(rule)
	_, err := c.CallWithTimeout(Service, Path, Interface, "AddMatch", "s", e.Bytes(), timeout)
	return err
}

// EmitSignal sends a D-Bus signal message.
func (c *Conn) EmitSignal(path ObjectPath, iface, member string, sig Signature, body []byte) {
	if c.closed.Load() {
		return
	}
	_ = c.WriteMessage(Message{
		Type:      TypeSignal,
		Path:      path,
		Interface: iface,
		Member:    member,
		Signature: sig,
		Body:      body,
	})
}

// WriteMessage marshals and writes msg to the underlying connection.
func (c *Conn) WriteMessage(msg Message) error {
	if msg.Serial == 0 {
		msg.Serial = c.nextSerial()
	}
	wire, err := MarshalMessage(msg)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closed.Load() {
		return net.ErrClosed
	}
	_, err = c.conn.Write(wire)
	return err
}

// Close closes the underlying connection and waits for the reader loop to exit.
func (c *Conn) Close() error {
	if c.closed.Swap(true) {
		<-c.done
		return nil
	}
	c.failAllPending()
	err := c.conn.Close()
	<-c.done
	return err
}

func (c *Conn) nextSerial() uint32 {
	for {
		s := c.serial.Add(1)
		if s != 0 {
			return s
		}
	}
}

func (c *Conn) failAllPending() {
	c.pendingMu.Lock()
	for serial, ch := range c.pending {
		delete(c.pending, serial)
		close(ch)
	}
	c.pendingMu.Unlock()
}

func (c *Conn) readLoop() {
	defer func() {
		c.failAllPending()
		close(c.done)
	}()
	for {
		msg, err := ReadMessage(c.reader)
		if err != nil {
			if err == io.EOF || c.closed.Load() {
				return
			}
			return
		}
		c.handleMessage(msg)
	}
}

func (c *Conn) handleMessage(msg Message) {
	switch msg.Type {
	case TypeMethodReturn, TypeError:
		if msg.ReplySerial != 0 {
			c.pendingMu.Lock()
			ch := c.pending[msg.ReplySerial]
			if ch != nil {
				delete(c.pending, msg.ReplySerial)
			}
			c.pendingMu.Unlock()
			if ch != nil {
				ch <- msg
			}
		}
	case TypeSignal:
		c.handlerMu.RLock()
		fn := c.onSignal
		c.handlerMu.RUnlock()
		if fn != nil {
			fn(msg)
		}
	case TypeMethodCall:
		c.handlerMu.RLock()
		fn := c.onMethod
		c.handlerMu.RUnlock()
		var (
			replySig  Signature
			replyBody []byte
			errName   string
			errMsg    string
		)
		if fn != nil {
			replySig, replyBody, errName, errMsg = fn(msg)
		} else {
			errName = ErrUnknownMethod
			errMsg = fmt.Sprintf("unknown method %s.%s on %s", msg.Interface, msg.Member, msg.Path)
		}
		if msg.Flags&FlagNoReplyExpected != 0 {
			return
		}
		if errName != "" {
			e := NewEncoder()
			e.WriteString(errMsg)
			_ = c.WriteMessage(Message{
				Type:        TypeError,
				Destination: msg.Sender,
				ReplySerial: msg.Serial,
				ErrorName:   errName,
				Signature:   "s",
				Body:        e.Bytes(),
			})
			return
		}
		_ = c.WriteMessage(Message{
			Type:        TypeMethodReturn,
			Destination: msg.Sender,
			ReplySerial: msg.Serial,
			Signature:   replySig,
			Body:        replyBody,
		})
	}
}
