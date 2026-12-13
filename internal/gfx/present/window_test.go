package present

import (
	"bytes"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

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
				if err := w.EndFrame(); err != nil {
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
				region, ok := w.atlas.Resolve(id)
				if !ok {
					t.Fatal("discard lost texture ID")
				}
				w.active.DrawImage(backend.Image{Bounds: gputest.Rect(0, 0, 8, 8), Region: region})
			}
			if err := w.EndFrame(); err != nil {
				t.Fatal(err)
			}
			w.wait(t)
			if rec.FrameCount() != 2 || w.busy != [2]bool{} {
				t.Fatal("replacement frame")
			}
			if tc.phase == stateRecording {
				f, ok := rec.LastFrame()
				region, found := w.atlas.Resolve(id)
				u := rec.Uploads()
				if !ok || !found || len(f.Images) != 1 || f.Images[0].Region != region ||
					len(u) != 1 || !bytes.Equal(u[0].Pixels, pixels) {
					t.Fatal("replacement draw did not use discarded definition")
				}
			}
		})
	}
}

func TestFirstFrame(t *testing.T) {
	for _, tc := range []struct {
		name   string
		action Change
		want   state
	}{
		{"early show", Show, stateReady},
		{"cancel show", Hide, stateHidden},
		{"new role", Role, stateTokenOut},
		{"close", Close, stateChanging},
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
			if err := w.EndFrame(); err != nil {
				t.Fatal(err)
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
