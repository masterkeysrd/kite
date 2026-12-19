package sni

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/internal/linux/dbus"
	"github.com/masterkeysrd/kite/internal/linux/dbusmenu"
	"github.com/masterkeysrd/kite/internal/xdg"
)

// ErrUnsupportedPlatform is returned by New on non-Linux platforms.
var ErrUnsupportedPlatform = errors.New("sni: unsupported platform")

const (
	sniInterface        = "org.kde.StatusNotifierItem"
	sniPath             = dbus.ObjectPath("/StatusNotifierItem")
	sniWatcherService   = "org.kde.StatusNotifierWatcher"
	sniWatcherPath      = dbus.ObjectPath("/StatusNotifierWatcher")
	sniWatcherInterface = "org.kde.StatusNotifierWatcher"
)

var busSeq atomic.Uint64

// Item implements [tray.Tray] over D-Bus using org.kde.StatusNotifierItem and
// com.canonical.dbusmenu.
type Item struct {
	conn    *dbus.Conn
	busName string
	itemID  string
	// desktop is XDG_CURRENT_DESKTOP, captured when the item was created.
	desktop string

	stateMu    sync.RWMutex
	title      string
	tooltip    string
	iconW      int32
	iconH      int32
	iconARGB   []byte
	lastIcon   tray.Icon
	hasIcon    bool
	trayDark   bool
	menuDark   bool
	onClick    func(tray.ClickEvent)
	dispatcher func(func())

	menu *dbusmenu.Server
}

var _ tray.Tray = (*Item)(nil)

func newItemWithConn(nc net.Conn, br *bufio.Reader) (*Item, error) {
	conn, err := dbus.NewConn(nc, br)
	if err != nil {
		return nil, fmt.Errorf("sni: %w", err)
	}
	return newItemFromDBusConn(conn, "")
}

// newItemFromDBusConn builds an item on conn. desktop is XDG_CURRENT_DESKTOP,
// which decides whether the tray panel is dark under a light color scheme.
func newItemFromDBusConn(conn *dbus.Conn, desktop string) (*Item, error) {
	seq := busSeq.Add(1)
	pid := os.Getpid()
	busName := fmt.Sprintf("org.kde.StatusNotifierItem-%d-%d", pid, seq)
	itemID := fmt.Sprintf("kite-%d-%d", pid, seq)

	it := &Item{
		conn:    conn,
		busName: busName,
		itemID:  itemID,
		desktop: desktop,
		menu:    dbusmenu.NewServer(),
	}
	conn.SetMethodHandler(it.handleMethodCall)
	conn.SetSignalHandler(it.handleSignal)

	if err := it.registerWatcher(); err != nil {
		_ = it.Close()
		return nil, err
	}
	return it, nil
}

func (it *Item) registerWatcher() error {
	reqEnc := dbus.NewEncoder()
	reqEnc.WriteString(it.busName)
	reqEnc.WriteUint32(0)
	reqReply, err := it.conn.Call(dbus.Service, dbus.Path, dbus.Interface, "RequestName", "su", reqEnc.Bytes())
	if err != nil {
		return fmt.Errorf("sni: dbus RequestName: %w", err)
	}
	if reqReply.Type == dbus.TypeError {
		return fmt.Errorf("sni: dbus RequestName error %s", reqReply.ErrorName)
	}

	_ = it.conn.AddMatch(
		"type='signal',interface='org.freedesktop.DBus',member='NameOwnerChanged',arg0='org.kde.StatusNotifierWatcher'",
		dbus.DefaultCallTimeout,
	)

	regEnc := dbus.NewEncoder()
	regEnc.WriteString(it.busName)
	regReply, err := it.conn.Call(sniWatcherService, sniWatcherPath, sniWatcherInterface, "RegisterStatusNotifierItem", "s", regEnc.Bytes())
	if err != nil {
		return fmt.Errorf("sni: RegisterStatusNotifierItem: %w", err)
	}
	if regReply.Type == dbus.TypeError {
		// On desktops without a StatusNotifierWatcher (e.g. stock GNOME without
		// the AppIndicator extension), degrade gracefully and stay subscribed to
		// NameOwnerChanged so the item registers automatically if one appears.
		if regReply.ErrorName == "org.freedesktop.DBus.Error.ServiceUnknown" ||
			regReply.ErrorName == "org.freedesktop.DBus.Error.NameHasNoOwner" {
			return nil
		}
		return fmt.Errorf("sni: StatusNotifierWatcher error (%s)", regReply.ErrorName)
	}
	return nil
}

