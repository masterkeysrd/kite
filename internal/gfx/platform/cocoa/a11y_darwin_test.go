//go:build darwin

package cocoa

import (
	"runtime"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

const (
	axTestViewHeight = 300
	axTestRoot       = a11y.NodeID(1)
	axTestButton     = a11y.NodeID(2)
	axTestSlider     = a11y.NodeID(3)
)

func axTestTree(focused a11y.NodeID) a11y.Tree {
	return a11y.Tree{
		Version: 1,
		Root:    axTestRoot,
		Focused: focused,
		Nodes: []a11y.Node{
			{
				ID:       axTestRoot,
				Role:     "group",
				Children: []a11y.NodeID{axTestButton, axTestSlider},
			},
			{
				ID:          axTestButton,
				ParentID:    axTestRoot,
				Role:        "button",
				Name:        "Save",
				Description: "Saves the file",
				States:      a11y.StateExpanded | a11y.StateSelected,
				Bounds: geom.Rect{
					Origin: geom.Point{X: 10, Y: 20},
					Size:   geom.Size{Width: 100, Height: 30},
				},
			},
			{
				ID:          axTestSlider,
				ParentID:    axTestRoot,
				Role:        "slider",
				States:      a11y.StateDisabled,
				HasValueNow: true,
				HasValueMin: true,
				HasValueMax: true,
				ValueNow:    4,
				ValueMin:    0,
				ValueMax:    10,
			},
		},
	}
}

func newAXTestWindow(t *testing.T) (*Window, *testInbox) {
	t.Helper()

	if err := initialize(); err != nil {
		t.Fatal(err)
	}

	frame := foundation.Rect{Size: foundation.Size{Width: 400, Height: axTestViewHeight}}
	view := appkit.NewView(viewClass, frame)
	inbox := &testInbox{}
	w := &Window{view: view, in: inbox}
	windows[view.ID()] = w

	t.Cleanup(func() {
		w.releaseAccessibility()
		delete(windows, view.ID())
		view.Release()
	})

	return w, inbox
}

func goString(id objc.ID) string { return foundation.StringFromID(id).GoString() }

func TestKiteAXElementClassRegistration(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := initialize(); err != nil {
		t.Fatal(err)
	}

	defer foundation.NewAutoreleasePool().Drain()

	class, err := axElementClass()
	if err != nil || class == 0 {
		t.Fatalf("axElementClass() = %v, %v", class, err)
	}

	again, _ := axElementClass()
	if again != class {
		t.Errorf("second registration = %v, want %v", again, class)
	}

	object := foundation.Send0(foundation.Send0(objc.ID(class), selAlloc), selInit)
	if object == 0 {
		t.Fatal("cannot instantiate KiteAXElement")
	}

	defer foundation.Release(object)

	if !foundation.SendBool(object, selIsAccessibilityElement) {
		t.Error("isAccessibilityElement = NO, want YES")
	}

	if got := foundation.Send0(object, selAccessibilityRole); got != 0 {
		t.Errorf("unbound element role = %v, want nil", got)
	}
}

func TestKiteAXElementProperties(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	defer foundation.NewAutoreleasePool().Drain()

	w, inbox := newAXTestWindow(t)
	w.UpdateAccessibility(axTestTree(axTestButton))

	button := w.ax.objects[axTestButton]
	slider := w.ax.objects[axTestSlider]
	root := w.ax.objects[axTestRoot]

	if button == 0 || slider == 0 || root == 0 {
		t.Fatalf("objects = %v, want one per node", w.ax.objects)
	}

	if got := goString(foundation.Send0(button, selAccessibilityRole)); got != "AXButton" {
		t.Errorf("role = %q, want AXButton", got)
	}

	if got := goString(foundation.Send0(button, selAccessibilityLabel)); got != "Save" {
		t.Errorf("label = %q, want Save", got)
	}

	if got := goString(foundation.Send0(button, selAccessibilityHelp)); got != "Saves the file" {
		t.Errorf("help = %q", got)
	}

	if got := foundation.Send0(button, selAccessibilitySubrole); got != 0 {
		t.Errorf("subrole = %v, want nil", got)
	}

	if !foundation.SendBool(button, selIsAccessibilityEnabled) ||
		!foundation.SendBool(button, selIsAccessibilityFocused) ||
		!foundation.SendBool(button, selIsAccessibilitySelected) ||
		!foundation.SendBool(button, selIsAccessibilityExpanded) {
		t.Error("button should be enabled, focused, selected and expanded")
	}

	if foundation.SendBool(slider, selIsAccessibilityEnabled) {
		t.Error("disabled slider reports enabled")
	}

	if got := foundation.Send0(slider, selAccessibilityValue); got == 0 {
		t.Error("slider value is nil")
	}

	if min := foundation.Send0(slider, selAccessibilityMinValue); min == 0 {
		t.Error("slider minimum is nil")
	}

	if max := foundation.Send0(slider, selAccessibilityMaxValue); max == 0 {
		t.Error("slider maximum is nil")
	}

	if got := foundation.Send0(button, selAccessibilityMinValue); got != 0 {
		t.Errorf("button minimum = %v, want nil", got)
	}

	if parent := foundation.Send0(button, selAccessibilityParent); parent != root {
		t.Errorf("button parent = %v, want root %v", parent, root)
	}

	if parent := foundation.Send0(root, selAccessibilityParent); parent != w.view.ID() {
		t.Errorf("root parent = %v, want view %v", parent, w.view.ID())
	}

	children := foundation.ArrayFromID(foundation.Send0(root, selAccessibilityChildren))
	if children.Count() != 2 || children.ObjectAt(0) != button {
		t.Errorf("root children count = %d, want [button slider]", children.Count())
	}

	var frameOf func(objc.ID, objc.SEL) foundation.Rect

	foundation.RegisterMsgSendStret(&frameOf)

	frame := frameOf(button, selAccessibilityFrame)
	want := foundation.Rect{
		Origin: foundation.Point{X: 10, Y: axTestViewHeight - 20 - 30},
		Size:   foundation.Size{Width: 100, Height: 30},
	}

	if frame != want {
		t.Errorf("frame = %+v, want %+v", frame, want)
	}

	if inbox.take() != nil {
		t.Error("reading properties posted events")
	}
}

func TestKiteAXElementActions(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	defer foundation.NewAutoreleasePool().Drain()

	w, inbox := newAXTestWindow(t)
	w.UpdateAccessibility(axTestTree(0))

	button := w.ax.objects[axTestButton]
	slider := w.ax.objects[axTestSlider]

	if !foundation.SendBool(button, selAccessibilityPerformPres) {
		t.Error("performPress = NO, want YES")
	}

	foundation.Send1(button, selSetAccessibilityFocused, foundation.BoolArg(true))
	foundation.Send1(button, selSetAccessibilityFocused, foundation.BoolArg(false))

	if foundation.SendBool(slider, selAccessibilityPerformPres) {
		t.Error("disabled slider accepted press")
	}

	events := inbox.take()
	wantActions := []a11y.ActionKind{a11y.ActionKindPress, a11y.ActionKindFocus}

	if len(events) != len(wantActions) {
		t.Fatalf("posted %d events, want %d", len(events), len(wantActions))
	}

	for i, raw := range events {
		event, ok := raw.(*backend.RawAccessibilityActionEvent)
		if !ok {
			t.Fatalf("event %d = %T, want *RawAccessibilityActionEvent", i, raw)
		}

		want := a11y.ActionRequest{NodeID: axTestButton, Action: wantActions[i]}
		if event.Request != want {
			t.Errorf("event %d request = %+v, want %+v", i, event.Request, want)
		}
	}
}

func TestKiteViewExposesAccessibilityTree(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	defer foundation.NewAutoreleasePool().Drain()

	w, _ := newAXTestWindow(t)
	view := w.view.ID()

	if got := foundation.Send0(view, selAccessibilityFocusedUI); got != 0 {
		t.Errorf("focused element before update = %v, want nil", got)
	}

	w.UpdateAccessibility(axTestTree(axTestSlider))

	children := foundation.ArrayFromID(foundation.Send0(view, selAccessibilityChildren))
	if children.Count() != 1 || children.ObjectAt(0) != w.ax.objects[axTestRoot] {
		t.Errorf("view children = %d, want just the root element", children.Count())
	}

	if got := foundation.Send0(view, selAccessibilityFocusedUI); got != w.ax.objects[axTestSlider] {
		t.Errorf("focused element = %v, want slider %v", got, w.ax.objects[axTestSlider])
	}
}

func TestUpdateAccessibilityReleasesRemovedNodes(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	defer foundation.NewAutoreleasePool().Drain()

	w, _ := newAXTestWindow(t)
	before := len(axRefs)

	w.UpdateAccessibility(axTestTree(axTestButton))

	if got := len(axRefs) - before; got != 3 {
		t.Fatalf("tracked %d elements, want 3", got)
	}

	button := w.ax.objects[axTestButton]
	tree := axTestTree(axTestRoot)
	tree.Nodes = tree.Nodes[:2]
	tree.Nodes[0].Children = []a11y.NodeID{axTestButton}

	w.UpdateAccessibility(tree)

	if got := len(axRefs) - before; got != 2 {
		t.Errorf("tracked %d elements after removal, want 2", got)
	}

	if w.ax.objects[axTestSlider] != 0 {
		t.Error("removed slider still has an object")
	}

	if w.ax.objects[axTestButton] != button {
		t.Error("surviving button was recreated")
	}

	w.releaseAccessibility()

	if got := len(axRefs); got != before {
		t.Errorf("tracked %d elements after release, want %d", got, before)
	}

	if len(w.ax.objects) != 0 {
		t.Errorf("window still holds %d objects", len(w.ax.objects))
	}
}

func TestAnnounceAccessibilityDoesNotPanic(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	defer foundation.NewAutoreleasePool().Drain()

	w, _ := newAXTestWindow(t)

	w.AnnounceAccessibility(a11y.Announcement{Text: "Saved"})
	w.AnnounceAccessibility(a11y.Announcement{Text: "Error!", HighPriority: true})
	w.AnnounceAccessibility(a11y.Announcement{})
}
