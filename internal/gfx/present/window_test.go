package present

import (
	"bytes"
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

type displayFake struct {
	fakeTicks
	committed bool
	wayland   bool
}

func (f *displayFake) fire(w *wrappedWindow) bool {
	if f.paused || (f.wayland && !f.committed) {
		return false
	}
	f.committed = false
	w.Tick()
	return true
}

func TestRetainedFrameHints(t *testing.T) {
	for _, tc := range []struct {
		hints [3]bool
		want  bool
	}{
		{hints: [3]bool{false, false, false}, want: false},
		{hints: [3]bool{true, false, false}, want: true},
		{hints: [3]bool{false, true, false}, want: true},
		{hints: [3]bool{false, false, true}, want: true},
		{hints: [3]bool{true, true, true}, want: true},
	} {
		hints := tc.hints
		w := NewRenderer().NewSwapchain()
		w.ticks = new(fakeTicks)
		in := new(recordingInbox)
		w.inbox = in

		for _, hint := range hints {
			w.state, w.ticked, w.repaint = stateReady, true, hint
			w.sendTokenIfDue()
		}
		if len(in.posted) != len(hints) {
			t.Fatalf("hints %v: got %d tokens", hints, len(in.posted))
		}

		var repaint bool
		for i, raw := range in.posted {
			token, ok := raw.(*backend.RawBeginFrameEvent)
			if !ok || token == nil || token.Repaint != hints[i] {
				t.Fatalf("hints %v: token %d = %+v", hints, i, raw)
			}
			repaint = repaint || token.Repaint
		}
		if repaint != tc.want {
			t.Errorf("hints %v: merged repaint = %t", hints, repaint)
		}
	}
}

func TestDrawAfterRendererClose(t *testing.T) {
	for _, name := range []string{"kept", "submitted"} {
		t.Run(name, func(t *testing.T) {
			r := newTestRenderer(new(gputest.Recorder))
			defer r.Close()
			w := newHidden(r, &sizedWindow{})
			if name == "kept" {
				w.end(t)
			} else {
				w.first = false
				w.begin(t, 8, 8, 1)
			}
			if err := r.Close(); err != nil {
				t.Fatal(err)
			}

			if name == "kept" {
				w.Request(Show, testChange{w: w.Swapchain, kind: Show})
				if !errors.Is(w.err, errRendererClosed) {
					t.Fatalf("show error = %v", w.err)
				}
			} else {
				outcome, err := w.EndFrame()
				if outcome != backend.FrameDiscarded || !errors.Is(err, errRendererClosed) {
					t.Fatalf("EndFrame = %v, %v", outcome, err)
				}
			}
			if w.state != stateHidden || w.busy[w.slot] || w.drawing != nil {
				t.Fatal("failed enqueue retained the draw")
			}
		})
	}
}

func TestDisplayPacing(t *testing.T) {
	for _, name := range []string{"wayland", "macOS"} {
		t.Run(name, func(t *testing.T) {
			r := newTestRenderer(new(gputest.Recorder))
			defer r.Close()
			w := newWrapped(r, &sizedWindow{})
			f := &displayFake{wayland: name == "wayland"}
			f.Pause()
			w.ticks = f
			w.pendingPresent = make(chan queuedFrame, 1)
			if f.fire(w) {
				t.Fatal("idle token consumed a tick")
			}
			w.end(t)
			p := <-w.pendingPresent
			if err := p.frame.Present(); err != nil {
				t.Fatal(err)
			}
			f.committed = true
			if !f.fire(w) || !w.ticked || len(w.done) != 0 {
				t.Fatal("tick during drawing")
			}
			p.done(nil)
			if len(w.done) != 1 || f.fire(w) {
				t.Fatal("remembered tick or idle pause")
			}
			<-w.done
			w.Request(Hide, testChange{w.Swapchain, Hide})
			if !f.paused || f.fire(w) {
				t.Fatal("hidden ticks")
			}
			w.Request(Show, testChange{w.Swapchain, Show})
			if len(w.done) != 1 || w.exposes.Load() != 1 || !f.paused {
				t.Fatal("no immediate repaint on remap")
			}
			<-w.done
			w.end(t)
			p = <-w.pendingPresent
			if f.wayland && f.fire(w) {
				t.Fatal("callback before mapping commit")
			}
			if err := p.frame.Present(); err != nil {
				t.Fatal(err)
			}
			f.committed = true
			p.done(nil)
			if len(w.done) != 0 || !f.fire(w) || len(w.done) != 1 || f.fire(w) {
				t.Fatal("normal pacing after remap")
			}
		})
	}
}

type recoverySurface struct {
	gpu.NopSurface
	misses   int
	rebuilds int
	dirty    bool
	shown    bool
}

var _ gpu.Surface = (*recoverySurface)(nil)
var _ gpu.DrawnFrame = (*recoverySurface)(nil)

func (s *recoverySurface) Draw(*backend.DisplayList) (gpu.DrawnFrame, error) {
	if s.dirty {
		s.dirty = false
		s.rebuilds++
	}
	return s, nil
}

func (s *recoverySurface) TryPresent(gpu.PresentWake) (bool, error) {
	return true, s.Present()
}

func (s *recoverySurface) Present() error {
	if s.misses > 0 {
		s.misses--
		s.dirty = true
		return backend.ErrFrameNotShown
	}
	s.shown = true
	return nil
}

func TestRendererFailureScope(t *testing.T) {
	cause := errors.New("draw")
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"window", cause},
		{"backend", errors.Join(&backend.BackendError{Err: cause})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var event backend.RawEvent

			w := &Window{}
			w.owner = &composed{}
			w.inbox = emitter(func(raw backend.RawEvent) {
				event = raw
			})
			w.recordFailure(tc.err)

			var got error
			switch e := event.(type) {
			case *backend.BackendError:
				if tc.name == "backend" {
					got = e
				}
			case *backend.WindowError:
				if tc.name == "window" {
					got = e
				}
			}
			if !errors.Is(got, cause) {
				t.Errorf("unexpected failure: %T %v", event, event)
			}
		})
	}
}

