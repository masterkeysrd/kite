package term_test

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/ui"

	"github.com/masterkeysrd/kite/term/style"
)

func TestReconciler_ComponentStyleUpdate(t *testing.T) {
	doc := dom.NewDocument()
	container := element.NewBox(doc)

	var setStyleFn func(style.Style)

	StyleComp := kitex.FC("StyleComp", func(props kitex.NoProps) kitex.Node {
		getStyle, setStyle := kitex.UseState(style.S())
		setStyleFn = setStyle
		return ui.Span(ui.SpanProps{ID: "target", Style: getStyle()})
	})

	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(StyleComp())

	spanReal := container.FirstChild().(element.Element)
	if spanReal.ID() != "target" {
		t.Fatalf("expected span with ID 'target'")
	}

	red := color.RGBA{R: 255, G: 0, B: 0, A: 255}
	setStyleFn(style.S().Foreground(red))

	// Verify that the style on the DOM element was updated!
	var baseComputed style.Computed
	applied := spanReal.RawStyle().Apply(baseComputed)
	if applied.Foreground != red {
		t.Errorf("expected Foreground to be updated to red, got %v", applied.Foreground)
	}
}

func TestReconciler_ComponentEventListenerUpdate(t *testing.T) {
	doc := dom.NewDocument()
	container := element.NewBox(doc)

	var setValFn func(int)
	var calledWithVal int

	ClickComp := kitex.FC("ClickComp", func(props kitex.NoProps) kitex.Node {
		getVal, setVal := kitex.UseState(10)
		setValFn = setVal
		return ui.Button(ui.ButtonProps{
			OnClick: func(e *event.MouseEvent) {
				calledWithVal = getVal()
			},
		})
	})

	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(ClickComp())

	btnReal := container.FirstChild().(*element.ButtonElement)

	// Trigger click on btnReal
	btnReal.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 10 {
		t.Errorf("expected calledWithVal to be 10, got %d", calledWithVal)
	}

	setValFn(20)

	// Trigger click on btnReal again
	btnReal.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 20 {
		t.Errorf("expected calledWithVal to be updated to 20, got %d (closure was not updated)", calledWithVal)
	}
}

func TestReconciler_ComponentNestedEventListenerUpdate(t *testing.T) {
	doc := dom.NewDocument()
	container := element.NewBox(doc)

	var setValFn func(int)
	var calledWithVal int

	InnerComp := kitex.FC("InnerComp", func(props struct{ OnClick func(*event.MouseEvent) }) kitex.Node {
		return ui.Button(ui.ButtonProps{
			OnClick: props.OnClick,
		})
	})

	ClickComp := kitex.FC("ClickComp", func(props kitex.NoProps) kitex.Node {
		getVal, setVal := kitex.UseState(10)
		setValFn = setVal
		return kitex.Fragment(
			InnerComp.Props(struct{ OnClick func(*event.MouseEvent) }{
				OnClick: func(e *event.MouseEvent) {
					calledWithVal = getVal()
				},
			}),
		)
	})

	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(ClickComp())

	btnReal := container.FirstChild().(*element.ButtonElement)

	// Trigger click on btnReal
	btnReal.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 10 {
		t.Errorf("expected calledWithVal to be 10, got %d", calledWithVal)
	}

	setValFn(20)

	// Trigger click on btnReal again
	btnReal.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 20 {
		t.Errorf("expected calledWithVal to be updated to 20, got %d (closure was not updated)", calledWithVal)
	}
}

func TestReconciler_ComponentStaleClosureValue(t *testing.T) {
	doc := dom.NewDocument()
	container := element.NewBox(doc)

	var setValFn func(int)
	var calledWithVal int

	ClickComp := kitex.FC("ClickComp", func(props kitex.NoProps) kitex.Node {
		getVal, setVal := kitex.UseState(10)
		setValFn = setVal
		val := getVal() // calls getter during render
		return ui.Button(ui.ButtonProps{
			OnClick: func(e *event.MouseEvent) {
				calledWithVal = val // captures the value, not the getter!
			},
		})
	})

	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(ClickComp())

	btnReal := container.FirstChild().(*element.ButtonElement)

	// Trigger click on btnReal
	btnReal.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 10 {
		t.Errorf("expected calledWithVal to be 10, got %d", calledWithVal)
	}

	setValFn(20)

	// Trigger click on btnReal again
	btnReal.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0))
	if calledWithVal != 20 {
		t.Errorf("expected calledWithVal to be updated to 20, got %d (closure was not updated)", calledWithVal)
	}

	ui.ClearAllSubscriptions(btnReal)
}

