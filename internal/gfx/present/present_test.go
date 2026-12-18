package present

import (
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/platformtest"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/batch"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

// sizedWindow reports a window size and counts how often it was asked. It is
// a frame target the tests drive directly, never reached through a backend.
type sizedWindow struct {
	platformtest.Window
	width, height, scale float32
	contentW             float32
	sizeCalls            atomic.Int32
}

var _ backend.Window = (*sizedWindow)(nil)

func (*sizedWindow) Capabilities() backend.Caps { return backend.CapWindowSize }

func (w *sizedWindow) Size() (float32, float32, float32) {
	w.sizeCalls.Add(1)
	return w.width, w.height, w.scale
}
func (w *sizedWindow) SetContentSize(width, _ float32)  { w.contentW = width }
func (w *sizedWindow) SetSizeLimits(_, _, _, _ float32) {}
func (w *sizedWindow) SetResizable(bool)                {}

type fakeTicks struct{ paused bool }

func (t *fakeTicks) Pause()  { t.paused = true }
func (t *fakeTicks) Resume() { t.paused = false }

type testChange struct {
	w    *Swapchain
	kind Change
}

func (c testChange) Apply() { c.w.Changed(c.kind) }

func (w *wrappedWindow) DisplayTicks(platform.TickTarget) platform.TickSource {
	return w.ticks
}

func (w *wrappedWindow) Present(f platform.Frame, done func(error)) {
	if w.pendingPresent != nil {
		w.pendingPresent <- queuedFrame{f, done}
		return
	}
	done(f.Present())
}

type queuedFrame struct {
	frame platform.Frame
	done  func(error)
}

type wrappedWindow struct {
	pendingPresent chan queuedFrame
	*sizedWindow
	*Swapchain
	tokens  atomic.Uint64
	done    chan uint64
	exposes atomic.Int32
}

func newHidden(r *Renderer, pw *sizedWindow) *wrappedWindow {
	w := &wrappedWindow{sizedWindow: pw, Swapchain: r.NewSwapchain(), done: make(chan uint64, 64)}
	w.ticks = &fakeTicks{}
	w.Attach(w, func(raw backend.RawEvent) {
		if ev, ok := raw.(*backend.RawBeginFrameEvent); ok {
			if ev.Repaint {
				w.exposes.Add(1)
			}
			w.done <- w.tokens.Add(1)
		}
	})
	<-w.done
	w.exposes.Store(0)
	return w
}

func newWrapped(r *Renderer, pw *sizedWindow) *wrappedWindow {
	w := newHidden(r, pw)
	w.Request(Show, testChange{w.Swapchain, Show})
	return w
}

// frame records one frame of the given logical size and waits until the
// renderer reports it done.
func (w *wrappedWindow) frame(t *testing.T, width, height, scale float32) {
	t.Helper()
	if !w.begin(t, width, height, scale) {
		return
	}
	if _, err := w.EndFrame(); err != nil {
		t.Fatalf("EndFrame: %v", err)
	}
	w.wait(t)
}

func (w *wrappedWindow) begin(t *testing.T, width, height, scale float32) bool {
	t.Helper()
	surf := w.BeginFrame()
	if surf == nil {
		t.Fatal("BeginFrame = nil")
		return false
	}
	surf.(*backend.DisplayList).SetViewport(geom.Size{Width: width, Height: height}, scale)
	return true
}

func (w *wrappedWindow) wait(t *testing.T) uint64 {
	t.Helper()
	w.Tick()
	w.settle(t)
	select {
	case n := <-w.done:
		return n
	default:
		t.Fatal("missing token after tick and presentation")
		return 0
	}
}

func newTestRenderer(rec *gputest.Recorder) *Renderer {
	r := NewRenderer()
	r.Bind(rec, func(backend.Window) (gpu.Surface, error) { return rec, nil })
	return r
}

// gateSurface is a surface whose Render waits for the test to release it.
type gateSurface struct {
	gpu.Surface
	entered chan struct{}
	gate    chan struct{}
	err     error
	renders atomic.Int32
	closes  atomic.Int32
}

func (s *gateSurface) Close() error {
	s.closes.Add(1)
	return s.Surface.Close()
}

func newGateSurface() *gateSurface {
	return &gateSurface{
		Surface: new(gputest.Recorder),
		entered: make(chan struct{}, 8),
		gate:    make(chan struct{}),
	}
}

func (s *gateSurface) Draw(list *backend.DisplayList) (gpu.DrawnFrame, error) {
	s.renders.Add(1)
	s.entered <- struct{}{}
	<-s.gate
	if s.err != nil {
		return nil, s.err
	}
	return s.Surface.Draw(list)
}

func newGateRenderer(s *gateSurface) *Renderer {
	r := NewRenderer()
	r.Bind(new(gputest.Recorder), func(backend.Window) (gpu.Surface, error) { return s, nil })
	return r
}

func TestWrappedWindowKeepsOptionalInterfacesAndCaps(t *testing.T) {
	bare := &sizedWindow{width: 100, height: 50, scale: 2}
	wrapped := newWrapped(newTestRenderer(new(gputest.Recorder)), bare)

	var win backend.Window = wrapped
	sizer, ok := win.(backend.Resizer)
	if !ok {
		t.Fatal("wrapped window lost WindowSizeTarget")
	}
	sizer.SetContentSize(320, 200)
	if bare.contentW != 320 {
		t.Errorf("SetContentSize reached the platform window = %v, want 320", bare.contentW)
	}
	if got, want := win.Capabilities(), bare.Capabilities(); got != want {
		t.Errorf("wrapped Capabilities = %v, want %v", got, want)
	}
	if !win.Capabilities().Has(backend.CapWindowSize) {
		t.Error("wrapped window does not report CapWindowSize")
	}
}

func TestSwapchainFrameLifecycle(t *testing.T) {
	rec := new(gputest.Recorder)
	w := newWrapped(newTestRenderer(rec), &sizedWindow{})

	first := w.BeginFrame()
	if first == nil {
		t.Fatal("first BeginFrame = nil")
	}
	if w.BeginFrame() != nil {
		t.Error("BeginFrame while a frame is open must return nil")
	}
	first.(*backend.DisplayList).SetViewport(geom.Size{Width: 100, Height: 50}, 2)
	if _, err := w.EndFrame(); err != nil {
		t.Fatal(err)
	}
	w.wait(t)
	if got := rec.Resizes(); len(got) != 1 || got[0].WidthPx != 200 || got[0].HeightPx != 100 {
		t.Errorf("resizes after first frame = %+v, want one 200x100", got)
	}
	if rec.FrameCount() != 1 {
		t.Errorf("frames = %d, want 1", rec.FrameCount())
	}

	w.frame(t, 100, 50, 2)
	if got := len(rec.Resizes()); got != 1 {
		t.Errorf("resizes after unchanged frame = %d, want 1", got)
	}

	w.frame(t, 120, 50, 2)
	if got := rec.Resizes(); len(got) != 2 || got[1].WidthPx != 240 {
		t.Errorf("resizes after host resize = %+v, want a second 240px wide", got)
	}
}

func TestSwapchainFrameSizeComesFromTheHost(t *testing.T) {
	tests := []struct {
		name         string
		window       [3]float32
		host         [3]float32
		wantW, wantH int
	}{
		{"host smaller than window", [3]float32{999, 999, 1}, [3]float32{100, 50, 2}, 200, 100},
		{"host larger than window", [3]float32{10, 10, 1}, [3]float32{300, 200, 1}, 300, 200},
		{"window scale ignored", [3]float32{100, 50, 4}, [3]float32{100, 50, 1}, 100, 50},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := new(gputest.Recorder)
			pw := &sizedWindow{width: tc.window[0], height: tc.window[1], scale: tc.window[2]}
			w := newWrapped(newTestRenderer(rec), pw)

			surf := w.BeginFrame().(*backend.DisplayList)
			if size, _ := surf.Viewport(); size != (geom.Size{}) {
				t.Errorf("viewport before the host set it = %v, want unset", size)
			}
			surf.SetViewport(geom.Size{Width: tc.host[0], Height: tc.host[1]}, tc.host[2])
			if _, err := w.EndFrame(); err != nil {
				t.Fatal(err)
			}
			w.wait(t)

			got := rec.Resizes()
			if len(got) != 1 || got[0].WidthPx != tc.wantW || got[0].HeightPx != tc.wantH {
				t.Errorf("resizes = %+v, want one %dx%d", got, tc.wantW, tc.wantH)
			}
			last, ok := rec.LastList()
			if !ok {
				t.Fatal("no frame rendered")
			}
			if size, scale := last.Viewport(); size.Width != tc.host[0] ||
				size.Height != tc.host[1] || scale != tc.host[2] {
				t.Errorf("rendered viewport = %v @%v, want the host's %v", size, scale, tc.host)
			}
			if n := pw.sizeCalls.Load(); n != 0 {
				t.Errorf("window Size called %d times, want 0", n)
			}
		})
	}
}

