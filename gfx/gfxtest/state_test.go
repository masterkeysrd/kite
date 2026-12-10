package gfxtest_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/kitex"
)

type stateRecorder struct {
	mu      sync.Mutex
	states  []gfx.WindowState
	changed []gfx.Changed
}

func (r *stateRecorder) record(s gfx.WindowState, c gfx.Changed) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.states = append(r.states, s)
	r.changed = append(r.changed, c)
}

func (r *stateRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.states)
}

func (r *stateRecorder) seen(flag gfx.Changed, match func(gfx.WindowState) bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, c := range r.changed {
		if c.Has(flag) && match(r.states[i]) {
			return true
		}
	}
	return false
}

func TestOnStateChangeReportsEachChange(t *testing.T) {
	_, win, _ := liveFixture(t)
	var rec stateRecorder
	cancel := win.OnStateChange(rec.record)

	tests := []struct {
		name  string
		apply func()
		flag  gfx.Changed
		match func(gfx.WindowState) bool
	}{
		{
			"title",
			func() { win.SetTitle("Renamed") },
			gfx.ChangedTitle,
			func(s gfx.WindowState) bool { return s.Title == "Renamed" },
		},
		{
			"opacity",
			func() { win.SetOpacity(0.5) },
			gfx.ChangedOpacity,
			func(s gfx.WindowState) bool { return s.Opacity == 0.5 },
		},
		{
			"hidden",
			win.Hide,
			gfx.ChangedVisible,
			func(s gfx.WindowState) bool { return !s.Visible },
		},
		{
			"shown",
			win.Show,
			gfx.ChangedVisible,
			func(s gfx.WindowState) bool { return s.Visible },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.apply()
			eventually(t, func() bool { return rec.seen(tc.flag, tc.match) },
				"a change event carrying "+tc.flag.String())
		})
	}

	cancel()
	before := rec.count()
	win.SetTitle("After cancel")
	eventually(t, func() bool { return win.State().Title == "After cancel" }, "the last title")
	if got := rec.count(); got != before {
		t.Errorf("listener ran %d more times after cancel", got-before)
	}
}

func TestStateChangeIsDispatchedOnTheDocument(t *testing.T) {
	_, win, _ := liveFixture(t)
	var rec stateRecorder
	win.Document().AddEventListener(gfx.EventWindowStateChange, func(ev event.Event) {
		if se, ok := ev.(*gfx.WindowStateEvent); ok {
			rec.record(se.State, se.Changed)
		}
	})
	win.SetTitle("Via DOM")
	eventually(t, func() bool {
		return rec.seen(gfx.ChangedTitle, func(s gfx.WindowState) bool {
			return s.Title == "Via DOM"
		})
	}, "the DOM event")
}

func TestUnsupportedWindowManagementWarns(t *testing.T) {
	app, win, _ := liveFixture(t)
	tests := []struct {
		name  string
		call  func()
		field string
	}{
		{"maximize", win.Maximize, "Maximized"},
		{"restore", win.Restore, "Maximized"},
		{"minimize", win.Minimize, "Minimized"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.call()
			if got := warningsFor(app, tc.field); len(got) != 1 {
				t.Errorf("%s warnings = %q, want one deduplicated warning", tc.field, got)
			}
		})
	}
	if st := win.State(); st.Maximized || st.MinimizedKnown {
		t.Errorf("State = maximized %v, minimized known %v; want both false",
			st.Maximized, st.MinimizedKnown)
	}
}

func TestSettersAreSafeAcrossGoroutines(t *testing.T) {
	_, win, panel := liveFixture(t)
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			for j := range 20 {
				win.SetTitle(fmt.Sprintf("title %d-%d", i, j))
				win.SetOpacity(float32(j%10) / 10)
				win.SetBackdrop(gfx.BackdropWindow)
				win.SetColorSchemePreference(gfx.PreferenceDark)
				panel.SetOpacity(0.5)
				panel.SetPinned(j%2 == 0)
				_ = win.State()
				_ = panel.Config()
			}
		})
	}
	wg.Wait()

	win.SetTitle("final")
	win.SetOpacity(0.75)
	eventually(t, func() bool {
		st := win.State()
		return st.Title == "final" && st.Opacity == 0.75
	}, "the last values to be applied")
}

