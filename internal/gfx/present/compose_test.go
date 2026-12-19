package present

import (
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/platformtest"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

type nativeProbe struct {
	platform.Window
	pending []func()
	shows   int
	hides   int
	canvas  backend.Color
}

var _ platform.Window = (*nativeProbe)(nil)

func (p *nativeProbe) Show(done func()) {
	p.pending = append(p.pending, func() { p.shows++; done() })
}

func (p *nativeProbe) Hide(done func()) {
	p.pending = append(p.pending, func() { p.hides++; done() })
}

func (p *nativeProbe) SetCanvasColor(c backend.Color) {
	p.pending = append(p.pending, func() { p.canvas = c })
}

func (p *nativeProbe) dispatch() {
	pending := p.pending
	p.pending = nil
	for _, run := range pending {
		run()
	}
}

type canvasSurface struct {
	gpu.NopSurface
	fill, drawn backend.Color
}

var _ gpu.Surface = (*canvasSurface)(nil)

func (s *canvasSurface) SetFrameCanvas(c backend.Color) { s.fill = c }

func (s *canvasSurface) Draw(list *backend.DisplayList) (gpu.DrawnFrame, error) {
	s.drawn = s.fill
	return s.NopSurface.Draw(list)
}

func TestComposedCanvas(t *testing.T) {
	for _, tc := range []struct {
		name string
		fill backend.Color
	}{
		{"opaque", backend.RGBA8(14, 26, 31, 255)},
		{"translucent", backend.RGBA8(1, 2, 3, 90)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.fill
			s := new(canvasSurface)
			r := NewRenderer()
			r.Bind(gpu.NopDriver{}, func(backend.Window) (gpu.Surface, error) {
				return s, nil
			})
			defer r.Close()
			w := newWrapped(r, &sizedWindow{})
			p := new(nativeProbe)
			native := composed{p, w.Swapchain}
			native.SetCanvasColor(c)
			w.frame(t, 40, 30, 1)
			if s.drawn != c || p.canvas != (backend.Color{}) || len(p.pending) != 1 {
				t.Fatalf("draw %v, native %v, pending %d", s.drawn, p.canvas, len(p.pending))
			}
			p.dispatch()
			if p.canvas != c {
				t.Errorf("native fill %v, want %v", p.canvas, c)
			}
		})
	}
}

type backdropProbe struct {
	nativeProbe
	facts platform.Facts
	last  theme.Backdrop
}

func (p *backdropProbe) Facts() platform.Facts { return p.facts }

func (p *backdropProbe) Sync(done func()) {
	p.pending = append(p.pending, done)
}

func (p *backdropProbe) SetBackdrop(b theme.Backdrop, done func(bool)) {
	p.pending = append(p.pending, func() {
		p.last = b
		p.facts.Backdrop = b != theme.BackdropOpaque
		done(p.facts.Backdrop)
	})
}

type alphaProbe struct {
	gpu.NopSurface
	available, enabled bool
}

func (p *alphaProbe) SupportsTransparent() bool { return p.available }
func (p *alphaProbe) SetTransparent(on bool) error {
	p.enabled = on && p.available
	return nil
}

