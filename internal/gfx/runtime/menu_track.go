package runtime

// menuTracking records who opened the menu showing in a window, so triggers
// can toggle and report whether their menu is open whether it shows as an OS
// popup or as an in-window overlay.
type menuTracking struct {
	gen   uint64
	open  bool
	owner any
}

// beginMenu records owner as the owner of a menu about to open and returns the
// token the menu's close callback presents.
func (e *Window) beginMenu(owner any) uint64 {
	e.menuMu.Lock()
	defer e.menuMu.Unlock()
	t := &e.menuTrack
	t.gen++
	t.open = owner != nil
	t.owner = owner
	return t.gen
}

// menuCloser returns the close callback of the menu opened with token gen. It
// clears the tracked owner only while that menu is still the current one, so a
// slow close of a replaced menu never clears its successor.
func (e *Window) menuCloser(gen uint64, user func()) func() {
	return func() {
		e.menuMu.Lock()
		if t := &e.menuTrack; t.gen == gen && t.open {
			t.open = false
			t.owner = nil
		}
		e.menuMu.Unlock()
		if user != nil {
			user()
		}
	}
}

// MenuOwner returns the owner passed with the menu currently showing in e, and
// whether one is showing. Menus opened without an owner are not tracked.
func MenuOwner(e *Window) (owner any, open bool) {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	return e.menuTrack.owner, e.menuTrack.open
}
