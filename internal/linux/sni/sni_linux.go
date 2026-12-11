//go:build linux

package sni

import (
	"github.com/masterkeysrd/kite/internal/linux/dbus"
	"github.com/masterkeysrd/kite/internal/xdg"
)

// New connects to the D-Bus session bus, exports a StatusNotifierItem and
// com.canonical.dbusmenu service, and registers with org.kde.StatusNotifierWatcher.
// env is the captured process environment the desktop theme detection reads.
func New(env xdg.Env) (*Item, error) {
	conn, err := dbus.DialSession()
	if err != nil {
		return nil, err
	}
	it, err := newItemFromDBusConn(conn, env.CurrentDesktop)
	if err != nil {
		return nil, err
	}
	it.initDesktopTheme(env)
	return it, nil
}

func (it *Item) initDesktopTheme(env xdg.Env) {
	_ = it.conn.AddMatch(xdg.PortalSettingsMatchRule, xdg.PortalQueryTimeout)

	dark, ok := xdg.QueryPortalColorScheme(it.conn)
	if !ok {
		dark = xdg.DetectDarkSchemeFallback(env.GTKTheme, env.CurrentDesktop)
	}
	it.SetDarkTheme(isDarkTrayBar(dark, env.CurrentDesktop), dark)
}
