package sni

import (
	"sync/atomic"

	"github.com/masterkeysrd/kite/internal/linux/dbus"
)

// SupportWatcher follows whether a StatusNotifierWatcher, the tray host, owns
// its bus name, and reports every change. It lets the app learn that a tray
// appeared or went away while it runs.
type SupportWatcher struct {
	conn     *dbus.Conn
	present  atomic.Bool
	onChange func(present bool)
}

// Present reports whether a tray host currently owns its bus name.
func (w *SupportWatcher) Present() bool {
	return w != nil && w.present.Load()
}

// Close stops watching and closes the D-Bus connection.
func (w *SupportWatcher) Close() error {
	if w == nil || w.conn == nil {
		return nil
	}
	return w.conn.Close()
}

func (w *SupportWatcher) handleSignal(msg dbus.Message) {
	present, ok := watcherOwnerChange(msg)
	if !ok {
		return
	}
	if w.present.Swap(present) != present && w.onChange != nil {
		w.onChange(present)
	}
}

// watcherOwnerChange decodes a NameOwnerChanged signal for the watcher name.
// ok is false for any other message.
func watcherOwnerChange(msg dbus.Message) (present, ok bool) {
	if msg.Type != dbus.TypeSignal || msg.Interface != dbus.Interface ||
		msg.Member != "NameOwnerChanged" {
		return false, false
	}
	d := dbus.NewDecoder(msg.Body)
	name, err := d.ReadString()
	if err != nil || name != sniWatcherService {
		return false, false
	}
	if _, err = d.ReadString(); err != nil {
		return false, false
	}
	newOwner, err := d.ReadString()
	if err != nil {
		return false, false
	}
	return newOwner != "", true
}
