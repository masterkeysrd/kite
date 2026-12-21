package integration_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	gfxelement "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	gfxruntime "github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/render"
	termelement "github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

// dndPort is one port's document with a draggable source and a target, and
// the pointer and key input that drives them.
type dndPort struct {
	doc            dom.Document
	source, target dom.Element
	down, move, up func(geom.Point)
	escape         func()
	view           func() *render.RenderView
}

// dndLog records the drag events of a port and what listeners saw.
type dndLog struct {
	events     []string
	dropData   string
	dropEffect datatransfer.DropEffect
	clicks     int
}

func newDndPort(t *testing.T, name string) *dndPort {
	t.Helper()

	if name == "term" {
		return newTermDndPort(t)
	}

	return newGfxDndPort(t)
}

func newTermDndPort(t *testing.T) *dndPort {
	t.Helper()

	env := termtest.New(t, termtest.Config{})
	source := termelement.Box("Source")
	target := termelement.Box("Target")
	source.SetID("source")
	target.SetID("target")
	source.SetDraggable(true)

	env.Mount(termelement.Box(source, target))
	env.Flush()

	cell := func(at geom.Point) (int, int) { return int(at.X), int(at.Y) }

	return &dndPort{
		doc:    env.Document(),
		source: source,
		target: target,
		down: func(at geom.Point) {
			x, y := cell(at)
			env.MouseDown(x, y, mouse.ButtonLeft)
			env.Flush()
		},
		move: func(at geom.Point) {
			x, y := cell(at)
			env.MouseMove(x, y)
			env.Flush()
		},
		up: func(at geom.Point) {
			x, y := cell(at)
			env.MouseUp(x, y, mouse.ButtonLeft)
			env.Flush()
		},
		escape: func() {
			env.Press("escape")
			env.Flush()
		},
		view: env.App.RenderView,
	}
}

func newGfxDndPort(t *testing.T) *dndPort {
	t.Helper()

	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 320, Height: 160, ScaleFactor: 1},
	})
	source := gfxelement.Box("Source")
	target := gfxelement.Box("Target")
	source.SetID("source")
	target.SetID("target")
	source.SetDraggable(true)

	env.Window.Body().AppendChild(gfxelement.Box(source, target))
	env.Flush()

	win, ok := gfxruntime.FromDocument(env.Window.Document())
	if !ok {
		t.Fatal("no GFX runtime for the document")
	}

	send := func(action mouse.Action) func(geom.Point) {
		return func(at geom.Point) {
			win.SendMouse(at.X, at.Y, mouse.ButtonLeft, action)
			env.Flush()
		}
	}

	return &dndPort{
		doc:    env.Window.Document(),
		source: source,
		target: target,
		down:   send(mouse.ActionDown),
		move:   send(mouse.ActionMove),
		up:     send(mouse.ActionUp),
		escape: func() {
			win.SendKey(key.Key{Code: key.KeyEscape})
			env.Flush()
		},
		view: win.RenderView,
	}
}

// inside returns a point inside el's border box.
func (p *dndPort) inside(t *testing.T, el dom.Element, dx float32) geom.Point {
	t.Helper()

	rect, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("no geometry for %s", el.ID())
	}

	return geom.Point{X: rect.Origin.X + dx, Y: rect.Origin.Y}
}

// record listens for every drag event and the source's click.
func (p *dndPort) record() *dndLog {
	log := &dndLog{}

	for _, typ := range []event.EventType{
		event.EventDragStart, event.EventDrag, event.EventDragEnter,
		event.EventDragOver, event.EventDragLeave, event.EventDrop,
		event.EventDragEnd,
	} {
		p.doc.AddEventListener(typ, func(ev event.Event) {
			log.observe(ev)
		})
	}

	p.source.AddEventListener(event.EventClick, func(event.Event) { log.clicks++ })

	return log
}

// observe logs one drag event and applies the listener behavior of a
// drop zone that accepts the source's text.
func (l *dndLog) observe(ev event.Event) {
	drag, ok := ev.(*event.DragEvent)
	if !ok {
		return
	}

	id := ""
	if el, isElement := drag.Target().(dom.Element); isElement {
		id = el.ID()
	}

	l.events = append(l.events, string(drag.Type())+":"+id)

	switch drag.Type() {
	case event.EventDragStart:
		drag.DataTransfer().SetData("text/plain", "payload")
		drag.DataTransfer().SetEffectAllowed(datatransfer.EffectAllowedCopy)
	case event.EventDragOver:
		if id == "target" {
			drag.PreventDefault()
		}
	case event.EventDrop:
		l.dropData = drag.DataTransfer().GetData("text/plain")
		drag.PreventDefault()
	case event.EventDragEnd:
		l.dropEffect = drag.DataTransfer().DropEffect()
	}
}

