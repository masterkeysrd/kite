package dbusmenu

import (
	"sync/atomic"

	"github.com/masterkeysrd/kite/internal/linux/dbus"
)

// RegistrarWatcher follows whether a com.canonical.AppMenu.Registrar owner
// (such as KDE Plasma's Global Menu daemon) is on the D-Bus session bus, and
// reports every change. It lets a window track the registrar appearing and
// disappearing while it is open.
type RegistrarWatcher struct {
	conn     *dbus.Conn
	present  atomic.Bool
	onChange func(present bool)
}

// Present reports whether a registrar currently owns its bus name.
func (w *RegistrarWatcher) Present() bool {
	return w != nil && w.present.Load()
}

// Close stops watching and closes the D-Bus connection.
func (w *RegistrarWatcher) Close() error {
	if w == nil || w.conn == nil {
		return nil
	}
	return w.conn.Close()
}

func (w *RegistrarWatcher) handleSignal(msg dbus.Message) {
	present, ok := registrarOwnerChange(msg)
	if !ok {
		return
	}
	if w.present.Swap(present) != present && w.onChange != nil {
		w.onChange(present)
	}
}

// registrarOwnerChange decodes a NameOwnerChanged signal for the registrar
// name. ok is false for any other message.
func registrarOwnerChange(msg dbus.Message) (present, ok bool) {
	if msg.Type != dbus.TypeSignal || msg.Interface != dbus.Interface ||
		msg.Member != "NameOwnerChanged" {
		return false, false
	}
	d := dbus.NewDecoder(msg.Body)
	name, err := d.ReadString()
	if err != nil || name != appMenuRegistrarService {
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
