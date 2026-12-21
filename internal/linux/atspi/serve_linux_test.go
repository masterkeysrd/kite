//go:build linux

package atspi

import (
	"testing"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/linux/dbus"
)

// testTree has an application window with a focused button and a slider.
func testTree() a11y.Tree {
	return a11y.Tree{
		Root:    1,
		Focused: 2,
		Nodes: []a11y.Node{
			{
				ID:       1,
				Role:     "frame",
				Name:     "Main",
				Children: []a11y.NodeID{2, 3},
				Bounds: geom.Rect{
					Size: geom.Size{Width: 200, Height: 100},
				},
			},
			{
				ID:       2,
				ParentID: 1,
				Role:     "button",
				Name:     "OK",
				States:   a11y.StateFocusable | a11y.StateFocused,
				Actions:  a11y.ActionPress,
				Bounds: geom.Rect{
					Origin: geom.Point{X: 10, Y: 10},
					Size:   geom.Size{Width: 50, Height: 20},
				},
			},
			{
				ID:          3,
				ParentID:    1,
				Role:        "slider",
				HasValueNow: true,
				ValueNow:    4,
				ValueMax:    10,
			},
		},
	}
}

// newTestBridge returns a bridge serving testTree without a connection.
func newTestBridge(requests *[]a11y.ActionRequest) *Bridge {
	bridge := New(Config{
		AppName: "demo",
		Dispatch: func(request a11y.ActionRequest) {
			*requests = append(*requests, request)
		},
	})

	tree := testTree()
	bridge.tree = tree
	bridge.index = indexNodes(tree)
	bridge.service = ":1.7"

	return bridge
}

func call(bridge *Bridge, path, iface, member string, body []byte) dbus.Message {
	sig, out, errName, _ := bridge.handleMethod(dbus.Message{
		Path:      dbus.ObjectPath(path),
		Interface: iface,
		Member:    member,
		Body:      body,
	})

	return dbus.Message{Signature: sig, Body: out, ErrorName: errName}
}

func TestAccessibleRoleAndState(t *testing.T) {
	var requests []a11y.ActionRequest

	bridge := newTestBridge(&requests)
	path := string(nodePath(2))

	role := call(bridge, path, ifaceAccessible, "GetRole", nil)
	if got, _ := dbus.NewDecoder(role.Body).ReadUint32(); Role(got) != RolePushButton {
		t.Fatalf("role = %d, want %d", got, RolePushButton)
	}

	state := call(bridge, path, ifaceAccessible, "GetState", nil)
	dec := dbus.NewDecoder(state.Body)

	var words []uint32

	err := dec.ReadArray(4, func(dec *dbus.Decoder) error {
		word, err := dec.ReadUint32()
		words = append(words, word)

		return err
	})
	if err != nil || len(words) != 2 {
		t.Fatalf("state words = %v, err = %v", words, err)
	}

	bits := StateBits{words[0], words[1]}
	for _, want := range []State{StateEnabled, StateFocusable, StateFocused, StateShowing} {
		if !bits.Has(want) {
			t.Errorf("state %d missing", want)
		}
	}
}

func TestDoActionAndGrabFocusDispatch(t *testing.T) {
	var requests []a11y.ActionRequest

	bridge := newTestBridge(&requests)
	path := string(nodePath(2))

	enc := dbus.NewEncoder()
	enc.WriteInt32(0)

	if res := call(bridge, path, ifaceAction, "DoAction", enc.Bytes()); res.ErrorName != "" {
		t.Fatalf("DoAction error %s", res.ErrorName)
	}

	if res := call(bridge, path, ifaceComponent, "GrabFocus", nil); res.ErrorName != "" {
		t.Fatalf("GrabFocus error %s", res.ErrorName)
	}

	want := []a11y.ActionRequest{
		{NodeID: 2, Action: a11y.ActionKindPress},
		{NodeID: 2, Action: a11y.ActionKindFocus},
	}

	if len(requests) != len(want) || requests[0] != want[0] || requests[1] != want[1] {
		t.Fatalf("requests = %+v, want %+v", requests, want)
	}
}

func TestChildrenAndParents(t *testing.T) {
	var requests []a11y.ActionRequest

	bridge := newTestBridge(&requests)

	count := call(bridge, string(rootPath), dbus.PropsInterface, "Get", propertyQuery(
		ifaceAccessible, "ChildCount",
	))
	if count.Signature != "v" || count.ErrorName != "" {
		t.Fatalf("ChildCount reply = %+v", count)
	}

	index := call(bridge, string(nodePath(3)), ifaceAccessible, "GetIndexInParent", nil)
	if got, _ := dbus.NewDecoder(index.Body).ReadInt32(); got != 1 {
		t.Fatalf("index in parent = %d, want 1", got)
	}

	missing := call(bridge, string(nodePath(99)), ifaceAccessible, "GetRole", nil)
	if missing.ErrorName != errUnknownObject {
		t.Fatalf("missing object error = %q", missing.ErrorName)
	}
}

func propertyQuery(iface, name string) []byte {
	enc := dbus.NewEncoder()
	enc.WriteString(iface)
	enc.WriteString(name)

	return enc.Bytes()
}

func TestExtentsAndHitTest(t *testing.T) {
	var requests []a11y.ActionRequest

	bridge := newTestBridge(&requests)

	enc := dbus.NewEncoder()
	enc.WriteUint32(1)

	extents := call(bridge, string(nodePath(2)), ifaceComponent, "GetExtents", enc.Bytes())

	var got [4]int32

	err := dbus.NewDecoder(extents.Body).ReadStruct(func(dec *dbus.Decoder) error {
		for i := range got {
			value, err := dec.ReadInt32()
			if err != nil {
				return err
			}

			got[i] = value
		}

		return nil
	})
	if err != nil || got != [4]int32{10, 10, 50, 20} {
		t.Fatalf("extents = %v, err = %v", got, err)
	}

	point := dbus.NewEncoder()
	point.WriteInt32(15)
	point.WriteInt32(15)
	point.WriteUint32(1)

	hit := call(bridge, string(rootPath), ifaceComponent, "GetAccessibleAtPoint", point.Bytes())

	var ref objectReference

	ref, err = decodeReference(dbus.NewDecoder(hit.Body))
	if err != nil || ref.path != nodePath(2) {
		t.Fatalf("hit = %+v, err = %v", ref, err)
	}
}

func TestSetCurrentValueDispatches(t *testing.T) {
	var requests []a11y.ActionRequest

	bridge := newTestBridge(&requests)

	enc := dbus.NewEncoder()
	enc.WriteString(ifaceValue)
	enc.WriteString("CurrentValue")

	if err := enc.WriteVariant(dbus.Variant{Signature: "d", Value: 7.5}); err != nil {
		t.Fatal(err)
	}

	res := call(bridge, string(nodePath(3)), dbus.PropsInterface, "Set", enc.Bytes())
	if res.ErrorName != "" {
		t.Fatalf("Set error %s", res.ErrorName)
	}

	want := a11y.ActionRequest{NodeID: 3, Action: a11y.ActionKindSetValue, Value: "7.5"}
	if len(requests) != 1 || requests[0] != want {
		t.Fatalf("requests = %+v, want [%+v]", requests, want)
	}
}

func TestBridgeWithoutBusStaysQuiet(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent/kite-atspi-test")

	bridge := New(Config{AppName: "demo"})
	bridge.Update(testTree())
	bridge.Announce(a11y.Announcement{Text: "hello"})
	bridge.Close()
	bridge.Close()
}