func TestDragAndDropAcrossPorts(t *testing.T) {
	for _, port := range []string{"term", "gfx"} {
		t.Run(port, func(t *testing.T) {
			p := newDndPort(t, port)
			log := p.record()

			start := p.inside(t, p.source, 0)
			over := p.inside(t, p.target, 0)
			over2 := p.inside(t, p.target, 1)

			p.down(start)
			p.move(over)
			p.move(over2)
			p.up(over2)

			want := []string{
				"dragstart:source",
				"drag:source", "dragenter:target", "dragover:target",
				"drag:source", "dragover:target",
				"drop:target",
				"dragend:source",
			}
			if !slices.Equal(log.events, want) {
				t.Fatalf("events = %v, want %v", log.events, want)
			}
			if log.dropData != "payload" {
				t.Errorf("GetData in drop = %q, want payload", log.dropData)
			}
			if log.dropEffect != datatransfer.DropEffectCopy {
				t.Errorf("dragend dropEffect = %q, want copy", log.dropEffect)
			}
			if log.clicks != 0 {
				t.Errorf("clicks = %d, want none after a drag", log.clicks)
			}
			if p.doc.Selection().RangeCount() != 0 {
				t.Error("dragging a draggable element must not select text")
			}
		})
	}
}

func TestDragAndDropEscapeCancelsAcrossPorts(t *testing.T) {
	for _, port := range []string{"term", "gfx"} {
		t.Run(port, func(t *testing.T) {
			p := newDndPort(t, port)
			log := p.record()

			start := p.inside(t, p.source, 0)
			over := p.inside(t, p.target, 0)

			p.down(start)
			p.move(over)
			p.escape()
			p.up(over)

			want := []string{
				"dragstart:source",
				"drag:source", "dragenter:target", "dragover:target",
				"dragleave:target",
				"dragend:source",
			}
			if !slices.Equal(log.events, want) {
				t.Fatalf("events = %v, want %v", log.events, want)
			}
			if log.dropEffect != datatransfer.DropEffectNone {
				t.Errorf("dragend dropEffect = %q, want none", log.dropEffect)
			}
			if log.clicks != 0 {
				t.Errorf("clicks = %d, want none after a canceled drag", log.clicks)
			}
		})
	}
}

func TestPressWithoutMovementStillClicksDraggable(t *testing.T) {
	for _, port := range []string{"term", "gfx"} {
		t.Run(port, func(t *testing.T) {
			p := newDndPort(t, port)
			log := p.record()

			start := p.inside(t, p.source, 0)
			p.down(start)
			p.up(start)

			if len(log.events) != 0 {
				t.Errorf("drag events = %v, want none", log.events)
			}
			if log.clicks != 1 {
				t.Errorf("clicks = %d, want 1", log.clicks)
			}
		})
	}
}

// hasGhost reports whether the port's render view shows a drag ghost.
func (p *dndPort) hasGhost() bool {
	_, _, _, ok := p.view().DragGhost()

	return ok
}

func TestDragGhostLifecycleAcrossPorts(t *testing.T) {
	ends := map[string]func(p *dndPort, over geom.Point){
		"drop":   func(p *dndPort, over geom.Point) { p.up(over) },
		"escape": func(p *dndPort, _ geom.Point) { p.escape() },
	}

	for _, port := range []string{"term", "gfx"} {
		for name, end := range ends {
			t.Run(port+"/"+name, func(t *testing.T) {
				p := newDndPort(t, port)
				p.doc.AddEventListener(event.EventDragOver, func(ev event.Event) {
					ev.PreventDefault()
				})

				runGhostLifecycle(t, p, end)
			})
		}
	}
}

// runGhostLifecycle drags the source over the target, checks the ghost while
// the drag runs and calls end to finish it.
func runGhostLifecycle(t *testing.T, p *dndPort, end func(*dndPort, geom.Point)) {
	t.Helper()

	bodyChildren := len(slices.Collect(p.doc.Body().Children()))
	log := p.record()
	start := p.inside(t, p.source, 0)
	over := p.inside(t, p.target, 0)

	p.down(start)

	if p.hasGhost() {
		t.Fatal("ghost shown before the drag started")
	}

	p.move(over)

	if !p.hasGhost() {
		t.Fatal("no ghost while the drag runs")
	}

	ro, _, opacity, _ := p.view().DragGhost()
	if ro.Fragment() == nil || opacity != 0.65 {
		t.Errorf("ghost fragment = %v, opacity = %v", ro.Fragment(), opacity)
	}

	if got := len(slices.Collect(p.doc.Body().Children())); got != bodyChildren {
		t.Errorf("body children = %d, want %d: DOM touched", got, bodyChildren)
	}

	if len(p.view().Overlays()) != 0 {
		t.Error("the ghost joined the overlay list")
	}

	if !slices.Contains(log.events, "dragover:target") {
		t.Errorf("events = %v: the ghost blocked dragover hit testing", log.events)
	}

	end(p, over)

	if p.hasGhost() {
		t.Error("ghost survived the end of the drag")
	}
}
