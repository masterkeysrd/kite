package win32

import (
	"unicode/utf16"

	"github.com/masterkeysrd/kite/core/composition"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/backend"
)

type imeSession struct {
	active bool
}

func (s *imeSession) start(emit func(backend.RawEvent)) {
	if !s.active {
		s.active = true
		emit(&backend.RawCompositionEvent{Phase: backend.CompositionStart})
	}
}

func (s *imeSession) end(commit string, emit func(backend.RawEvent)) {
	switch {
	case s.active:
		s.active = false
		emit(&backend.RawCompositionEvent{Phase: backend.CompositionEnd, Commit: commit})
	case commit != "":
		emit(&backend.RawKeyEvent{Key: key.Key{Text: commit}})
	}
}

func (s *imeSession) update(raw *backend.RawCompositionEvent, emit func(backend.RawEvent)) {
	if !s.active && raw.Preedit == "" {
		return
	}
	s.start(emit)
	emit(raw)
}

const (
	attrTargetConverted    = 1
	attrConverted          = 2
	attrTargetNotConverted = 3
)

func imeClauseKind(attrs []byte, unit int) composition.ClauseKind {
	if unit < len(attrs) {
		switch attrs[unit] {
		case attrTargetConverted, attrTargetNotConverted:
			return composition.ClauseTarget
		case attrConverted:
			return composition.ClauseConverted
		}
	}

	return composition.ClauseRaw
}

func imeUpdate(
	text string,
	cursor int,
	attrs []byte,
	bounds []uint32,
) *backend.RawCompositionEvent {
	raw := &backend.RawCompositionEvent{
		Phase: backend.CompositionUpdate, Preedit: text, Cursor: len(text),
	}
	unit := 0
	for offset, r := range text {
		width := utf16.RuneLen(r)
		if cursor >= unit && cursor < unit+width {
			raw.Cursor = offset
		}
		for len(bounds) > 0 && bounds[0] < uint32(unit) {
			bounds = bounds[1:]
		}
		boundary := len(bounds) > 0 && bounds[0] == uint32(unit)
		kind := imeClauseKind(attrs, unit)
		last := len(raw.Clauses) - 1
		if last < 0 || boundary || raw.Clauses[last].Kind != kind {
			if last >= 0 {
				raw.Clauses[last].End = offset
			}
			raw.Clauses = append(raw.Clauses, composition.Clause{
				Start: offset, End: len(text), Kind: kind,
			})
		}
		unit += width
	}

	return raw
}
