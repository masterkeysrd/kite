package integration_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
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

	if len(p.view().TopLayer()) != 0 {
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

// outboundLog collects what a draggable card saw during an outbound drag.
// Listeners run on the window loop and the test reads on its own goroutine.
type outboundLog struct {
	mu     sync.Mutex
	events []string
	effect datatransfer.DropEffect
}

func (l *outboundLog) observe(ev event.Event) {
	drag, ok := ev.(*event.DragEvent)
	if !ok {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.events = append(l.events, string(drag.Type()))

	switch drag.Type() {
	case event.EventDragStart:
		drag.DataTransfer().SetData("text/plain", "payload")
		drag.DataTransfer().SetEffectAllowed(datatransfer.EffectAllowedCopy)
	case event.EventDragEnd:
		l.effect = drag.DataTransfer().DropEffect()
	}
}

func (l *outboundLog) snapshot() ([]string, datatransfer.DropEffect) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return slices.Clone(l.events), l.effect
}

// outboundApp runs an app with one 300x200 window holding a draggable card
// and returns the window, its simulated OS window, the driver and the card's
// center.
func outboundApp(
	t *testing.T,
	log *outboundLog,
) (*gfx.WindowHandle, *headless.Window, *gfxtest.Driver, geom.Point) {
	t.Helper()

	return outboundAppWith(t, log, nil)
}

// outboundAppWith is outboundApp with a hook that configures the simulated
// desktop before the app starts.
func outboundAppWith(
	t *testing.T,
	log *outboundLog,
	configure func(*gfxtest.Driver),
) (*gfx.WindowHandle, *headless.Window, *gfxtest.Driver, geom.Point) {
	t.Helper()

	fp := gfxtest.NewDriver()
	if configure != nil {
		configure(fp)
	}

	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := app.CreateWindow(gfx.WindowConfig{Width: 300, Height: 200})

	app.OnStart(func(ctx context.Context) error {
		_, err := win.Open().Await(ctx)

		return err
	})

	finished := make(chan error, 1)
	go func() { finished <- app.Run(context.Background()) }()

	t.Cleanup(func() {
		app.Quit()

		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("Run did not return after Quit")
		}
	})

	var native *headless.Window

	select {
	case native = <-fp.Opened():
	case <-time.After(5 * time.Second):
		t.Fatal("the window did not open")
	}

	center := make(chan geom.Point, 1)

	win.Post(func() {
		card := gfxelement.Box("Card")
		card.SetDraggable(true)

		for _, typ := range []event.EventType{
			event.EventDragStart, event.EventDrag, event.EventDragEnter,
			event.EventDragOver, event.EventDragLeave, event.EventDrop,
			event.EventDragEnd,
		} {
			card.AddEventListener(typ, log.observe)
		}

		win.Body().AppendChild(card)

		rect, _ := card.GetBoundingClientRect()
		center <- geom.Point{
			X: rect.Origin.X + rect.Size.Width/2,
			Y: rect.Origin.Y + rect.Size.Height/2,
		}
	})

	fp.WaitForIdle()

	return win, native, fp, <-center
}

// pointer injects a primary-button mouse sample into the simulated window.
func pointer(w *headless.Window, at geom.Point, action mouse.Action) {
	w.Inject(&backend.RawMouseEvent{
		X: at.X, Y: at.Y, Button: mouse.ButtonLeft, Action: action,
	})
}

// outboundGhost reports whether the window currently paints a drag ghost.
func outboundGhost(t *testing.T, win *gfx.WindowHandle, fp *gfxtest.Driver) bool {
	t.Helper()

	shown := make(chan bool, 1)

	win.Post(func() {
		eng, ok := gfxruntime.FromDocument(win.Body().OwnerDocument())
		if !ok {
			t.Error("no GFX runtime for the document")
			shown <- false

			return
		}

		_, _, _, ghost := eng.RenderView().DragGhost()
		shown <- ghost
	})

	fp.WaitForIdle()

	return <-shown
}

