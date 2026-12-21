package headless

import (
	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// accessibility is what the simulated assistive technology received. The
// desktop guards it with its mutex.
type accessibility struct {
	tree          a11y.Tree
	window        *Window
	announcements []a11y.Announcement
}

// NoAccessibility makes every window opened afterwards behave like a backend
// without an accessibility bridge: it lacks CapAccessibility and ignores
// every tree and announcement.
func (d Driver) NoAccessibility() {
	d.app.mu.Lock()
	d.app.hide |= backend.CapAccessibility
	d.app.mu.Unlock()
}

// AccessibilityTree returns a copy of the latest tree a window published, or
// the empty tree before the first one, from any goroutine.
func (d Driver) AccessibilityTree() a11y.Tree {
	d.app.mu.Lock()
	defer d.app.mu.Unlock()

	return d.app.access.tree.Clone()
}

// Announcements returns every message the app asked assistive technology to
// speak, oldest first, from any goroutine.
func (d Driver) Announcements() []a11y.Announcement {
	d.app.mu.Lock()
	defer d.app.mu.Unlock()

	return append([]a11y.Announcement(nil), d.app.access.announcements...)
}

// SendAccessibilityAction posts an action request from the simulated
// assistive technology to the window that published the latest tree, or to
// the oldest open window before any tree was published. Without an open
// window it does nothing.
func (d Driver) SendAccessibilityAction(req a11y.ActionRequest) {
	a := d.app

	a.mu.Lock()
	target := a.access.window

	if target == nil || target.closed.Load() {
		target = nil

		for _, w := range a.windows {
			if !w.closed.Load() {
				target = w

				break
			}
		}
	}
	a.mu.Unlock()

	if target != nil {
		target.emit(&backend.RawAccessibilityActionEvent{Request: req})
	}
}

// UpdateAccessibility records the tree on the next poll. A window without
// CapAccessibility ignores it.
func (w *native) UpdateAccessibility(tree a11y.Tree) {
	tree = tree.Clone()

	w.enqueue(func() {
		if w.closed.Load() || !w.Capabilities().Has(backend.CapAccessibility) {
			return
		}

		w.app.mu.Lock()
		w.app.access.tree = tree
		w.app.access.window = w.Window
		w.app.mu.Unlock()
	})
}

// AnnounceAccessibility records the message on the next poll. A window
// without CapAccessibility ignores it.
func (w *native) AnnounceAccessibility(msg a11y.Announcement) {
	w.enqueue(func() {
		if w.closed.Load() || !w.Capabilities().Has(backend.CapAccessibility) {
			return
		}

		w.app.mu.Lock()
		w.app.access.announcements = append(w.app.access.announcements, msg)
		w.app.mu.Unlock()
	})
}
