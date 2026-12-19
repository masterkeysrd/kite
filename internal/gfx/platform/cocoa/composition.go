package cocoa

import (
	"unicode/utf16"

	"github.com/masterkeysrd/kite/core/composition"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func markedUpdate(text string, location, length uint64) *backend.RawCompositionEvent {
	start := utf8Offset(text, location)
	end := start + utf8Offset(text[start:], length)
	raw := &backend.RawCompositionEvent{
		Phase: backend.CompositionUpdate, Preedit: text, Cursor: start,
	}
	if end == start {
		raw.Clauses = []composition.Clause{{End: len(text), Kind: composition.ClauseRaw}}

		return raw
	}
	// A non-empty selection is the clause being converted, not an insertion
	// point; native fields show no caret while a clause is selected.
	raw.Cursor, raw.CursorHidden = end, true
	if start > 0 {
		raw.Clauses = append(raw.Clauses, composition.Clause{
			End: start, Kind: composition.ClauseConverted,
		})
	}
	raw.Clauses = append(raw.Clauses, composition.Clause{
		Start: start, End: end, Kind: composition.ClauseTarget,
	})
	if end < len(text) {
		raw.Clauses = append(raw.Clauses, composition.Clause{
			Start: end, End: len(text), Kind: composition.ClauseConverted,
		})
	}

	return raw
}

func utf8Offset(text string, units uint64) int {
	for i, r := range text {
		n := uint64(utf16.RuneLen(r))
		if units < n {
			return i
		}
		units -= n
	}

	return len(text)
}
