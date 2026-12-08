//go:build linux

package sni

import (
	"github.com/masterkeysrd/kite/internal/linux/dbus"
	"github.com/masterkeysrd/kite/internal/xdg"
)

// New connects to the D-Bus session bus, exports a StatusNotifierItem and
// com.canonical.dbusmenu service, and registers with org.kde.StatusNotifierWatcher.
func New() (*Item, error) {
	conn, err := dbus.DialSession()
	if err != nil {
		return nil, err
	}
	it, err := newItemFromDBusConn(conn)
	if err != nil {
		return nil, err
	}
	it.initDesktopTheme()
	return it, nil
}

func (it *Item) initDesktopTheme() {
	_ = it.conn.AddMatch(xdg.PortalSettingsMatchRule, xdg.PortalQueryTimeout)

	xdgDesktop := xdg.CurrentDesktop()
	dark, ok := xdg.QueryPortalColorScheme(it.conn)
	if !ok {
		dark = xdg.DetectDarkSchemeFallback(xdgDesktop)
	}
	it.SetDarkTheme(isDarkTrayBar(dark, xdgDesktop), dark)
}
