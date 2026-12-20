package atspi

import (
	"errors"
	"image"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/x/osdrive/internal/dbus"
)

const testTimeout = 2 * time.Second

// newFake connects a client to a scripted AT-SPI2 desktop.
func newFake(t *testing.T, handler func(dbus.Message) dbus.FakeReply) (*dbus.Conn, *dbus.FakeBus) {
	t.Helper()

	conn, bus, closeAll, err := dbus.NewFake(handler)
	if err != nil {
		t.Fatalf("NewFake: %v", err)
	}
	t.Cleanup(closeAll)

	return conn, bus
}

func TestAtspiHasState(t *testing.T) {
	tests := []struct {
		name   string
		states []uint32
		state  uint
		want   bool
	}{
		{
			name:   "low bit",
			states: StateWords(stateEnabled),
			state:  stateEnabled,
			want:   true,
		},
		{name: "other bit", states: StateWords(stateEnabled), state: stateFocused},
		{name: "second word", states: StateWords(40), state: 40, want: true},
		{name: "word boundary", states: StateWords(31, 32), state: 32, want: true},
		{name: "beyond words", states: StateWords(1), state: 64},
		{name: "nil", state: stateEnabled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasState(tt.states, tt.state); got != tt.want {
				t.Errorf("hasState = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAtspiEnabled(t *testing.T) {
	const showing = 25
	tests := []struct {
		name   string
		states []uint32
		role   string
		want   bool
	}{
		{name: "unavailable", role: "push button", want: true},
		{name: "enabled", states: StateWords(stateEnabled), role: "push button", want: true},
		{name: "sensitive", states: StateWords(stateSensitive), role: "entry", want: true},
		{name: "disabled control", states: StateWords(showing), role: "push button"},
		{name: "passive container", states: StateWords(showing), role: "filler", want: true},
		{name: "passive frame", states: StateWords(showing), role: "frame", want: true},
		{name: "selected is not sensitive", states: StateWords(23), role: "check box"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isEnabled(tt.states, tt.role); got != tt.want {
				t.Errorf("isEnabled = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNormalizeRole(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{name: "push button", want: "pushbutton"},
		{name: "  frame  ", want: "frame"},
		{name: "password text", want: "passwordtext"},
		{name: "", want: unknownRole},
	}

	for _, tt := range tests {
		if got := normalizeRole(tt.name); got != tt.want {
			t.Errorf("normalizeRole(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestAtspiRefs(t *testing.T) {
	input := []any{
		[]any{":1.2", "/a"},
		[]any{":1.3", nullPath},
		[]any{"", "/c"},
		[]any{":1.4"},
		"junk",
		[]any{":1.5", "/e"},
	}

	got := toRefs(input)
	want := []Ref{{Bus: ":1.2", Path: "/a"}, {Bus: ":1.5", Path: "/e"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("refs %v, want %v", got, want)
	}
	if toRefs("not an array") != nil || toRefs(nil) != nil {
		t.Error("non-array input produced references")
	}
}

func TestAtspiDecodedConversions(t *testing.T) {
	if got := toStrings([]any{"a", 3, "b"}); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("strings %v", got)
	}
	set := toInterfaces([]any{ifaceText, ifaceValue})
	if !set.has(ifaceText) || set.has(ifaceAction) {
		t.Errorf("interface set %v", set)
	}
	gotStates := toStates([]any{uint32(1), "x", uint32(2)})
	if !reflect.DeepEqual(gotStates, []uint32{1, 2}) {
		t.Errorf("states %v", gotStates)
	}

	x, y, w, h, ok := toExtents([]any{int32(1), int32(2), int32(3), int32(4)})
	if !ok || x != 1 || y != 2 || w != 3 || h != 4 {
		t.Errorf("extents %d %d %d %d %v", x, y, w, h, ok)
	}
	for _, bad := range []any{nil, []any{int32(1)}, []any{"a", "b", "c", "d"}} {
		if _, _, _, _, ok := toExtents(bad); ok {
			t.Errorf("accepted extents %#v", bad)
		}
	}

	actions := []any{[]any{"click", "", ""}, []any{}, []any{"", "d", "k"}, []any{"press", "", ""}}
	if got := toActionNames(actions); !reflect.DeepEqual(got, []string{"click", "press"}) {
		t.Errorf("actions %v", got)
	}
}

func TestAtspiValueText(t *testing.T) {
	long := strings.Repeat("é", maxValue)
	tests := []struct {
		name  string
		value any
		want  string
	}{
		{name: "string", value: "hello", want: "hello"},
		{name: "float", value: 0.25, want: "0.25"},
		{name: "whole float", value: 3.0, want: "3"},
		{name: "int", value: int32(-4), want: "-4"},
		{name: "other", value: []any{}},
		{name: "nil"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := valueText(tt.value); got != tt.want {
				t.Errorf("valueText = %q, want %q", got, tt.want)
			}
		})
	}

	got := valueText(long)
	if len(got) > maxValue || !strings.HasPrefix(long, got) {
		t.Errorf("truncated value has %d bytes", len(got))
	}
	if strings.ContainsRune(got, '\uFFFD') {
		t.Error("truncation split a rune")
	}
}

func TestListAtspiFrames(t *testing.T) {
	conn, _ := newFake(t, NewWaylandApps().Handle)

	frames, err := ListFrames(conn)
	if err != nil {
		t.Fatal(err)
	}

	want := []Frame{
		{
			Ref:     ObjectRef("90"),
			Owner:   App{PID: OtherPID, Name: "viewer"},
			Title:   "Editor",
			Pixels:  image.Rect(100, 50, 500, 350),
			Active:  true,
			Showing: true,
		},
		{
			Ref:     ObjectRef("1"),
			Owner:   App{PID: TestPID, Name: "editor-app"},
			Title:   "Editor",
			Pixels:  image.Rect(100, 50, 500, 350),
			Showing: true,
		},
		{
			Ref:     ObjectRef("2"),
			Owner:   App{PID: TestPID, Name: "editor-app"},
			Title:   "Other",
			Pixels:  image.Rect(0, 0, 10, 10),
			Showing: true,
		},
	}
	if !reflect.DeepEqual(frames, want) {
		t.Errorf("frames:\n got %+v\nwant %+v", frames, want)
	}
}

func TestListAtspiFramesReportsTransportFailure(t *testing.T) {
	conn, _ := newFake(t, dbus.NoReply)
	conn.SetTimeout(testTimeout / 40)

	if _, err := ListFrames(conn); !errors.Is(err, dbus.ErrTimeout) {
		t.Errorf("error %v, want dbus.ErrTimeout", err)
	}
}

func TestAtspiFrameWithoutExtentsOrState(t *testing.T) {
	f := NewWaylandApps()
	hidden := ObjectRef("2")
	f.Nodes[hidden].Extents = [4]int32{0, 0, 0, 0}
	f.Nodes[hidden].States = StateWords(stateEnabled)
	conn, _ := newFake(t, f.Handle)

	frames, err := ListFrames(conn)
	if err != nil {
		t.Fatal(err)
	}
	last := frames[len(frames)-1]
	if !last.Pixels.Empty() || last.Showing {
		t.Errorf("hidden frame %+v, want empty extents and not showing", last)
	}
}

func TestActiveAtspiApp(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*FakeAtspi)
		want    App
		wantErr error
	}{
		{name: "active frame", want: App{PID: OtherPID, Name: "viewer"}},
		{
			name: "second application is active",
			setup: func(f *FakeAtspi) {
				f.Nodes[ObjectRef("90")].States = StateWords(stateShowing)
				f.Nodes[ObjectRef("1")].States = StateWords(stateActive)
			},
			want: App{PID: TestPID, Name: "editor-app"},
		},
		{
			name: "nothing active",
			setup: func(f *FakeAtspi) {
				f.Nodes[ObjectRef("90")].States = StateWords(stateShowing)
			},
			wantErr: ErrNotFound,
		},
		{
			name:    "owner PID unknown fails closed",
			setup:   func(f *FakeAtspi) { delete(f.PIDs, AppA.Bus) },
			wantErr: ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := NewWaylandApps()
			if tt.setup != nil {
				tt.setup(f)
			}
			conn, _ := newFake(t, f.Handle)

			got, err := ActiveApp(conn)
			if !errors.Is(err, tt.wantErr) || got != tt.want {
				t.Errorf("got %+v, %v; want %+v, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestAtspiWindowIDIsStableAndNonZero(t *testing.T) {
	first := ObjectRef("1").WindowID()
	if first == 0 || first != ObjectRef("1").WindowID() {
		t.Errorf("unstable or zero ID %d", first)
	}
	if first == ObjectRef("2").WindowID() {
		t.Error("different frames share an ID")
	}
	other := Ref{Bus: ":1.99", Path: ObjectRef("1").Path}
	if first == other.WindowID() {
		t.Error("same path on another bus shares an ID")
	}
}