func TestSwapchainOneTokenPerPresentedFrameAndTick(t *testing.T) {
	tests := []struct {
		name     string
		frames   int
		wantDone []uint64
	}{
		{"one drawn frame", 1, []uint64{2}},
		{"three drawn frames", 3, []uint64{2, 3, 4}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := new(gputest.Recorder)
			w := newWrapped(newTestRenderer(rec), &sizedWindow{})
			var done []uint64
			for range tc.frames {
				if !w.begin(t, 10, 10, 1) {
					return
				}
				if _, err := w.EndFrame(); err != nil {
					t.Fatal(err)
				}
				done = append(done, w.wait(t))
			}
			if rec.FrameCount() != tc.frames {
				t.Fatalf("frames drawn = %d, want %d", rec.FrameCount(), tc.frames)
			}
			if !slices.Equal(done, tc.wantDone) {
				t.Fatalf("done = %v, want %v", done, tc.wantDone)
			}
		})
	}
}

func TestSwapchainEndFrameWithoutBeginFrame(t *testing.T) {
	w := newWrapped(newTestRenderer(new(gputest.Recorder)), &sizedWindow{})
	if _, err := w.EndFrame(); err == nil {
		t.Error("EndFrame without BeginFrame = nil, want an error")
	}
}

func TestSwapchainRejectsRecordingDuringDrawing(t *testing.T) {
	s := newGateSurface()
	w := newWrapped(newGateRenderer(s), &sizedWindow{})

	w.begin(t, 10, 10, 1)
	if _, err := w.EndFrame(); err != nil {
		t.Fatal(err)
	}
	<-s.entered
	w.Tick()
	if w.BeginFrame() != nil || w.state != stateDrawing || !w.busy[w.slot] {
		t.Fatal("a second recording used a renderer-owned list")
	}
	first := w.pool[w.slot]
	close(s.gate)
	if got := w.wait(t); got != 2 {
		t.Fatalf("next token = %d, want 2", got)
	}
	w.frame(t, 10, 10, 1)
	if s.renders.Load() != 2 || w.pool[w.slot] == first || len(w.pool) != 2 ||
		w.busy != [2]bool{} || w.active != nil {
		t.Fatal("pool ownership or render count after two frames")
	}
	w.Release()
}

