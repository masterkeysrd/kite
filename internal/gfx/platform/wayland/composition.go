package wayland

import (
	"github.com/masterkeysrd/kite/core/composition"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/backend"
)

type compositionState struct {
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

func (c *compositionState) reset(emit func(backend.RawEvent)) {
	if c.active {
		emit(&backend.RawCompositionEvent{Phase: backend.CompositionEnd})
	}
	*c = compositionState{}
}

func (c *compositionState) done(emit func(backend.RawEvent)) {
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

func (b textInputBatch) clauses() []composition.Clause {
	n := len(b.preedit)
	if b.begin < 0 || b.begin >= b.end || b.end > n {
		return []composition.Clause{{End: n, Kind: composition.ClauseRaw}}
	}
	clauses := make([]composition.Clause, 0, 3)
	if b.begin > 0 {
		clauses = append(clauses, composition.Clause{End: b.begin, Kind: composition.ClauseRaw})
	}
	clauses = append(clauses, composition.Clause{
		Start: b.begin, End: b.end, Kind: composition.ClauseTarget,
	})
	if b.end < n {
		clauses = append(clauses, composition.Clause{
			Start: b.end, End: n, Kind: composition.ClauseRaw,
		})
	}

	return clauses
}
