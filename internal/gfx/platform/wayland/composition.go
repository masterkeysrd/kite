package wayland

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/backend"
)

type composition struct {
	active  bool
	pending textInputBatch
}

type textInputBatch struct {
	preedit, commit       string
	begin, end            int
	hasPreedit, hasCommit bool
}

func (b *textInputBatch) setPreedit(text string, begin, end int) {
	b.preedit, b.begin, b.end = text, begin, end
	b.hasPreedit = true
}

func (c *composition) reset(emit func(backend.RawEvent)) {
	if c.active {
		emit(&backend.RawCompositionEvent{Phase: backend.CompositionEnd})
	}
	*c = composition{}
}

func (c *composition) done(emit func(backend.RawEvent)) {
	b := c.pending
	c.pending = textInputBatch{}
	switch {
	case c.active && (b.hasCommit || b.hasPreedit && b.preedit == ""):
		emit(&backend.RawCompositionEvent{Phase: backend.CompositionEnd, Commit: b.commit})
		c.active = false
	case b.commit != "":
		emit(&backend.RawKeyEvent{Key: key.Key{Text: b.commit}})
	}
	if b.preedit == "" {
		return
	}
	if !c.active {
		emit(&backend.RawCompositionEvent{Phase: backend.CompositionStart})
		c.active = true
	}
	update := &backend.RawCompositionEvent{
		Phase: backend.CompositionUpdate, Preedit: b.preedit, Cursor: b.begin,
		Clauses: b.clauses(),
	}
	if b.begin < 0 {
		update.Cursor, update.CursorHidden = len(b.preedit), true
	}
	emit(update)
}

func (b textInputBatch) clauses() []event.CompositionClause {
	n := len(b.preedit)
	if b.begin < 0 || b.begin >= b.end || b.end > n {
		return []event.CompositionClause{{End: n, Kind: event.ClauseRaw}}
	}
	clauses := make([]event.CompositionClause, 0, 3)
	if b.begin > 0 {
		clauses = append(clauses, event.CompositionClause{End: b.begin, Kind: event.ClauseRaw})
	}
	clauses = append(clauses, event.CompositionClause{
		Start: b.begin, End: b.end, Kind: event.ClauseTarget,
	})
	if b.end < n {
		clauses = append(clauses, event.CompositionClause{
			Start: b.end, End: n, Kind: event.ClauseRaw,
		})
	}

	return clauses
}