func matchingComponents(name string) []*kitex.VDOMSnapshot {
	var out []*kitex.VDOMSnapshot
	for _, root := range kitex.BuildDevToolsSnapshot(nil) {
		if root.Name == name {
			out = append(out, root)
		}
	}
	return out
}

func hasComponent(name string) bool { return len(matchingComponents(name)) > 0 }

func TestReconciler_AutoUnmountOnEngineStop(t *testing.T) {
	b := headless.New(80, 24)
	eng := term.New(b)
	doc := eng.Document()

	container := element.NewBox(doc)
	container.SetID("test-container")
	doc.AppendChild(container)

	cleanedUp := false
	comp := kitex.FC("LifecycleComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseLayoutEffectCleanup(func() func() {
			return func() {
				cleanedUp = true
			}
		})
		return ui.Box(ui.BoxProps{}, kitex.Text("running"))
	})

	root := ui.CreateRoot(container)
	eng.AddEventListener(event.EventStop, func(event.Event) { root.Unmount() })
	root.Render(comp())
	eng.Frame()

	if container.FirstChild() == nil {
		t.Fatal("expected component to be mounted")
	}

	// Verify it is registered in the DevTools snapshot
	if !hasComponent("LifecycleComp") {
		t.Fatal("expected container to be in the DevTools snapshot")
	}

	// Stop engine -> must trigger auto-unmount of Kitex tree
	eng.Stop()

	if !cleanedUp {
		t.Errorf("expected effect cleanup to run on engine stop")
	}
	if hasComponent("LifecycleComp") {
		t.Errorf("expected container to be removed from the DevTools snapshot on engine stop")
	}
	if container.FirstChild() != nil {
		t.Errorf("expected DOM nodes to be unmounted from container on engine stop")
	}
}

func TestReconciler_AutoUnmount_AsyncEffectCleanup(t *testing.T) {
	b := headless.New(80, 24)
	eng := term.New(b)
	doc := eng.Document()

	container := element.NewBox(doc)
	doc.AppendChild(container)

	cleanedUp := false
	comp := kitex.FC("AsyncComp", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() {
				cleanedUp = true
			}
		})
		return ui.Box(ui.BoxProps{}, kitex.Text("async"))
	})

	root := ui.CreateRoot(container)
	eng.AddEventListener(event.EventStop, func(event.Event) { root.Unmount() })
	root.Render(comp())
	eng.Frame()
	eng.Frame() // Flushes macrotasks, running effect setup

	eng.Stop()

	if !cleanedUp {
		t.Errorf("expected async effect cleanup to run on engine stop")
	}
}

func TestUnmount_Helper(t *testing.T) {
	doc := dom.NewDocument()
	container := element.NewBox(doc)

	root := ui.CreateRoot(container)
	defer root.Unmount()
	root.Render(ui.Box(ui.BoxProps{}, kitex.Text("content")))
	if container.FirstChild() == nil {
		t.Fatal("expected mounted child")
	}

	root.Unmount()
	if container.FirstChild() != nil {
		t.Errorf("expected container to be empty after Unmount")
	}
}

func TestReconciler_CustomElementSetStyleAndSetHidden(t *testing.T) {
	doc := dom.NewDocument()
	container := element.NewBox(doc)
	container.SetID("container")
	doc.AppendChild(container)
	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(ui.Box(ui.BoxProps{
		ID:     "b",
		Style:  style.S().Padding(2),
		Hidden: true,
	}))

	el := doc.GetElementByID("b").(element.Element)
	if !el.IsHidden() || el.RawStyle().PaddingOpt().Value() != style.Edges(2) {
		t.Fatalf("unexpected initial style/hidden: hidden=%v padding=%v", el.IsHidden(), el.RawStyle().PaddingOpt())
	}

	root.Render(ui.Box(ui.BoxProps{
		ID:     "b",
		Style:  style.S().Padding(4),
		Hidden: false,
	}))

	if el.IsHidden() || el.RawStyle().PaddingOpt().Value() != style.Edges(4) {
		t.Fatalf("unexpected updated style/hidden: hidden=%v padding=%v", el.IsHidden(), el.RawStyle().PaddingOpt())
	}
}
