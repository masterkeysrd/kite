package main

import (
	"os"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/examples/bench/frames"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

// testSceneRows keeps the list scenes small: the tests check structure and
// scroll arithmetic, and laying out frames.Rows rows several times under the
// race detector exceeded the package timeout on CI runners.
const testSceneRows = 200

func TestMain(m *testing.M) {
	sceneRows = testSceneRows
	os.Exit(m.Run())
}

func TestBenchmarkSceneFrames(t *testing.T) {
	for _, tc := range []struct {
		name       string
		opts       frames.Flags
		continuous bool
	}{
		{name: "idle", opts: frames.Flags{Scenario: "idle"}},
		{name: "animate", opts: frames.Flags{Scenario: "animate"}, continuous: true},
		{name: "autoscroll", opts: frames.Flags{Scenario: "scroll", AutoScroll: true}, continuous: true},
		{name: "manual scroll", opts: frames.Flags{Scenario: "scroll"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, gfxtest.Config{
				Offscreen: offscreen.Config{Width: 800, Height: 700},
			})
			callbacks := 0
			uitest.Mount(t, env, benchmarkScene(tc.opts, func(now time.Time) {
				callbacks++
				if got := env.FrameCount(); got != callbacks || now.IsZero() {
					t.Errorf("callback %d at %v: recorder has %d submissions", callbacks, now, got)
				}
			}))
			checkFrames := func(want int) {
				t.Helper()
				if got := env.FrameCount(); got != want || callbacks != want {
					t.Fatalf("submissions = %d, callbacks = %d; want %d each", got, callbacks, want)
				}
			}
			checkFrames(1)

			if tc.continuous {
				for want := 2; want <= 3; want++ {
					if !env.Window.StepFrame() {
						t.Fatalf("submission %d was not self-scheduled", want)
					}
					checkFrames(want)
				}
				return
			}

			checkQuiescent := func(want int) {
				t.Helper()
				if env.Window.StepFrame() {
					t.Fatal("unexpected self-scheduled frame")
				}
				checkFrames(want)
			}
			checkQuiescent(1)
			if tc.opts.Scenario == "scroll" {
				scene := env.Window.Document().Body().FirstChild()
				list, ok := scene.(*element.BoxElement)
				if !ok {
					t.Fatalf("benchmark scroll view is %T", scene)
				}
				env.Wheel(100, 100, 0, sceneRowHeight)
				if _, y := list.Scroll(); y != sceneRowHeight {
					t.Fatalf("scroll offset = %g, want %d", y, sceneRowHeight)
				}
				checkFrames(2)
				checkQuiescent(2)
			}
		})
	}
}
