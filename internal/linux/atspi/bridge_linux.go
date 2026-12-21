//go:build linux

package atspi

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/internal/linux/dbus"
)

// Bus names, paths and interfaces of the AT-SPI2 stack.
const (
	busService   = "org.a11y.Bus"
	busPath      = dbus.ObjectPath("/org/a11y/bus")
	busInterface = "org.a11y.Bus"

	registryService = "org.a11y.atspi.Registry"
	socketInterface = "org.a11y.atspi.Socket"

	rootPath   = dbus.ObjectPath("/org/a11y/atspi/accessible/root")
	nodePrefix = "/org/a11y/atspi/accessible/"
	nullPath   = dbus.ObjectPath("/org/a11y/atspi/null")

	objectEventInterface = "org.a11y.atspi.Event.Object"
	objectEventSignature = dbus.Signature("siiv(so)")

	// dialTimeout bounds every step of reaching the accessibility bus, so a
	// session without one stays quiet instead of stalling startup.
	dialTimeout = 2 * time.Second

	// Politeness values AT-SPI2 clients read from Announcement events.
	politenessPolite    = 1
	politenessAssertive = 2
)

var errNoAddress = errors.New("atspi: no usable accessibility bus address")

// connState is the progress of the lazy connection.
type connState uint8

const (
	stateIdle connState = iota
	stateConnecting
	stateReady
	stateFailed
)

// Bridge publishes an accessibility tree on the AT-SPI2 bus. It connects
// lazily on the first tree and stays idle, without an error, when the
// session has no accessibility bus.
type Bridge struct {
	cfg Config

	mu     sync.Mutex
	state  connState
	closed bool
	conn   *dbus.Conn
	// service is the unique bus name of conn, set before method calls arrive.
	service string
	tree    a11y.Tree
	index   map[a11y.NodeID]int
	parent  objectReference
}

// objectReference is the AT-SPI2 (so) pair naming one remote object.
type objectReference struct {
	service string
	path    dbus.ObjectPath
}

// New returns a bridge for one window. It does not touch D-Bus until the
// first tree arrives.
func New(cfg Config) *Bridge {
	return &Bridge{
		cfg:    cfg,
		index:  map[a11y.NodeID]int{},
		parent: objectReference{path: nullPath},
	}
}

// Update publishes the tree and signals a focus change.
func (b *Bridge) Update(tree a11y.Tree) {
	tree = tree.Clone()

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()

		return
	}

	previous := b.tree.Focused
	b.tree = tree
	b.index = indexNodes(tree)
	b.startConnectingLocked()
	conn := b.readyConnLocked()
	b.mu.Unlock()

	if conn != nil && previous != tree.Focused {
		b.emitFocusChange(conn, previous, tree.Focused)
	}
}

// Announce emits an Announcement event for the message.
func (b *Bridge) Announce(msg a11y.Announcement) {
	b.mu.Lock()
	conn := b.readyConnLocked()
	b.mu.Unlock()

	if conn == nil || msg.Text == "" {
		return
	}

	politeness := int32(politenessPolite)
	if msg.HighPriority {
		politeness = politenessAssertive
	}

	b.emitObjectEvent(conn, rootPath, "Announcement", "", politeness, msg.Text)
}

// Close leaves the accessibility bus. A connection still being dialled
// closes itself when it finishes, so Close never waits on the network.
func (b *Bridge) Close() {
	b.mu.Lock()
	b.closed = true
	conn := b.conn
	b.conn = nil
	b.state = stateFailed
	b.mu.Unlock()

	if conn != nil {
		_ = conn.Close()
	}
}

// indexNodes maps every node to its position in the tree.
func indexNodes(tree a11y.Tree) map[a11y.NodeID]int {
	index := make(map[a11y.NodeID]int, len(tree.Nodes))

	for position, node := range tree.Nodes {
		index[node.ID] = position
	}

	return index
}

// readyConnLocked returns the connection once the bridge is registered.
func (b *Bridge) readyConnLocked() *dbus.Conn {
	if b.state != stateReady {
		return nil
	}

	return b.conn
}

// startConnectingLocked begins the one connection attempt.
func (b *Bridge) startConnectingLocked() {
	if b.state != stateIdle {
		return
	}

	b.state = stateConnecting

	go b.connect()
}

// connect dials the accessibility bus and registers the application root.
func (b *Bridge) connect() {
	conn, err := dialAccessibilityBus()
	if err != nil {
		b.fail(nil)

		return
	}

	b.mu.Lock()
	b.service = conn.UniqueName()
	b.mu.Unlock()

	conn.SetMethodHandler(b.handleMethod)

	parent, err := embedApplication(conn)
	if err != nil {
		b.fail(conn)

		return
	}

	b.mu.Lock()
	if b.closed {
		b.state = stateFailed
		b.mu.Unlock()
		_ = conn.Close()

		return
	}

	b.conn = conn
	b.parent = parent
	b.state = stateReady
	focused := b.tree.Focused
	b.mu.Unlock()

	if focused != 0 {
		b.emitFocusChange(conn, 0, focused)
	}
}

