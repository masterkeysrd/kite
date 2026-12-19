package cocoa

import (
	"testing"

	"github.com/masterkeysrd/kite/core/composition"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestMarkedUpdate(t *testing.T) {
	for _, tc := range []struct {
		location, length uint64
		cursor, count    int
		hidden           bool
	}{
		{0, 0, 0, 1, false}, {1, 2, 7, 3, true}, {0, 4, 10, 1, true},
		{3, 0, 7, 1, false}, {4, 0, 10, 1, false},
	} {
		got := markedUpdate("日😀本", tc.location, tc.length)
		if got.Phase != backend.CompositionUpdate || got.Cursor != tc.cursor ||
			len(got.Clauses) != tc.count || got.CursorHidden != tc.hidden {
			t.Fatalf("%+v: got %+v", tc, got)
		}
		if tc.count == 3 {
			want := composition.Clause{Start: 3, End: 7, Kind: composition.ClauseTarget}
			if got.Clauses[1] != want {
				t.Errorf("target %+v, want %+v", got.Clauses[1], want)
			}
		}
	}
}
