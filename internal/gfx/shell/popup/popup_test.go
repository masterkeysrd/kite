package popup

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

// fakeWindow is a unit-test stub never reached through a backend: the popup
// tests run without an app, so it answers inline.
type fakeWindow struct {
	shownAt []geom.Point
	hidden  int
}

var _ backend.Window = (*fakeWindow)(nil)

// SetAppMenu ignores native menus on this target.
func (*fakeWindow) SetAppMenu(menu.Menu) {}

// SetContentSize keeps the test viewport fixed.
func (*fakeWindow) SetContentSize(float32, float32) {}

// SetPinned ignores native pinning.
func (*fakeWindow) SetPinned(bool) {}

// ShowAnchored shows without native positioning.
func (w *fakeWindow) ShowAnchored(geom.Rect, bool) { w.Show() }

func (*fakeWindow) Capabilities() backend.Caps { return backend.CapScreenCoords }

func (*fakeWindow) ID() backend.WindowID { return 1 }

func (w *fakeWindow) MapPoint(p geom.Point, done func(geom.Point, bool)) {
	done(w.ClientToScreen(p.X, p.Y))
}

func (w *fakeWindow) ClientToScreen(x, y float32) (geom.Point, bool) {
	return geom.Point{X: x, Y: y}, true
}

func (w *fakeWindow) ShowAtScreen(p geom.Point) { w.shownAt = append(w.shownAt, p) }

func (w *fakeWindow) Hide() { w.hidden++ }

func (*fakeWindow) Close()                                               {}
func (*fakeWindow) SetIMECaretRect(backend.IMECaret)                     {}
func (*fakeWindow) SetCursor(backend.Cursor)                             {}
func (*fakeWindow) SetTitle(string)                                      {}
func (*fakeWindow) SetCanvasColor(backend.Color)                         {}
func (*fakeWindow) PlaceChild(_ backend.ChildPlacement, done func(bool)) { done(false) }
func (*fakeWindow) BeginFrame() backend.Surface                          { return nil }
func (*fakeWindow) EndFrame() (backend.FrameOutcome, error) {
	return backend.FrameDiscarded, nil
}
func (*fakeWindow) Maximize(done func(bool))                      { done(false) }
func (*fakeWindow) Minimize(done func(bool))                      { done(false) }
func (*fakeWindow) Restore(done func(bool))                       { done(false) }
func (*fakeWindow) SetFullscreen(_ bool, done func(bool))         { done(false) }
func (*fakeWindow) Show()                                         {}
func (*fakeWindow) Size() (float32, float32, float32)             { return 300, 300, 1 }
func (*fakeWindow) ColorScheme() theme.Scheme                     { return theme.SchemeLight }
func (*fakeWindow) ShowWindowMenu(_ geom.Point, done func(bool))  { done(false) }
func (*fakeWindow) SetTransparency(_ float32, done func(bool))    { done(false) }
func (*fakeWindow) SetBackdrop(_ theme.Backdrop, done func(bool)) { done(false) }
func (*fakeWindow) StartOutboundDrag(_ backend.OutboundDrag, done func(backend.DragEffect)) {
	done(backend.DragEffectNone)
}
func (*fakeWindow) UpdateAccessibility(a11y.Tree)           {}
func (*fakeWindow) AnnounceAccessibility(a11y.Announcement) {}
func (*fakeWindow) ShowContextMenu(_ menu.Menu, _ geom.Point, done func(bool)) {
	done(false)
}
func (*fakeWindow) SetTitleBarStyle(_ backend.TitleBarStyle, done func(bool)) {
	done(false)
}

// plainWindow reports no capabilities.
type plainWindow struct{ *fakeWindow }

var _ backend.Window = plainWindow{}

func (plainWindow) Capabilities() backend.Caps { return 0 }

type popupRig struct {
	host   *Manager
	parent *runtime.Window
	reqs   []OpenRequest
	main   []func()
}

func newPopupRig(
	t *testing.T,
	traits backend.Traits,
	caps backend.Caps,
	window backend.Window,
) *popupRig {
	t.Helper()
	parent := runtime.New(runtime.Options{
		Width:       300,
		Height:      300,
		ScaleFactor: 1,
		Platform:    runtime.NewPlatformServices(nil, traits, nil),
	})
	t.Cleanup(parent.Close)
	parent.SetCaps(caps)
	r := &popupRig{parent: parent}
	r.host = New(Parent{
		Engine: parent,
		Window: window,
		Main:   func(fn func()) { r.main = append(r.main, fn) },
		Open: func(req OpenRequest) {
			runtime.BindHost(req.Engine, req.Engine)
			req.Bind(func(m MenuPlacement) {
				m.Screen(m.Child.Anchor.Origin)
			}, window.Hide, func(done func()) {
				req.Engine.OnStop(done)
				req.Engine.Close()
			})
			r.reqs = append(r.reqs, req)
		},
	})
	t.Cleanup(r.host.Cleanup)
	return r
}

