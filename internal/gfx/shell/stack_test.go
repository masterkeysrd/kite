package shell_test

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

type shownLevel struct {
	anchor geom.Rect
	place  shell.Placement
}

type fakeSurface struct {
	eng      *runtime.Window
	failShow bool
	loop     []func()
	shows    []shownLevel
	hides    int
	face     dom.Element
}

var _ shell.Surface = (*fakeSurface)(nil)

func (s *fakeSurface) Env() shell.Env {
	return shell.Env{
		Document: s.eng.Document(),
		Traits:   backend.Traits{ShortcutOS: "linux"},
		Theme:    s.eng.Theme(),
		Viewport: geom.Size{Width: 400, Height: 400},
	}
}

func (s *fakeSurface) ClientShadow() bool { return false }

func (s *fakeSurface) Show(face dom.Element, anchor geom.Rect, p shell.Placement) bool {
	if s.failShow {
		return false
	}
	s.face = face
	s.eng.Mount(face)
	runtime.MeasureContentSize(s.eng, 400)
	s.shows = append(s.shows, shownLevel{anchor: anchor, place: p})
	return true
}

func (s *fakeSurface) Hide() { s.loop = append(s.loop, func() { s.hides++ }) }

func (s *fakeSurface) Async(fn func()) { s.loop = append(s.loop, fn) }

func (s *fakeSurface) drain() {
	for len(s.loop) > 0 {
		fn := s.loop[0]
		s.loop = s.loop[1:]
		fn()
	}
}

type fakePresenter struct {
	t        *testing.T
	failShow bool
	surfaces map[int]*fakeSurface
	stackQ   []func()
}

var _ shell.Presenter = (*fakePresenter)(nil)

func (p *fakePresenter) Surface(depth int) (shell.Surface, bool) {
	if s, ok := p.surfaces[depth]; ok {
		return s, true
	}
	eng := runtime.New(runtime.Options{Width: 400, Height: 400, ScaleFactor: 1})
	p.t.Cleanup(eng.Close)
	s := &fakeSurface{eng: eng, failShow: p.failShow}
	p.surfaces[depth] = s
	return s, true
}

func (p *fakePresenter) Activate(fn func()) { fn() }

func (p *fakePresenter) Post(fn func()) { p.stackQ = append(p.stackQ, fn) }

func (p *fakePresenter) Reveal(int) {}

func (p *fakePresenter) drainStack() {
	for len(p.stackQ) > 0 {
		fn := p.stackQ[0]
		p.stackQ = p.stackQ[1:]
		fn()
	}
}

type rig struct {
	st     *shell.Stack
	closed int
	drain  func()
	posted func() int
	pump   func()
}

func newFakeRig(t *testing.T, failShow bool) (*rig, *fakePresenter) {
	t.Helper()
	p := &fakePresenter{t: t, failShow: failShow, surfaces: map[int]*fakeSurface{}}
	r := &rig{}
	r.st = shell.NewStack(p, &chrome.DefaultMenuRenderer{}, func() { r.closed++ })
	r.drain = func() {
		for _, s := range p.surfaces {
			s.drain()
		}
	}
	r.posted = func() int { return len(p.stackQ) }
	r.pump = p.drainStack
	return r, p
}

func newOverlayRig(t *testing.T) *rig {
	t.Helper()
	eng := runtime.New(runtime.Options{Width: 400, Height: 400, ScaleFactor: 1})
	t.Cleanup(eng.Close)
	var stackQ []func()
	ov := shell.NewOverlay(
		func() shell.Env {
			return shell.Env{
				Document: eng.Document(),
				Traits:   backend.Traits{ShortcutOS: "linux"},
				Theme:    eng.Theme(),
				Viewport: geom.Size{Width: 400, Height: 400},
			}
		},
		nil,
		3000,
		func(fn func()) { stackQ = append(stackQ, fn) },
	)
	r := &rig{}
	r.st = shell.NewStack(ov, &chrome.DefaultMenuRenderer{}, func() { r.closed++ })
	r.drain = func() {}
	r.posted = func() int { return len(stackQ) }
	r.pump = func() {
		for len(stackQ) > 0 {
			fn := stackQ[0]
			stackQ = stackQ[1:]
			fn()
		}
	}
	return r
}

