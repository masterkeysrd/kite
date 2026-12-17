package text

import (
	"iter"
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/core/event"
)

type preedit struct {
	value         string
	anchor, focus int
	start, end    int
	clauses       []event.CompositionClause
}

// CommittedValue excludes the temporary projection used for layout and scrolling.
func (b *Controller) CommittedValue() string {
	if p := b.preedit; p != nil {
		return p.value
	}
	return b.buf.Value()
}

// Preedit returns the marked range and selected clauses in display bytes.
// Only the owning document loop may consume the iterator.
func (b *Controller) Preedit() (int, int, iter.Seq2[int, int]) {
	p := b.preedit
	if p == nil || p.start == p.end {
		return 0, 0, nil
	}
	return b.bufferToDisplayOffset(p.start), b.bufferToDisplayOffset(p.end),
		func(yield func(int, int) bool) {
			for _, c := range p.clauses {
				invalid := c.Start < 0 || c.End > p.end-p.start || c.Start >= c.End
				if c.Kind != event.ClauseTarget || invalid {
					continue
				}
				a := b.bufferToDisplayOffset(p.start + c.Start)
				z := b.bufferToDisplayOffset(p.start + c.End)
				if !yield(a, z) {
					return
				}
			}
		}
}

func (b *Controller) composition(e *event.CompositionEvent) {
	data := b.typedText(e.Data)
	if e.Type() == event.EventCompositionEnd {
		b.restoreSelection()
		if data != "" {
			b.insertTyped(data)
		} else {
			b.syncCallback()
		}
		return
	}
	if b.preedit == nil {
		b.preedit = &preedit{
			value: b.buf.Value(), anchor: b.selectionStart, focus: b.selectionEnd,
		}
	}
	p := b.preedit
	p.start = min(p.anchor, p.focus)
	p.end = p.start + len(data)
	p.clauses = slices.Clone(e.Clauses)
	b.buf.Reset(p.value[:p.start] + data + p.value[max(p.anchor, p.focus):])
	b.buf.SetOffset(p.start + min(max(e.Cursor, 0), len(data)))
	b.selectionStart, b.selectionEnd = b.buf.ByteOffset(), b.buf.ByteOffset()
	b.syncCallback()
}

func (b *Controller) restoreSelection() {
	if p := b.preedit; p != nil {
		b.preedit = nil
		b.buf.Reset(p.value)
		b.buf.SetOffset(p.focus)
		b.selectionStart, b.selectionEnd = p.anchor, p.focus
	}
}

func (b *Controller) cancelComposition() {
	if b.preedit != nil {
		b.restoreSelection()
		b.syncCallback()
	}
}

func (b *Controller) typedText(s string) string {
	if b.isMultiline {
		return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", "")
}

func (b *Controller) insertTyped(s string) {
	b.deleteSelection()
	b.buf.Insert(s)
	b.preferLineEnd = b.isMultiline
	b.selectionStart = b.buf.ByteOffset()
	b.selectionEnd = b.selectionStart
	b.syncCallback()
	b.emitInput()
}