func TestOutboundDragHandsOffToOSAndFiresDragEnd(t *testing.T) {
	log := &outboundLog{}
	win, native, fp, center := outboundApp(t, log)

	pointer(native, center, mouse.ActionDown)
	pointer(native, geom.Point{X: center.X + 10, Y: center.Y}, mouse.ActionMove)
	fp.WaitForIdle()

	if _, ok := fp.PendingOutboundDrag(); ok {
		t.Fatal("the drag left for the OS while the pointer was still in the window")
	}

	if !outboundGhost(t, win, fp) {
		t.Fatal("no ghost while the drag runs inside the window")
	}

	pointer(native, geom.Point{X: 400, Y: center.Y}, mouse.ActionMove)
	fp.WaitForIdle()

	req, ok := fp.PendingOutboundDrag()
	if !ok {
		t.Fatal("the drag did not reach the OS after leaving the window")
	}

	if len(req.Items) != 1 || req.Items[0].Type != "text/plain" || req.Items[0].Data != "payload" {
		t.Errorf("OS drag items = %+v, want the card's text/plain payload", req.Items)
	}

	if req.Allowed != backend.DragEffectCopy {
		t.Errorf("OS drag allows %d, want copy only", req.Allowed)
	}

	if outboundGhost(t, win, fp) {
		t.Error("the in-app ghost stayed while the OS floats the drag")
	}

	events, _ := log.snapshot()
	if slices.Contains(events, string(event.EventDragEnd)) {
		t.Fatalf("dragend fired before the OS finished: %v", events)
	}

	if !fp.CompleteOutboundDrag(backend.DragEffectCopy) {
		t.Fatal("no pending OS drag to complete")
	}

	fp.WaitForIdle()

	events, effect := log.snapshot()
	if len(events) == 0 || events[len(events)-1] != string(event.EventDragEnd) {
		t.Fatalf("events = %v, want dragend last", events)
	}

	if effect != datatransfer.DropEffectCopy {
		t.Errorf("dragend dropEffect = %q, want copy", effect)
	}

	if outboundGhost(t, win, fp) {
		t.Error("ghost survived the end of the OS drag")
	}

	if _, ok := fp.PendingOutboundDrag(); ok {
		t.Error("the finished drag is still pending in the OS")
	}
}

func TestOutboundDragCanceledByOSReportsNone(t *testing.T) {
	log := &outboundLog{}
	_, native, fp, center := outboundApp(t, log)

	pointer(native, center, mouse.ActionDown)
	pointer(native, geom.Point{X: center.X + 10, Y: center.Y}, mouse.ActionMove)
	pointer(native, geom.Point{X: 400, Y: center.Y}, mouse.ActionMove)
	fp.WaitForIdle()

	if !fp.CompleteOutboundDrag(backend.DragEffectNone) {
		t.Fatal("no pending OS drag to cancel")
	}

	fp.WaitForIdle()

	if _, effect := log.snapshot(); effect != datatransfer.DropEffectNone {
		t.Errorf("dragend dropEffect = %q, want none", effect)
	}
}

func TestOutboundDragStaysInAppWithoutOSSupport(t *testing.T) {
	log := &outboundLog{}
	hide := func(fp *gfxtest.Driver) { fp.NoOutboundDrag() }
	win, native, fp, center := outboundAppWith(t, log, hide)

	pointer(native, center, mouse.ActionDown)
	pointer(native, geom.Point{X: center.X + 10, Y: center.Y}, mouse.ActionMove)
	pointer(native, geom.Point{X: 400, Y: center.Y}, mouse.ActionMove)
	fp.WaitForIdle()

	if _, ok := fp.PendingOutboundDrag(); ok {
		t.Error("a window without CapOutboundDrag handed the drag to the OS")
	}

	if !outboundGhost(t, win, fp) {
		t.Error("the drag lost its in-app ghost on a backend without outbound drags")
	}
}
