package interest

// Menu holds the first context menu offered during a mouse event.
type Menu struct {
	open func()
}

func (m *Menu) takeMenu() func() {
	open := m.open
	m.open = nil

	return open
}

// Offer records a default action on the owning loop unless one is pending.
func Offer(m *Menu, open func()) {
	if m.open == nil {
		m.open = open
	}
}

type menuEvent interface {
	// takeMenu clears and returns the pending default on the owning loop.
	takeMenu() func()
}

// TakeMenu consumes the pending action after propagation on the owning loop.
func TakeMenu(e menuEvent) func() { return e.takeMenu() }
