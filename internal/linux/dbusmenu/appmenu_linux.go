//go:build linux

package dbusmenu

import (
	"time"

	"github.com/masterkeysrd/kite/internal/linux/dbus"
	"github.com/masterkeysrd/kite/internal/xdg"
)

// HasAppMenuRegistrar reports whether an active com.canonical.AppMenu.Registrar
// owner (such as KDE Plasma's Global Menu daemon) is currently listening on the
// D-Bus session bus.
func HasAppMenuRegistrar() bool {
	conn, err := dbus.DialSession()
	if err != nil {
		return false
	}
	defer func() { _ = conn.Close() }()
	enc := dbus.NewEncoder()
	enc.WriteString(appMenuRegistrarService)
	reply, err := conn.CallWithTimeout(
		dbus.Service,
		dbus.Path,
		dbus.Interface,
		"NameHasOwner",
		"s",
		enc.Bytes(),
		150*time.Millisecond,
	)
	if err != nil {
		return false
	}
	hasOwner, err := dbus.NewDecoder(reply.Body).ReadBool()
	return err == nil && hasOwner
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
