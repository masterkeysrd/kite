package text

import (
	"iter"
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/core/composition"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

type preedit struct {
	value         string
	anchor, focus int
	start, end    int
	clauses       []composition.Clause
	caretHidden   bool
}

// PreeditText returns provisional input on the document loop, before display mapping.
func (b *Controller) PreeditText() string {
	if p := b.preedit; p != nil {
		return b.buf.Value()[p.start:p.end]
	}

	return ""
}

// PreeditCaretHidden reports whether the input method hid the caret.
func (b *Controller) PreeditCaretHidden() bool {
	return b.preedit != nil && b.preedit.caretHidden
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
				if c.Kind != composition.ClauseTarget || invalid {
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

// composition runs the default action of compositionstart and
// compositionupdate. Starting a session only marks it: the buffer, the
// selection and the listeners stay untouched until the first update.
func (b *Controller) composition(e *event.CompositionEvent) {
	switch e.Type() {
	case event.EventCompositionStart:
		b.composing = true
	case event.EventCompositionUpdate:
		b.composing = true
		b.updatePreedit(e, b.typedText(e.Data))
	}
}

// finishComposition ends the open session before compositionend is
// dispatched. A non-empty commit replaces the text the session covered; an
// empty one restores the text from before the session. Both report
// beforeinput and input with InsertCompositionText, never cancelable, so
// compositionend listeners observe the final value.
func (b *Controller) finishComposition(commit string) {
	if !b.composing {
		return
	}
	b.composing = false

	if data := b.typedText(commit); data != "" {
		b.commitPreedit(data)

		return
	}
	b.discardPreedit()
}

// abortComposition ends the open session without a commit and dispatches the
// compositionend that pairs with its compositionstart. Focus loss, paste and
// a click inside the control end a session this way.
func (b *Controller) abortComposition() {
	if !b.composing {
		return
	}

	b.finishComposition("")
	internaldom.Fire(b.owner, newCompositionEvent(event.EventCompositionEnd, ""))
}

// newCompositionEvent builds the trusted event an input method transition
// produces, with the flags of the UI Events summary table: all three types
// bubble and are composed, and only compositionstart is cancelable.
func newCompositionEvent(typ event.EventType, data string) *event.CompositionEvent {
	return event.NewCompositionEvent(typ, event.CompositionEventInit{
		Bubbles:    true,
		Cancelable: typ == event.EventCompositionStart,
		Composed:   true,
		Data:       data,
	})
}

// commitPreedit replaces the pre-composition selection with data. The change
// handler runs once, for the final text.
func (b *Controller) commitPreedit(data string) {
	b.restoreSelection()
	b.beforeEdit(event.InputInsertCompositionText, data, true)

	b.deleteSelection()
	b.buf.Insert(data)
	b.preferLineEnd = b.isMultiline
	b.selectionStart = b.buf.ByteOffset()
	b.selectionEnd = b.selectionStart
	b.syncCallback()

	if b.onChange != nil {
		b.onChange(b.buf.Value())
	}
	b.afterEdit(event.InputInsertCompositionText, data, true)
}

// discardPreedit restores the text from before the session. Without
// provisional text there is nothing to report.
func (b *Controller) discardPreedit() {
	if b.preedit == nil {
		return
	}

	b.beforeEdit(event.InputInsertCompositionText, "", true)
	b.restoreSelection()
	b.syncCallback()
	b.afterEdit(event.InputInsertCompositionText, "", true)
}

// updatePreedit replaces the provisional text. The beforeinput it dispatches
// reports IsComposing and is never cancelable, so listeners cannot corrupt the
// input method session.
func (b *Controller) updatePreedit(e *event.CompositionEvent, data string) {
	b.beforeEdit(event.InputInsertCompositionText, data, true)
	if b.preedit == nil {
		b.preedit = &preedit{
			value: b.buf.Value(), anchor: b.selectionStart, focus: b.selectionEnd,
		}
	}
	p := b.preedit
	p.start = min(p.anchor, p.focus)
	p.end = p.start + len(data)
	p.clauses = slices.Clone(e.Clauses)
	p.caretHidden = e.CursorHidden
	cursor := min(max(e.Cursor, 0), len(data))
	if e.CursorHidden {
		// The OS still anchors its candidate window at the caret rect.
		cursor = len(data)
	}
	b.buf.Reset(p.value[:p.start] + data + p.value[max(p.anchor, p.focus):])
	b.buf.SetOffset(p.start + cursor)
	b.selectionStart, b.selectionEnd = b.buf.ByteOffset(), b.buf.ByteOffset()
	b.syncCallback()
	b.afterEdit(event.InputInsertCompositionText, data, true)
}

func (b *Controller) restoreSelection() {
	if p := b.preedit; p != nil {
		b.preedit = nil
		b.buf.Reset(p.value)
		b.buf.SetOffset(p.focus)
		b.selectionStart, b.selectionEnd = p.anchor, p.focus
	}
}

func (b *Controller) typedText(s string) string {
	if b.isMultiline {
		return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	}

	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", "")
}