func BenchmarkFrameHandoff(b *testing.B) {
	r := NewRenderer()
	r.Bind(gpu.NopDriver{}, func(backend.Window) (gpu.Surface, error) {
		return gpu.NopSurface{}, nil
	})
	w := newWrapped(r, &sizedWindow{})
	list := backend.NewDisplayList()
	list.SetViewport(geom.Size{Width: 8, Height: 8}, 1)
	b.ReportAllocs()
	for b.Loop() {
		w.state = stateDrawing
		w.renderJob(list)
	}
	if w.err != nil || w.state != stateReady {
		b.Fatalf("state=%v error=%v", w.state, w.err)
	}
	if err := r.Close(); err != nil {
		b.Fatal(err)
	}
}

func TestPresentationOnAnotherGoroutine(t *testing.T) {
	for _, tc := range []struct {
		name      string
		err       error
		wantHooks int32
	}{
		{"success", nil, 1},
		{"failure", errors.New("present failed"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestRenderer(new(gputest.Recorder))
			defer r.Close()
			w := newWrapped(r, &sizedWindow{})
			w.pendingPresent = make(chan queuedFrame, 1)
			var hooks atomic.Int32
			w.OnPresented(func() { hooks.Add(1) })
			w.begin(t, 10, 10, 1)
			if _, err := w.EndFrame(); err != nil {
				t.Fatal(err)
			}
			p := <-w.pendingPresent
			w.Tick()
			if w.tokens.Load() != 1 || hooks.Load() != 0 || w.BeginFrame() != nil {
				t.Fatal("frame released before presentation")
			}
			p.done(errors.Join(p.frame.Present(), tc.err))
			if got := w.pendingDone(); !slices.Equal(got, []uint64{2}) {
				t.Fatalf("tokens = %v, want [2]", got)
			}
			if hooks.Load() != tc.wantHooks || !errors.Is(w.err, tc.err) {
				t.Fatalf("hooks = %d, error = %v", hooks.Load(), w.err)
			}
			w.Release()
		})
	}
}

func TestSwapchainReportsRendererErrorsOnce(t *testing.T) {
	boom := errors.New("render failed")
	s := newGateSurface()
	s.err = boom
	close(s.gate)
	w := newWrapped(newGateRenderer(s), &sizedWindow{})

	w.begin(t, 10, 10, 1)
	if _, err := w.EndFrame(); err != nil {
		t.Fatalf("EndFrame of the failing frame = %v, want nil", err)
	}
	w.wait(t)

	w.begin(t, 10, 10, 1)
	if _, err := w.EndFrame(); !errors.Is(err, boom) {
		t.Fatalf("EndFrame after the failure = %v, want %v", err, boom)
	}
	w.wait(t)
	s.err = nil
	w.begin(t, 10, 10, 1)
	if _, err := w.EndFrame(); !errors.Is(err, boom) {
		t.Fatalf("the second failing frame = %v, want %v", err, boom)
	}
	w.wait(t)
	w.begin(t, 10, 10, 1)
	if _, err := w.EndFrame(); err != nil {
		t.Fatalf("EndFrame after the error was reported = %v, want nil", err)
	}
	w.wait(t)
}

