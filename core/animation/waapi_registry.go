package animation

import (
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
)

// registry lists the animations that are current or in effect per document.
// Entries leave it when an animation is canceled or stops having output, so
// finished animations are never retained.
var registry = struct {
	mu   sync.Mutex
	docs map[dom.Document][]*Animation
}{docs: map[dom.Document][]*Animation{}}

// GetAnimations returns the animations of doc that are running, paused or
// filling, in creation order. Calling it drops animations that were canceled
// or finished without a fill, and cancels those whose target disconnected.
// Call it on the document loop.
func GetAnimations(doc dom.Document) []*Animation {
	if doc == nil {
		return nil
	}

	registry.mu.Lock()
	listed := slices.Clone(registry.docs[doc])
	registry.mu.Unlock()

	var live []*Animation
	for _, anim := range listed {
		switch {
		case anim.targetDisconnected():
			anim.Cancel()
			anim.unregister()
		case anim.relevant():
			live = append(live, anim)
		default:
			anim.unregister()
		}
	}

	slices.SortFunc(live, func(a, b *Animation) int {
		switch {
		case a.seq < b.seq:
			return -1
		case a.seq > b.seq:
			return 1
		default:
			return 0
		}
	})

	return live
}

// GetElementAnimations returns the animations of el that [GetAnimations]
// would list for its document.
func GetElementAnimations(el dom.Element) []*Animation {
	if el == nil {
		return nil
	}

	var own []*Animation
	for _, anim := range GetAnimations(el.OwnerDocument()) {
		if anim.target == el {
			own = append(own, anim)
		}
	}

	return own
}

// register lists a in its document's registry once.
func (a *Animation) register() {
	if a.doc == nil {
		return
	}

	registry.mu.Lock()
	defer registry.mu.Unlock()

	if slices.Contains(registry.docs[a.doc], a) {
		return
	}

	registry.docs[a.doc] = append(registry.docs[a.doc], a)
}

// unregister removes a from its document's registry.
func (a *Animation) unregister() {
	if a.doc == nil {
		return
	}

	registry.mu.Lock()
	defer registry.mu.Unlock()

	list := slices.DeleteFunc(slices.Clone(registry.docs[a.doc]), func(other *Animation) bool {
		return other == a
	})
	if len(list) == 0 {
		delete(registry.docs, a.doc)

		return
	}

	registry.docs[a.doc] = list
}