func (r *popupRig) drainMain() {
	for len(r.main) > 0 {
		fn := r.main[0]
		r.main = r.main[1:]
		fn()
	}
}

func rigMenu() menu.Menu {
	return menu.Menu{Items: []menu.Item{
		{
			Kind:  menu.KindSubmenu,
			Label: "More",
			Submenu: menu.Menu{Items: []menu.Item{
				{Kind: menu.KindAction, Label: "Deep"},
			}},
		},
		{Kind: menu.KindAction, Label: "Copy"},
	}}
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
		t.Fatalf("%s waited for a popup's loop", what)
	}
}

func TestPopupShowsOnlyAfterItsFirstFrame(t *testing.T) {
	win := &fakeWindow{}
	r := newPopupRig(t, backend.Traits{}, 0, win)
	var opened bool
	returnsPromptly(t, "Show", func() { opened = r.host.Show(rigMenu(), 10, 20, shell.Options{}) })
	if !opened || len(r.reqs) != 1 {
		t.Fatalf("opened = %v, window requests = %d, want true and 1", opened, len(r.reqs))
	}
	req := r.reqs[0]
	lvl := r.host.levelAt(popupScreen, 0)
	var frames uint64
	lvl.presented = func() uint64 { return frames }

	for _, tc := range []struct {
		name      string
		do        func()
		wantShown int
	}{
		{"window not created yet", func() {}, 0},
		{"window ready and content mounted", func() {
			req.Ready(win, nil)
			req.Engine.StepFrame()
			r.drainMain()
		}, 0},
		{"a frame done that was not the mounted content", func() {
			req.Handle(&backend.RawBeginFrameEvent{})
			r.drainMain()
		}, 0},
		{"the mounted content is submitted, before it is drawn", func() {
			frames++
			req.Engine.RequestFrame()
			req.Engine.StepFrame()
			r.drainMain()
		}, 1},
		{"its frame being drawn does not show it again", func() {
			req.Handle(&backend.RawBeginFrameEvent{})
			r.drainMain()
		}, 1},
		{"later frames do not show it again", func() {
			frames++
			req.Engine.RequestFrame()
			req.Engine.StepFrame()
			req.Handle(&backend.RawBeginFrameEvent{})
			r.drainMain()
		}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.do()
			if got := len(win.shownAt); got != tc.wantShown {
				t.Errorf("window shown %d times, want %d", got, tc.wantShown)
			}
		})
	}
}

func TestPopupRepaintTokenRequestsAFullRedraw(t *testing.T) {
	win := &fakeWindow{}
	r := newPopupRig(t, backend.Traits{}, 0, win)
	if !r.host.Show(rigMenu(), 10, 20, shell.Options{}) {
		t.Fatal("Show refused the menu")
	}
	req := r.reqs[0]
	req.Ready(win, nil)
	req.Engine.StepFrame()
	eng := r.host.levelAt(popupScreen, 0).eng
	for _, tc := range []struct {
		name          string
		raw           backend.RawEvent
		wantRequested bool
	}{
		{"plain token changes nothing", &backend.RawBeginFrameEvent{}, false},
		{"repaint token asks for a frame", &backend.RawBeginFrameEvent{Repaint: true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for eng.FrameRequested() {
				req.Engine.StepFrame()
			}
			req.Handle(tc.raw)
			if got := eng.FrameRequested(); got != tc.wantRequested {
				t.Errorf("frame requested = %v, want %v", got, tc.wantRequested)
			}
		})
	}
}

func TestPopupClosedBeforeItsFirstFrameNeverShows(t *testing.T) {
	win := &fakeWindow{}
	r := newPopupRig(t, backend.Traits{}, 0, win)
	if !r.host.Show(rigMenu(), 10, 20, shell.Options{}) {
		t.Fatal("Show refused the menu")
	}
	req := r.reqs[0]
	frames := uint64(0)
	r.host.levelAt(popupScreen, 0).presented = func() uint64 { return frames }
	req.Ready(win, nil)
	req.Engine.StepFrame()
	r.host.CloseAll()
	req.Engine.StepFrame()
	frames++
	req.Engine.StepFrame()
	req.Handle(&backend.RawBeginFrameEvent{})
	r.drainMain()
	if len(win.shownAt) != 0 || win.hidden != 0 {
		t.Errorf("window shown %d times, hidden %d times, want neither",
			len(win.shownAt), win.hidden)
	}
}

