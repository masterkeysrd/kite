package osdrive

import (
	"image"
	"reflect"
	"strings"
	"testing"
)

// stateWords builds the two-word AT-SPI state set with the given bits.
func stateWords(states ...uint) []uint32 {
	words := make([]uint32, 2)
	for _, state := range states {
		words[state/32] |= 1 << (state % 32)
	}

	return words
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
			states: stateWords(atspiStateEnabled),
			state:  atspiStateEnabled,
			want:   true,
		},
		{name: "other bit", states: stateWords(atspiStateEnabled), state: atspiStateFocused},
		{name: "second word", states: stateWords(40), state: 40, want: true},
		{name: "word boundary", states: stateWords(31, 32), state: 32, want: true},
		{name: "beyond words", states: stateWords(1), state: 64},
		{name: "nil", state: atspiStateEnabled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := atspiHasState(tt.states, tt.state); got != tt.want {
				t.Errorf("atspiHasState = %v, want %v", got, tt.want)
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
		{name: "enabled", states: stateWords(atspiStateEnabled), role: "push button", want: true},
		{name: "sensitive", states: stateWords(atspiStateSensitive), role: "entry", want: true},
		{name: "disabled control", states: stateWords(showing), role: "push button"},
		{name: "passive container", states: stateWords(showing), role: "filler", want: true},
		{name: "passive frame", states: stateWords(showing), role: "frame", want: true},
		{name: "selected is not sensitive", states: stateWords(23), role: "check box"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := atspiEnabled(tt.states, tt.role); got != tt.want {
				t.Errorf("atspiEnabled = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAtspiRoleAndSubrole(t *testing.T) {
	tests := []struct {
		name    string
		role    string
		subrole string
	}{
		{name: "push button", role: "pushbutton"},
		{name: "  frame  ", role: "frame"},
		{name: "password text", role: "passwordtext", subrole: uiaSecureSubrole},
		{name: "", role: atspiUnknownRole},
	}

	for _, tt := range tests {
		if got := atspiRole(tt.name); got != tt.role {
			t.Errorf("atspiRole(%q) = %q, want %q", tt.name, got, tt.role)
		}
		if got := atspiSubrole(tt.name); got != tt.subrole {
			t.Errorf("atspiSubrole(%q) = %q, want %q", tt.name, got, tt.subrole)
		}
	}
	if !secure(role("password text"), atspiSubrole("password text")) {
		t.Error("password subrole is not redacted by the shared walker")
	}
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

	got := atspiBounds(d, 100, 40, 400, 200)
	want := Rect{Origin: Point{X: 50, Y: 20}, Size: Size{Width: 200, Height: 100}}
	if got != want {
		t.Errorf("bounds %+v, want %+v", got, want)
	}
	for _, empty := range [][2]int32{{0, 0}, {-1, 5}, {5, -1}} {
		if got := atspiBounds(d, -1, -1, empty[0], empty[1]); got != (Rect{}) {
			t.Errorf("hidden extents %v mapped to %+v", empty, got)
		}
	}
}

func TestAtspiRefs(t *testing.T) {
	input := []any{
		[]any{":1.2", "/a"},
		[]any{":1.3", atspiNullPath},
		[]any{"", "/c"},
		[]any{":1.4"},
		"junk",
		[]any{":1.5", "/e"},
	}

	got := atspiRefs(input)
	want := []atspiRef{{bus: ":1.2", path: "/a"}, {bus: ":1.5", path: "/e"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("refs %v, want %v", got, want)
	}
	if atspiRefs("not an array") != nil || atspiRefs(nil) != nil {
		t.Error("non-array input produced references")
	}
}

func TestAtspiDecodedConversions(t *testing.T) {
	if got := atspiStrings([]any{"a", 3, "b"}); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("strings %v", got)
	}
	set := atspiInterfaceSet([]any{atspiText, atspiValue})
	if !set.has(atspiText) || set.has(atspiAction) {
		t.Errorf("interface set %v", set)
	}
	gotStates := atspiStates([]any{uint32(1), "x", uint32(2)})
	if !reflect.DeepEqual(gotStates, []uint32{1, 2}) {
		t.Errorf("states %v", gotStates)
	}

	x, y, w, h, ok := atspiExtents([]any{int32(1), int32(2), int32(3), int32(4)})
	if !ok || x != 1 || y != 2 || w != 3 || h != 4 {
		t.Errorf("extents %d %d %d %d %v", x, y, w, h, ok)
	}
	for _, bad := range []any{nil, []any{int32(1)}, []any{"a", "b", "c", "d"}} {
		if _, _, _, _, ok := atspiExtents(bad); ok {
			t.Errorf("accepted extents %#v", bad)
		}
	}

	actions := []any{[]any{"click", "", ""}, []any{}, []any{"", "d", "k"}, []any{"press", "", ""}}
	if got := atspiActionNames(actions); !reflect.DeepEqual(got, []string{"click", "press"}) {
		t.Errorf("actions %v", got)
	}
}

func TestAtspiValueText(t *testing.T) {
	long := strings.Repeat("é", atspiMaxValue)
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
			if got := atspiValueText(tt.value); got != tt.want {
				t.Errorf("atspiValueText = %q, want %q", got, tt.want)
			}
		})
	}

	got := atspiValueText(long)
	if len(got) > atspiMaxValue || !strings.HasPrefix(long, got) {
		t.Errorf("truncated value has %d bytes", len(got))
	}
	if strings.ContainsRune(got, '\uFFFD') {
		t.Error("truncation split a rune")
	}
}