func testMenu(onClick func()) menu.Menu {
	return menu.Menu{Items: []menu.Item{
		{
			Kind:  menu.KindSubmenu,
			Label: "More",
			Submenu: menu.Menu{Items: []menu.Item{
				{Kind: menu.KindAction, Label: "Deep"},
			}},
		},
		{Kind: menu.KindAction, Label: "Copy", OnClick: onClick},
	}}
}

func keyDown(code rune) *event.KeyEvent {
	return event.NewKeyEvent(event.EventKeyDown, key.Key{Code: code})
}

func returnsPromptly(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		fn()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s waited for a level's loop", what)
	}
}

func menuRows(face dom.Element) []dom.Element {
	var rows []dom.Element
	var walk func(n dom.Node)
	walk = func(n dom.Node) {
		if el, ok := n.(dom.Element); ok {
			if role, _ := el.Attribute("role"); role == "menuitem" {
				rows = append(rows, el)
			}
		}
		for c := range n.ChildNodes() {
			walk(c)
		}
	}
	walk(face)
	return rows
}

func openShown(t *testing.T) (*rig, *fakePresenter) {
	t.Helper()
	r, p := newFakeRig(t, false)
	if !r.st.Open(testMenu(nil), geom.Rect{}, shell.PlaceAuto) {
		t.Fatal("Open did not accept the menu")
	}
	r.drain()
	r.pump()
	return r, p
}

func TestStackNeverWaitsForALevelLoop(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T) (*rig, *fakePresenter)
		act   func(r *rig)
		check func(t *testing.T, r *rig, p *fakePresenter)
	}{
		{
			"open level",
			func(t *testing.T) (*rig, *fakePresenter) { return newFakeRig(t, false) },
			func(r *rig) { r.st.Open(testMenu(nil), geom.Rect{}, shell.PlaceAuto) },
			func(t *testing.T, r *rig, p *fakePresenter) {
				if len(p.surfaces[0].loop) == 0 || len(p.surfaces[0].shows) != 0 {
					t.Errorf("level 0 queue = %d, shows = %d, want queued and not shown",
						len(p.surfaces[0].loop), len(p.surfaces[0].shows))
				}
				if !r.st.IsOpen() || r.st.Depth() != 1 {
					t.Errorf("open=%v depth=%d, want the requested level counted",
						r.st.IsOpen(), r.st.Depth())
				}
			},
		},
		{
			"update item",
			openShown,
			func(r *rig) { r.st.HandleKey(keyDown(key.KeyDown)) },
			func(t *testing.T, r *rig, p *fakePresenter) {
				if len(p.surfaces[0].loop) == 0 {
					t.Error("highlight did not queue an update on the level")
				}
			},
		},
		{
			"open submenu",
			openShown,
			func(r *rig) { r.st.HandleKey(keyDown(key.KeyRight)) },
			func(t *testing.T, r *rig, p *fakePresenter) {
				if len(p.surfaces[0].loop) == 0 {
					t.Error("submenu request was not queued on the level")
				}
				if _, ok := p.surfaces[1]; ok {
					t.Error("submenu level was requested before the level reported its row")
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, p := tc.setup(t)
			returnsPromptly(t, tc.name, func() { tc.act(r) })
			tc.check(t, r, p)
		})
	}
}