func TestComposedBackdrop(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		backdrop                     theme.Backdrop
		support, panel, loss, active bool
	}{
		{"supported", theme.BackdropTransparent, true, false, false, true},
		{"unsupported", theme.BackdropTransparent, false, false, false, false},
		{"panel", theme.BackdropOpaque, true, true, false, false},
		{"late loss", theme.BackdropTransparent, true, false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := &alphaProbe{available: tc.support}
				r := NewRenderer()
				r.Bind(gpu.NopDriver{}, func(backend.Window) (gpu.Surface, error) {
					return s, nil
				})
				defer r.Close()
				w := newWrapped(r, &sizedWindow{})
				p := &backdropProbe{facts: platform.Facts{Caps: backend.CapBackdrop, Alpha: tc.panel}}
				win := &composed{p, w.Swapchain}
				w.owner = win
				caps, inactive, answers := 0, 0, 0
				wantCaps := []bool{tc.support, false}
				in := w.inbox
				w.inbox = emitter(func(raw backend.RawEvent) {
					switch e := raw.(type) {
					case *backend.RawCapsChangeEvent:
						if e.Caps != win.Capabilities() {
							t.Errorf("payload %v, published %v", e.Caps, win.Capabilities())
						}
						got := win.Capabilities().Has(backend.CapBackdrop)
						if caps < len(wantCaps) && got != wantCaps[caps] {
							t.Errorf("caps change %d read backdrop=%v, want %v", caps, got,
								wantCaps[caps])
						}
						caps++
					case *backend.RawBackdropActiveEvent:
						if !e.Active {
							inactive++
						}
					}
					in.Post(raw)
				})
				reads := 0
				win.SetBackdrop(tc.backdrop, func(active bool) {
					answers++
					if active != tc.active {
						t.Errorf("active=%v, want %v", active, tc.active)
					}
					if got := win.Capabilities(); got.Has(backend.CapBackdrop) != tc.support {
						t.Errorf("caps=%v when the backdrop answered", got)
					}
					reads++
				})
				p.dispatch()
				synctest.Wait()
				if reads != 0 || answers != 0 || caps != 1 || s.enabled != tc.support {
					t.Fatalf("answers=%d caps=%d enabled=%v", answers, caps, s.enabled)
				}
				p.dispatch()
				if reads != 1 || answers != 1 || p.facts.Backdrop != tc.active {
					t.Fatalf("answers=%d native=%v", answers, p.last)
				}
				corrected := tc.backdrop != theme.BackdropOpaque && !tc.support
				if corrected != (p.last == theme.BackdropOpaque && inactive == 1) {
					t.Fatalf("native=%v inactive=%d, corrected want %v", p.last, inactive, corrected)
				}
				if tc.loss {
					s.available, s.enabled = false, false
					w.frame(t, 20, 20, 1)
					synctest.Wait()
					p.dispatch()
					if caps != 2 || inactive != 1 || p.last != theme.BackdropOpaque || answers != 1 {
						t.Errorf("caps=%d inactive=%d native=%v answers=%d", caps, inactive, p.last, answers)
					}
				}
			})
		})
	}
}

func TestNativeConfigure(t *testing.T) {
	for _, tc := range []struct {
		name      string
		queueHide bool
	}{
		{"ack and reuse", false},
		{"hide before ack", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := new(gputest.Recorder)
			r := newTestRenderer(rec)
			defer r.Close()
			w := newHidden(r, &sizedWindow{})
			p := new(nativeProbe)
			native := composed{p, w.Swapchain}
			w.RequireConfigure()
			native.Show()
			p.dispatch()
			if p.shows != 0 {
				t.Fatal("mapped before recording")
			}
			w.end(t)
			p.dispatch()
			w.unavailable(t)
			if p.shows != 1 || w.state != stateChanging || rec.FrameCount() != 0 {
				t.Fatal("incorrect state before configure")
			}
			if tc.queueHide {
				native.Hide()
			}
			w.Configured()
			p.dispatch()
			w.settle(t)
			if tc.queueHide {
				if p.hides != 1 || w.state != stateHidden || rec.FrameCount() != 0 {
					t.Fatal("queued hide must precede drawing")
				}
				return
			}
			if rec.FrameCount() != 1 || w.state != stateReady {
				t.Fatal("first draw")
			}
			native.Show()
			p.dispatch()
			w.Tick()
			if w.state != stateTokenOut || p.shows != 2 {
				t.Fatal("configured reuse")
			}
		})
	}
}

// seeThroughNative is a platform window created with an active backdrop.
type seeThroughNative struct {
	*platformtest.Native
	active bool
}