func TestQueuedPresentationDefersTeardownToRenderer(t *testing.T) {
	for _, result := range []error{nil, errors.New("presentation failed")} {
		rec := new(gputest.Recorder)
		r := newTestRenderer(rec)
		w := newWrapped(r, &sizedWindow{})
		w.pendingPresent = make(chan queuedFrame, 1)
		w.begin(t, 8, 8, 1)
		if _, err := w.EndFrame(); err != nil {
			t.Fatal(err)
		}
		p := <-w.pendingPresent
		entered, resume := make(chan struct{}), make(chan struct{})
		r.enqueue(func() {
			close(entered)
			<-resume
		})
		<-entered
		w.Release()
		p.done(errors.Join(p.frame.Present(), result))
		if rec.Closed() {
			t.Error("presentation goroutine freed the GPU surface")
		}
		drained := make(chan struct{})
		r.enqueue(func() { close(drained) })
		close(resume)
		<-drained
		if !rec.Closed() {
			t.Error("renderer did not tear down the surface before shutdown")
		}
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
		if !rec.Closed() || !errors.Is(w.err, result) {
			t.Fatalf("closed=%v error=%v", rec.Closed(), w.err)
		}
	}
}

func TestSwapchainReleaseDefersTeardownUntilPresented(t *testing.T) {
	rec := new(gputest.Recorder)
	s := newGateSurface()
	s.Surface = rec
	w := newWrapped(newGateRenderer(s), &sizedWindow{})

	w.begin(t, 10, 10, 1)
	if _, err := w.EndFrame(); err != nil {
		t.Fatal(err)
	}
	<-s.entered

	w.Release()
	w.Release()
	if w.state != stateWaiting || rec.Closed() || w.BeginFrame() != nil {
		t.Fatal("close during drawing did not defer teardown")
	}
	close(s.gate)
	w.settle(t)
	w.settle(t)
	if s.closes.Load() != 1 || s.renders.Load() != 1 {
		t.Fatal("expected one draw followed by one teardown")
	}
	if !w.closed || w.state != stateChanging || len(w.pending) != 0 {
		t.Fatal("presentation did not complete teardown")
	}
	if !rec.Closed() {
		t.Error("Release did not close the surface")
	}
	if rec.FrameCount() != 1 {
		t.Errorf("frames = %d, want the frame in flight drawn", rec.FrameCount())
	}
	if w.BeginFrame() != nil {
		t.Error("BeginFrame after Release must return nil")
	}
	if _, err := w.EndFrame(); err == nil {
		t.Error("EndFrame after Release = nil, want an error")
	}
}

func TestSwapchainCloseFreesSurface(t *testing.T) {
	rec := new(gputest.Recorder)
	w := newWrapped(newTestRenderer(rec), &sizedWindow{})
	w.frame(t, 10, 10, 1)
	w.Release()
	w.Release()
	w.settle(t)
	if !rec.Closed() {
		t.Error("Release did not close the surface")
	}
}

func TestSwapchainPresentedRunsAfterRenderBeforeDone(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantCalled bool
	}{
		{"successful frame", nil, true},
		{"failed frame", errors.New("render failed"), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newGateSurface()
			s.err = tc.err
			close(s.gate)
			w := newWrapped(newGateRenderer(s), &sizedWindow{})
			var called atomic.Bool
			w.OnPresented(func() { called.Store(true) })
			w.begin(t, 10, 10, 1)
			if _, err := w.EndFrame(); err != nil {
				t.Fatal(err)
			}
			w.wait(t)
			if got := called.Load(); got != tc.wantCalled {
				t.Errorf("presented called = %v, want %v", got, tc.wantCalled)
			}
		})
	}
}

func TestRendererQueuesUploadsUntilFirstSwapchain(t *testing.T) {
	rec := new(gputest.Recorder)
	r := newTestRenderer(rec)
	w := newHidden(r, &sizedWindow{})
	w.begin(t, 4, 4, 1)
	pixels := []byte{1}
	id := backend.GlyphTextureID(1, 2, 3)
	w.active.DefineTexture(id, backend.TextureData{Width: 1, Height: 1, Pixels: pixels})
	pixels[0] = 9
	if _, err := w.EndFrame(); err != nil {
		t.Fatal(err)
	}
	w.settle(t)
	if _, ok := w.atlas.Resolve(id); !ok || w.surf != nil || len(gputest.DeviceWrites(rec)) != 0 {
		t.Fatal("expected placement without surface or upload")
	}
	w.Request(Show, testChange{w.Swapchain, Show})
	w.wait(t)
	got := gputest.DeviceWrites(rec)
	if len(got) != 1 || !slices.Equal(got[0].Pixels, []byte{1}) {
		t.Errorf("driver uploads = %+v, want the queued copy with pixel 1", got)
	}
}

