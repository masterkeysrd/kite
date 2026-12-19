package runtime_test

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/paint"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

func TestConcurrentSessionRequests(t *testing.T) {
	for _, tc := range []struct {
		name    string
		request func(*runtime.Window)
		pending func(*runtime.Window) bool
	}{
		{
			"animation frame",
			func(e *runtime.Window) { e.RequestAnimationFrame(func(time.Time) {}) },
			func(e *runtime.Window) bool { return runtime.Loop(e).HasPendingRAF() },
		},
		{
			"macrotask",
			func(e *runtime.Window) { runtime.Loop(e).PostMacro(func() {}) },
			func(e *runtime.Window) bool {
				return runtime.Loop(e).Scheduler.HasPendingTasks()
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				e := runtime.New(runtime.Options{Dormant: true})
				defer e.Close()
				e.Pause()
				done := make(chan struct{})
				go func() {
					if err := runtime.RunSession(e, done); err != nil {
						t.Errorf("RunSession: %v", err)
					}
				}()
				tc.request(e)
				synctest.Wait()
				if !tc.pending(e) {
					t.Error("request lost during session startup")
				}
				close(done)
				tc.request(e)
				synctest.Wait()
				if !tc.pending(e) {
					t.Error("pending work lost during session shutdown")
				}
			})
		})
	}
}

func TestDocumentBodyGeometry(t *testing.T) {
	for _, tc := range []struct {
		name string
		auto bool
		want float32
	}{
		{"viewport", false, 80},
		{"auto height panel", true, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := runtime.New(runtime.Options{Width: 100, Height: 80, AutoHeight: tc.auto})
			defer e.Close()
			rec := new(gputest.Recorder)
			e.Bind(rec)
			body, ok := e.Document().Body().(element.Element)
			if !ok {
				t.Fatal("body is not a GFX element")
			}
			body.SetStyle(style.S().Background(style.RGB(20, 60, 80)))
			e.Mount(element.Box().Style(style.S().Height(style.Px(20))))
			e.Flush()
			box, ok := body.GetBoundingClientRect()
			if !ok || box.Size.Width != 100 || box.Size.Height != tc.want {
				t.Errorf("body = %v, want 100 x %v", box, tc.want)
			}
			frame, ok := rec.LastFrame()
			if !ok || len(frame.Rects) == 0 {
				t.Fatal("missing canvas")
			}
			fill := frame.RectFor(frame.Commands[0])
			want := backend.RGBA8(20, 60, 80, 255)
			if fill.Bounds.Size != frame.Viewport || fill.Background != want {
				t.Errorf("canvas fill = %+v, viewport = %v", fill, frame.Viewport)
			}
		})
	}
}

type spyWindow struct {
	definitions int
	renders     int
	list        *backend.DisplayList
}

func (w *spyWindow) BeginFrame() backend.Surface {
	if w.list == nil {
		w.list = backend.NewDisplayList()
	}
	w.list.Reset()
	return w.list
}

func (w *spyWindow) EndFrame() error {
	for range w.list.Defines() {
		w.definitions++
	}
	w.renders++
	return nil
}

type outcomeWindow struct {
	spyWindow
	outcome backend.FrameOutcome
}

var _ runtime.WindowTarget = (*outcomeWindow)(nil)

func (*outcomeWindow) MapPoint(p geom.Point, done func(geom.Point, bool)) { done(p, false) }
func (*outcomeWindow) SetCanvasColor(backend.Color)                       {}

func (w *outcomeWindow) EndFrame() (backend.FrameOutcome, error) {
	return w.outcome, nil
}