// watcherPresent reports whether a StatusNotifierWatcher, the tray host, owns
// its bus name on conn.
func watcherPresent(conn *dbus.Conn) bool {
	enc := dbus.NewEncoder()
	enc.WriteString(sniWatcherService)
	reply, err := conn.Call(
		dbus.Service,
		dbus.Path,
		dbus.Interface,
		"NameHasOwner",
		"s",
		enc.Bytes(),
	)
	if err != nil || reply.Type == dbus.TypeError {
		return false
	}
	owned, err := dbus.NewDecoder(reply.Body).ReadBool()
	return err == nil && owned
}

// SetDispatcher configures a callback marshaler (such as a Wayland/X11 App loop
// poster) so tray click and menu callbacks run on the host's UI thread.
func (it *Item) SetDispatcher(fn func(func())) {
	it.stateMu.Lock()
	it.dispatcher = fn
	it.stateMu.Unlock()
}

func (it *Item) dispatch(fn func()) {
	if fn == nil {
		return
	}
	it.stateMu.RLock()
	d := it.dispatcher
	it.stateMu.RUnlock()
	if d != nil {
		d(fn)
		return
	}
	fn()
}

// SetIcon updates the StatusNotifierItem icon pixmap and emits NewIcon.
func (it *Item) SetIcon(icon tray.Icon) {
	if it.conn.Closed() {
		return
	}
	it.stateMu.RLock()
	trayDark := it.trayDark
	it.stateMu.RUnlock()

	tinted := dbusmenu.TintTemplateImage(icon.Image, icon.Template, trayDark)
	w, h, argb := EncodeSNIPixmap(tinted)

	it.stateMu.Lock()
	it.lastIcon = icon
	it.hasIcon = true
	it.iconW = w
	it.iconH = h
	it.iconARGB = argb
	it.stateMu.Unlock()
	it.conn.EmitSignal(sniPath, sniInterface, "NewIcon", "", nil)
}

// SetDarkTheme configures whether monochrome template icons are tinted for a
// dark tray bar and/or dark popup menu, re-encoding any active template icon
// and menu when the polarity changes.
func (it *Item) SetDarkTheme(trayDark, menuDark bool) {
	if it.conn.Closed() {
		return
	}
	it.stateMu.Lock()
	trayChanged := it.trayDark != trayDark
	it.trayDark = trayDark
	it.menuDark = menuDark
	hasIcon := it.hasIcon
	lastIcon := it.lastIcon
	it.stateMu.Unlock()

	if trayChanged && hasIcon && lastIcon.Template {
		tinted := dbusmenu.TintTemplateImage(lastIcon.Image, true, trayDark)
		w, h, argb := EncodeSNIPixmap(tinted)
		it.stateMu.Lock()
		if it.trayDark == trayDark && it.hasIcon && it.lastIcon.Template {
			it.iconW = w
			it.iconH = h
			it.iconARGB = argb
		}
		it.stateMu.Unlock()
		it.conn.EmitSignal(sniPath, sniInterface, "NewIcon", "", nil)
	}

	if rev, changed := it.menu.SetDarkIcons(menuDark); changed {
		e := dbus.NewEncoder()
		e.WriteUint32(rev)
		e.WriteInt32(0)
		it.conn.EmitSignal(dbusmenu.DefaultPath, dbusmenu.Interface, "LayoutUpdated", "ui", e.Bytes())
	}
}