func TestRendererUploadWaitsForTheFrameInFlight(t *testing.T) {
	s := newGateSurface()
	rec := new(gputest.Recorder)
	r := NewRenderer()
	r.Bind(rec, func(backend.Window) (gpu.Surface, error) { return s, nil })
	w := newWrapped(r, &sizedWindow{})

	w.begin(t, 10, 10, 1)
	if _, err := w.EndFrame(); err != nil {
		t.Fatal(err)
	}
	<-s.entered

	if w.BeginFrame() != nil {
		t.Fatal("recording during draw")
	}
	other := newWrapped(r, &sizedWindow{})
	other.begin(t, 8, 8, 1)
	other.active.DefineTexture(backend.ImageTextureID(1), backend.TextureData{
		Width: 1, Height: 1, Pixels: []byte{1},
	})
	if _, err := other.EndFrame(); err != nil {
		t.Fatal(err)
	}
	if got := len(gputest.DeviceWrites(rec)); got != 0 {
		t.Fatalf("upload reached the driver during a render: %d", got)
	}
	close(s.gate)
	w.wait(t)
	other.wait(t)
	if got := len(gputest.DeviceWrites(rec)); got != 1 {
		t.Errorf("driver uploads = %d, want 1", got)
	}
}

type orderDriver struct {
	mu  sync.Mutex
	log []string
}

func (d *orderDriver) add(s string) {
	d.mu.Lock()
	d.log = append(d.log, s)
	d.mu.Unlock()
}

func (d *orderDriver) UploadAtlas(*gpu.DeviceAtlas, []gpu.Upload) error {
	d.add("upload")
	return nil
}
func (d *orderDriver) Close() error { d.add("driver.close"); return nil }

type orderSurface struct {
	gpu.NopSurface
	d    *orderDriver
	name string
}

func (s orderSurface) Resize(int, int, float32) error { return nil }
func (s orderSurface) Draw(*backend.DisplayList) (gpu.DrawnFrame, error) {
	s.d.add("render:" + s.name)
	return gpu.NopSurface{}, nil
}
func (s orderSurface) Close() error { s.d.add("close:" + s.name); return nil }

type deviceProbe struct {
	gputest.Recorder
	opened       bool
	uploadCounts []int
	placements   *gpu.DeviceAtlas
	drawn        int
}

func (d *deviceProbe) UploadAtlas(a *gpu.DeviceAtlas, u []gpu.Upload) error {
	if !d.opened {
		return errors.New("upload before first surface")
	}
	d.placements = a
	return d.Recorder.UploadAtlas(a, u)
}

func (d *deviceProbe) Draw(l *backend.DisplayList) (gpu.DrawnFrame, error) {
	writes := gputest.DeviceWrites(&d.Recorder)
	d.uploadCounts = append(d.uploadCounts, len(writes))
	var b batch.Batcher
	for _, draw := range b.Build(l, d.placements) {
		if draw.Textured && len(writes) == 1 && draw.Page == writes[0].Page &&
			draw.Format == writes[0].Format &&
			slices.Equal(writes[0].Pixels, []byte{127, 63, 31, 255}) {
			d.drawn += draw.Count
		}
	}
	return d.Recorder.Draw(l)
}

func TestRetainedDefinitionsByDevice(t *testing.T) {
	for _, tc := range []struct {
		name    string
		private bool
	}{
		{"shared", false},
		{"private", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewRenderer()
			t.Cleanup(func() { _ = r.Close() })
			devices := []*deviceProbe{{}, {}}
			opens := 0
			open := func(backend.Window) (DeviceSurface, error) {
				d := devices[0]
				if tc.private {
					d = devices[opens]
				}
				opens++
				d.opened = true
				return d, nil
			}
			if tc.private {
				r.BindDevices(open)
			} else {
				r.Bind(devices[0], func(w backend.Window) (gpu.Surface, error) { return open(w) })
			}
			id := backend.ImageTextureID(7)
			for range 2 {
				w := newHidden(r, &sizedWindow{})
				before := opens
				s := w.BeginFrame()
				if s == nil {
					t.Fatal("missing recording surface")
				}
				w.active.SetViewport(geom.Size{Width: 4, Height: 4}, 1)
				s.DefineTexture(id, backend.TextureData{
					Format: backend.FormatRGBA8, Width: 1, Height: 1,
					Pixels: []byte{127, 63, 31, 255},
				})
				s.DrawImage(backend.Image{
					Bounds: gputest.Rect(0, 0, 4, 4), Texture: id,
					Tint: backend.RGBA8(255, 255, 255, 255),
				})
				if _, err := w.EndFrame(); err != nil {
					t.Fatal(err)
				}
				w.settle(t)
				if w.kept == nil || w.state != stateHidden {
					t.Fatal("missing retained list")
				}
				if opens != before {
					t.Fatal("hidden definition opened a surface")
				}
				w.Request(Show, testChange{w.Swapchain, Show})
				w.wait(t)
				w.frame(t, 4, 4, 1)
			}
			for i, d := range devices {
				want := []int{1, 1}
				if !tc.private && i == 0 {
					want = []int{1, 1, 1, 1}
				} else if !tc.private {
					want = nil
				}
				if d.drawn != len(want)/2 {
					t.Errorf("device %d drew %d retained textures, want %d",
						i, d.drawn, len(want)/2)
				}
				if !slices.Equal(d.uploadCounts, want) {
					t.Errorf("device %d: uploads at draw = %v, want %v", i, d.uploadCounts, want)
				}
			}
		})
	}
}

