package dbusmenu

import (
	"bufio"
	"fmt"
	"net"
	"sync"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/linux/dbus"
	"github.com/masterkeysrd/kite/internal/xdg"
)

const (
	appMenuRegistrarService   = "com.canonical.AppMenu.Registrar"
	appMenuRegistrarPath      = dbus.ObjectPath("/com/canonical/AppMenu/Registrar")
	appMenuRegistrarInterface = "com.canonical.AppMenu.Registrar"
)

var appMenuSeq atomic.Uint64

// AppMenu exports a window's menu bar over D-Bus via com.canonical.dbusmenu for
// KDE Plasma's org_kde_kwin_appmenu (Wayland) and _KDE_NET_WM_APPMENU_* /
// com.canonical.AppMenu.Registrar (X11).
type AppMenu struct {
	conn       *dbus.Conn
	objectPath dbus.ObjectPath
	server     *Server

	stateMu    sync.RWMutex
	dispatcher func(func())
}

func newAppMenuWithConn(nc net.Conn, br *bufio.Reader) (*AppMenu, error) {
	conn, err := dbus.NewConn(nc, br)
	if err != nil {
		return nil, fmt.Errorf("dbusmenu: %w", err)
	}
	return newAppMenuFromDBusConn(conn), nil
}

func newAppMenuFromDBusConn(conn *dbus.Conn) *AppMenu {
	seq := appMenuSeq.Add(1)
	am := &AppMenu{
		conn:       conn,
		objectPath: dbus.ObjectPath(fmt.Sprintf("/MenuBar/%d", seq)),
		server:     NewServer(),
	}
	conn.SetMethodHandler(am.handleMethodCall)
	conn.SetSignalHandler(am.handleSignal)
	return am
}

// ServiceName returns the unique D-Bus bus name hosting this menu (e.g. ":1.42").
func (am *AppMenu) ServiceName() string {
	return am.conn.UniqueName()
}

// ObjectPath returns the D-Bus object path exporting com.canonical.dbusmenu.
func (am *AppMenu) ObjectPath() dbus.ObjectPath {
	return am.objectPath
}

// SetDispatcher configures the callback marshaler for D-Bus menu item clicks.
func (am *AppMenu) SetDispatcher(fn func(func())) {
	am.stateMu.Lock()
	am.dispatcher = fn
	am.stateMu.Unlock()
}

func (am *AppMenu) dispatch(fn func()) {
	if fn == nil {
		return
	}
	am.stateMu.RLock()
	d := am.dispatcher
	am.stateMu.RUnlock()
	if d != nil {
		d(fn)
		return
	}
	fn()
}

// SetMenu replaces the exported com.canonical.dbusmenu tree and emits LayoutUpdated.
func (am *AppMenu) SetMenu(m menu.Menu) {
	if am.conn.Closed() {
		return
	}
	rev := am.server.SetMenu(m)
	am.emitLayoutUpdated(rev)
}

// SetDarkTheme updates monochrome template icon tinting for menu items and
// emits LayoutUpdated if the menu changed.
func (am *AppMenu) SetDarkTheme(dark bool) {
	if am.conn.Closed() {
		return
	}
	if rev, changed := am.server.SetDarkIcons(dark); changed {
		am.emitLayoutUpdated(rev)
	}
}

func (am *AppMenu) emitLayoutUpdated(rev uint32) {
	e := dbus.NewEncoder()
	e.WriteUint32(rev)
	e.WriteInt32(0)
	am.conn.EmitSignal(am.objectPath, Interface, "LayoutUpdated", "ui", e.Bytes())
}

// RegisterX11Window best-effort registers windowID with com.canonical.AppMenu.Registrar.
func (am *AppMenu) RegisterX11Window(windowID uint32) {
	if am.conn.Closed() || windowID == 0 {
		return
	}
	e := dbus.NewEncoder()
	e.WriteUint32(windowID)
	e.WriteObjectPath(am.objectPath)
	_, _ = am.conn.CallWithTimeout(
		appMenuRegistrarService,
		appMenuRegistrarPath,
		appMenuRegistrarInterface,
		"RegisterWindow",
		"uo",
		e.Bytes(),
		xdg.PortalQueryTimeout,
	)
}

// UnregisterX11Window best-effort unregisters windowID from com.canonical.AppMenu.Registrar.
func (am *AppMenu) UnregisterX11Window(windowID uint32) {
	if am.conn.Closed() || windowID == 0 {
		return
	}
	e := dbus.NewEncoder()
	e.WriteUint32(windowID)
	_, _ = am.conn.CallWithTimeout(
		appMenuRegistrarService,
		appMenuRegistrarPath,
		appMenuRegistrarInterface,
		"UnregisterWindow",
		"u",
		e.Bytes(),
		xdg.PortalQueryTimeout,
	)
}

// Close closes the underlying D-Bus connection.
func (am *AppMenu) Close() error {
	return am.conn.Close()
}

func (am *AppMenu) handleSignal(msg dbus.Message) {
	if dark, matched := xdg.ParsePortalColorSchemeSignal(msg); matched {
		go am.SetDarkTheme(dark)
	}
}

func (am *AppMenu) handleMethodCall(msg dbus.Message) (dbus.Signature, []byte, string, string) {
	switch {
	case msg.Interface == dbus.IntrospectInterface && msg.Member == "Introspect":
		e := dbus.NewEncoder()
		e.WriteString(IntrospectXML)
		return "s", e.Bytes(), "", ""

	case msg.Interface == dbus.PropsInterface:
		return am.handlePropertiesCall(msg)

	case msg.Path == am.objectPath && msg.Interface == Interface:
		return am.server.HandleMethodCall(msg, am.dispatch)

	default:
		return "", nil, dbus.ErrUnknownMethod, fmt.Sprintf("unknown method %s.%s on %s", msg.Interface, msg.Member, msg.Path)
	}
}

func (am *AppMenu) handlePropertiesCall(msg dbus.Message) (dbus.Signature, []byte, string, string) {
	switch msg.Member {
	case "Get":
		d := dbus.NewDecoder(msg.Body)
		iface, err := d.ReadString()
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		propName, err := d.ReadString()
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		if msg.Path != am.objectPath || (iface != "" && iface != Interface) {
			return "", nil, dbus.ErrUnknownProperty, fmt.Sprintf("unknown interface %q on %s", iface, msg.Path)
		}
		props := am.server.Properties()
		val, exists := props[propName]
		if !exists {
			return "", nil, dbus.ErrUnknownProperty, fmt.Sprintf("unknown property %s.%s", iface, propName)
		}
		e := dbus.NewEncoder()
		if err := e.WriteVariant(val); err != nil {
			return "", nil, dbus.ErrFailed, err.Error()
		}
		return "v", e.Bytes(), "", ""

	case "GetAll":
		d := dbus.NewDecoder(msg.Body)
		iface, err := d.ReadString()
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		if msg.Path != am.objectPath || (iface != "" && iface != Interface) {
			return "", nil, dbus.ErrUnknownProperty, fmt.Sprintf("unknown interface %q on %s", iface, msg.Path)
		}
		e := dbus.NewEncoder()
		if err := e.WriteValue("a{sv}", am.server.Properties()); err != nil {
			return "", nil, dbus.ErrFailed, err.Error()
		}
		return "a{sv}", e.Bytes(), "", ""

	case "Set":
		return "", nil, dbus.ErrPropertyReadOnly, "properties are read-only"

	default:
		return "", nil, dbus.ErrUnknownMethod, fmt.Sprintf("unknown Properties method %q", msg.Member)
	}
}