type seeThroughWindow struct {
	fakeWindow
	t       *testing.T
	queried bool
	reads   atomic.Int32
}

var _ backend.Window = (*seeThroughWindow)(nil)

// Capabilities counts reads: the popup decides from this snapshot alone.
func (w *seeThroughWindow) Capabilities() backend.Caps {
	w.reads.Add(1)
	return backend.CapBackdrop | backend.CapScreenCoords
}

func (w *seeThroughWindow) SetBackdrop(_ theme.Backdrop, done func(bool)) {
	w.queried = true
	w.t.Error("the popup changed the window's backdrop itself")
	done(true)
}

type backdropSpy struct{ calls []theme.Backdrop }

func (s *backdropSpy) SetBackdrop(b theme.Backdrop) { s.calls = append(s.calls, b) }

func TestPopupTransparencyIsDecidedFromTheWindowCaps(t *testing.T) {
	shadowTraits := backend.Traits{DrawsPopupShadowsInClient: true}
	for _, tc := range []struct {
		name         string
		window       backend.Window
		wantBackdrop int
	}{
		{"window that can be see-through", &seeThroughWindow{t: t}, 1},
		{"window without a backdrop", &fakeWindow{}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if w, ok := tc.window.(*seeThroughWindow); ok {
				w.t = t
			}
			r := newPopupRig(t, shadowTraits, 0, tc.window)
			if !r.host.Show(rigMenu(), 10, 20, shell.Options{}) {
				t.Fatal("Show refused the menu")
			}
			req := r.reqs[0]
			spy := &backdropSpy{}
			runtime.ConfigureBackdropDriver(r.host.levelAt(popupScreen, 0).eng, spy)
			req.Ready(tc.window, nil)
			req.Engine.StepFrame()
			if got := len(spy.calls); got != tc.wantBackdrop {
				t.Errorf("backdrop requests = %d, want %d", got, tc.wantBackdrop)
			}
			if w, ok := tc.window.(*seeThroughWindow); ok && (w.queried || w.reads.Load() == 0) {
				t.Errorf("backdrop changed natively=%v, caps reads=%d; want false and > 0",
					w.queried, w.reads.Load())
			}
		})
	}
}

func TestPopupShadowIsDecidedBeforeTheWindowExists(t *testing.T) {
	shadowTraits := backend.Traits{DrawsPopupShadowsInClient: true}
	for _, tc := range []struct {
		name         string
		traits       backend.Traits
		caps         backend.Caps
		window       backend.Window
		kind         popupKind
		wantShadow   bool
		wantBackdrop theme.Backdrop
	}{
		{
			"screen popup where the platform draws shadows",
			shadowTraits, 0, &fakeWindow{}, popupScreen,
			true, theme.BackdropTransparent,
		},
		{
			"screen popup where the OS draws shadows",
			backend.Traits{}, 0, &fakeWindow{}, popupScreen,
			false, theme.BackdropPanel,
		},
		{
			"child popup keeps the OS frame",
			shadowTraits, backend.CapChildPopupWindow, plainWindow{new(fakeWindow)}, popupChild,
			false, theme.BackdropPanel,
		},
		{
			"tray popup keeps the OS frame",
			shadowTraits, 0, &fakeWindow{}, popupTray,
			false, theme.BackdropPanel,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newPopupRig(t, tc.traits, tc.caps, tc.window)
			var opened bool
			if tc.kind == popupTray {
				opened = r.host.ShowTrayMenu(rigMenu(), geom.Rect{}, false)
			} else {
				opened = r.host.Show(rigMenu(), 10, 20, shell.Options{})
			}
			if !opened || len(r.reqs) != 1 {
				t.Fatalf("opened = %v, window requests = %d, want true and 1", opened, len(r.reqs))
			}
			if got := r.reqs[0].Options.Backdrop; got != tc.wantBackdrop {
				t.Errorf("window backdrop = %v, want %v", got, tc.wantBackdrop)
			}
			lvl := r.host.levelAt(tc.kind, 0)
			if lvl.reveal != nil || lvl.cursor != nil || lvl.present != nil {
				t.Fatal("the level already has a window")
			}
			surface := &popupSurface{lvl: lvl}
			if lvl.shadow != tc.wantShadow || surface.ClientShadow() != tc.wantShadow {
				t.Errorf("shadow = %v, want %v", lvl.shadow, tc.wantShadow)
			}
			if got := lvl.eng.Backdrop(); got != tc.wantBackdrop {
				t.Errorf("engine backdrop = %v, want %v", got, tc.wantBackdrop)
			}
		})
	}
}

