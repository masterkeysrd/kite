package dom

import "github.com/masterkeysrd/kite/core/dom"

// EnterPhase scopes a pipeline stage to its document. Synchronous geometry
// queries can nest stages, so defer the returned restore function.
func EnterPhase(doc dom.Document, phase Phase) func() {
	d := doc.(*Document)
	d.assertInTask()
	return d.lifecycle.enter(phase)
}

// Phase identifies the work running within an active document loop turn.
type Phase uint32

const (
	// InTask permits author mutations, including during initial setup.
	InTask Phase = iota
	// Sync projects the logical tree onto render objects.
	Sync
	// Style resolves the cascade over the projected tree.
	Style
	// Layout computes fragments from resolved styles.
	Layout
	// Paint records the fragments into the target surface.
	Paint
)
