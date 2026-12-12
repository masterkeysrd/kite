package engine_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

type spyApp struct {
	uploads int
}

func (a *spyApp) UploadTextures(uploads []backend.TextureUpload) error {
	a.uploads += len(uploads)
	return nil
}

type spyWindow struct {
	renders int
	list    *backend.DisplayList
}

func (w *spyWindow) BeginFrame() backend.Surface {
	if w.list == nil {
		w.list = backend.NewDisplayList()
	}
	w.list.Reset()
	return w.list
}

func (w *spyWindow) EndFrame() error {
	w.renders++
	return nil
}

func TestEngineBindPresentsAndUploads(t *testing.T) {
	app := &spyApp{}
	win := &spyWindow{}

	eng := engine.New(engine.Options{Width: 240, Height: 120, ScaleFactor: 2})
	eng.Mount(element.View("Bound text"))
	eng.Flush()
	if win.renders != 0 || app.uploads != 0 {
		t.Fatalf("presented before Bind: renders=%d uploads=%d", win.renders, app.uploads)
	}

	eng.Bind(app, win)
	eng.Flush()
	if win.renders == 0 || app.uploads == 0 {
		t.Fatalf("expected upload and present after Bind: renders=%d uploads=%d", win.renders, app.uploads)
	}
	eng.Close()
}

func TestEngineRepaintPresentsAFullFrameWithoutChanges(t *testing.T) {
	for _, tc := range []struct {
		name        string
		repaint     bool
		wantRenders int
	}{
		{"nothing changed", false, 1},
		{"after a repaint", true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			win := &spyWindow{}
			eng := engine.New(engine.Options{Width: 240, Height: 120, ScaleFactor: 1})
			defer eng.Close()
			eng.Mount(element.View("Content"))
			eng.Bind(&spyApp{}, win)
			eng.Flush()
			if win.renders != 1 {
				t.Fatalf("renders after the first flush = %d, want 1", win.renders)
			}
			if tc.repaint {
				eng.Repaint()
			}
			eng.StepFrame()
			if win.renders != tc.wantRenders {
				t.Errorf("renders = %d, want %d", win.renders, tc.wantRenders)
			}
			if tc.repaint && len(slices.Collect(win.list.Items())) == 0 {
				t.Error("the repainted frame is empty, want the whole document")
			}
		})
	}
}

func TestEngineSharedAtlasAcrossSurfaces(t *testing.T) {
	sharedAtlas := gpu.NewAtlas(2048)
	app := &spyApp{}
	win1 := &spyWindow{}
	win2 := &spyWindow{}

	eng1 := engine.New(engine.Options{Width: 300, Height: 150, ScaleFactor: 1, Atlas: sharedAtlas})
	eng1.Bind(app, win1)
	eng1.Mount(element.View("Shared Atlas Text"))
	eng1.Flush()
	defer eng1.Close()

	uploadsAfterFirst := app.uploads
	if uploadsAfterFirst == 0 {
		t.Fatal("expected first engine to upload glyphs to driver")
	}

	eng2 := engine.New(engine.Options{Width: 300, Height: 150, ScaleFactor: 1, Atlas: sharedAtlas})
	eng2.Bind(app, win2)
	eng2.Mount(element.View("Shared Atlas Text"))
	eng2.Flush()
	defer eng2.Close()

	if app.uploads != uploadsAfterFirst {
		t.Fatalf("second engine sharing atlas caused extra uploads: before=%d after=%d", uploadsAfterFirst, app.uploads)
	}
	if win2.renders == 0 {
		t.Fatal("expected second surface to render")
	}

	// Recorder also works when passed as both app and window.
	rec := new(gputest.Recorder)
	eng3 := engine.New(engine.Options{Width: 200, Height: 100, ScaleFactor: 1, Atlas: sharedAtlas})
	eng3.Bind(rec, rec)
	eng3.Mount(element.View("Shared Atlas Text"))
	eng3.Flush()
	eng3.Close()
	if len(rec.Uploads()) != 0 {
		t.Fatalf("expected 0 uploads on third engine sharing warmed atlas, got %d", len(rec.Uploads()))
	}
	if rec.Closed() {
		t.Fatal("bound Recorder must not be closed on Engine.Close()")
	}
}
