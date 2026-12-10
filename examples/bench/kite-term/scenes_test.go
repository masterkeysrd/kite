package main

import (
	"slices"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/examples/bench/frames"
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
