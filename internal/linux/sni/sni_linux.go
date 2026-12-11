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

// Available reports whether the session has a system tray: a running
// org.kde.StatusNotifierWatcher. Stock GNOME has none without the
// AppIndicator extension.
func Available() bool {
	conn, err := dbus.DialSession()
	if err != nil {
		return false
	}
	defer conn.Close()
	return watcherPresent(conn)
}

// WatchSupport starts following the tray host on the D-Bus session bus.
// onChange runs on the bus reader goroutine each time a StatusNotifierWatcher
// appears or disappears and must not block. The watcher reports the current
// state through [SupportWatcher.Present] right away.
func WatchSupport(onChange func(present bool)) (*SupportWatcher, error) {
	conn, err := dbus.DialSession()
	if err != nil {
		return nil, err
	}
	w := &SupportWatcher{conn: conn, onChange: onChange}
	conn.SetSignalHandler(w.handleSignal)
	err = conn.AddMatch(
		"type='signal',interface='org.freedesktop.DBus',member='NameOwnerChanged',"+
			"arg0='"+sniWatcherService+"'",
		dbus.DefaultCallTimeout,
	)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	w.present.Store(watcherPresent(conn))
	return w, nil
}

func (it *Item) initDesktopTheme(env xdg.Env) {
	_ = it.conn.AddMatch(xdg.PortalSettingsMatchRule, xdg.PortalQueryTimeout)

	dark, ok := xdg.QueryPortalColorScheme(it.conn)
	if !ok {
		dark = xdg.DetectDarkSchemeFallback(env.GTKTheme, env.CurrentDesktop)
	}
	it.SetDarkTheme(isDarkTrayBar(dark, env.CurrentDesktop), dark)
}
