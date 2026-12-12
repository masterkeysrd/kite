package engine

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/trace"
)

type frameProbe struct {
	surface, paints, commits int
	painted                  int
	err                      error
}

var _ Painter[int] = (*frameProbe)(nil)
var _ Target[int] = (*frameProbe)(nil)

func (f *frameProbe) BeginFrame() int { return f.surface }

func (f *frameProbe) Paint(_ *render.RenderView, s int) {
	f.paints++
	f.painted = s
}

func (f *frameProbe) EndFrame() error {
	f.commits++
	return f.err
}

func TestPipelineDeferredFrame(t *testing.T) {
	for _, tc := range []struct {
		name   string
		dirty  render.DirtyFlag
		tracer *trace.Tracer
		err    error
	}{
		{name: "clean request"},
		{name: "dirty paint", dirty: render.DirtyPaint, tracer: trace.NewTracer()},
		{name: "layout", dirty: render.DirtyLayout},
		{name: "commit failure", err: errors.New("commit failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _, _ := newBenchPipeline(1, 1)
			if p.NeedsFrame() {
				t.Fatal("expected a clean initial frame")
			}
			probe := &frameProbe{err: tc.err}
			p.Target, p.Painter = probe, probe
			if tc.dirty != 0 {
				p.View.MarkDirty(tc.dirty)
			}
			for range 2 {
				if err := p.Render(tc.tracer); err != nil {
					t.Fatal(err)
				}
				if !p.NeedsFrame() || !p.Deferred() || probe.paints != 0 || probe.commits != 0 {
					t.Fatalf("wanted deferred frame without painting or committing: %+v", probe)
				}
			}
			probe.surface = 42
			if err := p.Render(tc.tracer); !errors.Is(err, tc.err) {
				t.Fatalf("Render returned %v, want %v", err, tc.err)
			}
			if probe.paints != 1 || probe.painted != 42 || probe.commits != 1 || p.Deferred() {
				t.Fatalf("expected one paint and commit on retry: %+v", probe)
			}
			if tc.err == nil && p.NeedsFrame() {
				t.Fatal("successful retry left the frame pending")
			}
		})
	}
}
