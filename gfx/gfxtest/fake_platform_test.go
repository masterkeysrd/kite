package gfxtest_test

import (
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
)

type stateEvent struct {
	state   gfx.WindowState
	changed gfx.Changed
}

type frameFixture struct {
	driver *gfxtest.Driver
	h      *gfx.WindowHandle
	win    *headless.Window
	app    *gfx.App
	mu     sync.Mutex
	events []stateEvent
	stop   func() error
}

func (f *frameFixture) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.events)
}

func (f *frameFixture) last() stateEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.events) == 0 {
		return stateEvent{}
	}
	return f.events[len(f.events)-1]
}

func (f *frameFixture) warned(field string) bool {
	for _, w := range f.app.ResolvedConfig().Warnings {
		if w.Field == field {
			return true
		}
	}
	return false
}

func openFrame(t *testing.T, cfg gfx.WindowConfig, fp *gfxtest.Driver) *frameFixture {
	t.Helper()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	f := &frameFixture{driver: fp, app: app, h: testWindow(app, cfg)}
	f.stop = runApp(t, app)
	f.win = waitOpened(t, fp)
	select {
	case <-fp.Running():
	case <-time.After(5 * time.Second):
		t.Fatal("app did not reach its event loop")
	}
	fp.WaitForIdle()
	f.h.Post(func() {
		f.h.AddEventListener(event.EventStateChange, func(ev event.Event) {
			change, ok := ev.(*gfx.WindowStateEvent)
			if !ok {
				t.Errorf("unexpected state event %T", ev)

				return
			}
			f.mu.Lock()
			f.events = append(f.events, stateEvent{state: change.State, changed: change.Changed})
			f.mu.Unlock()
		})
	})
	fp.WaitForIdle()
	t.Cleanup(func() { _ = f.stop() })
	return f
}