func TestReadyAfterRevocation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prevent bool
		shows   int
	}{
		{"show", false, 1},
		{"prevent", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := runtime.New(runtime.Options{Width: 20, Height: 20})
			defer e.Close()
			e.Mount(element.Box())
			w := new(outcomeWindow)
			ready, shown := 0, 0
			e.AddEventListener(event.EventReadyToShow, func(ev event.Event) {
				ready++
				if tc.prevent {
					ev.PreventDefault()
				}
			})
			for cycle := range 2 {
				runtime.BindWindow(e, w)
				runtime.OnReady(e, func() { shown++ })
				for _, step := range []struct {
					outcome backend.FrameOutcome
					count   uint64
					ready   int
				}{
					{backend.FrameDiscarded, 0, 0},
					{backend.FrameKept, 1, 1},
					{backend.FrameSubmitted, 2, 1},
				} {
					w.outcome = step.outcome
					e.Repaint()
					e.Flush()
					want := cycle + step.ready
					if ready != want || shown != want*tc.shows {
						t.Errorf("outcome %v: ready=%d shown=%d", step.outcome, ready, shown)
					}
					if got := runtime.PresentCount(e); got != uint64(2*cycle)+step.count {
						t.Errorf("outcome %v: count=%d", step.outcome, got)
					}
				}
			}
		})
	}
}

func TestHiddenAndPausedTimers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		paused bool
		want   int
	}{{"hidden", false, 1}, {"paused", true, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				e := runtime.New(runtime.Options{Width: 20, Height: 20, Hidden: true})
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
			e := runtime.New(runtime.Options{Width: 20, Height: 20})
			defer e.Close()
			win := &revokedWindow{}
			e.Bind(win)
			e.Flush()
			loop := runtime.Loop(e)
			runtime.RequireFrameTokens(e)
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
		e := runtime.New(runtime.Options{Width: 20, Height: 20})
		win := &spyWindow{}
		e.Bind(win)
		e.Flush()
		loop := runtime.Loop(e)
		runtime.RequireFrameTokens(e)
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
	win := &spyWindow{}

	eng := runtime.New(runtime.Options{Width: 240, Height: 120, ScaleFactor: 2})
	eng.Mount(element.Box("Bound text"))
	eng.Flush()
	if win.renders != 0 || win.definitions != 0 {
		t.Fatalf("before Bind: renders=%d definitions=%d", win.renders, win.definitions)
	}

	eng.Bind(win)
	eng.Flush()
	if win.renders == 0 || win.definitions == 0 {
		t.Fatalf("after Bind: renders=%d definitions=%d", win.renders, win.definitions)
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
			eng := runtime.New(runtime.Options{Width: 240, Height: 120, ScaleFactor: 1})
			defer eng.Close()
			eng.Mount(element.Box("Content"))
			eng.Bind(win)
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
	opts := runtime.Options{
		Width:       300,
		Height:      150,
		ScaleFactor: 1,
		Rasters:     new(paint.RasterCache),
	}
	win1 := &spyWindow{}
	win2 := &spyWindow{}

	eng1 := runtime.New(opts)
	eng1.Bind(win1)
	eng1.Mount(element.Box("Shared Atlas Text"))
	eng1.Flush()
	defer eng1.Close()

	if win1.definitions == 0 {
		t.Fatal("expected first engine to define glyphs")
	}

	eng2 := runtime.New(opts)
	eng2.Bind(win2)
	eng2.Mount(element.Box("Shared Atlas Text"))
	eng2.Flush()
	defer eng2.Close()

	if win2.definitions != win1.definitions {
		t.Fatalf("second window definitions = %d, want %d", win2.definitions, win1.definitions)
	}
	if win2.renders == 0 {
		t.Fatal("expected second surface to render")
	}

	rec := new(gputest.Recorder)
	opts.Width, opts.Height = 200, 100
	eng3 := runtime.New(opts)
	eng3.Bind(rec)
	eng3.Mount(element.Box("Shared Atlas Text"))
	eng3.Flush()
	eng3.Close()
	if len(rec.Definitions()) != win1.definitions || len(gputest.DeviceWrites(rec)) != 0 {
		t.Fatal("third engine must record the same definitions without direct device writes")
	}
	if rec.Closed() {
		t.Fatal("bound Recorder must not be closed on Engine.Close()")
	}
}