func TestWindowOfFindsTheHandle(t *testing.T) {
	_, win, panel := liveFixture(t)
	if got := gfx.WindowOf(win.Document()); got != win {
		t.Errorf("WindowOf(window document) = %p, want %p", got, win)
	}
	if got := gfx.WindowOf(panel.Document()); got != nil {
		t.Errorf("WindowOf(panel document) = %p, want nil", got)
	}
	if got := gfx.PanelOf(panel.Document()); got != panel {
		t.Errorf("PanelOf(panel document) = %p, want %p", got, panel)
	}
}

// useOpacityFromPublicAPI is gfx.UseWindowState rebuilt from WindowOf and
// OnStateChange only, to show the hook adds nothing the imperative API lacks.
func useOpacityFromPublicAPI() float32 {
	getDoc := gfx.UseDocument()
	opacity, setOpacity := kitex.UseState(gfx.WindowOf(getDoc()).State().Opacity)
	kitex.UseEffectCleanup(func() func() {
		return gfx.WindowOf(getDoc()).OnStateChange(func(s gfx.WindowState, _ gfx.Changed) {
			if s.Opacity != opacity() {
				setOpacity(s.Opacity)
			}
		})
	})
	return opacity()
}

func TestAppMenuPresentationChangeIsReported(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	fp.HostAppMenu()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := app.AddWindow(gfx.WindowConfig{})
	stop := runApp(t, app)
	t.Cleanup(func() {
		if err := stop(); err != nil {
			t.Errorf("Run: %v", err)
		}
	})
	waitOpened(t, fp)
	waitCapsKnown(t, win.Engine())

	var rec stateRecorder
	cancel := win.OnStateChange(rec.record)
	defer cancel()
	if got := win.State().AppMenu; got != gfx.PresentNative {
		t.Fatalf("State().AppMenu = %v, want Native on an OS-hosted window", got)
	}
	win.SetAppMenuPresentation(gfx.PresentManaged)
	eventually(t, func() bool {
		return rec.seen(gfx.ChangedAppMenu, func(s gfx.WindowState) bool {
			return s.AppMenu == gfx.PresentManaged
		})
	}, "a change event carrying AppMenu")
	if got := win.Config().AppMenuConfig.Presentation; got != gfx.PresentManaged {
		t.Errorf("Config().AppMenuConfig.Presentation = %v, want Managed", got)
	}
}

func TestHooksAreThinWrappersOverTheImperativeAPI(t *testing.T) {
	env := gfxtest.New(t, 300, 200)
	var hookHandle *gfx.WindowHandle
	Probe := kitex.FC("WrapperProbe", func(kitex.NoProps) kitex.Node {
		hookHandle = gfx.UseWindow()
		viaHook := gfx.UseWindowState(func(s gfx.WindowState) float32 {
			return s.Opacity
		})
		viaAPI := useOpacityFromPublicAPI()
		return gfx.View(gfx.ViewProps{ID: "wrap"},
			kitex.Text(fmt.Sprintf("hook=%v api=%v", viaHook, viaAPI)),
		)
	})
	env.Render(Probe())
	gfxtest.Expect(t, env.GetNodeByID("wrap")).ToHaveTextContent("hook=1 api=1")
	if want := gfx.WindowOf(env.Engine.Document()); hookHandle == nil || hookHandle != want {
		t.Errorf("UseWindow() = %p, want WindowOf(document) = %p", hookHandle, want)
	}

	for _, v := range []float32{0.5, 0.25} {
		env.SetOpacity(v)
		want := fmt.Sprintf("hook=%v api=%v", v, v)
		gfxtest.Expect(t, env.GetNodeByID("wrap")).ToHaveTextContent(want)
	}
}