func TestWindowFrameSetters(t *testing.T) {
	tests := []struct {
		name  string
		do    func(h *gfx.WindowHandle)
		want  gfx.Changed
		check func(t *testing.T, f *frameFixture, s gfx.WindowState)
	}{
		{
			name: "SetSize",
			do:   func(h *gfx.WindowHandle) { h.SetSize(gfx.Size{Width: 500, Height: 400}) },
			want: gfx.ChangedSize,
			check: func(t *testing.T, f *frameFixture, s gfx.WindowState) {
				if s.Size != (gfx.Size{Width: 500, Height: 400}) {
					t.Errorf("State.Size = %v, want 500x400", s.Size)
				}
				if w, h := f.win.Dimensions(); w != 500 || h != 400 {
					t.Errorf("platform size = %vx%v", w, h)
				}
				if got := f.h.Config().Size; got != (gfx.Size{Width: 500, Height: 400}) {
					t.Errorf("Config.Size = %v", got)
				}
			},
		},
		{
			name: "SetMinSize",
			do:   func(h *gfx.WindowHandle) { h.SetMinSize(gfx.Size{Width: 200, Height: 100}) },
			want: gfx.ChangedMinSize,
			check: func(t *testing.T, f *frameFixture, s gfx.WindowState) {
				if s.MinSize != (gfx.Size{Width: 200, Height: 100}) {
					t.Errorf("State.MinSize = %v", s.MinSize)
				}
				if w, h, _, _ := f.win.SizeLimits(); w != 200 || h != 100 {
					t.Errorf("platform min = %vx%v", w, h)
				}
			},
		},
		{
			name: "SetMaxSize",
			do:   func(h *gfx.WindowHandle) { h.SetMaxSize(gfx.Size{Width: 1000, Height: 900}) },
			want: gfx.ChangedMaxSize,
			check: func(t *testing.T, f *frameFixture, s gfx.WindowState) {
				if s.MaxSize != (gfx.Size{Width: 1000, Height: 900}) {
					t.Errorf("State.MaxSize = %v", s.MaxSize)
				}
				if _, _, w, h := f.win.SizeLimits(); w != 1000 || h != 900 {
					t.Errorf("platform max = %vx%v", w, h)
				}
			},
		},
		{
			name: "SetResizable",
			do:   func(h *gfx.WindowHandle) { h.SetResizable(false) },
			want: gfx.ChangedResizable,
			check: func(t *testing.T, f *frameFixture, s gfx.WindowState) {
				if s.Resizable || f.win.Resizable() {
					t.Errorf("Resizable state %v platform %v, want false", s.Resizable, f.win.Resizable())
				}
			},
		},
		{
			name: "SetPosition",
			do:   func(h *gfx.WindowHandle) { h.SetPosition(gfx.Point{X: -300, Y: 40}) },
			want: gfx.ChangedPosition,
			check: func(t *testing.T, f *frameFixture, s gfx.WindowState) {
				if !s.PositionKnown || s.Position != (gfx.Point{X: -300, Y: 40}) {
					t.Errorf("Position = %v known %v", s.Position, s.PositionKnown)
				}
			},
		},
		{
			name: "Center",
			do:   func(h *gfx.WindowHandle) { h.Center() },
			want: gfx.ChangedPosition,
			check: func(t *testing.T, f *frameFixture, s gfx.WindowState) {
				want := gfx.Point{X: (1920 - 800) / 2, Y: (1040 - 600) / 2}
				if !s.PositionKnown || s.Position != want {
					t.Errorf("Position = %v known %v, want %v", s.Position, s.PositionKnown, want)
				}
			},
		},
		{
			name: "SetAlwaysOnTop",
			do:   func(h *gfx.WindowHandle) { h.SetAlwaysOnTop(true) },
			want: gfx.ChangedAlwaysOnTop,
			check: func(t *testing.T, f *frameFixture, s gfx.WindowState) {
				if !s.AlwaysOnTop || !f.win.AlwaysOnTop() {
					t.Errorf("AlwaysOnTop state %v platform %v", s.AlwaysOnTop, f.win.AlwaysOnTop())
				}
			},
		},
		{
			name: "SetFullscreen",
			do:   func(h *gfx.WindowHandle) { h.SetFullscreen(true) },
			want: gfx.ChangedDisplay | gfx.ChangedSize,
			check: func(t *testing.T, f *frameFixture, s gfx.WindowState) {
				if s.Display != gfx.DisplayStateFullscreen {
					t.Errorf("Display = %v, want fullscreen", s.Display)
				}
				if s.Size != (gfx.Size{Width: 1920, Height: 1080}) {
					t.Errorf("Size = %v, want the monitor", s.Size)
				}
			},
		},
		{
			name: "Maximize",
			do:   func(h *gfx.WindowHandle) { h.Maximize() },
			want: gfx.ChangedDisplay,
			check: func(t *testing.T, f *frameFixture, s gfx.WindowState) {
				if s.Display != gfx.DisplayStateMaximized {
					t.Errorf("Display = %v, want maximized", s.Display)
				}
			},
		},
		{
			name: "Minimize",
			do:   func(h *gfx.WindowHandle) { h.Minimize() },
			want: gfx.ChangedDisplay | gfx.ChangedVisible,
			check: func(t *testing.T, f *frameFixture, s gfx.WindowState) {
				if s.Display != gfx.DisplayStateMinimized || s.Visible {
					t.Errorf("Display = %v visible %v", s.Display, s.Visible)
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := openFrame(t, gfx.WindowConfig{}, gfxtest.NewDriver())
			before := f.count()
			tc.do(f.h)
			checkIdle(t, f.driver, func() bool { return f.count() > before }, "a state change")

			if got := f.count() - before; got != 1 {
				t.Fatalf("%d state changes, want exactly 1", got)
			}
			ev := f.last()
			if ev.changed != tc.want {
				t.Errorf("Changed = %v, want %v", ev.changed, tc.want)
			}
			tc.check(t, f, f.h.State())
		})
	}
}

func TestWindowFrameRestore(t *testing.T) {
	f := openFrame(t, gfx.WindowConfig{}, gfxtest.NewDriver())
	f.h.Maximize()
	checkIdle(t, f.driver, func() bool {
		return f.h.State().Display == gfx.DisplayStateMaximized
	}, "maximized")
	before := f.count()
	f.h.Restore()
	checkIdle(
		t,
		f.driver,
		func() bool { return f.h.State().Display == gfx.DisplayStateNormal },
		"restored",
	)
	checkIdle(t, f.driver, func() bool { return f.count() > before }, "a state change")
	if !f.last().changed.Has(gfx.ChangedDisplay) {
		t.Errorf("Changed = %v, want Maximized", f.last().changed)
	}
}

func TestWindowFrameFullscreenRoundTrip(t *testing.T) {
	f := openFrame(t, gfx.WindowConfig{}, gfxtest.NewDriver())
	f.h.SetFullscreen(true)
	checkIdle(t, f.driver, func() bool {
		return f.h.State().Display == gfx.DisplayStateFullscreen
	}, "fullscreen")
	f.h.SetFullscreen(false)
	checkIdle(
		t,
		f.driver,
		func() bool { return f.h.State().Display == gfx.DisplayStateNormal },
		"windowed",
	)
	if got := f.h.State().Size; got != (gfx.Size{Width: 800, Height: 600}) {
		t.Errorf("Size after leaving fullscreen = %v, want 800x600", got)
	}
}

func TestWindowFrameActivation(t *testing.T) {
	f := openFrame(t, gfx.WindowConfig{}, gfxtest.NewDriver())
	f.h.Focus()
	f.h.RequestAttention()
	f.h.RequestAttention()
	checkIdle(t, f.driver, func() bool {
		return f.win.FocusRequests() == 1 && f.win.AttentionRequests() == 2
	}, "focus and attention requests")
}

func TestWindowFrameInvalidValuesAreIgnored(t *testing.T) {
	nan := float32(math.NaN())
	tests := []struct {
		name  string
		do    func(h *gfx.WindowHandle)
		field string
	}{
		{"nan size", func(h *gfx.WindowHandle) { h.SetSize(gfx.Size{Width: nan, Height: 10}) }, "Size"},
		{"negative size", func(h *gfx.WindowHandle) { h.SetSize(gfx.Size{Width: -1, Height: 10}) }, "Size"},
		{"zero size", func(h *gfx.WindowHandle) { h.SetSize(gfx.Size{}) }, "Size"},
		{"negative min", func(h *gfx.WindowHandle) { h.SetMinSize(gfx.Size{Width: -5}) }, "MinSize"},
		{"negative max", func(h *gfx.WindowHandle) { h.SetMaxSize(gfx.Size{Height: -5}) }, "MaxSize"},
		{"nan position", func(h *gfx.WindowHandle) { h.SetPosition(gfx.Point{X: nan}) }, "Position"},
		{
			"min above max",
			func(h *gfx.WindowHandle) {
				h.SetMaxSize(gfx.Size{Width: 300})
				h.SetMinSize(gfx.Size{Width: 400})
			},
			"MinSize",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := openFrame(t, gfx.WindowConfig{}, gfxtest.NewDriver())
			tc.do(f.h)
			f.driver.WaitForIdle()
			if !f.warned(tc.field) {
				t.Errorf("no warning for %s: %v", tc.field, f.app.ResolvedConfig().Warnings)
			}
			if w, h := f.win.Dimensions(); w != 800 || h != 600 {
				t.Errorf("platform size = %vx%v, want unchanged", w, h)
			}
			if got := f.h.State().MinSize; got != (gfx.Size{}) {
				t.Errorf("State.MinSize = %v, want unchanged", got)
			}
		})
	}
}

