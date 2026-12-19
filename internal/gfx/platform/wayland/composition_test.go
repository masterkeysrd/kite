package wayland

import (
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/core/composition"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestComposition(t *testing.T) {
	start := &backend.RawCompositionEvent{Phase: backend.CompositionStart}
	cancel := &backend.RawCompositionEvent{Phase: backend.CompositionEnd}
	commit := &backend.RawCompositionEvent{Phase: backend.CompositionEnd, Commit: "字"}
	update := &backend.RawCompositionEvent{
		Phase: backend.CompositionUpdate, Preedit: "じ", Cursor: 3,
		Clauses: []composition.Clause{{End: 3, Kind: composition.ClauseRaw}},
	}
	for _, tc := range []struct {
		name       string
		active     bool
		batch      textInputBatch
		reset      bool
		want       []backend.RawEvent
		wantActive bool
	}{
		{
			name:  "first preedit",
			batch: textInputBatch{hasPreedit: true, preedit: "じ", begin: 3, end: 3},
			want:  []backend.RawEvent{start, update}, wantActive: true,
		},
		{
			name: "target in UTF-8 bytes", active: true,
			batch: textInputBatch{hasPreedit: true, preedit: "あ字い", begin: 3, end: 6},
			want: []backend.RawEvent{&backend.RawCompositionEvent{
				Phase: backend.CompositionUpdate, Preedit: "あ字い", Cursor: 3,
				Clauses: []composition.Clause{
					{End: 3, Kind: composition.ClauseRaw},
					{Start: 3, End: 6, Kind: composition.ClauseTarget},
					{Start: 6, End: 9, Kind: composition.ClauseRaw},
				},
			}}, wantActive: true,
		},
		{
			name: "hidden cursor", active: true,
			batch: textInputBatch{hasPreedit: true, preedit: "じ", begin: -1, end: -1},
			want: []backend.RawEvent{&backend.RawCompositionEvent{
				Phase: backend.CompositionUpdate, Preedit: "じ", Cursor: 3,
				Clauses:      []composition.Clause{{End: 3, Kind: composition.ClauseRaw}},
				CursorHidden: true,
			}}, wantActive: true,
		},
		{
			name: "clear cancels", active: true,
			batch: textInputBatch{hasPreedit: true}, want: []backend.RawEvent{cancel},
		},
		{
			name: "clear and commit end once", active: true,
			batch: textInputBatch{hasPreedit: true, hasCommit: true, commit: "字"},
			want:  []backend.RawEvent{commit},
		},
		{
			name:  "standalone commit is typing",
			batch: textInputBatch{hasCommit: true, commit: "字"},
			want:  []backend.RawEvent{&backend.RawKeyEvent{Key: key.Key{Text: "字"}}},
		},
		{
			name: "commit before new preedit", active: true,
			batch: textInputBatch{
				hasCommit: true, commit: "字", hasPreedit: true, preedit: "じ", begin: 3, end: 3,
			},
			want: []backend.RawEvent{commit, start, update}, wantActive: true,
		},
		{
			name: "reset discards pending commit", active: true, reset: true,
			batch: textInputBatch{hasCommit: true, commit: "字"},
			want:  []backend.RawEvent{cancel},
		},
		{name: "empty done", active: true, wantActive: true},
		{name: "idle clear", batch: textInputBatch{hasPreedit: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []backend.RawEvent
			emit := func(raw backend.RawEvent) { got = append(got, raw) }
			c := compositionState{active: tc.active}
			if tc.batch.hasPreedit {
				c.pending.setPreedit("stale", 0, 5)
				c.pending.setPreedit(tc.batch.preedit, tc.batch.begin, tc.batch.end)
			}
			c.pending.commit, c.pending.hasCommit = tc.batch.commit, tc.batch.hasCommit
			if tc.reset {
				c.reset(emit)
			}
			c.done(emit)
			c.done(emit)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("events: %+v, want %+v", got, tc.want)
			}
			if c != (compositionState{active: tc.wantActive}) {
				t.Errorf("state: %+v, want active=%t and empty batch", c, tc.wantActive)
			}
		})
	}
}
