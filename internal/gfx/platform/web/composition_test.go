package web

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestComposition(t *testing.T) {
	for _, tc := range []struct {
		phase                 backend.CompositionPhase
		data, preedit, commit string
	}{
		{backend.CompositionStart, "selection", "", ""},
		{backend.CompositionUpdate, "に", "に", ""},
		{backend.CompositionEnd, "日本", "", "日本"},
		{backend.CompositionEnd, "", "", ""},
	} {
		got := composition(tc.phase, tc.data)
		if got.Phase != tc.phase || got.Preedit != tc.preedit || got.Commit != tc.commit ||
			got.Cursor != len(tc.preedit) {
			t.Errorf("%+v: got %+v", tc, got)
		}
	}
}
