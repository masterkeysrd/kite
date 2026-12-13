package host_test

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/internal/gfx/host"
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

func TestHiddenAndPausedTimers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		paused bool
		want   int
	}{{"hidden", false, 1}, {"paused", true, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				e := host.New(host.Options{Width: 20, Height: 20, Hidden: true})
				defer e.Close()
				if tc.paused {
					e.Pause()
				}
				calls := 0
				time.AfterFunc(time.Second, func() { e.PostMacro(func() { calls++ }) })
				<-time.After(2 * time.Second)
				synctest.Wait()
				e.Flush()
				if calls != tc.want {
					t.Errorf("timer calls = %d, want %d", calls, tc.want)
				}
				e.Resume()
				e.Flush()
				if calls != 1 {
					t.Errorf("resumed calls = %d, want 1", calls)
				}
			})
		})
	}
}

type revokedWindow struct {
	spyWindow
	revoked bool
}

func (w *revokedWindow) BeginFrame() backend.Surface {
	if w.revoked {
		return nil
	}
	return w.spyWindow.BeginFrame()
}

func TestRevokedFrameKeepsPaintDirty(t *testing.T) {
	for _, cause := range []string{"hide", "role"} {
		t.Run(cause, func(t *testing.T) {
			e := host.New(host.Options{Width: 20, Height: 20})
			defer e.Close()
			win := &revokedWindow{}
			e.Bind(&spyApp{}, win)
			e.Flush()
			loop := host.Loop(e)
			loop.Tokens = e
			before := win.renders
			loop.Post(&backend.RawBeginFrameEvent{})
			if err := loop.Frame(nil); err != nil || win.renders != before {
				t.Fatalf("idle frame: %v, renders %d", err, win.renders-before)
			}
			win.revoked = true
			e.Repaint()
			err := loop.Frame(nil)
			if err != nil || !loop.Runner.NeedsFrame() || win.renders != before {
				t.Fatalf("revoked frame: %v, renders %d", err, win.renders-before)
			}
			win.revoked = false
			loop.Post(&backend.RawBeginFrameEvent{Repaint: true})
			if err := loop.Frame(nil); err != nil || win.renders != before+1 {
				t.Fatalf("replacement frame: %v, renders %d", err, win.renders-before)
			}
		})
	}
}

func TestMergedFrameTokens(t *testing.T) {
	for _, hints := range [][2]bool{{true, false}, {false, true}, {true, true}} {
		e := host.New(host.Options{Width: 20, Height: 20})
		win := &spyWindow{}
		e.Bind(&spyApp{}, win)
		e.Flush()
		loop := host.Loop(e)
		loop.Tokens = e
		before := win.renders
		for _, hint := range hints {
			loop.Post(&backend.RawBeginFrameEvent{Repaint: hint})
		}
		if err := loop.Frame(nil); err != nil {
			t.Fatal(err)
		}
		e.Flush()
		if win.renders != before+1 {
			t.Errorf("hints %v: frames = %d", hints, win.renders-before)
		}
		e.Close()
	}
}

func TestEngineBindPresentsAndUploads(t *testing.T) {
	app := &spyApp{}
	win := &spyWindow{}

	eng := host.New(host.Options{Width: 240, Height: 120, ScaleFactor: 2})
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
			eng := host.New(host.Options{Width: 240, Height: 120, ScaleFactor: 1})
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

	eng1 := host.New(host.Options{Width: 300, Height: 150, ScaleFactor: 1, Atlas: sharedAtlas})
	eng1.Bind(app, win1)
	eng1.Mount(element.View("Shared Atlas Text"))
	eng1.Flush()
	defer eng1.Close()

	uploadsAfterFirst := app.uploads
	if uploadsAfterFirst == 0 {
		t.Fatal("expected first engine to upload glyphs to driver")
	}

	eng2 := host.New(host.Options{Width: 300, Height: 150, ScaleFactor: 1, Atlas: sharedAtlas})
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
	eng3 := host.New(host.Options{Width: 200, Height: 100, ScaleFactor: 1, Atlas: sharedAtlas})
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
