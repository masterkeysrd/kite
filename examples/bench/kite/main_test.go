package main

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/desktop/desktoptest"
	"github.com/masterkeysrd/kite/desktop/element"
	"github.com/masterkeysrd/kite/examples/bench/frames"
)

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
			env := desktoptest.New(t, 800, 700)
			callbacks := 0
			env.Render(benchmarkScene(tc.opts, func(now time.Time) {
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
					if !env.Engine.StepFrame() {
						t.Fatalf("submission %d was not self-scheduled", want)
					}
					checkFrames(want)
				}
				return
			}

			checkQuiescent := func(want int) {
				t.Helper()
				if env.Engine.StepFrame() {
					t.Fatal("unexpected self-scheduled frame")
				}
				checkFrames(want)
			}
			checkQuiescent(1)
			if tc.opts.Scenario == "scroll" {
				scene := env.Engine.Document().Body().FirstChild()
				list, ok := scene.(*element.ScrollViewElement)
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