func TestParentLoopNeverWaitsForAPopupLoop(t *testing.T) {
	win := &fakeWindow{}
	r := newPopupRig(t, backend.Traits{}, 0, win)
	returnsPromptly(t, "open level", func() { r.host.Show(rigMenu(), 10, 20, shell.Options{}) })
	req := r.reqs[0]
	req.Ready(win, nil)
	req.Engine.StepFrame()
	r.parent.StepFrame()
	st := r.host.currentStack()
	if st == nil {
		t.Fatal("no menu stack is open")
	}
	for _, tc := range []struct {
		name string
		code rune
	}{
		{"update item", key.KeyDown},
		{"update item back", key.KeyUp},
		{"open submenu", key.KeyRight},
	} {
		t.Run(tc.name, func(t *testing.T) {
			returnsPromptly(t, tc.name, func() {
				st.HandleKey(event.NewKeyEvent(event.EventKeyDown, key.Key{Code: tc.code}))
			})
		})
	}
	returnsPromptly(t, "close", r.host.CloseAll)
}

func TestShadowLevelRootStaysTransparent(t *testing.T) {
	for _, tc := range []struct {
		name   string
		shadow bool
		want   func(lvl *menuLevel) style.Color
	}{
		{
			"shadow level on an opaque window",
			true,
			func(*menuLevel) style.Color { return style.Transparent },
		},
		{
			"plain level on an opaque window",
			false,
			func(lvl *menuLevel) style.Color {
				return shell.PaletteFor(lvl.eng.Platform().Traits(), lvl.eng.Theme(), false).PopupBg
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eng := runtime.New(runtime.Options{Width: 100, Height: 100, ScaleFactor: 1})
			defer eng.Close()
			lvl := &menuLevel{eng: eng, shadow: tc.shadow}
			if got, want := popupRootBackground(lvl), tc.want(lvl); got != want {
				t.Errorf("root background = %+v, want %+v", got, want)
			}
		})
	}
}

func TestPopupRootBackground(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts runtime.Options
		want func(lvl *menuLevel) style.Color
	}{
		{
			"opaque popup paints the palette color on its root",
			runtime.Options{},
			func(lvl *menuLevel) style.Color {
				return shell.PaletteFor(lvl.eng.Platform().Traits(), lvl.eng.Theme(), false).PopupBg
			},
		},
		{
			"see-through popup leaves its root transparent",
			runtime.Options{Backdrop: theme.BackdropTransparent, BackdropActive: true},
			func(*menuLevel) style.Color { return style.Transparent },
		},
		{
			"material popup leaves its root transparent",
			runtime.Options{Backdrop: theme.BackdropPanel, BackdropActive: true},
			func(*menuLevel) style.Color { return style.Transparent },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.opts.Width, tc.opts.Height, tc.opts.ScaleFactor = 100, 100, 1
			eng := runtime.New(tc.opts)
			defer eng.Close()
			lvl := &menuLevel{eng: eng}
			if got, want := popupRootBackground(lvl), tc.want(lvl); got != want {
				t.Errorf("root background = %+v, want %+v", got, want)
			}
		})
	}
}

func TestPopupWrapStyleCarriesTheBackground(t *testing.T) {
	bg := style.RGB(10, 20, 30)
	computed := popupWrapStyle(false, bg).Apply(style.DefaultStyle())
	if computed.Background != bg {
		t.Errorf("wrap background = %+v, want %+v", computed.Background, bg)
	}
	computed = popupWrapStyle(true, style.Transparent).Apply(style.DefaultStyle())
	if computed.Background != style.Transparent {
		t.Errorf("client-shadow wrap background = %+v, want transparent", computed.Background)
	}
}

func TestMaterialBackdropIgnoresPlainTransparency(t *testing.T) {
	for _, tc := range []struct {
		name string
		b    theme.Backdrop
		want bool
	}{
		{"transparent has no material", theme.BackdropTransparent, false},
		{"panel is a material", theme.BackdropPanel, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eng := runtime.New(runtime.Options{
				Width: 100, Height: 100, ScaleFactor: 1,
				Backdrop: tc.b, BackdropActive: true,
			})
			defer eng.Close()
			if got := materialBackdrop(eng); got != tc.want {
				t.Errorf("materialBackdrop = %v, want %v", got, tc.want)
			}
		})
	}
}
