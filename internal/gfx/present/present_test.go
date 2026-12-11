package present

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

type sizedWindow struct {
	backend.Window
	width, height, scale float32
	contentW             float32
}

func (w *sizedWindow) Size() (float32, float32, float32) { return w.width, w.height, w.scale }
func (w *sizedWindow) SetContentSize(width, _ float32)   { w.contentW = width }
func (w *sizedWindow) SetSizeLimits(_, _, _, _ float32)  {}
func (w *sizedWindow) SetResizable(bool)                 {}

type wrappedWindow struct {
	*sizedWindow
	*Swapchain
}

func newWrapped(r *Renderer, pw *sizedWindow) *wrappedWindow {
	w := &wrappedWindow{sizedWindow: pw, Swapchain: r.NewSwapchain()}
	w.Attach(w, nil)
	return w
}

func newTestRenderer(rec *gputest.Recorder) *Renderer {
	r := NewRenderer()
	r.Bind(rec, func(backend.Window) (gpu.Surface, error) { return rec, nil })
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
	if got, want := backend.CapsOf(win), backend.CapsOf(bare); got != want {
		t.Errorf("CapsOf(wrapped) = %v, want %v", got, want)
	}
	if !backend.CapsOf(win).Has(backend.CapWindowSize) {
		t.Error("wrapped window does not report CapWindowSize")
	}
}

func TestSwapchainFrameLifecycle(t *testing.T) {
	rec := new(gputest.Recorder)
	pw := &sizedWindow{width: 100, height: 50, scale: 2}
	w := newWrapped(newTestRenderer(rec), pw)

	if rec.FrameCount() != 0 || len(rec.Resizes()) != 0 {
		t.Fatal("swapchain was created before the first frame")
	}
	first := w.BeginFrame()
	if first == nil {
		t.Fatal("first BeginFrame = nil")
	}
	if size, scale := first.Viewport(); size.Width != 100 || size.Height != 50 || scale != 2 {
		t.Errorf("viewport = %v @%v, want 100x50 @2", size, scale)
	}
	if w.BeginFrame() != nil {
		t.Error("BeginFrame while a frame is open must return nil")
	}
	if err := w.EndFrame(); err != nil {
		t.Fatal(err)
	}
	if got := rec.Resizes(); len(got) != 1 || got[0].WidthPx != 200 || got[0].HeightPx != 100 {
		t.Errorf("resizes after first frame = %+v, want one 200x100", got)
	}
	if rec.FrameCount() != 1 {
		t.Errorf("frames = %d, want 1", rec.FrameCount())
	}

	second := w.BeginFrame()
	if second == nil || second == first {
		t.Fatalf("second BeginFrame = %v, want a different pooled surface", second)
	}
	if err := w.EndFrame(); err != nil {
		t.Fatal(err)
	}
	if got := len(rec.Resizes()); got != 1 {
		t.Errorf("resizes after unchanged frame = %d, want 1", got)
	}

	pw.width = 120
	if w.BeginFrame() == nil {
		t.Fatal("BeginFrame after resize = nil")
	}
	if err := w.EndFrame(); err != nil {
		t.Fatal(err)
	}
	if got := rec.Resizes(); len(got) != 2 || got[1].WidthPx != 240 {
		t.Errorf("resizes after window resize = %+v, want a second 240px wide", got)
	}
}

func TestSwapchainNumbersFramesAndReportsDone(t *testing.T) {
	tests := []struct {
		name     string
		frames   int
		wantDone []uint64
	}{
		{"one drawn frame", 1, []uint64{1}},
		{"three drawn frames", 3, []uint64{1, 2, 3}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := new(gputest.Recorder)
			w := newWrapped(newTestRenderer(rec), &sizedWindow{width: 10, height: 10, scale: 1})
			var done []uint64
			w.Attach(w, func(raw backend.RawEvent) {
				if r, ok := raw.(*backend.RawFrameEvent); ok {
					done = append(done, r.Done)
				}
			})
			for i := 1; i <= tc.frames; i++ {
				if w.BeginFrame() == nil {
					t.Fatalf("BeginFrame %d = nil", i)
				}
				if err := w.EndFrame(); err != nil {
					t.Fatalf("EndFrame %d: %v", i, err)
				}
			}
			if !slices.Equal(done, tc.wantDone) {
				t.Fatalf("done = %v, want %v", done, tc.wantDone)
			}
		})
	}
}

func TestSwapchainEndFrameWithoutBeginFrame(t *testing.T) {
	w := newWrapped(newTestRenderer(new(gputest.Recorder)), &sizedWindow{scale: 1})
	if err := w.EndFrame(); err == nil {
		t.Error("EndFrame without BeginFrame = nil, want an error")
	}
}

func TestSwapchainCloseFreesSurface(t *testing.T) {
	rec := new(gputest.Recorder)
	w := newWrapped(newTestRenderer(rec), &sizedWindow{width: 10, height: 10, scale: 1})
	if w.BeginFrame() == nil {
		t.Fatal("BeginFrame = nil")
	}
	if err := w.EndFrame(); err != nil {
		t.Fatal(err)
	}
	w.Release()
	if !rec.Closed() {
		t.Error("Release did not close the surface")
	}
	if w.BeginFrame() != nil {
		t.Error("BeginFrame after Release must return nil")
	}
}

func TestRendererQueuesUploadsUntilFirstSwapchain(t *testing.T) {
	rec := new(gputest.Recorder)
	r := newTestRenderer(rec)
	uploads := []backend.TextureUpload{
		{Format: backend.FormatR8, Width: 1, Height: 1, Pixels: []byte{1}},
	}
	if err := r.UploadTextures(uploads); err != nil {
		t.Fatal(err)
	}
	uploads[0].Pixels[0] = 9
	if len(rec.Uploads()) != 0 {
		t.Fatal("upload reached the driver before the first swapchain")
	}
	w := newWrapped(r, &sizedWindow{width: 4, height: 4, scale: 1})
	if w.BeginFrame() == nil {
		t.Fatal("BeginFrame = nil")
	}
	if err := w.EndFrame(); err != nil {
		t.Fatal(err)
	}
	got := rec.Uploads()
	if len(got) != 1 || got[0].Pixels[0] != 1 {
		t.Errorf("driver uploads = %+v, want the queued copy with pixel 1", got)
	}
}
