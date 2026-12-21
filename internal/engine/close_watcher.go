package engine

import (
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
)

// eventAbort is the type of the event an aborting signal fires.
const eventAbort dom.EventType = "abort"

// initialAllowedGroups lets a document with no user activation create its
// first watcher group, as WHATWG HTML §6.10.2 allows.
const initialAllowedGroups = 1

// CloseWatcherManager keeps a host's active close watchers (WHATWG HTML
// §6.10). Watchers created while the document has no spare user activation
// join the topmost group, so a page cannot stack unclosable watchers
// without the user's help. It is used on the host loop only.
type CloseWatcherManager struct {
	assertInTask  func()
	groups        [][]*closeWatcher
	allowedGroups int
	activated     bool
}

// closeWatcher is the manager's [dom.CloseWatcher].
type closeWatcher struct {
	dom.EventTarget
	manager   *CloseWatcherManager
	abortSub  dom.Subscription
	destroyed bool
}

var _ dom.CloseWatcher = (*closeWatcher)(nil)

// NewCloseWatcherManager creates a manager whose methods call assertInTask
// first, so strict builds reject use outside the host's tasks.
func NewCloseWatcherManager(assertInTask func()) *CloseWatcherManager {
	return &CloseWatcherManager{
		assertInTask:  assertInTask,
		allowedGroups: initialAllowedGroups,
	}
}

// New creates a watcher whose events run in host's task context.
func (m *CloseWatcherManager) New(
	host dom.Host,
	opts dom.CloseWatcherOptions,
) dom.CloseWatcher {
	m.assertInTask()

	w := &closeWatcher{EventTarget: host.NewEventTarget(), manager: m}
	if opts.Signal != nil && opts.Signal.Aborted() {
		w.destroyed = true

		return w
	}
	if opts.Signal != nil {
		w.abortSub = opts.Signal.AddEventListener(
			eventAbort,
			func(dom.Event) { w.Destroy() },
			dom.Once(),
		)
	}
	m.attach(w)

	return w
}

// NotifyUserActivation records a trusted user action. It lets the next
// watcher open its own group and lets the current groups veto a close.
func (m *CloseWatcherManager) NotifyUserActivation() {
	m.assertInTask()
	m.allowedGroups = max(m.allowedGroups, len(m.groups)+1)
	m.activated = true
}

// RequestCloseTop asks the topmost group to close, last watcher first. A
// listener that prevents "cancel" keeps the rest of the group open. It
// reports whether a group was present.
func (m *CloseWatcherManager) RequestCloseTop() bool {
	m.assertInTask()
	if len(m.groups) == 0 {
		return false
	}

	top := slices.Clone(m.groups[len(m.groups)-1])
	for _, w := range slices.Backward(top) {
		if w.requestClose() {
			break
		}
	}

	return true
}

// HasActive reports whether any watcher is waiting for a close request.
func (m *CloseWatcherManager) HasActive() bool { return len(m.groups) > 0 }

// RequestClose implements [dom.CloseWatcher].
func (w *closeWatcher) RequestClose() {
	w.manager.assertInTask()
	w.requestClose()
}

// Close implements [dom.CloseWatcher].
func (w *closeWatcher) Close() {
	w.manager.assertInTask()
	if w.destroyed {
		return
	}

	w.destroy()
	w.DispatchEvent(event.New(event.EventClose, event.Init{}))
}

// Destroy implements [dom.CloseWatcher].
func (w *closeWatcher) Destroy() {
	w.manager.assertInTask()
	w.destroy()
}

// requestClose fires "cancel" when the host allows a veto, then closes. It
// reports whether a listener vetoed the close.
func (w *closeWatcher) requestClose() (vetoed bool) {
	if w.destroyed {
		return false
	}

	m := w.manager
	if m.canCancel() {
		cancel := event.New(event.EventCancel, event.Init{Cancelable: true})
		w.DispatchEvent(cancel)

		if cancel.DefaultPrevented() {
			m.activated = false

			return true
		}
	}
	w.Close()

	return false
}

// destroy detaches the watcher without firing events.
func (w *closeWatcher) destroy() {
	if w.destroyed {
		return
	}

	w.destroyed = true
	w.manager.detach(w)
	if w.abortSub != nil {
		w.abortSub.Cancel()
		w.abortSub = nil
	}
}

// canCancel reports whether a close request may fire a cancelable "cancel":
// the user acted since the last veto and the groups fit the allowance.
func (m *CloseWatcherManager) canCancel() bool {
	return m.activated && len(m.groups) < m.allowedGroups
}

// attach joins w to a new group when the allowance permits one, otherwise to
// the topmost group.
func (m *CloseWatcherManager) attach(w *closeWatcher) {
	if len(m.groups) < m.allowedGroups {
		m.groups = append(m.groups, []*closeWatcher{w})

		return
	}

	top := len(m.groups) - 1
	m.groups[top] = append(m.groups[top], w)
}

// detach removes w from its group and drops the group if it is empty.
func (m *CloseWatcherManager) detach(w *closeWatcher) {
	for i, group := range m.groups {
		at := slices.Index(group, w)
		if at < 0 {
			continue
		}

		group = slices.Delete(group, at, at+1)
		if len(group) == 0 {
			m.groups = slices.Delete(m.groups, i, i+1)
		} else {
			m.groups[i] = group
		}

		return
	}
}

// GrantsUserActivation reports whether ev is a key or pointer press, which
// counts as a user activation for close watchers. Hosts call it only for
// events built from native input, before dispatch stamps them as trusted.
func GrantsUserActivation(ev dom.Event) bool {
	switch ev.Type() {
	case event.EventKeyDown, event.EventPointerDown, event.EventMouseDown:
		return true
	}

	return false
}