func (*seeThroughNative) Capabilities() backend.Caps { return backend.CapBackdrop }
func (n *seeThroughNative) BackdropActive() bool     { return n.active }
func (n *seeThroughNative) SetBackdrop(b theme.Backdrop) bool {
	n.active = b != theme.BackdropOpaque
	return n.active
}

// queuePlatform binds its windows to one command queue the test drains as
// the window system's thread.
type queuePlatform struct {
	q    platform.Queue
	last *seeThroughNative
}

var _ platform.WindowSystem = (*queuePlatform)(nil)

func (*queuePlatform) SupportsTray() bool               { return false }
func (*queuePlatform) OpenTray() (tray.Tray, error)     { return tray.NewMemoryTray(), nil }
func (*queuePlatform) Start(backend.StartOptions) error { return nil }
func (*queuePlatform) Wake()                            {}
func (*queuePlatform) Close()                           {}
func (*queuePlatform) PollEvents(_ time.Time, buf []backend.RawEvent) []backend.RawEvent {
	return buf
}
func (p *queuePlatform) CreateWindow(
	_ backend.WindowOptions, _ backend.Inbox, target platform.Target,
) (platform.Window, error) {
	p.last = &seeThroughNative{Native: new(platformtest.Native), active: true}
	return platform.Bind(p.last, &p.q, p, target), nil
}

// eventLog records the window events posted from any goroutine.
type eventLog struct {
	mu             sync.Mutex
	caps, inactive int
}

func (l *eventLog) Post(raw backend.RawEvent) {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch e := raw.(type) {
	case *backend.RawCapsChangeEvent:
		l.caps++
	case *backend.RawBackdropActiveEvent:
		if !e.Active {
			l.inactive++
		}
	}
}

func (l *eventLog) counts() (int, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.caps, l.inactive
}

func TestComposedBackdropBusyRenderer(t *testing.T) {
	for _, tc := range []struct {
		name    string
		support bool
	}{{"supported", true}, {"unsupported", false}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := &alphaProbe{available: tc.support}
				r := NewRenderer()
				r.Bind(gpu.NopDriver{}, func(backend.Window) (gpu.Surface, error) {
					return s, nil
				})
				gate := make(chan struct{})
				r.enqueue(func() { <-gate })
				p := new(queuePlatform)
				in := new(eventLog)
				win, err := r.Compose(p, backend.WindowOptions{}, in)
				if err != nil {
					t.Fatal(err)
				}
				synctest.Wait()
				caps, inactive := in.counts()
				if caps != 0 || inactive != 0 || !p.last.active || s.enabled ||
					!win.Capabilities().Has(backend.CapBackdrop) {
					t.Fatalf("caps=%d inactive=%d before the GPU answered", caps, inactive)
				}
				close(gate)
				synctest.Wait()
				caps, _ = in.counts()
				if caps != 1 || s.enabled != tc.support ||
					win.Capabilities().Has(backend.CapBackdrop) != tc.support {
					t.Fatalf("caps events=%d gpu=%v caps=%v", caps, s.enabled, win.Capabilities())
				}
				p.q.Drain()
				_, inactive = in.counts()
				if p.last.active != tc.support || inactive != boolCount(!tc.support) {
					t.Errorf("native=%v inactive=%d", p.last.active, inactive)
				}
				win.Close()
				synctest.Wait()
				p.q.Drain()
				if err := r.Close(); err != nil {
					t.Error(err)
				}
			})
		})
	}
}

// menuNative is a platform window whose application menu host comes and
// goes from another goroutine, as the D-Bus watcher does on Linux.
type menuNative struct {
	*platformtest.Native
	inbox backend.Inbox
	caps  atomic.Uint64
}

func (n *menuNative) Capabilities() backend.Caps { return backend.Caps(n.caps.Load()) }

// setHost changes the native caps, then posts the change, like the watcher.
func (n *menuNative) setHost(hosted bool) {
	var c backend.Caps
	if hosted {
		c = backend.CapAppMenu
	}
	n.caps.Store(uint64(c))
	n.inbox.Post(&backend.RawCapsChangeEvent{Caps: c})
}

