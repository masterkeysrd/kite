package backend

import "testing"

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