// fail records that no accessibility bus is available.
func (b *Bridge) fail(conn *dbus.Conn) {
	b.mu.Lock()
	b.state = stateFailed
	b.mu.Unlock()

	if conn != nil {
		_ = conn.Close()
	}
}

// dialAccessibilityBus asks the session bus for the accessibility bus
// address and connects to it.
func dialAccessibilityBus() (*dbus.Conn, error) {
	session, err := dbus.DialSession()
	if err != nil {
		return nil, err
	}

	defer func() { _ = session.Close() }()

	reply, err := session.CallWithTimeout(
		busService, busPath, busInterface, "GetAddress", "", nil, dialTimeout,
	)
	if err != nil {
		return nil, err
	}

	if reply.Type == dbus.TypeError {
		return nil, fmt.Errorf("atspi: GetAddress: %s", reply.ErrorName)
	}

	address, err := dbus.NewDecoder(reply.Body).ReadString()
	if err != nil {
		return nil, fmt.Errorf("atspi: GetAddress reply: %w", err)
	}

	return dialAddress(address)
}

// dialAddress connects to the first usable entry of a bus address.
func dialAddress(address string) (*dbus.Conn, error) {
	entries, err := dbus.ParseBusAddress(address)
	if err != nil {
		return nil, err
	}

	lastErr := errNoAddress

	for _, entry := range entries {
		conn, err := dialEntry(entry)
		if err == nil {
			return conn, nil
		}

		lastErr = err
	}

	return nil, lastErr
}

// dialEntry connects to one unix socket entry and authenticates.
func dialEntry(entry dbus.BusAddress) (*dbus.Conn, error) {
	network := entry.Params["path"]
	if network == "" && entry.Params["abstract"] != "" {
		network = "@" + entry.Params["abstract"]
	}

	if entry.Transport != "unix" || network == "" {
		return nil, fmt.Errorf("atspi: unsupported bus address %q", entry.Transport)
	}

	nc, err := net.DialTimeout("unix", network, dialTimeout)
	if err != nil {
		return nil, err
	}

	reader, err := dbus.AuthenticateExternal(nc, os.Getuid())
	if err != nil {
		_ = nc.Close()

		return nil, err
	}

	return dbus.NewConn(nc, reader)
}

// embedApplication registers the application root with the AT-SPI registry
// and returns the desktop object that becomes its parent.
func embedApplication(conn *dbus.Conn) (objectReference, error) {
	enc := dbus.NewEncoder()
	encodeReference(enc, objectReference{service: conn.UniqueName(), path: rootPath})

	reply, err := conn.CallWithTimeout(
		registryService, rootPath, socketInterface, "Embed", "(so)", enc.Bytes(), dialTimeout,
	)
	if err != nil {
		return objectReference{}, err
	}

	if reply.Type == dbus.TypeError {
		return objectReference{}, fmt.Errorf("atspi: Embed: %s", reply.ErrorName)
	}

	return decodeReference(dbus.NewDecoder(reply.Body))
}

// encodeReference writes a (so) pair.
func encodeReference(enc *dbus.Encoder, ref objectReference) {
	enc.WriteStruct(func(enc *dbus.Encoder) {
		enc.WriteString(ref.service)
		enc.WriteObjectPath(ref.path)
	})
}

// decodeReference reads a (so) pair.
func decodeReference(dec *dbus.Decoder) (objectReference, error) {
	var ref objectReference

	err := dec.ReadStruct(func(dec *dbus.Decoder) error {
		service, err := dec.ReadString()
		if err != nil {
			return err
		}

		path, err := dec.ReadObjectPath()
		if err != nil {
			return err
		}

		ref = objectReference{service: service, path: path}

		return nil
	})

	return ref, err
}

// nodePath returns the object path of a node.
func nodePath(id a11y.NodeID) dbus.ObjectPath {
	return dbus.ObjectPath(nodePrefix + strconv.FormatUint(uint64(id), 10))
}

// emitFocusChange signals the node that lost focus and the one that gained it.
func (b *Bridge) emitFocusChange(conn *dbus.Conn, lost, gained a11y.NodeID) {
	if lost != 0 {
		b.emitObjectEvent(conn, nodePath(lost), "StateChanged", "focused", 0, int32(0))
	}

	if gained != 0 {
		b.emitObjectEvent(conn, nodePath(gained), "StateChanged", "focused", 1, int32(0))
	}
}

// emitObjectEvent sends one org.a11y.atspi.Event.Object signal. data is the
// event's variant payload: an int32 or a string.
func (b *Bridge) emitObjectEvent(
	conn *dbus.Conn,
	path dbus.ObjectPath,
	member string,
	detail string,
	detail1 int32,
	data any,
) {
	enc := dbus.NewEncoder()
	enc.WriteString(detail)
	enc.WriteInt32(detail1)
	enc.WriteInt32(0)

	signature := "i"
	if _, isText := data.(string); isText {
		signature = "s"
	}

	if err := enc.WriteVariant(dbus.Variant{Signature: signature, Value: data}); err != nil {
		return
	}

	encodeReference(enc, objectReference{service: conn.UniqueName(), path: rootPath})
	conn.EmitSignal(path, objectEventInterface, member, objectEventSignature, enc.Bytes())
}