type menuPlatform struct {
	queuePlatform
	native     *menuNative
	whileBound bool
}

func (p *menuPlatform) CreateWindow(
	_ backend.WindowOptions, in backend.Inbox, target platform.Target,
) (platform.Window, error) {
	p.native = &menuNative{Native: new(platformtest.Native), inbox: in}
	win := platform.Bind(p.native, &p.q, p, target)
	if p.whileBound {
		p.native.setHost(true)
	}
	return win, nil
}

// capsReads records what Capabilities returned when each change arrived.
type capsReads struct {
	mu       sync.Mutex
	win      backend.Window
	reads    []backend.Caps
	payloads []backend.Caps
}

func (c *capsReads) Post(raw backend.RawEvent) {
	change, ok := raw.(*backend.RawCapsChangeEvent)
	if !ok {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads = append(c.reads, c.win.Capabilities())
	c.payloads = append(c.payloads, change.Caps)
}

func (c *capsReads) got() []backend.Caps {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.reads)
}

func TestQueuedCapsSnapshots(t *testing.T) {
	for _, want := range [][]backend.Caps{
		{backend.CapAppMenu, 0},
		{0, backend.CapAppMenu, 0},
	} {
		p := new(menuPlatform)
		in := new(capsReads)
		queue := &capsInbox{Inbox: in}
		native := &menuNative{Native: new(platformtest.Native), inbox: queue}
		for _, caps := range want {
			native.setHost(caps.Has(backend.CapAppMenu))
		}
		w := &composed{platform.Bind(native, &p.q, p, nil), new(Swapchain)}
		in.win = w
		queue.bind(w)
		p.q.Drain()
		if !slices.Equal(in.payloads, want) || !slices.Equal(in.got(), want) {
			t.Errorf("payloads %v, published %v; want %v", in.payloads, in.got(), want)
		}
	}
}

func TestComposedCapsChangePublishedFirst(t *testing.T) {
	for _, tc := range []struct {
		name       string
		whileBound bool
		toggles    []bool
		want       []backend.Caps
	}{
		{"host appears", false, []bool{true}, []backend.Caps{backend.CapAppMenu}},
		{"host appears and leaves", false, []bool{true, false},
			[]backend.Caps{backend.CapAppMenu, 0}},
		{"change while the window is created", true, nil, []backend.Caps{backend.CapAppMenu}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewRenderer()
			r.Bind(gpu.NopDriver{}, func(backend.Window) (gpu.Surface, error) {
				return gpu.NopSurface{}, nil
			})
			defer r.Close()
			p := &menuPlatform{whileBound: tc.whileBound}
			in := new(capsReads)
			in.mu.Lock()
			win, err := r.Compose(p, backend.WindowOptions{}, in)
			if err != nil {
				in.mu.Unlock()
				t.Fatal(err)
			}
			in.win = win
			in.mu.Unlock()
			if got := in.got(); len(got) != 0 {
				t.Fatalf("change reached the app before the window thread ran: %v", got)
			}
			p.q.Drain()
			for i, hosted := range tc.toggles {
				done := make(chan struct{})
				go func() {
					defer close(done)
					p.native.setHost(hosted)
				}()
				<-done
				if got := in.got(); len(got) != i {
					t.Fatalf("change %d reached the app before the window thread ran: %v", i, got)
				}
				p.q.Drain()
			}
			if got := in.got(); !slices.Equal(got, tc.want) {
				t.Errorf("caps read on each change = %v, want %v", got, tc.want)
			}
			if !slices.Equal(in.payloads, tc.want) {
				t.Errorf("caps payloads = %v, want %v", in.payloads, tc.want)
			}
			win.Close()
			p.q.Drain()
		})
	}
}

func boolCount(b bool) int {
	if b {
		return 1
	}
	return 0
}