func TestFrameRecovery(t *testing.T) {
	for _, n := range []int{1, 2, 3} {
		t.Run(string(rune('0'+n)), func(t *testing.T) {
			s := &recoverySurface{misses: n}
			r := NewRenderer()
			r.Bind(gpu.NopDriver{}, func(backend.Window) (gpu.Surface, error) { return s, nil })
			defer r.Close()
			w := newWrapped(r, &sizedWindow{})
			w.pendingPresent = make(chan queuedFrame, 1)
			for i := 1; i <= n; i++ {
				w.end(t)
				p := <-w.pendingPresent
				if i == 3 {
					w.Tick()
				}
				p.done(p.frame.Present())
				if s.shown || !s.dirty || s.rebuilds != i-1 {
					t.Fatal("unexpected presentation or missing rebuild")
				}
				if i == 3 {
					if len(w.done) != 0 || !errors.Is(w.err, backend.ErrFrameNotShown) {
						t.Fatal("missing retry limit or error")
					}
					w.Tick()
				}
				if len(w.done) != 1 || int(w.exposes.Load()) != i {
					t.Fatal("missing repaint")
				}
				<-w.done
			}
			w.begin(t, 8, 8, 1)
			var want error
			if n == 3 {
				want = backend.ErrFrameNotShown
			}
			if _, err := w.EndFrame(); !errors.Is(err, want) {
				t.Fatalf("error = %v, want %v", err, want)
			}
			p := <-w.pendingPresent
			p.done(p.frame.Present())
			if !s.shown || s.rebuilds != n || s.dirty {
				t.Fatal("recovery did not rebuild and show the new frame")
			}
			if w.notShown != 0 || len(w.done) != 0 || w.state != stateReady {
				t.Fatal("successful presentation did not restore pacing")
			}
		})
	}
	t.Run("draw error", func(t *testing.T) {
		s := newGateSurface()
		s.err = errors.New("draw failed")
		close(s.gate)
		r := newGateRenderer(s)
		defer r.Close()
		w := newWrapped(r, &sizedWindow{})
		w.end(t)
		w.settle(t)
		if len(w.done) != 0 || !errors.Is(w.err, s.err) {
			t.Fatal("unexpected draw retry or missing error")
		}
	})
}

func TestTokenRevocation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change Change
		phase  state
	}{
		{"hide before begin", Hide, stateTokenOut},
		{"role before begin", Role, stateTokenOut},
		{"hide during recording", Hide, stateRecording},
		{"role during recording", Role, stateRecording},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := new(gputest.Recorder)
			r := newTestRenderer(rec)
			defer r.Close()
			w := newWrapped(r, &sizedWindow{})
			w.frame(t, 8, 8, 1)
			w.exposes.Store(0)
			id := backend.ImageTextureID(91)
			pixels := []byte{11, 22, 33, 255}
			if tc.phase == stateRecording {
				w.begin(t, 8, 8, 1)
				w.active.DefineTexture(id, backend.TextureData{
					Width: 1, Height: 1, Format: backend.FormatRGBA8, Pixels: pixels,
				})
				w.active.DrawRect(backend.Rect{Bounds: gputest.Rect(0, 0, 8, 8)})
			}
			gen := w.generation
			w.Request(tc.change, nil)
			w.unavailable(t)
			if w.state != stateChanging || w.generation != gen+1 || len(w.done) != 0 {
				t.Fatal("change did not revoke token")
			}
			if tc.change == Hide {
				w.Changed(Hide)
				w.unavailable(t)
				w.Request(Show, nil)
			}
			w.Changed(Show)
			w.Tick()
			w.Tick()
			if tc.phase == stateRecording {
				if _, err := w.EndFrame(); err != nil {
					t.Fatal(err)
				}
			}
			w.settle(t)
			if rec.FrameCount() != 1 || w.state != stateTokenOut || len(w.done) != 1 ||
				w.exposes.Load() != 1 || w.busy != [2]bool{} || len(w.pool) != 2 {
				t.Fatal("discard drew, leaked a list, or lost the replacement token")
			}
			<-w.done
			w.begin(t, 8, 8, 1)
			if w.BeginFrame() != nil {
				t.Fatal("token reused")
			}
			if tc.phase == stateRecording {
				_, ok := w.atlas.Resolve(id)
				if !ok {
					t.Fatal("discard lost texture ID")
				}
				w.active.DrawImage(backend.Image{Bounds: gputest.Rect(0, 0, 8, 8), Texture: id})
			}
			if _, err := w.EndFrame(); err != nil {
				t.Fatal(err)
			}
			w.wait(t)
			if rec.FrameCount() != 2 || w.busy != [2]bool{} {
				t.Fatal("replacement frame")
			}
			if tc.phase == stateRecording {
				f, ok := rec.LastFrame()
				region, found := w.atlas.Resolve(id)
				u := gputest.DeviceWrites(rec)
				if !ok || !found || len(f.Images) != 1 || f.Images[0].Texture != id ||
					len(u) != 1 || u[0].Page != region.Page || u[0].X != region.X ||
					u[0].Y != region.Y || !bytes.Equal(u[0].Pixels, pixels) {
					t.Fatal("replacement draw did not use discarded definition")
				}
			}
		})
	}
}