func TestRendererAppliesQueueInOrderAcrossWindows(t *testing.T) {
	d := &orderDriver{}
	r := NewRenderer()
	n := 0
	r.Bind(d, func(backend.Window) (gpu.Surface, error) {
		n++
		return orderSurface{d: d, name: string(rune('a' + n - 1))}, nil
	})
	wa := newWrapped(r, &sizedWindow{})
	wb := newWrapped(r, &sizedWindow{})
	wa.frame(t, 4, 4, 1)
	wb.begin(t, 4, 4, 1)
	wb.active.DefineTexture(backend.ImageTextureID(1), backend.TextureData{
		Width: 1, Height: 1, Pixels: []byte{1},
	})
	if _, err := wb.EndFrame(); err != nil {
		t.Fatal(err)
	}
	wb.wait(t)
	wa.Release()
	wb.Release()
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	want := []string{"render:a", "upload", "render:b", "close:a", "close:b", "driver.close"}
	if !slices.Equal(d.log, want) {
		t.Fatalf("driver order = %v, want %v", d.log, want)
	}
}

func TestRendererSharesTheDriverAcrossWindowsUnderRace(t *testing.T) {
	rec := new(gputest.Recorder)
	r := newTestRenderer(rec)
	const windows, frames = 4, 20
	var wg sync.WaitGroup
	for range windows {
		w := newWrapped(r, &sizedWindow{})
		wg.Go(func() {
			for range frames {
				surf := w.BeginFrame()
				if surf == nil {
					t.Error("BeginFrame = nil")
					return
				}
				surf.(*backend.DisplayList).SetViewport(geom.Size{Width: 8, Height: 8}, 1)
				if _, err := w.EndFrame(); err != nil {
					t.Error(err)
					return
				}
				w.Tick()
				w.settle(t)
				select {
				case <-w.done:
				default:
					t.Error("missing token after presentation")
					return
				}
			}
			w.Release()
		})
	}
	wg.Wait()
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if got := rec.FrameCount(); got != windows*frames {
		t.Errorf("frames = %d, want %d", got, windows*frames)
	}
}

func (w *wrappedWindow) end(t *testing.T) {
	t.Helper()
	if !w.begin(t, 8, 8, 1) {
		return
	}
	if _, err := w.EndFrame(); err != nil {
		t.Fatalf("EndFrame: %v", err)
	}
}

func (w *wrappedWindow) settle(t *testing.T) {
	t.Helper()
	settled := make(chan struct{})
	if !w.r.enqueue(func() { close(settled) }) {
		t.Fatal("renderer closed")
	}
	<-settled
}

func (w *wrappedWindow) pendingDone() []uint64 {
	var got []uint64
	for {
		select {
		case n := <-w.done:
			got = append(got, n)
		default:
			return got
		}
	}
}

func TestSwapchainWithholdsTokensUntilConfigured(t *testing.T) {
	rec := new(gputest.Recorder)
	w := newWrapped(newTestRenderer(rec), &sizedWindow{})
	var presented atomic.Int32
	w.OnPresented(func() { presented.Add(1) })

	for _, tc := range []struct {
		name       string
		do         func()
		wantFrames int
		wantDone   []uint64
	}{
		{"awaiting configure", func() {
			w.Request(Show, nil)
			w.end(t)
			w.unavailable(t)
		}, 0, nil},
		{"still awaiting configure", func() { w.unavailable(t) }, 0, nil},
		{"configured: retained frame drawn", func() {
			w.Changed(Show)
			w.settle(t)
			w.Tick()
		}, 1, []uint64{2}},
		{"unmapped", func() {
			w.Request(Role, nil)
			w.unavailable(t)
		}, 1, nil},
		{"remapped: the next frame is drawn", func() {
			w.Changed(Show)
			w.Tick()
			w.end(t)
			w.settle(t)
		}, 2, []uint64{3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.do()
			if got := rec.FrameCount(); got != tc.wantFrames {
				t.Errorf("frames drawn = %d, want %d", got, tc.wantFrames)
			}
			if got := w.pendingDone(); !slices.Equal(got, tc.wantDone) {
				t.Errorf("frames reported done = %v, want %v", got, tc.wantDone)
			}
		})
	}
	if got := presented.Load(); got != 2 {
		t.Errorf("presented hook ran %d times, want once per drawn frame (2)", got)
	}
}

func (w *wrappedWindow) unavailable(t *testing.T) {
	t.Helper()
	w.Tick()
	w.settle(t)
	if w.BeginFrame() != nil {
		t.Fatal("unexpected recording without a live token")
	}
}

func TestSwapchainDroppedFrameNeverTouchesTheSurface(t *testing.T) {
	rec := new(gputest.Recorder)
	w := newWrapped(newTestRenderer(rec), &sizedWindow{})
	w.Request(Role, nil)
	w.unavailable(t)
	w.Changed(Show)
	if got := len(rec.Resizes()); got != 0 {
		t.Errorf("surface resized %d times for a dropped frame, want 0", got)
	}
	if w.BeginFrame() == nil {
		t.Error("BeginFrame after a dropped frame = nil, want the list back in the pool")
	}
}

