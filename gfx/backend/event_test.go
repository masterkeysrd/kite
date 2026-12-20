package backend

import "testing"

func TestRawDropEventIsRawEvent(t *testing.T) {
	var ev RawEvent = &RawDropEvent{Phase: DropPerform}

	drop, ok := ev.(*RawDropEvent)
	if !ok || drop.Phase != DropPerform {
		t.Fatalf("got %#v, want a DropPerform *RawDropEvent", ev)
	}
}

func TestDropPhaseOrder(t *testing.T) {
	for _, tc := range []struct {
		phase DropPhase
		want  uint8
	}{
		{DropEnter, 0},
		{DropOver, 1},
		{DropLeave, 2},
		{DropPerform, 3},
	} {
		if uint8(tc.phase) != tc.want {
			t.Errorf("phase %d, want %d", tc.phase, tc.want)
		}
	}
}

func TestDisplayStateOf(t *testing.T) {
	const all = DisplayMinimized | DisplayMaximized | DisplayFullscreen
	for _, tc := range []struct {
		flags DisplayFlags
		want  DisplayState
	}{
		{0, DisplayStateNormal},
		{DisplayMaximized, DisplayStateMaximized},
		{DisplayMinimized, DisplayStateMinimized},
		{DisplayFullscreen, DisplayStateFullscreen},
		{DisplayMaximized | DisplayMinimized, DisplayStateMinimized},
		{DisplayMaximized | DisplayFullscreen, DisplayStateFullscreen},
		{DisplayMinimized | DisplayFullscreen, DisplayStateMinimized},
		{all, DisplayStateMinimized},
	} {
		if got := DisplayStateOf(tc.flags); got != tc.want {
			t.Errorf("flags %03b: got %s, want %s", tc.flags, got, tc.want)
		}
	}
}

func TestDisplayStateString(t *testing.T) {
	for _, tc := range []struct {
		state DisplayState
		want  string
	}{
		{DisplayStateUnknown, "unknown"},
		{DisplayStateNormal, "normal"},
		{DisplayStateMaximized, "maximized"},
		{DisplayStateMinimized, "minimized"},
		{DisplayStateFullscreen, "fullscreen"},
		{255, "DisplayState(?)"},
	} {
		if got := tc.state.String(); got != tc.want {
			t.Errorf("state %d: got %q, want %q", tc.state, got, tc.want)
		}
	}
}
