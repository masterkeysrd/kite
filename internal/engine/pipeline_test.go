package engine

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
	"github.com/masterkeysrd/kite/internal/trace"
)

type phaseProbe struct {
	internaldom.ElementStorage
	check func(string)
}

var _ internaldom.ElementStorage = (*phaseProbe)(nil)
var _ render.RenderObjectHook = (*phaseProbe)(nil)
var _ layout.TextShaper = (*phaseProbe)(nil)
var _ Painter[int] = (*phaseProbe)(nil)

func (p *phaseProbe) OnRenderObjectCreated(render.Object) { p.check("Sync") }
func (p *phaseProbe) Paint(*render.RenderView, int)       { p.check("Paint") }

func (p *phaseProbe) ShapeRun(text string, _ layout.Node) layout.ShapedRun {
	p.check("Layout")
	return layout.ShapedRun{
		LineHeight: 1,
		Clusters:   []layout.ShapedCluster{{Bytes: []byte(text), Advance: 1}},
	}
}

func mutationPanic(fn func()) (value any) {
	defer func() { value = recover() }()
	fn()
	return nil
}

func TestPipelinePhaseHooks(t *testing.T) {
	if !checkTasks {
		t.Skip("requires kitestrict")
	}
	for _, mode := range []string{"frame", "geometry"} {
		t.Run(mode, func(t *testing.T) {
			p, root, _ := newBenchPipeline(0, 0)
			doc := p.Document.(*internaldom.Document)
			host := doc.Host().(*domtest.StandaloneHost)
			host.Scope = &Loop[int]{Scheduler: &Scheduler{}}
			host.LayoutSource = p.DocumentLayout()
			other := internaldom.NewDocument()
			probe := &phaseProbe{}
			probe.ElementStorage = internaldom.NewElement(doc, "probe", probe)
			text := doc.CreateTextNode("x")
			probe.AppendChild(text)
			root.AppendChild(probe)
			seen := make(map[string]bool)
			probe.check = func(phase string) {
				seen[phase] = true
				other.Body().SetID(phase)
				if doc.Body() == nil || probe.FirstChild() != text || text.Data() != "x" {
					t.Errorf("%s: inconsistent DOM", phase)
				}
				for _, tc := range []struct {
					name  string
					write func()
				}{
					{"structure", func() { probe.RemoveChild(text) }},
					{"attribute", func() { root.SetID("bad") }},
					{"text", func() { text.SetData("bad") }},
					{"focus", root.Focus},
					{"blur", root.Blur},
					{"next", func() { doc.FocusNext() }},
					{"prev", func() { doc.FocusPrev() }},
					{"navigate", func() { doc.NavigateFocus(dom.DirectionUp) }},
					{"push", func() { doc.PushScope(&dom.FocusScope{Root: root}) }},
					{"pop", doc.PopScope},
					{"scroll", func() { root.ScrollTo(0, 0) }},
					{"overlay", func() { internaldom.AddTopLayer(doc, root, 1) }},
					{"selection", func() { doc.Selection().RemoveAllRanges() }},
				} {
					if got := mutationPanic(tc.write); got != "kite: DOM mutation during "+phase {
						t.Errorf("%s/%s: unexpected panic value %v", phase, tc.name, got)
					}
				}
			}
			p.Context.Shaper, p.Painter = probe, probe
			p.Resolver = styler.NewResolver(styler.Spec[benchComputed, benchComputed]{
				Inherit: func(c *benchComputed) benchComputed { return *c },
				ResolveNode: func(_ render.Object, _ dom.Node, c benchComputed) benchComputed {
					probe.check("Style")
					return c
				},
				ProjectLayout: func(*benchComputed) layout.Style {
					return layout.Style{Display: layout.DisplayBlock}
				},
				AffectsLayout: func(_, _ *benchComputed) bool { return true },
			})
			if mode == "geometry" {
				root.GetBoundingClientRect()
			} else if err := p.Render(nil); err != nil {
				t.Fatal(err)
			}
			for _, phase := range []string{"Sync", "Style", "Layout", "Paint"} {
				if seen[phase] != (phase != "Paint" || mode == "frame") {
					t.Errorf("%s hook called = %v", phase, seen[phase])
				}
			}
			root.SetID("restored")
		})
	}
}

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
