package runtime

import (
	"testing"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

// a11yCapture is an AccessibilityTarget that records what it receives.
type a11yCapture struct {
	trees         []a11y.Tree
	announcements []a11y.Announcement
}

var _ AccessibilityTarget = (*a11yCapture)(nil)

func (c *a11yCapture) UpdateAccessibility(tree a11y.Tree) { c.trees = append(c.trees, tree) }

func (c *a11yCapture) AnnounceAccessibility(msg a11y.Announcement) {
	c.announcements = append(c.announcements, msg)
}

// newA11yWindow returns a mounted window with one labelled button.
func newA11yWindow(t *testing.T, caps backend.Caps) (*Window, *a11yCapture, *element.BoxElement) {
	t.Helper()

	e := New(Options{Width: 200, Height: 100, ScaleFactor: 1})
	e.Bind(new(gputest.Recorder))
	t.Cleanup(e.Close)

	button := element.Box().Style(style.S().Width(style.Px(80)).Height(style.Px(20)))
	button.SetAttribute("role", "button")
	button.SetAttribute("aria-label", "Save")
	button.SetTabIndex(0)

	e.Mount(element.Box(button))
	e.SetCaps(caps)

	target := new(a11yCapture)
	BindAccessibility(e, target)

	return e, target, button
}

func TestBindAccessibilityPublishesChangedTrees(t *testing.T) {
	e, target, button := newA11yWindow(t, backend.CapAccessibility)

	e.Flush()

	if len(target.trees) != 1 {
		t.Fatalf("trees after first frame = %d, want 1", len(target.trees))
	}

	var found bool

	for _, node := range target.trees[0].Nodes {
		found = found || node.Role == "button" && node.Name == "Save"
	}

	if !found {
		t.Errorf("first tree has no Save button: %+v", target.trees[0].Nodes)
	}

	e.Flush()

	if len(target.trees) != 1 {
		t.Errorf("unchanged frame published a tree: %d trees", len(target.trees))
	}

	button.SetAttribute("aria-label", "Store")
	e.Flush()

	if len(target.trees) != 2 || target.trees[1].Version <= target.trees[0].Version {
		t.Errorf("changed frame trees = %d, want a second newer tree", len(target.trees))
	}
}

func TestBindAccessibilityDoesNothingWithoutCapability(t *testing.T) {
	e, target, _ := newA11yWindow(t, 0)

	e.Flush()
	e.AriaNotify("hello", dom.AriaNotifyOptions{})

	if len(target.trees) != 0 || len(target.announcements) != 0 {
		t.Errorf("target got %d trees and %d announcements, want none",
			len(target.trees), len(target.announcements))
	}
}

func TestBindAccessibilityGainedCapabilityPublishesTree(t *testing.T) {
	e, target, _ := newA11yWindow(t, backend.CapAccessibility)

	e.Flush()

	DispatchWindow(e, &backend.RawCapsChangeEvent{Caps: 0})
	e.Flush()
	DispatchWindow(e, &backend.RawCapsChangeEvent{Caps: backend.CapAccessibility})
	e.Flush()

	if len(target.trees) != 2 {
		t.Errorf("trees = %d, want the first plus one republished after the capability returned",
			len(target.trees))
	}
}

func TestBindAccessibilityForwardsAnnouncements(t *testing.T) {
	e, target, _ := newA11yWindow(t, backend.CapAccessibility)

	e.AriaNotify("polite", dom.AriaNotifyOptions{})
	e.AriaNotify("urgent", dom.AriaNotifyOptions{Priority: dom.AriaNotifyHigh})

	want := []a11y.Announcement{
		{Text: "polite"},
		{Text: "urgent", HighPriority: true},
	}

	if len(target.announcements) != len(want) ||
		target.announcements[0] != want[0] || target.announcements[1] != want[1] {
		t.Errorf("announcements = %+v, want %+v", target.announcements, want)
	}
}

func TestDispatchWindowRoutesAccessibilityActions(t *testing.T) {
	e, target, button := newA11yWindow(t, backend.CapAccessibility)

	var clicks int

	button.AddEventListener(event.EventClick, func(dom.Event) { clicks++ })
	e.Flush()

	id := buttonNodeID(t, target.trees[0])
	req := a11y.ActionRequest{NodeID: id, Action: a11y.ActionKindPress}

	update := DispatchWindow(e, &backend.RawAccessibilityActionEvent{Request: req})

	if update != (WindowUpdate{}) {
		t.Errorf("update = %+v, want none", update)
	}

	if clicks != 1 {
		t.Errorf("clicks = %d, want 1", clicks)
	}

	if !e.FrameRequested() {
		t.Error("the action did not request a frame")
	}
}

// buttonNodeID returns the ID of the button node in tree.
func buttonNodeID(t *testing.T, tree a11y.Tree) a11y.NodeID {
	t.Helper()

	for _, node := range tree.Nodes {
		if node.Role == "button" {
			return node.ID
		}
	}

	t.Fatal("tree has no button")

	return 0
}
