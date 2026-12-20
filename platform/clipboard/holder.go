package clipboard

import "sync"

// ownerHolder keeps at most one running [x11Owner]. A new owner replaces the
// previous one, and release stops it, so no goroutine or socket outlives the
// clipboard content it serves.
type ownerHolder struct {
	mu    sync.Mutex
	owner *x11Owner
	item  selectionItem
}

// acquire stops the current owner and starts one that serves item.
func (h *ownerHolder) acquire(endpoint x11Endpoint, item selectionItem) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.stopLocked()

	owner, err := startX11Owner(endpoint, item)
	if err != nil {
		return err
	}

	h.owner = owner
	h.item = item

	return nil
}

// release stops the current owner, if any, and gives up the selection.
func (h *ownerHolder) release() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.stopLocked()
}

// active returns the content of the running owner. It reports false when no
// owner runs or another client took the selection over.
func (h *ownerHolder) active() (selectionItem, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.owner == nil {
		return selectionItem{}, false
	}

	select {
	case <-h.owner.Done():
		h.stopLocked()

		return selectionItem{}, false
	default:
		return h.item, true
	}
}

// stopLocked closes the owner. The caller holds h.mu.
func (h *ownerHolder) stopLocked() {
	if h.owner == nil {
		return
	}

	_ = h.owner.Close()

	h.owner = nil
	h.item = selectionItem{}
}
