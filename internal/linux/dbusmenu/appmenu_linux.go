//go:build linux

package dbusmenu

import (
	"time"

	"github.com/masterkeysrd/kite/internal/linux/dbus"
	"github.com/masterkeysrd/kite/internal/xdg"
)

// registrarMatchRule selects the signal that reports the Global Menu
// registrar gaining or losing its bus name owner.
const registrarMatchRule = "type='signal',interface='org.freedesktop.DBus'," +
	"member='NameOwnerChanged',arg0='" + appMenuRegistrarService + "'"

// registrarQueryTimeout bounds the D-Bus calls the watcher makes.
const registrarQueryTimeout = 150 * time.Millisecond

// HasAppMenuRegistrar reports whether an active com.canonical.AppMenu.Registrar
// owner (such as KDE Plasma's Global Menu daemon) is currently listening on the
// D-Bus session bus.
func HasAppMenuRegistrar() bool {
	conn, err := dbus.DialSession()
	if err != nil {
		return false
	}
	defer func() { _ = conn.Close() }()
	return registrarHasOwner(conn)
}

func registrarHasOwner(conn *dbus.Conn) bool {
	enc := dbus.NewEncoder()
	enc.WriteString(appMenuRegistrarService)
	reply, err := conn.CallWithTimeout(
		dbus.Service,
		dbus.Path,
		dbus.Interface,
		"NameHasOwner",
		"s",
		enc.Bytes(),
		registrarQueryTimeout,
	)
	if err != nil {
		return false
	}
	hasOwner, err := dbus.NewDecoder(reply.Body).ReadBool()
	return err == nil && hasOwner
}

// WatchAppMenuRegistrar starts following the Global Menu registrar on the
// D-Bus session bus. onChange runs on the bus reader goroutine each time the
// registrar appears or disappears, in order, and must not block. The watcher
// reports the current state through [RegistrarWatcher.Present] right away.
func WatchAppMenuRegistrar(onChange func(present bool)) (*RegistrarWatcher, error) {
	conn, err := dbus.DialSession()
	if err != nil {
		return nil, err
	}
	w := &RegistrarWatcher{conn: conn, onChange: onChange}
	conn.SetSignalHandler(w.handleSignal)
	if err := conn.AddMatch(registrarMatchRule, registrarQueryTimeout); err != nil {
		_ = conn.Close()
		return nil, err
	}
	w.present.Store(registrarHasOwner(conn))
	return w, nil
}

// NewAppMenu connects to the D-Bus session bus and exports a com.canonical.dbusmenu
// service for a window's application menu bar (KDE Wayland org_kde_kwin_appmenu
// and X11 _KDE_NET_WM_APPMENU_* / com.canonical.AppMenu.Registrar). env is the
// captured process environment the desktop theme detection reads.
func NewAppMenu(env xdg.Env) (*AppMenu, error) {
	conn, err := dbus.DialSession()
	if err != nil {
		return nil, err
	}
	am := newAppMenuFromDBusConn(conn)
	am.initDesktopTheme(env)
	return am, nil
}

func (am *AppMenu) initDesktopTheme(env xdg.Env) {
	_ = am.conn.AddMatch(xdg.PortalSettingsMatchRule, xdg.PortalQueryTimeout)

	dark, ok := xdg.QueryPortalColorScheme(am.conn)
	if !ok {
		dark = xdg.DetectDarkSchemeFallback(env.GTKTheme, env.CurrentDesktop)
	}
	am.SetDarkTheme(dark)
}
