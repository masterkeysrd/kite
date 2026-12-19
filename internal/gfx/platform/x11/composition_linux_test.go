//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"reflect"
	"testing"
	"unsafe"

	"github.com/masterkeysrd/kite/core/composition"
	"github.com/masterkeysrd/kite/gfx/backend"
)

type compositionInbox []backend.RawEvent

var _ backend.Inbox = (*compositionInbox)(nil)

// Post records synchronous callback results for the test.
func (in *compositionInbox) Post(raw backend.RawEvent) {
	*in = append(*in, raw)
}

func TestInputMethodCallbacks(t *testing.T) {
	wide := []rune("日本")
	multi := cString("日本")
	for _, tc := range []struct {
		name   string
		text   ximText
		commit string
	}{
		{"wide commit", ximText{wide: 1, data: unsafe.Pointer(&wide[0])}, "日本語"},
		{"multibyte cancel", ximText{data: unsafe.Pointer(&multi[0])}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var in compositionInbox
			w := &Window{in: &in}
			feedback := [2]uint64{ximUnderline, ximHighlight}
			tc.text.length, tc.text.feedback = 2, &feedback[0]
			preeditStart(0, w, 0)
			drawPreedit(0, w, &ximDraw{caret: 2, text: &tc.text})
			movePreeditCaret(0, w, &ximCaret{direction: 1})
			preeditDone(0, w, 0)
			if !w.ime.done {
				t.Fatal("Done must allow a queued commit")
			}
			w.endPreedit(tc.commit)
			w.endPreedit("")
			update := backend.RawCompositionEvent{
				Phase: backend.CompositionUpdate, Preedit: "日本", Cursor: 6,
				Clauses: []composition.Clause{{End: 3},
					{Start: 3, End: 6, Kind: composition.ClauseTarget}},
			}
			moved := update
			moved.Cursor = 3
			want := compositionInbox{
				&backend.RawCompositionEvent{Phase: backend.CompositionStart},
				&update, &moved,
				&backend.RawCompositionEvent{Phase: backend.CompositionEnd, Commit: tc.commit},
			}
			if !reflect.DeepEqual(in, want) {
				t.Errorf("callback events = %v, want %v", in, want)
			}
		})
	}
}

func TestInputMethodDestroyed(t *testing.T) {
	for _, composing := range []bool{false, true} {
		var in compositionInbox
		w := &Window{in: &in}
		base := w.Capabilities()
		w.ime.im, w.ime.ic = 1, 2
		w.ime.available.Store(true)
		if w.Capabilities() != base|backend.CapIME {
			t.Fatal("missing CapIME with a context")
		}
		w.ime.composing = composing
		inputMethodDestroyed(1, w, 0)
		inputMethodDestroyed(1, w, 0)
		var want compositionInbox
		if composing {
			want = append(want, &backend.RawCompositionEvent{Phase: backend.CompositionEnd})
		}
		want = append(want, &backend.RawCapsChangeEvent{Caps: base})
		if w.ime.ic != 0 || w.ime.im != 0 || w.Capabilities() != base {
			t.Errorf("composing=%v: unexpected context or caps after server loss", composing)
		}
		if !reflect.DeepEqual(in, want) {
			t.Errorf("composing=%v: events %v, want %v", composing, in, want)
		}
	}
}
