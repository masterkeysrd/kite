package main

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/trail"
	"github.com/masterkeysrd/kite/trail/traildt"
)

func renderText(b *headless.Backend) string {
	surf := b.LastFrame().Surface
	if surf == nil {
		return ""
	}
	var sb strings.Builder
	for y := 0; y < surf.Height; y++ {
		if y > 0 {
			sb.WriteByte('\n')
		}
		for x := 0; x < surf.Width; x++ {
			c := surf.CellAt(x, y).Content
			if c == "" {
				sb.WriteByte(' ')
			} else {
				sb.WriteString(c)
			}
		}
	}
	return sb.String()
}

func findTrailSnap(t *testing.T, insp *inspector.Inspector) traildt.Snapshot {
	t.Helper()
	payload := insp.TakeSnapshot()
	for _, ext := range payload.Extensions {
		if ext.ID == "trail" {
			snap, ok := ext.Payload.(traildt.Snapshot)
			if !ok {
				t.Fatalf("expected traildt.Snapshot, got %T", ext.Payload)
			}
			return snap
		}
	}
	t.Fatal("expected 'trail' extension in inspector snapshot")
	return traildt.Snapshot{}
}

func TestTrailDemo_InteractiveControlsAndDevTools(t *testing.T) {
	b := headless.New(100, 30)
	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("trail.New failed: %v", err)
	}
	t.Cleanup(func() {
		inst.Engine().Stop()
	})

	insp := inspector.New(inst.Engine())
	kitexdt.Register(insp)
	traildt.Register(insp, inst)

	inst.Frame()

	// Semantic IDs exist in the live DOM tree.
	doc := inst.Engine().Document()
	for _, id := range []string{"trail-live", "trail-header", "trail-tasks", "trail-controls"} {
		if doc.GetElementByID(id) == nil {
			t.Errorf("expected DOM element with id=%q", id)
		}
	}

	initialText := renderText(b)
	if !strings.Contains(initialText, "[LIVE]") {
		t.Errorf("expected initial frame to contain [LIVE], got:\n%s", initialText)
	}
	if !strings.Contains(initialText, "[Space]") || !strings.Contains(initialText, "[F12]") {
		t.Errorf("expected controls hint bar in initial frame, got:\n%s", initialText)
	}

	compactHeight := inst.InspectState().LiveHeight
	if compactHeight <= 0 {
		t.Fatalf("expected positive compact LiveHeight, got %d", compactHeight)
	}

	// Press 'n' twice to emit two <Static> items immediately into scrollback.
	inst.Engine().ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Text: "n", Code: 'n'}})
	inst.Frame()
	inst.Engine().ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Text: "n", Code: 'n'}})
	inst.Frame()

	snap := findTrailSnap(t, insp)
	if len(snap.Entries) != 2 {
		t.Fatalf("expected 2 <Static> entries in traildt snapshot after pressing 'n' twice, got %d (%+v)", len(snap.Entries), snap.Entries)
	}
	if snap.Entries[0].Source != "static" || !strings.Contains(snap.Entries[0].Lines[0], deploymentSteps[0].Name) {
		t.Errorf("unexpected first static entry: %+v", snap.Entries[0])
	}
	if snap.Entries[1].Source != "static" || !strings.Contains(snap.Entries[1].Lines[0], deploymentSteps[1].Name) {
		t.Errorf("unexpected second static entry: %+v", snap.Entries[1])
	}
	if snap.ContainerKey == "" {
		t.Errorf("expected non-empty ContainerKey in traildt snapshot")
	}

	// Press 'e' to expand live detail rows and confirm inline height grows.
	inst.Engine().ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Text: "e", Code: 'e'}})
	inst.Frame()

	if doc.GetElementByID("trail-details") == nil {
		t.Errorf("expected id='trail-details' after pressing 'e'")
	}
	expandedHeight := inst.InspectState().LiveHeight
	if expandedHeight <= compactHeight {
		t.Errorf("expected LiveHeight to grow when expanded: compact=%d expanded=%d", compactHeight, expandedHeight)
	}

	// Press 'e' again to collapse back to compact height.
	inst.Engine().ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Text: "e", Code: 'e'}})
	inst.Frame()

	if doc.GetElementByID("trail-details") != nil {
		t.Errorf("expected id='trail-details' to unmount after collapsing")
	}
	collapsedHeight := inst.InspectState().LiveHeight
	if collapsedHeight != compactHeight {
		t.Errorf("expected LiveHeight to shrink back to %d, got %d", compactHeight, collapsedHeight)
	}

	// Press Space to toggle pause and confirm [PAUSED] badge appears.
	inst.Engine().ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Text: " ", Code: ' '}})
	inst.Frame()

	pausedText := renderText(b)
	if !strings.Contains(pausedText, "[PAUSED]") {
		t.Errorf("expected [PAUSED] badge after pressing Space, got:\n%s", pausedText)
	}

	// Press Space again to resume.
	inst.Engine().ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Text: " ", Code: ' '}})
	inst.Frame()

	resumedText := renderText(b)
	if !strings.Contains(resumedText, "[LIVE]") {
		t.Errorf("expected [LIVE] badge after resuming with Space, got:\n%s", resumedText)
	}
}
