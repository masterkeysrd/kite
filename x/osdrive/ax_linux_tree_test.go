package osdrive

import (
	"errors"
	"image"
	"reflect"
	"testing"
	"time"
)

const (
	testPID      = 200
	otherPID     = 100
	testShowing  = 25
	errUnknownOb = "org.freedesktop.DBus.Error.UnknownObject"
)

// fakeAccessible is one scripted AT-SPI2 object.
type fakeAccessible struct {
	role     string
	name     string
	desc     string
	states   []uint32
	ifaces   []string
	extents  [4]int32
	children []atspiRef
	actions  []string
	text     string
	number   float64
	noState  bool
}

// fakeAtspi scripts the registry, application roots and their descendants.
type fakeAtspi struct {
	nodes map[atspiRef]*fakeAccessible
	pids  map[string]uint32
}

func (f *fakeAtspi) add(ref atspiRef, node *fakeAccessible) atspiRef {
	f.nodes[ref] = node

	return ref
}

func (f *fakeAtspi) handle(msg dbusMessage) fakeReply {
	args, _ := msg.values()
	if msg.dest == dbusDaemonName && msg.member == "GetConnectionUnixProcessID" {
		return f.processID(args)
	}

	node, ok := f.nodes[atspiRef{bus: msg.dest, path: string(msg.path)}]
	if !ok {
		return fakeReply{errName: errUnknownOb}
	}
	out := &dbusEncoder{}

	switch msg.iface + "." + msg.member {
	case atspiAccessible + ".GetChildren":
		out.putRefs(node.children)

		return fakeReply{sig: "a(so)", body: out.buf}
	case atspiAccessible + ".GetRoleName":
		out.putString(node.role)

		return fakeReply{sig: "s", body: out.buf}
	case atspiAccessible + ".GetState":
		if node.noState {
			return fakeReply{errName: "org.freedesktop.DBus.Error.NoReply"}
		}
		out.putWords(node.states)

		return fakeReply{sig: "au", body: out.buf}
	case atspiAccessible + ".GetInterfaces":
		out.putStrings(node.ifaces)

		return fakeReply{sig: "as", body: out.buf}
	case atspiComponent + ".GetExtents":
		out.putExtents(node.extents)

		return fakeReply{sig: "(iiii)", body: out.buf}
	case atspiAction + ".GetActions":
		out.putActions(node.actions)

		return fakeReply{sig: "a(sss)", body: out.buf}
	case atspiText + ".GetText":
		out.putString(node.text)

		return fakeReply{sig: "s", body: out.buf}
	case dbusProperties + ".Get":
		return f.property(node, args)
	}

	return fakeReply{errName: "org.freedesktop.DBus.Error.UnknownMethod"}
}

func (f *fakeAtspi) processID(args []any) fakeReply {
	name, _ := args[0].(string)
	pid, ok := f.pids[name]
	if !ok {
		return fakeReply{errName: "org.freedesktop.DBus.Error.NameHasNoOwner"}
	}
	out := &dbusEncoder{}
	out.putUint32(pid)

	return fakeReply{sig: "u", body: out.buf}
}

