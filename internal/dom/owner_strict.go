//go:build kitestrict

package dom

import (
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/dom"
)

// CheckPhases enables stage scopes in the shared pipeline and port hosts.
const CheckPhases = true

// The loop owns idle checks. Setup and active tasks share the writable
// zero phase so standalone documents also protect forced layout queries.
type lifecycle struct {
	phase atomic.Uint32
}

func (l *lifecycle) enter(phase Phase) func() {
	previous := l.phase.Swap(uint32(phase))
	return func() { l.phase.Store(previous) }
}

// AssertMutable checks a port's author-facing writes before changing local state.
func AssertMutable(n dom.Node) {
	if b := asBase(n); b != nil {
		b.assertMutable()
	}
}

func (b *BaseNode) assertMutable() {
	b.assertInTask()
	if d, ok := b.ownerDocument.(*Document); ok && d != nil {
		if d.readOnly {
			panic("kite: mutation of a read-only DOM snapshot")
		}
		if phase := Phase(d.phase.Load()); phase != InTask {
			names := [...]string{Sync: "Sync", Style: "Style", Layout: "Layout", Paint: "Paint"}
			panic("kite: DOM mutation during " + names[phase])
		}
	}
}

func (b *BaseNode) assertInTask() {
	if d, ok := b.ownerDocument.(*Document); ok && d != nil && d.Callbacks != nil {
		d.Callbacks.AssertInTask()
	}
}
