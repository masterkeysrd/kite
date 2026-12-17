package x11

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestPreeditDraw(t *testing.T) {
	initial := preedit{}.draw(preeditDraw{
		text: []rune("a日🍵"), feedback: []uint64{ximUnderline, ximHighlight, ximReverse},
	})
	for _, tc := range []struct {
		name    string
		draw    preeditDraw
		text    string
		cursor  int
		clauses []event.CompositionClause
	}{
		{"insert", preeditDraw{first: 1, text: []rune("é"), caret: 2}, "aé日🍵", 3,
			[]event.CompositionClause{{End: 3}, {Start: 3, End: 10, Kind: event.ClauseTarget}}},
		{"replace", preeditDraw{first: 1, length: 1, text: []rune("中文"), caret: 3,
			feedback: []uint64{ximReverse | ximUnderline}}, "a中文🍵", 7,
			[]event.CompositionClause{
				{End: 1}, {Start: 1, End: 4, Kind: event.ClauseTarget},
				{Start: 4, End: 7}, {Start: 7, End: 11, Kind: event.ClauseTarget},
			}},
		{"delete", preeditDraw{length: 2, caret: 9}, "🍵", 4,
			[]event.CompositionClause{{End: 4, Kind: event.ClauseTarget}}},
		{"feedback only", preeditDraw{first: 1, length: 2, feedback: []uint64{0, ximUnderline}},
			"a日🍵", 0, []event.CompositionClause{{End: 8}}},
		{"clear", preeditDraw{first: -2, length: 99, caret: -1}, "", 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := initial.draw(tc.draw).update()
			if got.Phase != backend.CompositionUpdate || got.Preedit != tc.text ||
				got.Cursor != tc.cursor || !slices.Equal(got.Clauses, tc.clauses) {
				t.Errorf("update = %+v, want %q at %d with %v",
					got, tc.text, tc.cursor, tc.clauses)
			}
		})
	}
}