// SetTitle updates the StatusNotifierItem title and emits NewTitle and XAyatanaNewLabel.
func (it *Item) SetTitle(title string) {
	if it.conn.Closed() {
		return
	}
	it.stateMu.Lock()
	it.title = title
	it.stateMu.Unlock()
	it.conn.EmitSignal(sniPath, sniInterface, "NewTitle", "", nil)
	e := dbus.NewEncoder()
	e.WriteString(title)
	e.WriteString("")
	it.conn.EmitSignal(sniPath, sniInterface, "XAyatanaNewLabel", "ss", e.Bytes())
}

// SetTooltip updates the StatusNotifierItem tooltip and emits NewToolTip.
func (it *Item) SetTooltip(tooltip string) {
	if it.conn.Closed() {
		return
	}
	it.stateMu.Lock()
	it.tooltip = tooltip
	it.stateMu.Unlock()
	it.conn.EmitSignal(sniPath, sniInterface, "NewToolTip", "", nil)
}

// SetMenu updates the com.canonical.dbusmenu tree and emits LayoutUpdated.
func (it *Item) SetMenu(m menu.Menu) {
	if it.conn.Closed() {
		return
	}
	rev := it.menu.SetMenu(m)
	e := dbus.NewEncoder()
	e.WriteUint32(rev)
	e.WriteInt32(0)
	it.conn.EmitSignal(dbusmenu.DefaultPath, dbusmenu.Interface, "LayoutUpdated", "ui", e.Bytes())
}

// OnClick registers the click callback invoked for Activate, SecondaryActivate,
// and ContextMenu calls from the StatusNotifierWatcher/tray host.
func (it *Item) OnClick(fn func(tray.ClickEvent)) {
	it.stateMu.Lock()
	it.onClick = fn
	it.stateMu.Unlock()
}

// Close closes the D-Bus connection and stops the reader goroutine.
func (it *Item) Close() error {
	return it.conn.Close()
}

func (it *Item) handleSignal(msg dbus.Message) {
	if msg.Interface == dbus.Interface && msg.Member == "NameOwnerChanged" {
		it.handleNameOwnerChanged(msg)
		return
	}
	if dark, matched := xdg.ParsePortalColorSchemeSignal(msg); matched {
		go it.SetDarkTheme(isDarkTrayBar(dark, it.desktop), dark)
	}
}

func (it *Item) handleNameOwnerChanged(msg dbus.Message) {
	d := dbus.NewDecoder(msg.Body)
	name, err := d.ReadString()
	if err != nil || name != sniWatcherService {
		return
	}
	if _, err = d.ReadString(); err != nil {
		return
	}
	newOwner, err := d.ReadString()
	if err != nil || newOwner == "" {
		return
	}
	go func() {
		if it.conn.Closed() {
			return
		}
		e := dbus.NewEncoder()
		e.WriteString(it.busName)
		_, _ = it.conn.Call(sniWatcherService, sniWatcherPath, sniWatcherInterface, "RegisterStatusNotifierItem", "s", e.Bytes())
	}()
}

func (it *Item) handleMethodCall(msg dbus.Message) (dbus.Signature, []byte, string, string) {
	switch {
	case msg.Interface == dbus.IntrospectInterface && msg.Member == "Introspect":
		xml := sniIntrospectXML
		if msg.Path == dbusmenu.DefaultPath {
			xml = dbusmenu.IntrospectXML
		}
		e := dbus.NewEncoder()
		e.WriteString(xml)
		return "s", e.Bytes(), "", ""

	case msg.Interface == dbus.PropsInterface:
		return it.handlePropertiesCall(msg)

	case msg.Path == sniPath && msg.Interface == sniInterface:
		return it.handleSNICall(msg)

	case msg.Path == dbusmenu.DefaultPath && msg.Interface == dbusmenu.Interface:
		return it.menu.HandleMethodCall(msg, it.dispatch)

	default:
		return "", nil, dbus.ErrUnknownMethod, fmt.Sprintf("unknown method %s.%s on %s", msg.Interface, msg.Member, msg.Path)
	}
}

