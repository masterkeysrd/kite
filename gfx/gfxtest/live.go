package gfxtest

import (
	"fmt"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/testutil"
)

type managedMenu struct {
	data   menu.Menu
	origin geom.Point
}

// ManagedMenu retains the requested menu on the owning document loop.
func (s *loopSet) ManagedMenu(w *runtime.Window, m menu.Menu, at geom.Point) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.menus == nil {
		s.menus = make(map[*runtime.Window]managedMenu)
	}
	s.menus[w] = managedMenu{m, at}
}

// Live drives a running window and its popup documents from the test goroutine.
type Live struct {
	win          *headless.Window
	loops        *loopSet
	user         domtest.User
	owners       map[dom.Element]*headless.Window
	bar, context menuProjection
	native       *headless.NativeMenu
}

// Harness binds one input session to a running headless window or panel.
func (p *Driver) Harness(w *headless.Window) *Live {
	l := &Live{win: w, loops: &p.loops, owners: make(map[dom.Element]*headless.Window)}
	l.loops.wait()
	l.user = testutil.NewDriver(l.loops.tb, l.pointer, l.send, l.loops.wait)
	return l
}

// User returns this session's input driver.
func (l *Live) User() domtest.User { return l.user }

func (l *Live) on(w *headless.Window, fn func(*runtime.Window)) {
	s := l.loops
	s.tb.Helper()
	s.mu.Lock()
	eng := s.documents[w.ID()]
	s.mu.Unlock()
	if eng == nil {
		s.tb.Fatalf("document %v is not running", w.ID())
		return
	}
	done := make(chan struct{})
	eng.PostMacro(func() { fn(eng); close(done) })
	s.wait()
	select {
	case <-done:
	default:
		s.tb.Fatalf("document %v stopped before the test action", w.ID())
	}
}

func (l *Live) screen(w *headless.Window) domtest.Screen {
	var doc dom.Document
	l.on(w, func(eng *runtime.Window) { doc = eng.Document() })
	run := func(read func() []dom.Element) []dom.Element {
		var matches []dom.Element
		l.on(w, func(*runtime.Window) { matches = read() })
		for _, el := range matches {
			l.owners[el] = w
		}
		return matches
	}
	return domtest.ForDocument(doc, l.loops.wait).OnLoop(run).Bind(l.loops.tb)
}

// Screen runs queries on the window loop. Pass results to User; direct DOM
// access still requires a document task.
func (l *Live) Screen() domtest.Screen { return l.screen(l.win) }

func (l *Live) send(k key.Key) { l.on(l.win, func(eng *runtime.Window) { eng.SendKey(k) }) }

func (l *Live) pointer(el dom.Element, b event.MouseButton, mod key.Mod) (geom.Point, error) {
	var p geom.Point
	var err error
	if w := l.owners[el]; w != nil {
		l.on(w, func(eng *runtime.Window) { p, err = pointAt(eng, el, b, mod) })
		return p, err
	}
	projection := &l.bar
	var selection *headless.NativeMenu
	if _, ok := l.context.items[el]; ok {
		projection = &l.context
		selection = l.native
	}
	if _, ok := projection.items[el]; !ok {
		return p, fmt.Errorf("missing or unknown live target")
	}
	fn, err := projection.action(el, b)
	if err != nil {
		return p, err
	}
	w := l.win
	var stale bool
	w.Select(selection, fn, func(ok bool) { stale = !ok })
	l.loops.wait()
	if stale {
		return p, fmt.Errorf("native context menu is no longer open")
	}
	return p, nil
}

func (l *Live) deepest() *headless.Window {
	w := l.win
	windows := l.loops.driver.Windows()
	for _, child := range windows {
		owned := child.ParentID() == w.ID()
		if owned && !child.Closed() && child.Visible() {
			w = child
		}
	}
	return w
}

func (l *Live) contextRoot() (dom.Element, domtest.Screen, geom.Point) {
	l.loops.wait()
	w := l.win
	n := w.ContextMenu()
	if n != nil {
		if l.native != n {
			l.native = n
			l.context.build(n.Data, dom.RoleMenu)
		}
		root := l.context.root

		return root, domtest.Within(root).Bind(l.loops.tb), n.Origin
	}
	s := l.loops
	s.mu.Lock()
	m := s.menus[s.documents[w.ID()]]
	s.mu.Unlock()
	if m.data.IsEmpty() {
		return nil, domtest.Screen{}, geom.Point{}
	}
	screen := l.screen(l.deepest())
	return lastMenu(screen), screen, m.origin
}

// QueryContextMenu returns the active menu root or nil on the test goroutine.
func (l *Live) QueryContextMenu() dom.Element { root, _, _ := l.contextRoot(); return root }

// ContextMenu scopes queries to the deepest open managed or native menu.
func (l *Live) ContextMenu() Menu {
	root, screen, at := l.contextRoot()
	m := requiredMenu(l.loops.tb, screen, root)
	m.Origin = at
	return m
}

// QueryAppMenu returns the managed bar or the native application menu projection.
func (l *Live) QueryAppMenu() dom.Element {
	if bar := l.Screen().QueryByRole(dom.RoleMenuBar, ""); bar != nil {
		return bar
	}
	if m := l.win.AppMenu(); l.win.Capabilities().Has(backend.CapAppMenu) && !m.IsEmpty() {
		return l.bar.build(m, dom.RoleMenuBar)
	}
	return nil
}

// AppMenu scopes queries to the displayed application menu.
func (l *Live) AppMenu() Menu {
	root := l.QueryAppMenu()
	if root == l.bar.root {
		return requiredMenu(l.loops.tb, domtest.Within(root).Bind(l.loops.tb), root)
	}
	return requiredMenu(l.loops.tb, l.Screen(), root)
}
