package engine

import (
	"fmt"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
)

type benchComputed struct {
	display layout.Display
	height  layout.Unit
	paint   int
}

type benchPort struct{}

var _ Painter[int] = benchPort{}
var _ Target[int] = benchPort{}

func (benchPort) Paint(*render.RenderView, int) {}
func (benchPort) BeginFrame() int               { return 1 }
func (benchPort) EndFrame() error               { return nil }

type benchPipeline = Pipeline[benchComputed, benchComputed, int]

func newBenchPipeline(rows, cols int) (*benchPipeline, dom.Element, []dom.Element) {
	doc := internaldom.NewDocument()
	root := doc.CreateElement("root", nil)
	doc.AppendChild(root)

	leaves := make([]dom.Element, 0, rows*cols)
	for r := range rows {
		row := doc.CreateElement("row", nil)
		root.AppendChild(row)
		for c := range cols {
			cell := doc.CreateElement("cell", nil)
			cell.AppendChild(doc.CreateTextNode(fmt.Sprintf("item-%d-%d", r, c), nil))
			row.AppendChild(cell)
			leaves = append(leaves, cell)
		}
	}

	view := render.NewRenderView()
	view.SetViewportSize(geom.Size{Width: 120, Height: 40})
	resolver := styler.NewResolver(styler.Spec[benchComputed, benchComputed]{
		Defaults: benchComputed{display: layout.DisplayBlock, height: 1},
		Root:     benchComputed{display: layout.DisplayBlock, height: 1},
		Inherit:  func(parent *benchComputed) benchComputed { return *parent },
		ApplyElementDefaults: func(_ dom.Node, base benchComputed, _ *benchComputed) benchComputed {
			return base
		},
		ResolveNode: func(_ render.Object, _ dom.Node, base benchComputed) benchComputed {
			return base
		},
		ProjectLayout: func(c *benchComputed) layout.Style {
			return layout.Style{
				Display: c.display,
				Height:  layout.Length(c.height),
			}
		},
		AffectsLayout: func(old, next *benchComputed) bool {
			return old.display != next.display || old.height != next.height
		},
		AffectsPaint: func(old, next *benchComputed) bool {
			return old.paint != next.paint
		},
	})

	p := &benchPipeline{
		Document: doc,
		View:     view,
		Resolver: resolver,
		Context:  &layout.Context{},
		Focus:    focus.NewManager(doc, event.NewDispatcher()),
		Painter:  benchPort{},
		Target:   benchPort{},
	}
	_ = p.Render(nil)
	return p, root, leaves
}

func BenchmarkPipelineNeedsFrame_Clean(b *testing.B) {
	p, _, _ := newBenchPipeline(25, 4)
	var sink bool
	b.ReportAllocs()
	for b.Loop() {
		sink = p.NeedsFrame()
	}
	_ = sink
}

func BenchmarkPipelineRunFrame_Clean(b *testing.B) {
	p, _, _ := newBenchPipeline(25, 4)
	b.ReportAllocs()
	for b.Loop() {
		if err := p.Render(nil); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPipelineSync_DiffChild(b *testing.B) {
	p, root, _ := newBenchPipeline(1, 100)
	container := root.FirstChild().(dom.Element)
	extra := p.Document.CreateElement("extra", nil)
	b.ReportAllocs()
	for b.Loop() {
		container.AppendChild(extra)
		p.Sync()
		container.RemoveChild(extra)
		p.Sync()
	}
}

func BenchmarkPipelineStyle_SingleDirtyNode(b *testing.B) {
	p, _, leaves := newBenchPipeline(50, 4)
	target := internaldom.AsDirtyElement(leaves[len(leaves)/2])
	b.ReportAllocs()
	for b.Loop() {
		target.MarkStyleDirty()
		p.Style()
	}
}

func BenchmarkPipelineLayout_FullRelayout(b *testing.B) {
	p, _, _ := newBenchPipeline(50, 2)
	b.ReportAllocs()
	for b.Loop() {
		p.View.MarkDirty(render.DirtyLayout)
		p.Layout(nil)
	}
}

type benchTextHitTester struct{}

var _ layout.TextHitTester = benchTextHitTester{}

func (benchTextHitTester) PositionForOffset(*layout.Fragment, int) (layout.Unit, layout.Unit, bool) {
	return 0, 0, false
}

func (benchTextHitTester) OffsetAtPoint(frag *layout.Fragment, p layout.Point) int {
	off := 0
	var x layout.Unit
	for _, c := range frag.Text {
		if x+c.Advance > p.X {
			return off
		}
		x += c.Advance
		off += len(c.Bytes)
	}
	return off
}

func BenchmarkRenderView_NodeAtPoint(b *testing.B) {
	const lines = 40
	const sample = "The quick brown fox jumps over the lazy dog"
	doc := internaldom.NewDocument()
	tree := render.NewRenderView()
	rootFrag := &layout.Fragment{Size: layout.Size{Width: 100, Height: lines}}
	rootFrag.Children = make([]layout.FragmentLink, 0, lines)
	clusters := make([]layout.ShapedCluster, 0, len(sample))
	for i := range len(sample) {
		clusters = append(clusters, layout.ShapedCluster{
			Bytes:   []byte{sample[i]},
			Advance: 1,
		})
	}
	for i := range lines {
		txt := doc.CreateTextNode(sample, nil)
		ro := render.NewText(txt, nil)
		rootFrag.Children = append(rootFrag.Children, layout.FragmentLink{
			Offset: layout.Pt(0, layout.Unit(i)),
			Fragment: &layout.Fragment{
				Node: ro,
				Size: layout.Size{Width: layout.Unit(len(sample)), Height: 1},
				Text: clusters,
			},
		})
	}
	tree.SetCachedLayout(layout.ConstraintSpace{}, rootFrag)
	view := RenderView{
		QuantumScale:      1,
		Tree:              tree,
		Document:          doc,
		TextHitTester:     benchTextHitTester{},
		EnsureFreshLayout: func() {},
		RootOffset:        func() layout.Point { return layout.Point{} },
	}
	b.ReportAllocs()
	for b.Loop() {
		n, off := view.NodeAtPoint(20, 20)
		if n == nil || off < 0 {
			b.Fatal("expected hit")
		}
	}
}

func BenchmarkScheduler_Microtasks(b *testing.B) {
	s := NewScheduler(0, RealClock(), 4*time.Millisecond, nil)
	defer s.Stop(time.Second)
	var count int
	task := func() { count++ }
	b.ReportAllocs()
	for b.Loop() {
		for range 16 {
			s.QueueMicrotask(task)
		}
		s.DrainMicrotasks()
	}
	_ = count
}

func BenchmarkScheduler_Macrotasks(b *testing.B) {
	s := NewScheduler(0, RealClock(), 4*time.Millisecond, nil)
	defer s.Stop(time.Second)
	var count int
	task := func() { count++ }
	b.ReportAllocs()
	for b.Loop() {
		for range 16 {
			s.QueueMacrotask(task)
		}
		s.DrainMacrotasks(32)
	}
	_ = count
}