func TestFirstFrame(t *testing.T) {
	for _, tc := range []struct {
		name    string
		action  Change
		want    state
		outcome backend.FrameOutcome
	}{
		{"early show", Show, stateReady, backend.FrameKept},
		{"cancel show", Hide, stateHidden, backend.FrameKept},
		{"new role", Role, stateTokenOut, backend.FrameDiscarded},
		{"close", Close, stateChanging, backend.FrameDiscarded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := new(gputest.Recorder)
			r := newTestRenderer(rec)
			defer r.Close()
			w := newHidden(r, &sizedWindow{})
			w.Tick()
			if w.tokens.Load() != 1 || w.state != stateTokenOut {
				t.Fatal("initial token")
			}
			w.begin(t, 8, 8, 1)
			w.Request(Show, testChange{w.Swapchain, Show})
			if w.state != stateRecording || w.generation != 0 {
				t.Fatal("early show revoked")
			}
			if tc.action != Show {
				w.Request(tc.action, testChange{w.Swapchain, tc.action})
			}
			outcome, err := w.EndFrame()
			if err != nil {
				t.Fatal(err)
			}
			if outcome != tc.outcome {
				t.Errorf("outcome = %v, want %v", outcome, tc.outcome)
			}
			w.settle(t)
			if w.state != tc.want {
				t.Fatalf("state = %v, want %v", w.state, tc.want)
			}
			if tc.action != Show && rec.FrameCount() != 0 {
				t.Fatal("unexpected first draw")
			}
			switch tc.action {
			case Hide:
				w.unavailable(t)
				if w.kept == nil || len(w.done) != 0 {
					t.Fatal("hidden list or token")
				}
				w.Request(Show, testChange{w.Swapchain, Show})
			case Role:
				if len(w.done) != 1 || w.exposes.Load() != 1 {
					t.Fatal("replacement token")
				}
				<-w.done
				w.end(t)
			case Close:
				w.unavailable(t)
				if !w.closed || w.busy != [2]bool{} {
					t.Fatal("closed list ownership")
				}
				return
			}
			w.wait(t)
			if rec.FrameCount() != 1 || w.kept != nil {
				t.Fatal("first presentation")
			}
			w.frame(t, 17, 17, 1)
			if rec.FrameCount() != 2 || len(rec.Resizes()) != 2 {
				t.Fatal("presentation order")
			}
		})
	}
}

func TestChangeDuringDrawing(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind Change
	}{
		{"show", Show}, {"hide", Hide}, {"role", Role},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newGateSurface()
			r := newGateRenderer(s)
			w := newWrapped(r, &sizedWindow{})
			w.end(t)
			<-s.entered
			w.Tick()
			if !w.ticked || w.state != stateDrawing {
				t.Error("drawing lost tick")
			}
			w.Request(tc.kind, nil)
			w.Tick()
			if w.state != stateWaiting || len(w.done) != 0 || w.BeginFrame() != nil {
				t.Error("change raced renderer")
			}
			close(s.gate)
			defer r.Close()
			w.settle(t)
			w.unavailable(t)
			if w.state != stateChanging || len(w.done) != 0 {
				t.Fatal("change before ack")
			}
			w.Changed(tc.kind)
			w.Tick()
			if tc.kind == Hide {
				if w.state != stateHidden || len(w.done) != 0 {
					t.Fatal("hidden token")
				}
			} else if w.state != stateTokenOut || w.exposes.Load() != 1 {
				t.Fatal("missing repaint after change")
			}
		})
	}
}
