package osdrive

import (
	"errors"
	"image"
	"reflect"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/x/osdrive/internal/atspi"
	"github.com/masterkeysrd/kite/x/osdrive/internal/dbus"
)

func TestDialAccessibilityUnavailable(t *testing.T) {
	t.Setenv("AT_SPI_BUS_ADDRESS", "unix:path=/nonexistent/at-spi/bus")

	conn, err := dialAccessibility()
	if conn != nil || !errors.Is(err, ErrUnsupported) {
		t.Errorf("dialAccessibility = %v, %v; want ErrUnsupported", conn, err)
	}
}

func TestDialAccessibilityWithoutSessionBus(t *testing.T) {
	t.Setenv("AT_SPI_BUS_ADDRESS", "")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	t.Setenv("XDG_RUNTIME_DIR", "")

	if _, err := dialAccessibility(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("error %v, want ErrUnsupported", err)
	}
}

func testDesktop(t *testing.T) desktop {
	t.Helper()

	d, err := newDesktop([]monitor{{
		id:     1,
		pixels: image.Rect(0, 0, 1000, 800),
		scale:  1,
		main:   true,
	}})
	if err != nil {
		t.Fatal(err)
	}

	return d
}

// newFake connects a client to a scripted daemon.
func newFake(t *testing.T, handler func(dbus.Message) dbus.FakeReply) (*dbus.Conn, *dbus.FakeBus) {
	t.Helper()

	conn, bus, closeAll, err := dbus.NewFake(handler)
	if err != nil {
		t.Fatalf("NewFake: %v", err)
	}
	t.Cleanup(closeAll)

	return conn, bus
}

func TestAtspiBounds(t *testing.T) {
	d, err := newDesktop([]monitor{{
		id:     1,
		pixels: image.Rect(0, 0, 2000, 1000),
		scale:  2,
		main:   true,
	}})
	if err != nil {
		t.Fatal(err)
	}

	got := atspiBounds(d, image.Rect(100, 40, 500, 240))
	want := Rect{Origin: Point{X: 50, Y: 20}, Size: Size{Width: 200, Height: 100}}
	if got != want {
		t.Errorf("bounds %+v, want %+v", got, want)
	}
	if got := atspiBounds(d, image.Rectangle{}); got != (Rect{}) {
		t.Errorf("hidden extents mapped to %+v", got)
	}
}

func TestToNodeRedactsPasswordFields(t *testing.T) {
	d := testDesktop(t)
	node := toNode(d, atspi.Node{Role: "passwordtext", Secure: true, Enabled: true})

	if node.Subrole != uiaSecureSubrole || !secure(role(node.Role), node.Subrole) {
		t.Errorf("password node %+v is not redacted by the shared walker", node)
	}
	if got := toNode(d, atspi.Node{Role: "frame"}); got.Subrole != "" {
		t.Errorf("plain node subrole %q", got.Subrole)
	}
}

func editorWindow() Window {
	return Window{
		ID:    42,
		Owner: App{PID: atspi.TestPID},
		Title: "Editor",
		Bounds: Rect{
			Origin: Point{X: 100, Y: 50},
			Size:   Size{Width: 400, Height: 300},
		},
	}
}

func readFake(
	t *testing.T,
	f *atspi.FakeAtspi,
	live Window,
	opts ReadOptions,
) (*Tree, *dbus.FakeBus, error) {
	t.Helper()

	conn, bus := newFake(t, f.Handle)
	tree, err := readAtspi(conn, live, testDesktop(t), opts)

	return tree, bus, err
}

