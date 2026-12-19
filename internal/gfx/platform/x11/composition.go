package x11

import (
	"slices"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/composition"
	"github.com/masterkeysrd/kite/gfx/backend"
)

const (
	ximReverse = 1 << iota
	ximUnderline
	ximHighlight
)

type preedit struct {
	text     []rune
	feedback []uint64
	caret    int
}

type preeditDraw struct {
	first, length, caret int
	text                 []rune
	feedback             []uint64
}

func (p preedit) draw(d preeditDraw) preedit {
	start := min(max(d.first, 0), len(p.text))
	end := start + min(max(d.length, 0), len(p.text)-start)
	if d.text == nil && d.feedback != nil {
		// XIM can repaint a selection without replacing its characters.
		p.feedback = slices.Clone(p.feedback)
		copy(p.feedback[start:end], d.feedback)
	} else {
		p.text = slices.Concat(p.text[:start], d.text, p.text[end:])
		insert := make([]uint64, len(d.text))
		copy(insert, d.feedback)
		p.feedback = slices.Concat(p.feedback[:start], insert, p.feedback[end:])
	}
	p.caret = min(max(d.caret, 0), len(p.text))

	return p
}

func (p preedit) update() *backend.RawCompositionEvent {
	raw := &backend.RawCompositionEvent{
		Phase:   backend.CompositionUpdate,
		Preedit: string(p.text),
	}
	offset := 0
	for i, r := range p.text {
		kind := composition.ClauseRaw
		if p.feedback[i]&(ximReverse|ximHighlight) != 0 {
			kind = composition.ClauseTarget
		}
		n := len(raw.Clauses)
		if n == 0 || raw.Clauses[n-1].Kind != kind {
			raw.Clauses = append(raw.Clauses, composition.Clause{Start: offset, Kind: kind})
		}
		offset += utf8.RuneLen(r)
		raw.Clauses[len(raw.Clauses)-1].End = offset
		if i < p.caret {
			raw.Cursor = offset
		}
	}

	return raw
}