func (it *Item) handleSNICall(msg dbus.Message) (dbus.Signature, []byte, string, string) {
	switch msg.Member {
	case "Activate":
		x, y, err := readXY(msg.Body)
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		it.triggerClick(mouse.ButtonLeft, x, y)
		return "", nil, "", ""
	case "SecondaryActivate":
		x, y, err := readXY(msg.Body)
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		it.triggerClick(mouse.ButtonMiddle, x, y)
		return "", nil, "", ""
	case "ContextMenu":
		x, y, err := readXY(msg.Body)
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		it.triggerClick(mouse.ButtonRight, x, y)
		return "", nil, "", ""
	case "Scroll":
		d := dbus.NewDecoder(msg.Body)
		if _, err := d.ReadInt32(); err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		if _, err := d.ReadString(); err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		return "", nil, "", ""
	default:
		return "", nil, dbus.ErrUnknownMethod, fmt.Sprintf("unknown method %s.%s", msg.Interface, msg.Member)
	}
}

func readXY(body []byte) (int32, int32, error) {
	d := dbus.NewDecoder(body)
	x, err := d.ReadInt32()
	if err != nil {
		return 0, 0, err
	}
	y, err := d.ReadInt32()
	if err != nil {
		return 0, 0, err
	}
	return x, y, nil
}

func (it *Item) triggerClick(btn mouse.Button, x, y int32) {
	it.stateMu.RLock()
	fn := it.onClick
	it.stateMu.RUnlock()
	if fn == nil {
		return
	}
	ev := tray.ClickEvent{
		Button: btn,
		Anchor: geom.Rect{
			Origin: geom.Point{X: float32(x), Y: float32(y)},
		},
		HasAnchor: x != 0 || y != 0,
	}
	it.dispatch(func() {
		fn(ev)
	})
}

func (it *Item) sniProperties() map[string]dbus.Variant {
	it.stateMu.RLock()
	title := it.title
	tooltip := it.tooltip
	w := it.iconW
	h := it.iconH
	var argb []byte
	if len(it.iconARGB) > 0 {
		argb = make([]byte, len(it.iconARGB))
		copy(argb, it.iconARGB)
	}
	it.stateMu.RUnlock()

	var pixmaps []any
	if w > 0 && h > 0 && len(argb) > 0 {
		pixmaps = []any{[]any{w, h, argb}}
	}

	return map[string]dbus.Variant{
		"Category":            {Signature: "s", Value: "ApplicationStatus"},
		"Id":                  {Signature: "s", Value: it.itemID},
		"Title":               {Signature: "s", Value: title},
		"Status":              {Signature: "s", Value: "Active"},
		"WindowId":            {Signature: "u", Value: uint32(0)},
		"IconThemePath":       {Signature: "s", Value: ""},
		"IconName":            {Signature: "s", Value: ""},
		"IconPixmap":          {Signature: "a(iiay)", Value: pixmaps},
		"OverlayIconName":     {Signature: "s", Value: ""},
		"OverlayIconPixmap":   {Signature: "a(iiay)", Value: []any(nil)},
		"AttentionIconName":   {Signature: "s", Value: ""},
		"AttentionIconPixmap": {Signature: "a(iiay)", Value: []any(nil)},
		"AttentionMovieName":  {Signature: "s", Value: ""},
		"ToolTip":             {Signature: "(sa(iiay)ss)", Value: []any{"", []any(nil), tooltip, ""}},
		"ItemIsMenu":          {Signature: "b", Value: false},
		"Menu":                {Signature: "o", Value: dbusmenu.DefaultPath},
		"XAyatanaLabel":       {Signature: "s", Value: title},
		"XAyatanaLabelGuide":  {Signature: "s", Value: ""},
	}
}

func (it *Item) propsForPath(path dbus.ObjectPath, iface string) (map[string]dbus.Variant, bool) {
	switch path {
	case sniPath:
		if iface == "" || iface == sniInterface {
			return it.sniProperties(), true
		}
		return nil, false
	case dbusmenu.DefaultPath:
		if iface == "" || iface == dbusmenu.Interface {
			return it.menu.Properties(), true
		}
		return nil, false
	default:
		return nil, false
	}
}

