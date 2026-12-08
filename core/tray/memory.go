package tray

import (
	"sync"

	"github.com/masterkeysrd/kite/core/menu"
)

// MemoryTray is a thread-safe in-memory [Tray] implementation intended for
// unit and headless integration testing.
type MemoryTray struct {
	mu      sync.RWMutex
	icon    Icon
	title   string
	tooltip string
	menu    menu.Menu
	onClick func(ClickEvent)
	closed  bool
}

var _ Tray = (*MemoryTray)(nil)

// NewMemoryTray constructs a new open [MemoryTray].
func NewMemoryTray() *MemoryTray {
	return &MemoryTray{}
}

// SetIcon updates the tray icon unless the tray is closed.
func (t *MemoryTray) SetIcon(icon Icon) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.icon = icon
}

// SetTitle updates the tray title unless the tray is closed.
func (t *MemoryTray) SetTitle(title string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.title = title
}

// SetTooltip updates the tray tooltip unless the tray is closed.
func (t *MemoryTray) SetTooltip(tooltip string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.tooltip = tooltip
}

// SetMenu stores a deep clone of m unless the tray is closed.
func (t *MemoryTray) SetMenu(m menu.Menu) {
	cloned := m.Clone()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.menu = cloned
}

// OnClick registers the callback invoked when [MemoryTray.Click] is called,
// unless the tray is closed.
func (t *MemoryTray) OnClick(fn func(ClickEvent)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.onClick = fn
}

// Close marks the tray closed and clears any registered click callback.
// Subsequent calls are idempotent no-ops.
func (t *MemoryTray) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	t.onClick = nil
	return nil
}

// Icon returns the current icon.
func (t *MemoryTray) Icon() Icon {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.icon
}

// Title returns the current title.
func (t *MemoryTray) Title() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.title
}

// Tooltip returns the current tooltip.
func (t *MemoryTray) Tooltip() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.tooltip
}

// Menu returns a deep clone of the current menu.
func (t *MemoryTray) Menu() menu.Menu {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.menu.Clone()
}

// Closed reports whether Close has been called.
func (t *MemoryTray) Closed() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.closed
}

// Click simulates a tray click event and invokes the registered OnClick
// callback if the tray is open and a callback is registered.
func (t *MemoryTray) Click(ev ClickEvent) {
	t.mu.RLock()
	if t.closed {
		t.mu.RUnlock()
		return
	}
	fn := t.onClick
	t.mu.RUnlock()

	if fn != nil {
		fn(ev)
	}
}

// TriggerMenu finds and triggers the menu item with the given ID if the tray
// is open. Returns false if the tray is closed or the item cannot be triggered.
func (t *MemoryTray) TriggerMenu(id string) bool {
	t.mu.RLock()
	if t.closed {
		t.mu.RUnlock()
		return false
	}
	m := t.menu.Clone()
	t.mu.RUnlock()

	return m.Trigger(id)
}
