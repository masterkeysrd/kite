package integration_test

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	gfxelement "github.com/masterkeysrd/kite/gfx/element"
	gfxruntime "github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	termruntime "github.com/masterkeysrd/kite/internal/term/runtime"
	"github.com/masterkeysrd/kite/internal/trace"
	"github.com/masterkeysrd/kite/term/backend/headless"
	termelement "github.com/masterkeysrd/kite/term/element"
)

func TestPipelineTrace(t *testing.T) {
	want := []string{
		"Phase:Sync", "Phase:Style", "Phase:Layout", "Phase:Paint", "Phase:Commit",
	}
	for _, tc := range []struct {
		name   string
		record func(*testing.T) *trace.Tracer
	}{
		{"term", recordTermFrame},
		{"gfx", recordGFXFrame},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := tc.record(t).WriteJSON(&buf); err != nil {
				t.Fatal(err)
			}
			var events []trace.Event
			if err := json.Unmarshal(buf.Bytes(), &events); err != nil {
				t.Fatal(err)
			}
			var phases []string
			for _, ev := range events {
				if ev.Ph == trace.Begin && strings.HasPrefix(ev.Name, "Phase:") &&
					ev.Name != "Phase:Tasks" && ev.Name != "Phase:RAF" {
					phases = append(phases, ev.Name)
				}
			}
			if !slices.Equal(phases, want) {
				t.Fatalf("phases = %v, want %v", phases, want)
			}
		})
	}
}

func recordTermFrame(t *testing.T) *trace.Tracer {
	t.Helper()
	b := headless.New(80, 24)
	e := termruntime.New(b, termruntime.Options{})
	t.Cleanup(e.Stop)
	e.Mount(termelement.Box())
	e.StartProfiling()
	e.Frame()
	if b.EndFrameCalls != 1 {
		t.Fatalf("terminal commits = %d, want 1", b.EndFrameCalls)
	}
	return e.StopProfiling()
}

func recordGFXFrame(t *testing.T) *trace.Tracer {
	t.Helper()
	b := new(gputest.Recorder)
	e := gfxruntime.New(gfxruntime.Options{Width: 300, Height: 150, ScaleFactor: 1})
	t.Cleanup(e.Close)
	e.Bind(b)
	e.Mount(gfxelement.Box())
	e.StartProfiling()
	e.Flush()
	if got := gfxruntime.PresentCount(e); got != 1 {
		t.Fatalf("gfx commits = %d, want 1: %v", got, e.Err())
	}
	return e.StopProfiling()
}
