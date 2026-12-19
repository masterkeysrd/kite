package win32

import (
	"reflect"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/composition"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestIMEUpdate(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		cursor     int
		attrs      []byte
		bounds     []uint32
		wantCursor int
		want       []composition.Clause
	}{
		{
			name: "UTF-16 clauses", text: "a😀漢字", cursor: 3,
			attrs: []byte{0, 1, 1, 2, 3}, bounds: []uint32{0, 1, 3, 4, 5},
			wantCursor: 5,
			want: []composition.Clause{
				{End: 1}, {Start: 1, End: 5, Kind: composition.ClauseTarget},
				{Start: 5, End: 8, Kind: composition.ClauseConverted},
				{Start: 8, End: 11, Kind: composition.ClauseTarget},
			},
		},
		{
			name: "same attribute across clauses", text: "日本語", cursor: 0,
			attrs: []byte{2, 2, 2}, bounds: []uint32{0, 2, 3},
			want: []composition.Clause{
				{End: 6, Kind: composition.ClauseConverted},
				{Start: 6, End: 9, Kind: composition.ClauseConverted},
			},
		},
		{
			name: "attribute runs", text: "abc", cursor: 3, attrs: []byte{3, 3},
			wantCursor: 3,
			want: []composition.Clause{
				{End: 2, Kind: composition.ClauseTarget}, {Start: 2, End: 3},
			},
		},
		{
			name: "inside surrogate", text: "a😀", cursor: 2, bounds: []uint32{0, 2, 9},
			wantCursor: 1, want: []composition.Clause{{End: 5}},
		},
		{
			name: "missing metadata", text: "あ", cursor: -1,
			wantCursor: 3, want: []composition.Clause{{End: 3}},
		},
		{name: "cleared"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := imeUpdate(tc.text, tc.cursor, tc.attrs, tc.bounds)
			if got.Phase != backend.CompositionUpdate || got.Preedit != tc.text ||
				got.Cursor != tc.wantCursor || !slices.Equal(got.Clauses, tc.want) {
				t.Errorf("got %+v, want cursor %d clauses %+v", got, tc.wantCursor, tc.want)
			}
		})
	}
}

func TestIMESession(t *testing.T) {
	start := &backend.RawCompositionEvent{Phase: backend.CompositionStart}
	end := &backend.RawCompositionEvent{Phase: backend.CompositionEnd}
	commit := &backend.RawCompositionEvent{Phase: backend.CompositionEnd, Commit: "字"}
	preedit := imeUpdate("じ", 1, nil, nil)
	clearText := imeUpdate("", 0, nil, nil)
	for _, tc := range []struct {
		name   string
		result string
		next   *backend.RawCompositionEvent
		want   []backend.RawEvent
	}{
		{"cancel", "", nil, []backend.RawEvent{start, preedit, end}},
		{"commit", "字", nil, []backend.RawEvent{start, preedit, commit}},
		{"commit and clear", "字", clearText, []backend.RawEvent{start, preedit, commit}},
		{"commit and continue", "字", preedit, []backend.RawEvent{
			start, preedit, commit, start, preedit, end,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var s imeSession
			var got []backend.RawEvent
			emit := func(raw backend.RawEvent) { got = append(got, raw) }
			s.start(emit)
			s.update(preedit, emit)
			if tc.result != "" {
				s.end(tc.result, emit)
			}
			if tc.next != nil {
				s.update(tc.next, emit)
			}
			s.end("", emit)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIMESessionEndOutsideComposition(t *testing.T) {
	for _, tc := range []struct {
		name   string
		commit string
		want   []backend.RawEvent
	}{
		{"commit is typing", "字", []backend.RawEvent{
			&backend.RawKeyEvent{Key: key.Key{Text: "字"}},
		}},
		{"empty end is ignored", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var s imeSession
			var got []backend.RawEvent
			s.end(tc.commit, func(raw backend.RawEvent) { got = append(got, raw) })
			if !reflect.DeepEqual(got, tc.want) || s.active {
				t.Errorf("got %v active %t, want %v", got, s.active, tc.want)
			}
		})
	}
}