func (it *Item) handlePropertiesCall(msg dbus.Message) (dbus.Signature, []byte, string, string) {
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
		props, ok := it.propsForPath(msg.Path, iface)
		if !ok {
			return "", nil, dbus.ErrUnknownProperty, fmt.Sprintf("unknown interface %q on %s", iface, msg.Path)
		}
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
		props, ok := it.propsForPath(msg.Path, iface)
		if !ok {
			return "", nil, dbus.ErrUnknownProperty, fmt.Sprintf("unknown interface %q on %s", iface, msg.Path)
		}
		e := dbus.NewEncoder()
		if err := e.WriteValue("a{sv}", props); err != nil {
			return "", nil, dbus.ErrFailed, err.Error()
		}
		return "a{sv}", e.Bytes(), "", ""

	case "Set":
		return "", nil, dbus.ErrPropertyReadOnly, "properties are read-only"

	default:
		return "", nil, dbus.ErrUnknownMethod, fmt.Sprintf("unknown Properties method %q", msg.Member)
	}
}

const sniIntrospectXML = `<node>
  <interface name="org.freedesktop.DBus.Introspectable">
    <method name="Introspect">
      <arg name="xml_data" type="s" direction="out"/>
    </method>
  </interface>
  <interface name="org.freedesktop.DBus.Properties">
    <method name="Get">
      <arg name="interface_name" type="s" direction="in"/>
      <arg name="property_name" type="s" direction="in"/>
      <arg name="value" type="v" direction="out"/>
    </method>
    <method name="GetAll">
      <arg name="interface_name" type="s" direction="in"/>
      <arg name="properties" type="a{sv}" direction="out"/>
    </method>
    <method name="Set">
      <arg name="interface_name" type="s" direction="in"/>
      <arg name="property_name" type="s" direction="in"/>
      <arg name="value" type="v" direction="in"/>
    </method>
    <signal name="PropertiesChanged">
      <arg name="interface_name" type="s"/>
      <arg name="changed_properties" type="a{sv}"/>
      <arg name="invalidated_properties" type="as"/>
    </signal>
  </interface>
  <interface name="org.kde.StatusNotifierItem">
    <property name="Category" type="s" access="read"/>
    <property name="Id" type="s" access="read"/>
    <property name="Title" type="s" access="read"/>
    <property name="Status" type="s" access="read"/>
    <property name="WindowId" type="u" access="read"/>
    <property name="IconThemePath" type="s" access="read"/>
    <property name="IconName" type="s" access="read"/>
    <property name="IconPixmap" type="a(iiay)" access="read"/>
    <property name="OverlayIconName" type="s" access="read"/>
    <property name="OverlayIconPixmap" type="a(iiay)" access="read"/>
    <property name="AttentionIconName" type="s" access="read"/>
    <property name="AttentionIconPixmap" type="a(iiay)" access="read"/>
    <property name="AttentionMovieName" type="s" access="read"/>
    <property name="ToolTip" type="(sa(iiay)ss)" access="read"/>
    <property name="ItemIsMenu" type="b" access="read"/>
    <property name="Menu" type="o" access="read"/>
    <property name="XAyatanaLabel" type="s" access="read"/>
    <property name="XAyatanaLabelGuide" type="s" access="read"/>
    <method name="Activate">
      <arg name="x" type="i" direction="in"/>
      <arg name="y" type="i" direction="in"/>
    </method>
    <method name="SecondaryActivate">
      <arg name="x" type="i" direction="in"/>
      <arg name="y" type="i" direction="in"/>
    </method>
    <method name="ContextMenu">
      <arg name="x" type="i" direction="in"/>
      <arg name="y" type="i" direction="in"/>
    </method>
    <method name="Scroll">
      <arg name="delta" type="i" direction="in"/>
      <arg name="orientation" type="s" direction="in"/>
    </method>
    <signal name="NewTitle"/>
    <signal name="NewIcon"/>
    <signal name="NewAttentionIcon"/>
    <signal name="NewOverlayIcon"/>
    <signal name="NewToolTip"/>
    <signal name="NewStatus">
      <arg name="status" type="s"/>
    </signal>
    <signal name="XAyatanaNewLabel">
      <arg name="label" type="s"/>
      <arg name="guide" type="s"/>
    </signal>
  </interface>
</node>`