func TestReadAtspiTree(t *testing.T) {
	tree, bus, err := readFake(t, atspi.NewEditorApp(), editorWindow(), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if tree.Truncated {
		t.Error("small tree reported truncated")
	}
	if bus.Called("GetChildren") == 0 {
		t.Fatal("no tree traffic")
	}

	root := tree.Root
	wantBounds := Rect{Origin: Point{X: 100, Y: 50}, Size: Size{Width: 400, Height: 300}}
	if root.Ref != "e1" || root.Role != "frame" || root.Title != "Editor" ||
		root.Description != "main window" || root.Bounds != wantBounds || len(root.Children) != 4 {
		t.Fatalf("root: %+v", root)
	}
	if !root.Enabled || root.Focused {
		t.Errorf("frame without enabled state: enabled=%v focused=%v", root.Enabled, root.Focused)
	}

	button := root.Children[0]
	if button.Role != "pushbutton" || button.Title != "Save" ||
		button.Description != "Save the file" {
		t.Errorf("button: %+v", button)
	}
	wantActions := []string{"click", "press"}
	if !button.Enabled || !button.Focused || !reflect.DeepEqual(button.Actions, wantActions) {
		t.Errorf("button state: %+v", button)
	}
	if got := button.Center(); got != (Point{X: 150, Y: 72}) {
		t.Errorf("button center %+v", got)
	}
}

func TestReadAtspiValuesAndRedaction(t *testing.T) {
	tree, bus, err := readFake(t, atspi.NewEditorApp(), editorWindow(), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}

	password := tree.Root.Children[1]
	if password.Role != "passwordtext" || password.Subrole != "securetextfield" {
		t.Errorf("password roles: %q/%q", password.Role, password.Subrole)
	}
	if password.Value != "" {
		t.Errorf("password value leaked: %q", password.Value)
	}
	if bus.Called("GetText") != 1 {
		t.Errorf("GetText calls: %d, want 1 (password must not be read)", bus.Called("GetText"))
	}

	if entry := tree.Root.Children[2]; entry.Value != "Ada" || !entry.Enabled {
		t.Errorf("entry: %+v", entry)
	}

	filler := tree.Root.Children[3]
	if !filler.Enabled || filler.Bounds != (Rect{}) || filler.Title != "" {
		t.Errorf("hidden filler: %+v", filler)
	}
	if slider := filler.Children[0]; slider.Value != "0.5" || slider.Bounds != (Rect{}) {
		t.Errorf("slider: %+v", slider)
	}
}

func TestReadAtspiDefaultsWhenStateFails(t *testing.T) {
	tree, _, err := readFake(t, atspi.NewEditorApp(), editorWindow(), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}

	broken := tree.Root.Children[3].Children[1]
	if broken.Title != "Broken" || !broken.Enabled || broken.Focused {
		t.Errorf("node without state: %+v", broken)
	}
}

func TestReadAtspiDisabledControl(t *testing.T) {
	f := atspi.NewEditorApp()
	f.Nodes[atspi.ObjectRef("10")].States = atspi.StateWords(25)

	tree, _, err := readFake(t, f, editorWindow(), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if button := tree.Root.Children[0]; button.Enabled {
		t.Errorf("control with neither enabled nor sensitive reads enabled: %+v", button)
	}
}

func TestReadAtspiLimits(t *testing.T) {
	tests := []struct {
		name      string
		opts      ReadOptions
		nodes     int
		truncated bool
	}{
		{name: "depth", opts: ReadOptions{MaxDepth: 1}, nodes: 5, truncated: true},
		{name: "nodes", opts: ReadOptions{MaxNodes: 3}, nodes: 3, truncated: true},
		{name: "whole tree", opts: ReadOptions{}, nodes: 7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree, _, err := readFake(t, atspi.NewEditorApp(), editorWindow(), tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			if got := countNodes(tree.Root); got != tt.nodes {
				t.Errorf("%d nodes, want %d", got, tt.nodes)
			}
			if tree.Truncated != tt.truncated {
				t.Errorf("truncated = %v, want %v", tree.Truncated, tt.truncated)
			}
		})
	}
}

func countNodes(n *Node) int {
	total := 1
	for _, child := range n.Children {
		total += countNodes(child)
	}

	return total
}

func TestReadAtspiCycleIsBounded(t *testing.T) {
	f := atspi.NewEditorApp()
	editor := atspi.ObjectRef("1")
	f.Nodes[editor].Children = []atspi.Ref{editor}

	tree, _, err := readFake(t, f, editorWindow(), ReadOptions{MaxDepth: 4})
	if err != nil {
		t.Fatal(err)
	}
	if !tree.Truncated || countNodes(tree.Root) != 5 {
		t.Errorf("cycle read %d nodes, truncated=%v", countNodes(tree.Root), tree.Truncated)
	}
}

func TestReadAtspiMatchesOwnerAndBounds(t *testing.T) {
	tree, bus, err := readFake(t, atspi.NewEditorApp(), editorWindow(), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if tree.Root.Title != "Editor" {
		t.Errorf("root title %q", tree.Root.Title)
	}

	for _, call := range bus.Calls() {
		if call.Dest == atspi.AppA.Bus &&
			call.Member == "GetChildren" &&
			call.Path == atspi.AppA.Path {
			t.Error("walked an application owned by another process")
		}
	}
}

func TestReadAtspiTitleBreaksTies(t *testing.T) {
	f := atspi.NewEditorApp()
	f.Nodes[atspi.ObjectRef("2")].Extents = [4]int32{100, 50, 400, 300}
	live := editorWindow()
	live.Title = "Other"

	tree, _, err := readFake(t, f, live, ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if tree.Root.Title != "Other" {
		t.Errorf("matched %q, want Other", tree.Root.Title)
	}
}

func TestReadAtspiNotFound(t *testing.T) {
	missing := editorWindow()
	missing.Bounds.Origin.X = 7
	otherOwner := editorWindow()
	otherOwner.Owner.PID = 999

	for name, live := range map[string]Window{"bounds": missing, "owner": otherOwner} {
		t.Run(name, func(t *testing.T) {
			_, _, err := readFake(t, atspi.NewEditorApp(), live, ReadOptions{})
			if !errors.Is(err, ErrNotFound) {
				t.Errorf("error %v, want ErrNotFound", err)
			}
		})
	}
}

func TestReadAtspiTimeout(t *testing.T) {
	f := atspi.NewEditorApp()
	conn, _ := newFake(t, func(msg dbus.Message) dbus.FakeReply {
		if msg.Member == "GetState" {
			return dbus.FakeReply{Skip: true}
		}

		return f.Handle(msg)
	})
	conn.SetTimeout(50 * time.Millisecond)

	tree, err := readAtspi(conn, editorWindow(), testDesktop(t), ReadOptions{})
	if !errors.Is(err, ErrTimeout) || tree != nil {
		t.Errorf("tree %v, error %v; want ErrTimeout", tree, err)
	}
}