func TestSwapchainDrawsOnlyWhileShown(t *testing.T) {
	rec := new(gputest.Recorder)
	var opens atomic.Int32
	r := NewRenderer()
	r.Bind(rec, func(backend.Window) (gpu.Surface, error) {
		opens.Add(1)
		return rec, nil
	})
	w := newHidden(r, &sizedWindow{})

	for _, tc := range []struct {
		name        string
		do          func()
		wantFrames  int
		wantOpens   int32
		wantDone    []uint64
		wantExposes int32
	}{
		{"before first show: retained", func() {
			w.end(t)
			w.unavailable(t)
		}, 0, 0, nil, 0},
		{"shown: retained frame draws", func() {
			w.Request(Show, testChange{w.Swapchain, Show})
			w.settle(t)
			w.Tick()
		}, 1, 1, []uint64{2}, 1},
		{"shown again: replace token", func() {
			w.Request(Show, testChange{w.Swapchain, Show})
			w.Tick()
			w.end(t)
			w.settle(t)
		}, 2, 1, []uint64{3}, 2},
		{"hidden: no recording", func() {
			w.Request(Hide, testChange{w.Swapchain, Hide})
			w.unavailable(t)
		}, 2, 1, nil, 2},
		{"hidden twice: no recording", func() {
			w.Request(Hide, testChange{w.Swapchain, Hide})
			w.unavailable(t)
		}, 2, 1, nil, 2},
		{"shown after hide: repaint", func() {
			w.Request(Show, testChange{w.Swapchain, Show})
			w.Tick()
			w.end(t)
			w.settle(t)
		}, 3, 1, []uint64{4}, 3},
		{"shown but unconfigured", func() {
			w.Request(Role, nil)
			w.unavailable(t)
		}, 3, 1, nil, 3},
		{"configured: repaint", func() {
			w.Changed(Show)
			w.Tick()
			w.end(t)
			w.settle(t)
		}, 4, 1, []uint64{5}, 4},
		{"configured while hidden: no token", func() {
			w.Request(Hide, testChange{w.Swapchain, Hide})
			w.Request(Role, testChange{w.Swapchain, Hide})
			w.unavailable(t)
		}, 4, 1, nil, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.do()
			if got := rec.FrameCount(); got != tc.wantFrames {
				t.Errorf("frames drawn = %d, want %d", got, tc.wantFrames)
			}
			if got := opens.Load(); got != tc.wantOpens {
				t.Errorf("surfaces opened = %d, want %d", got, tc.wantOpens)
			}
			if got := w.pendingDone(); !slices.Equal(got, tc.wantDone) {
				t.Errorf("frames reported done = %v, want %v", got, tc.wantDone)
			}
			if got := w.exposes.Load(); got != tc.wantExposes {
				t.Errorf("expose events = %d, want %d", got, tc.wantExposes)
			}
		})
	}
}

type recordingInbox struct {
	mu     sync.Mutex
	posted []backend.RawEvent
}

func (i *recordingInbox) Post(raw backend.RawEvent) {
	i.mu.Lock()
	i.posted = append(i.posted, raw)
	i.mu.Unlock()
}

func TestChangesDriveShownIndependentlyOfVisibilityEvents(t *testing.T) {
	rec := new(gputest.Recorder)
	w := newHidden(newTestRenderer(rec), &sizedWindow{})
	in := &recordingInbox{}

	for _, tc := range []struct {
		name       string
		post       backend.RawEvent
		wantFrames int
		wantExpose int32
	}{
		{"hidden at first", &backend.RawResizeEvent{}, 0, 0},
		{"visible event shows the window", &backend.RawVisibilityEvent{Visible: true}, 1, 1},
		{"hidden event hides it again", &backend.RawVisibilityEvent{Visible: false}, 1, 1},
		{"visible again redraws", &backend.RawVisibilityEvent{Visible: true}, 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in.Post(tc.post)
			if v, ok := tc.post.(*backend.RawVisibilityEvent); !ok {
				w.end(t)
			} else if v.Visible {
				kept := w.kept != nil
				w.Request(Show, testChange{w.Swapchain, Show})
				w.Tick()
				if !kept {
					w.end(t)
				}
			} else {
				w.Request(Hide, testChange{w.Swapchain, Hide})
				w.unavailable(t)
			}
			w.settle(t)
			if got := rec.FrameCount(); got != tc.wantFrames {
				t.Errorf("frames drawn = %d, want %d", got, tc.wantFrames)
			}
			if got := w.exposes.Load(); got != tc.wantExpose {
				t.Errorf("expose events = %d, want %d", got, tc.wantExpose)
			}
		})
	}
	if got := len(in.posted); got != 4 {
		t.Errorf("events forwarded = %d, want all 4", got)
	}
}

