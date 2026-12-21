package headless_test

import (
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
)

// recordInbox keeps every event a window posts.
type recordInbox struct {
	mu     sync.Mutex
	posted []backend.RawEvent
}

var _ backend.Inbox = (*recordInbox)(nil)

func (r *recordInbox) Post(raw backend.RawEvent) {
	r.mu.Lock()
	r.posted = append(r.posted, raw)
	r.mu.Unlock()
}

func (r *recordInbox) actions() []*backend.RawAccessibilityActionEvent {
	r.mu.Lock()
	defer r.mu.Unlock()

	var out []*backend.RawAccessibilityActionEvent

	for _, raw := range r.posted {
		if ev, ok := raw.(*backend.RawAccessibilityActionEvent); ok {
			out = append(out, ev)
		}
	}

	return out
}

// accessRig is a started backend with one window.
type accessRig struct {
	backend *headless.Backend
	driver  headless.Driver
	window  backend.Window
	inbox   *recordInbox
}

func newAccessRig(t *testing.T, hide bool) *accessRig {
	t.Helper()

	driver := headless.NewDriver(headless.DriverConfig{})
	if hide {
		driver.NoAccessibility()
	}

	b := headless.New(headless.Config{Driver: driver})
	if err := b.Start(backend.StartOptions{}); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = b.Close() })

	inbox := &recordInbox{}

	win, err := b.CreateWindow(backend.WindowOptions{Width: 100, Height: 80}, inbox)
	if err != nil {
		t.Fatal(err)
	}

	return &accessRig{backend: b, driver: driver, window: win, inbox: inbox}
}

func (r *accessRig) poll() {
	r.backend.PollEvents(time.Now(), nil)
}

func sampleAccessTree() a11y.Tree {
	return a11y.Tree{
		Version: 1,
		Root:    1,
		Nodes: []a11y.Node{
			{ID: 1, Role: "generic", Children: []a11y.NodeID{2}},
			{ID: 2, ParentID: 1, Role: "button", Name: "Save"},
		},
	}
}

func TestAccessibilityCapability(t *testing.T) {
	tests := []struct {
		name string
		hide bool
		want bool
	}{
		{name: "advertised by default", hide: false, want: true},
		{name: "hidden by NoAccessibility", hide: true, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rig := newAccessRig(t, tc.hide)

			if got := rig.window.Capabilities().Has(backend.CapAccessibility); got != tc.want {
				t.Errorf("CapAccessibility = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestUpdateAccessibilityStoresClone(t *testing.T) {
	rig := newAccessRig(t, false)
	tree := sampleAccessTree()

	rig.window.UpdateAccessibility(tree)
	tree.Nodes[1].Name = "Mutated"
	tree.Nodes[0].Children[0] = 9

	if got := rig.driver.AccessibilityTree(); len(got.Nodes) != 0 {
		t.Fatalf("tree recorded before poll: %+v", got)
	}

	rig.poll()

	got := rig.driver.AccessibilityTree()
	if !got.Equal(sampleAccessTree()) {
		t.Errorf("tree = %+v, want the published snapshot", got)
	}

	got.Nodes[1].Name = "Reader mutation"

	if again := rig.driver.AccessibilityTree(); again.Nodes[1].Name != "Save" {
		t.Error("AccessibilityTree shares memory with the driver")
	}
}

func TestAnnounceAccessibilityKeepsOrder(t *testing.T) {
	rig := newAccessRig(t, false)

	rig.window.AnnounceAccessibility(a11y.Announcement{Text: "one"})
	rig.window.AnnounceAccessibility(a11y.Announcement{Text: "two", HighPriority: true})
	rig.poll()

	want := []a11y.Announcement{{Text: "one"}, {Text: "two", HighPriority: true}}
	got := rig.driver.Announcements()

	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("Announcements = %+v, want %+v", got, want)
	}
}

func TestNoAccessibilityIgnoresPublications(t *testing.T) {
	rig := newAccessRig(t, true)

	rig.window.UpdateAccessibility(sampleAccessTree())
	rig.window.AnnounceAccessibility(a11y.Announcement{Text: "ignored"})
	rig.poll()

	if got := rig.driver.AccessibilityTree(); len(got.Nodes) != 0 {
		t.Errorf("tree = %+v, want empty", got)
	}

	if got := rig.driver.Announcements(); len(got) != 0 {
		t.Errorf("announcements = %+v, want none", got)
	}
}

func TestSendAccessibilityActionPostsEvent(t *testing.T) {
	rig := newAccessRig(t, false)
	req := a11y.ActionRequest{NodeID: 2, Action: a11y.ActionKindSetValue, Value: "hello"}

	rig.driver.SendAccessibilityAction(req)

	got := rig.inbox.actions()
	if len(got) != 1 || got[0].Request != req {
		t.Errorf("posted actions = %+v, want one %+v", got, req)
	}
}