func TestSubmenuOpensBesideTheRowTheLevelReported(t *testing.T) {
	r, p := openShown(t)
	rows := menuRows(p.surfaces[0].face)
	if len(rows) == 0 {
		t.Fatal("level 0 built no rows")
	}
	want, ok := rows[0].GetBoundingClientRect()
	if !ok || want.Size == (geom.Size{}) {
		t.Fatalf("row rect = %+v ok=%v, want a laid out row", want, ok)
	}
	r.st.HandleKey(keyDown(key.KeyRight))
	if _, ok := p.surfaces[1]; ok {
		t.Fatal("stack opened the submenu without the level's answer")
	}
	r.drain()
	r.pump()
	sub, ok := p.surfaces[1]
	if !ok {
		t.Fatal("stack did not open the submenu after the level answered")
	}
	sub.drain()
	if len(sub.shows) != 1 {
		t.Fatalf("submenu shows = %d, want 1", len(sub.shows))
	}
	if got := sub.shows[0]; got.anchor != want || got.place != shell.PlaceRight {
		t.Errorf("submenu anchor = %+v place=%v, want %+v PlaceRight", got.anchor, got.place, want)
	}
	if r.st.Depth() != 2 {
		t.Errorf("depth = %d, want 2", r.st.Depth())
	}
}

func TestStackIgnoresRepliesOfClosedLevels(t *testing.T) {
	for _, tc := range []struct {
		name       string
		failShow   bool
		act        func(r *rig)
		wantOpen   bool
		wantClosed int
	}{
		{
			"shown reply after close",
			false,
			func(r *rig) {
				r.drain()
				r.st.Close()
				r.pump()
			},
			false, 1,
		},
		{
			"failed reply after close",
			true,
			func(r *rig) {
				r.drain()
				r.st.Close()
				r.pump()
			},
			false, 1,
		},
		{
			"replies of a replaced menu",
			false,
			func(r *rig) {
				r.drain()
				r.st.Open(testMenu(nil), geom.Rect{}, shell.PlaceAuto)
				r.drain()
				r.pump()
			},
			true, 0,
		},
		{
			"failed reply of a replaced menu",
			true,
			func(r *rig) {
				r.drain()
				r.st.CloseSilently()
				r.pump()
			},
			false, 0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := newFakeRig(t, tc.failShow)
			r.st.Open(testMenu(nil), geom.Rect{}, shell.PlaceAuto)
			tc.act(r)
			if got := r.st.IsOpen(); got != tc.wantOpen {
				t.Errorf("open = %v, want %v", got, tc.wantOpen)
			}
			if r.closed != tc.wantClosed {
				t.Errorf("close callbacks = %d, want %d", r.closed, tc.wantClosed)
			}
		})
	}
}

func TestLevelThatCannotShowIsDropped(t *testing.T) {
	r, _ := newFakeRig(t, true)
	if !r.st.Open(testMenu(nil), geom.Rect{}, shell.PlaceAuto) {
		t.Fatal("Open refused the request")
	}
	r.drain()
	r.pump()
	if r.st.IsOpen() || r.closed != 1 {
		t.Errorf("open = %v closed = %d, want the stack closed once", r.st.IsOpen(), r.closed)
	}
}

func TestOverlayAndPopupLevelsUseTheSameMessages(t *testing.T) {
	for _, tc := range []struct {
		name string
		rig  func(t *testing.T) *rig
	}{
		{"overlay", newOverlayRig},
		{"popup", func(t *testing.T) *rig { r, _ := newFakeRig(t, false); return r }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := tc.rig(t)
			activated := 0
			if !r.st.Open(testMenu(func() { activated++ }), geom.Rect{}, shell.PlaceAuto) {
				t.Fatal("Open did not accept the menu")
			}
			r.drain()
			if got := r.posted(); got != 1 {
				t.Errorf("messages to the stack after the level showed = %d, want 1", got)
			}
			r.pump()
			if r.st.Depth() != 1 {
				t.Fatalf("depth = %d, want 1", r.st.Depth())
			}
			r.st.HandleKey(keyDown(key.KeyDown))
			r.drain()
			r.st.HandleKey(keyDown(key.KeyEnter))
			r.drain()
			r.pump()
			if activated != 1 || r.st.IsOpen() || r.closed != 1 {
				t.Errorf("activated=%d open=%v closed=%d, want 1 false 1",
					activated, r.st.IsOpen(), r.closed)
			}
		})
	}
}