// hiddenBlockSurface stands for a driver that blocks presenting to a window
// that is not on screen, such as a CAMetalLayer drawable wait.
type hiddenBlockSurface struct {
	gpu.Surface
	hidden  atomic.Bool
	blocked atomic.Int32
	release chan struct{}
}

func (s *hiddenBlockSurface) Draw(list *backend.DisplayList) (gpu.DrawnFrame, error) {
	if s.hidden.Load() {
		s.blocked.Add(1)
		<-s.release
	}
	return s.Surface.Draw(list)
}

func TestHiddenWindowNeverStallsTheGPUGoroutine(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	popupSurf := &hiddenBlockSurface{Surface: new(gputest.Recorder), release: release}
	popupSurf.hidden.Store(true)
	parentSurf := &hiddenBlockSurface{Surface: new(gputest.Recorder), release: release}

	var popup backend.Window
	r := NewRenderer()
	r.Bind(new(gputest.Recorder), func(win backend.Window) (gpu.Surface, error) {
		if win == popup {
			return popupSurf, nil
		}
		return parentSurf, nil
	})
	parent := newWrapped(r, &sizedWindow{})
	hiddenPopup := newHidden(r, &sizedWindow{})
	popup = hiddenPopup

	for _, tc := range []struct {
		name string
		do   func()
	}{
		{"popup level opens: its first frame is submitted hidden", func() {
			hiddenPopup.end(t)
		}},
		{"parent frame still completes", func() { parent.frame(t, 8, 8, 1) }},
		{"another parent frame still completes", func() { parent.frame(t, 8, 8, 1) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.do()
			if got := popupSurf.blocked.Load(); got != 0 {
				t.Errorf("hidden window was presented to %d times, want 0", got)
			}
		})
	}
	if got := hiddenPopup.pendingDone(); len(got) != 0 || hiddenPopup.kept == nil {
		t.Errorf("expected retained popup without more tokens, got %v", got)
	}
}

func TestRendererBatches(t *testing.T) {
	for _, sizes := range [][4]int{{2, 3, 2, 3}, {5, 4, 1, 2}} {
		synctest.Test(t, func(t *testing.T) {
			r := NewRenderer()
			defer r.Close()
			var buffers [2][]func()
			var order []int
			var submitted int

			for i, size := range sizes {
				batch := pushBatch(r, &order, size)
				submitted += size
				synctest.Wait()
				if len(order) != submitted {
					t.Fatalf("batch %d: completed %d of %d jobs", i, len(order), submitted)
				}
				checkBatch(t, batch, buffers[i%2])
				buffers[i%2] = batch
			}

			for i, got := range order {
				if got != i {
					t.Fatalf("batches %v: order = %v", sizes, order)
				}
			}
		})
	}
}

func pushBatch(r *Renderer, order *[]int, size int) []func() {
	r.qmu.Lock()
	defer r.qmu.Unlock()
	for i := range size {
		id := len(*order) + i
		r.push(func() { *order = append(*order, id) })
	}
	r.wakeLoop()

	return r.queue
}

func checkBatch(t *testing.T, batch, previous []func()) {
	t.Helper()
	if len(batch) == 0 {
		t.Fatal("empty renderer batch")
	}
	if previous != nil && &batch[0] != &previous[0] {
		t.Fatal("renderer did not reuse the idle buffer")
	}
	for i, fn := range batch[:cap(batch)] {
		if fn != nil {
			t.Fatalf("processed batch retained job %d", i)
		}
	}
}

func TestFrameAllocations(t *testing.T) {
	r := NewRenderer()
	defer r.Close()
	r.Bind(gpu.NopDriver{}, func(backend.Window) (gpu.Surface, error) {
		return gpu.NopSurface{}, nil
	})
	w := newWrapped(r, &sizedWindow{})
	w.frame(t, 8, 8, 1)

	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	frame := func() {
		if w.BeginFrame() == nil {
			t.Fatal("missing frame token")
		}
		if outcome, err := w.EndFrame(); err != nil || outcome != backend.FrameSubmitted {
			t.Fatalf("EndFrame = %v, %v", outcome, err)
		}
		w.Tick()
		select {
		case <-w.done:
		case <-deadline.C:
			t.Fatal("presentation stalled")
		}
	}
	frame()
	frame()

	if got := testing.AllocsPerRun(100, frame); got != 0 {
		t.Fatalf("allocations per draw = %v, want 0", got)
	}
}

func TestRendererCloseStopsOpenSwapchains(t *testing.T) {
	rec := new(gputest.Recorder)
	r := newTestRenderer(rec)
	w := newWrapped(r, &sizedWindow{})
	w.frame(t, 10, 10, 1)
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if !rec.Closed() {
		t.Error("Renderer.Close did not close the surface")
	}
	if w.BeginFrame() != nil {
		t.Error("BeginFrame after Renderer.Close must return nil")
	}
}
