package main

import (
	"slices"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/examples/bench/frames"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestScenes(t *testing.T) {
	for _, tc := range []struct {
		scenario string
		ticks    bool
		children int
	}{
		{"startup", false, 1},
		{"idle", false, frames.Rows},
		{"resize", false, frames.Rows},
		{"scroll", true, frames.Rows},
		{"animate", true, 1},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			root, tick := newScene(tc.scenario)
			if root == nil {
				t.Fatal("no root")
			}
			if (tick != nil) != tc.ticks {
				t.Fatalf("tick present = %v, want %v", tick != nil, tc.ticks)
			}
			if got := len(slices.Collect(root.ChildNodes())); got != tc.children {
				t.Fatalf("children = %d, want %d", got, tc.children)
			}
		})
	}
}

func TestScrollTickAdvancesOneRowPerFrame(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 120, Height: 40})
	root, tick := newScene("scroll")
	list, ok := root.(*element.BoxElement)
	if !ok {
		t.Fatalf("root is %T, want *element.BoxElement", root)
	}
	env.Mount(list)
	env.Flush()
	for want := 1; want <= 5; want++ {
		tick(time.Duration(want) * time.Millisecond)
		env.Flush()
		if x, y := list.Scroll(); x != 0 || y != float32(want) {
			t.Fatalf("after %d ticks scroll = (%v, %v), want (0, %d)", want, x, y, want)
		}
	}
}

func TestAnimateTickRuns(t *testing.T) {
	_, tick := newScene("animate")
	for _, elapsed := range []time.Duration{0, meterCycle / 4, meterCycle / 2, meterCycle} {
		tick(elapsed)
	}
}

func TestUnknownScenePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	newScene("nope")
}
