//go:build kitedebug

package dom

func (b *BaseNode) assertInTask() {
	if d, ok := b.ownerDocument.(*Document); ok && d != nil && d.Callbacks != nil {
		d.Callbacks.AssertInTask()
	}
}