func TestWindowFramePositionUnsupportedWarnsAndKeepsState(t *testing.T) {
	fp := gfxtest.NewDriver()
	fp.NoWindowPosition()
	f := openFrame(t, gfx.WindowConfig{}, fp)
	before := f.count()
	f.h.SetPosition(gfx.Point{X: 10, Y: 10})
	f.h.Center()
	f.driver.WaitForIdle()
	if !f.warned("Position") {
		t.Errorf("no Position warning: %v", f.app.ResolvedConfig().Warnings)
	}
	st := f.h.State()
	if st.PositionKnown || st.Position != (gfx.Point{}) {
		t.Errorf("Position = %v known %v, want unknown", st.Position, st.PositionKnown)
	}
	if f.count() != before {
		t.Errorf("%d state changes, want none", f.count()-before)
	}
}

func TestWindowFrameInitialConfigAndKnownFlags(t *testing.T) {
	cfg := gfx.WindowConfig{
		MinWidth: 100, MinHeight: 50, MaxWidth: 900, MaxHeight: 700,
		FixedSize: true, AlwaysOnTop: true,
	}
	f := openFrame(t, cfg, gfxtest.NewDriver())
	st := f.h.State()
	if st.MinSize != (gfx.Size{Width: 100, Height: 50}) ||
		st.MaxSize != (gfx.Size{Width: 900, Height: 700}) {
		t.Errorf("limits = %v %v", st.MinSize, st.MaxSize)
	}
	if st.Resizable || !st.AlwaysOnTop {
		t.Errorf("Resizable %v AlwaysOnTop %v", st.Resizable, st.AlwaysOnTop)
	}
	if !st.PositionKnown || !st.MonitorKnown || st.Display != gfx.DisplayStateNormal {
		t.Errorf("initial state = %+v", st)
	}
	if st.Monitor.Scale != 1 || st.Monitor.Bounds.Size.Width != 1920 {
		t.Errorf("Monitor = %+v", st.Monitor)
	}
	if !strings.Contains(gfx.ChangedMinSize.String(), "MinSize") {
		t.Error("Changed names are missing MinSize")
	}
}

func TestWindowFrameSettersBeforeRun(t *testing.T) {
	fp := gfxtest.NewDriver()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	h := testWindow(app, gfx.WindowConfig{})
	h.SetMaxSize(gfx.Size{Width: 700, Height: 650})
	h.SetPosition(gfx.Point{X: 25, Y: 35})
	if got := h.State().MaxSize; got != (gfx.Size{Width: 700, Height: 650}) {
		t.Errorf("MaxSize before open = %v", got)
	}
	stop := runApp(t, app)
	win := waitOpened(t, fp)
	checkIdle(t, fp, func() bool {
		p, _ := win.Position()
		_, _, mw, mh := win.SizeLimits()
		return p == (gfx.Point{X: 25, Y: 35}) && mw == 700 && mh == 650
	}, "queued setters applied at open")
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

func TestWindowFrameSettersFromOtherGoroutines(t *testing.T) {
	f := openFrame(t, gfx.WindowConfig{}, gfxtest.NewDriver())
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			f.h.SetPosition(gfx.Point{X: float32(i), Y: float32(i)})
			f.h.SetAlwaysOnTop(i%2 == 0)
			f.h.SetTitle(string(rune('a' + i)))
		})
	}
	wg.Wait()
	checkIdle(t, f.driver, func() bool {
		st := f.h.State()
		return st.PositionKnown &&
			f.win.AlwaysOnTop() == st.AlwaysOnTop &&
			f.win.Title() == st.Title
	}, "the native window to match State after concurrent setters")
}
