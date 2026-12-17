//go:build !kitestrict

package dom

import "github.com/masterkeysrd/kite/core/dom"

// CheckPhases eliminates stage scopes from release builds.
const CheckPhases = false

type lifecycle struct{}

func (*lifecycle) enter(Phase) func() { return nil }

// AssertMutable has no effect in release builds.
func AssertMutable(dom.Node) {}

func (b *BaseNode) assertMutable() {
	if d, ok := b.ownerDocument.(*Document); ok && d != nil && d.readOnly {
		panic("kite: mutation of a read-only DOM snapshot")
	}
}

func (*BaseNode) assertInTask() {}