func (f *fakeAtspi) property(node *fakeAccessible, args []any) fakeReply {
	out := &dbusEncoder{}
	switch args[1] {
	case "Name":
		out.putVariantString(node.name)
	case "Description":
		out.putVariantString(node.desc)
	case "CurrentValue":
		out.putVariantFloat(node.number)
	default:
		return fakeReply{errName: "org.freedesktop.DBus.Error.UnknownProperty"}
	}

	return fakeReply{sig: "v", body: out.buf}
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

var (
	registryRef = atspiRef{bus: atspiRegistryBus, path: atspiRegistryPath}
	appA        = atspiRef{bus: ":1.10", path: "/org/a11y/atspi/accessible/root"}
	appB        = atspiRef{bus: ":1.11", path: "/org/a11y/atspi/accessible/root"}
)

func objectRef(index string) atspiRef {
	return atspiRef{bus: appB.bus, path: "/org/a11y/atspi/accessible/" + index}
}

// newEditorApp builds the fake desktop: application A belongs to another
// process, application B owns a titled editor frame and a decoy frame.
func newEditorApp() *fakeAtspi {
	f := &fakeAtspi{
		nodes: map[atspiRef]*fakeAccessible{},
		pids:  map[string]uint32{appA.bus: otherPID, appB.bus: testPID},
	}
	editor, decoy := objectRef("1"), objectRef("2")
	f.add(registryRef, &fakeAccessible{role: "desktop frame", children: []atspiRef{appA, appB}})
	f.add(appA, &fakeAccessible{role: "application", children: []atspiRef{objectRef("90")}})
	f.add(objectRef("90"), &fakeAccessible{
		role:    "frame",
		name:    "Editor",
		ifaces:  []string{atspiComponent},
		extents: [4]int32{100, 50, 400, 300},
	})
	f.add(appB, &fakeAccessible{role: "application", children: []atspiRef{editor, decoy}})
	f.add(decoy, &fakeAccessible{
		role:    "frame",
		name:    "Other",
		ifaces:  []string{atspiComponent},
		extents: [4]int32{0, 0, 10, 10},
	})
	f.add(editor, &fakeAccessible{
		role:     "frame",
		name:     "Editor",
		desc:     "main window",
		states:   stateWords(testShowing),
		ifaces:   []string{atspiAccessible, atspiComponent},
		extents:  [4]int32{100, 50, 400, 300},
		children: []atspiRef{objectRef("10"), objectRef("11"), objectRef("12"), objectRef("13")},
	})
	f.add(objectRef("10"), &fakeAccessible{
		role:    "push button",
		name:    "Save",
		desc:    "Save the file",
		states:  stateWords(atspiStateEnabled, atspiStateSensitive, atspiStateFocused),
		ifaces:  []string{atspiComponent, atspiAction},
		extents: [4]int32{110, 60, 80, 24},
		actions: []string{"click", "press"},
	})
	f.add(objectRef("11"), &fakeAccessible{
		role:    "password text",
		name:    "Password",
		states:  stateWords(atspiStateEnabled, atspiStateEditable),
		ifaces:  []string{atspiComponent, atspiText},
		extents: [4]int32{110, 100, 200, 24},
		text:    "hunter2",
	})
	f.add(objectRef("12"), &fakeAccessible{
		role:    "entry",
		name:    "Name",
		states:  stateWords(atspiStateSensitive, atspiStateEditable),
		ifaces:  []string{atspiComponent, atspiText},
		extents: [4]int32{110, 140, 200, 24},
		text:    "Ada",
	})
	f.add(objectRef("13"), &fakeAccessible{
		role:     "filler",
		states:   stateWords(testShowing),
		ifaces:   []string{atspiComponent},
		extents:  [4]int32{-1, -1, 0, 0},
		children: []atspiRef{objectRef("14"), objectRef("15")},
	})
	f.add(objectRef("14"), &fakeAccessible{
		role:    "slider",
		name:    "Volume",
		states:  stateWords(atspiStateSensitive),
		ifaces:  []string{atspiValue},
		number:  0.5,
		noState: false,
	})
	f.add(objectRef("15"), &fakeAccessible{
		role:    "check box",
		name:    "Broken",
		noState: true,
	})

	return f
}

func editorWindow() Window {
	return Window{
		ID:    42,
		Owner: App{PID: testPID},
		Title: "Editor",
		Bounds: Rect{
			Origin: Point{X: 100, Y: 50},
			Size:   Size{Width: 400, Height: 300},
		},
	}
}

func readFake(
	t *testing.T,
	f *fakeAtspi,
	live Window,
	opts ReadOptions,
) (*Tree, *fakeBus, error) {
	t.Helper()

	conn, bus := newFakeBus(t, f.handle)
	tree, err := readAtspi(conn, live, testDesktop(t), opts)

	return tree, bus, err
}

func TestReadAtspiTree(t *testing.T) {
	tree, bus, err := readFake(t, newEditorApp(), editorWindow(), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if tree.Truncated {
		t.Error("small tree reported truncated")
	}
	if bus.called("GetChildren") == 0 {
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
	tree, bus, err := readFake(t, newEditorApp(), editorWindow(), ReadOptions{})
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
	if bus.called("GetText") != 1 {
		t.Errorf("GetText calls: %d, want 1 (password must not be read)", bus.called("GetText"))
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
	tree, _, err := readFake(t, newEditorApp(), editorWindow(), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}

	broken := tree.Root.Children[3].Children[1]
	if broken.Title != "Broken" || !broken.Enabled || broken.Focused {
		t.Errorf("node without state: %+v", broken)
	}
}

func TestReadAtspiDisabledControl(t *testing.T) {
	f := newEditorApp()
	f.nodes[objectRef("10")].states = stateWords(testShowing)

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
			tree, _, err := readFake(t, newEditorApp(), editorWindow(), tt.opts)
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
	f := newEditorApp()
	editor := objectRef("1")
	f.nodes[editor].children = []atspiRef{editor}

	tree, _, err := readFake(t, f, editorWindow(), ReadOptions{MaxDepth: 4})
	if err != nil {
		t.Fatal(err)
	}
	if !tree.Truncated || countNodes(tree.Root) != 5 {
		t.Errorf("cycle read %d nodes, truncated=%v", countNodes(tree.Root), tree.Truncated)
	}
}

func TestReadAtspiMatchesOwnerAndBounds(t *testing.T) {
	tree, bus, err := readFake(t, newEditorApp(), editorWindow(), ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if tree.Root.Title != "Editor" {
		t.Errorf("root title %q", tree.Root.Title)
	}

	bus.mu.Lock()
	defer bus.mu.Unlock()
	for _, call := range bus.calls {
		if call.dest == appA.bus && call.member == "GetChildren" && call.path == appA.path {
			t.Error("walked an application owned by another process")
		}
	}
}

func TestReadAtspiTitleBreaksTies(t *testing.T) {
	f := newEditorApp()
	f.nodes[objectRef("2")].extents = [4]int32{100, 50, 400, 300}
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
			_, _, err := readFake(t, newEditorApp(), live, ReadOptions{})
			if !errors.Is(err, ErrNotFound) {
				t.Errorf("error %v, want ErrNotFound", err)
			}
		})
	}
}

func TestReadAtspiTimeout(t *testing.T) {
	f := newEditorApp()
	conn, _ := newFakeBus(t, func(msg dbusMessage) fakeReply {
		if msg.member == "GetState" {
			return fakeReply{skip: true}
		}

		return f.handle(msg)
	})
	conn.timeout = 50 * time.Millisecond

	tree, err := readAtspi(conn, editorWindow(), testDesktop(t), ReadOptions{})
	if !errors.Is(err, ErrTimeout) || tree != nil {
		t.Errorf("tree %v, error %v; want ErrTimeout", tree, err)
	}
}
