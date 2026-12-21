package engine

import (
	"fmt"
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// PopoverConfig wires a [PopoverManager] to its host loop.
type PopoverConfig struct {
	// AssertInTask checks that the caller runs in a document task.
	AssertInTask func()
	// PostMacro queues fn as a macrotask of the host loop, which is where
	// coalesced toggle events fire.
	PostMacro func(fn func())
}

// PopoverManager implements the WHATWG HTML popover API (§6.12) for one
// host: the stack of showing auto popovers, the set of showing manual ones,
// beforetoggle and toggle events, light dismiss and focus restoration. It is
// used on the host loop only and implements [internaldom.Popovers].
type PopoverManager struct {
	config  PopoverConfig
	open    map[dom.Element]*openPopover
	auto    []*openPopover
	manual  []*openPopover
	pending map[dom.Element]*toggleTask
	// downAncestor is the topmost auto popover containing the last pointer
	// press, held until the matching release.
	downAncestor *openPopover
}

var _ internaldom.Popovers = (*PopoverManager)(nil)

// openPopover is one showing popover.
type openPopover struct {
	el            dom.Element
	mode          dom.PopoverMode
	source        dom.Element
	previousFocus dom.Element
	watcher       dom.CloseWatcher
}

// toggleTask is a queued toggle event. Showing and hiding an element again
// before it runs replaces the task and keeps its oldState.
type toggleTask struct {
	oldState event.ToggleState
	newState event.ToggleState
	canceled bool
}

// NewPopoverManager creates a manager bound to the host loop in config.
func NewPopoverManager(config PopoverConfig) *PopoverManager {
	return &PopoverManager{
		config:  config,
		open:    make(map[dom.Element]*openPopover),
		pending: make(map[dom.Element]*toggleTask),
	}
}

// ShowPopover implements [internaldom.Popovers].
func (m *PopoverManager) ShowPopover(el dom.Element, opts dom.PopoverOptions) error {
	m.assertInTask()

	if el.Popover() == dom.PopoverNone {
		return fmt.Errorf("showPopover: element is not a popover: %w", dom.NotSupportedError)
	}

	if !el.IsConnected() {
		return fmt.Errorf("showPopover: element is disconnected: %w", dom.InvalidStateError)
	}

	m.show(el, opts.Source)

	return nil
}

// HidePopover implements [internaldom.Popovers].
func (m *PopoverManager) HidePopover(el dom.Element) error {
	m.assertInTask()

	if el.Popover() == dom.PopoverNone {
		return fmt.Errorf("hidePopover: element is not a popover: %w", dom.NotSupportedError)
	}

	if op := m.open[el]; op != nil {
		m.hide(op, true)
	}

	return nil
}

// TogglePopover implements [internaldom.Popovers].
func (m *PopoverManager) TogglePopover(
	el dom.Element,
	opts dom.TogglePopoverOptions,
) (bool, error) {
	m.assertInTask()

	if el.Popover() == dom.PopoverNone {
		return false, fmt.Errorf(
			"togglePopover: element is not a popover: %w",
			dom.NotSupportedError,
		)
	}

	showing := m.open[el] != nil
	wantOpen := !showing

	switch opts.Force {
	case dom.ToggleForceOpen:
		wantOpen = true
	case dom.ToggleForceClose:
		wantOpen = false
	}

	if wantOpen && !showing {
		err := m.ShowPopover(el, dom.PopoverOptions{Source: opts.Source})
		if err != nil {
			return false, err
		}
	}

	if !wantOpen && showing {
		if err := m.HidePopover(el); err != nil {
			return false, err
		}
	}

	return m.open[el] != nil, nil
}

// IsPopoverOpen implements [internaldom.Popovers]. It only reads, so style
// resolution may call it.
func (m *PopoverManager) IsPopoverOpen(el dom.Element) bool {
	return m.open[el] != nil
}

// PopoverSource implements [internaldom.Popovers].
func (m *PopoverManager) PopoverSource(el dom.Element) dom.Element {
	if op := m.open[el]; op != nil {
		return op.source
	}

	return nil
}

// PopoverLeaving implements [internaldom.Popovers]. A removed popover closes
// without events, as the HTML removing steps specify.
func (m *PopoverManager) PopoverLeaving(subtree dom.Node) {
	if len(m.open) == 0 {
		return
	}

	m.assertInTask()

	var leaving []*openPopover
	for el, op := range m.open {
		if isInclusiveDescendant(el, subtree) {
			leaving = append(leaving, op)
		}
	}

	for _, op := range leaving {
		m.detach(op)
		m.cancelToggle(op.el)
	}
}

// LightDismissDown records which auto popover contains a pointer press.
func (m *PopoverManager) LightDismissDown(target dom.Node) {
	m.assertInTask()

	m.downAncestor = m.topmostAutoAncestor(target)
}

// LightDismissUp closes the auto popovers a pointer release lands outside
// of. The deeper of the press and release ancestors stays open, so dragging
// from inside a popover to outside does not dismiss it.
func (m *PopoverManager) LightDismissUp(target dom.Node) {
	m.assertInTask()

	down := m.downAncestor
	m.downAncestor = nil

	if len(m.auto) == 0 {
		return
	}

	keep := m.topmostAutoAncestor(target)
	if m.stackIndex(down) > m.stackIndex(keep) {
		keep = down
	}

	m.hideAbove(m.stackIndex(keep), false)
}

// HasOpenAuto reports whether any auto popover is showing.
func (m *PopoverManager) HasOpenAuto() bool { return len(m.auto) > 0 }

func (m *PopoverManager) assertInTask() {
	if m.config.AssertInTask != nil {
		m.config.AssertInTask()
	}
}

// show runs the "show popover" algorithm for a validated popover.
func (m *PopoverManager) show(el, source dom.Element) {
	if m.open[el] != nil {
		return
	}

	cancelable := event.Init{Cancelable: true}
	if !m.fireBeforeToggle(el, event.ToggleStateOpen, source, cancelable) {
		return
	}

	if !m.canOpen(el) {
		return
	}

	mode := el.Popover()
	if mode == dom.PopoverAuto {
		m.hideAbove(m.stackIndex(m.showAncestor(el, source)), false)

		if !m.canOpen(el) {
			return
		}
	}

	m.add(el, source, mode)
	m.queueToggle(el, event.ToggleStateClosed, event.ToggleStateOpen)
}

// canOpen reports whether el may still open after listeners ran.
func (m *PopoverManager) canOpen(el dom.Element) bool {
	return el.IsConnected() && el.Popover() != dom.PopoverNone && m.open[el] == nil
}

// add puts el in the top layer and records it as showing.
func (m *PopoverManager) add(el, source dom.Element, mode dom.PopoverMode) {
	doc := el.OwnerDocument()
	op := &openPopover{
		el:            el,
		mode:          mode,
		source:        source,
		previousFocus: focusedOutside(doc, el),
	}

	m.open[el] = op
	if mode == dom.PopoverAuto {
		m.auto = append(m.auto, op)
		op.watcher = m.newCloseWatcher(doc, el)
	} else {
		m.manual = append(m.manual, op)
	}

	internaldom.AddTopLayer(doc, el, internaldom.DefaultTopLayerZIndex)
	markStyleDirty(el)
}

// newCloseWatcher lets Escape close the auto popover el.
func (m *PopoverManager) newCloseWatcher(doc dom.Document, el dom.Element) dom.CloseWatcher {
	host := doc.Host()
	if host == nil {
		return nil
	}

	watcher := host.NewCloseWatcher(dom.CloseWatcherOptions{})
	watcher.AddEventListener(event.EventClose, func(dom.Event) {
		_ = m.HidePopover(el)
	})

	return watcher
}

// hide runs the "hide popover" algorithm with events. Auto popovers opened
// above op close first.
func (m *PopoverManager) hide(op *openPopover, restoreFocus bool) {
	if op.mode == dom.PopoverAuto {
		m.hideAbove(slices.Index(m.auto, op), restoreFocus)
	}

	if m.open[op.el] != op {
		return
	}

	if op.watcher != nil {
		op.watcher.Destroy()
	}

	m.fireBeforeToggle(op.el, event.ToggleStateClosed, nil, event.Init{})
	if m.open[op.el] != op {
		return
	}

	activeInside := isFocusInside(op.el)
	m.detach(op)

	if restoreFocus && activeInside {
		restoreFocusTo(op.previousFocus)
	}

	m.queueToggle(op.el, event.ToggleStateOpen, event.ToggleStateClosed)
}

// hideAbove closes every auto popover stacked above index, topmost first.
// An index of -1 closes them all.
func (m *PopoverManager) hideAbove(index int, restoreFocus bool) {
	for len(m.auto) > index+1 {
		top := m.auto[len(m.auto)-1]
		m.hide(top, restoreFocus)

		if m.open[top.el] == top {
			m.detach(top)
		}
	}
}

// detach removes op from the top layer and the open sets without events.
func (m *PopoverManager) detach(op *openPopover) {
	if m.open[op.el] != op {
		return
	}

	delete(m.open, op.el)
	m.auto = slices.DeleteFunc(m.auto, func(o *openPopover) bool { return o == op })
	m.manual = slices.DeleteFunc(m.manual, func(o *openPopover) bool { return o == op })

	if op.watcher != nil {
		op.watcher.Destroy()
		op.watcher = nil
	}

	internaldom.RemoveTopLayer(op.el.OwnerDocument(), op.el)
	markStyleDirty(op.el)
}

// fireBeforeToggle fires beforetoggle at el and reports whether the change
// may proceed. Only an opening change is cancelable.
func (m *PopoverManager) fireBeforeToggle(
	el dom.Element,
	newState event.ToggleState,
	source dom.Element,
	init event.Init,
) bool {
	old := event.ToggleStateClosed
	if newState == event.ToggleStateClosed {
		old = event.ToggleStateOpen
	}

	ev := event.NewToggleEvent(event.EventBeforeToggle, event.ToggleEventInit{
		Init:     init,
		OldState: old,
		NewState: newState,
		Source:   source,
	})
	internaldom.Fire(el, ev)

	return !ev.DefaultPrevented()
}

// queueToggle queues the toggle event of el, folding it into a task that has
// not run yet so the event reports the earliest oldState.
func (m *PopoverManager) queueToggle(el dom.Element, oldState, newState event.ToggleState) {
	if prior := m.pending[el]; prior != nil {
		oldState = prior.oldState
		prior.canceled = true
	}

	task := &toggleTask{oldState: oldState, newState: newState}
	m.pending[el] = task

	run := func() {
		if task.canceled {
			return
		}

		delete(m.pending, el)
		internaldom.Fire(el, event.NewToggleEvent(event.EventToggle, event.ToggleEventInit{
			OldState: task.oldState,
			NewState: task.newState,
		}))
	}

	if m.config.PostMacro == nil {
		run()

		return
	}

	m.config.PostMacro(run)
}

// cancelToggle drops the queued toggle event of el.
func (m *PopoverManager) cancelToggle(el dom.Element) {
	if task := m.pending[el]; task != nil {
		task.canceled = true
		delete(m.pending, el)
	}
}

// showAncestor finds the showing auto popover a new popover nests under:
// the topmost of its own ancestors' and its source's.
func (m *PopoverManager) showAncestor(el, source dom.Element) *openPopover {
	var parent dom.Node
	if p := el.Parent(); p != nil {
		parent = p
	}

	byTree := m.topmostAutoAncestor(parent)
	bySource := m.topmostAutoAncestor(source)

	if m.stackIndex(bySource) > m.stackIndex(byTree) {
		return bySource
	}

	return byTree
}

// topmostAutoAncestor returns the highest showing auto popover that contains
// n, counting an element that invoked a popover as part of that popover.
func (m *PopoverManager) topmostAutoAncestor(n dom.Node) *openPopover {
	if len(m.auto) == 0 || n == nil {
		return nil
	}

	var topmost *openPopover
	for cur := n; cur != nil; cur = parentOf(cur) {
		el, ok := cur.(dom.Element)
		if !ok {
			continue
		}

		for _, op := range m.auto {
			contains := op.el == el || op.source == el
			if contains && m.stackIndex(op) > m.stackIndex(topmost) {
				topmost = op
			}
		}
	}

	return topmost
}

// stackIndex is op's place in the auto stack, or -1 for nil or a popover
// that is not stacked.
func (m *PopoverManager) stackIndex(op *openPopover) int {
	if op == nil {
		return -1
	}

	return slices.Index(m.auto, op)
}

// parentOf climbs one level, leaving a UA shadow subtree through its host.
func parentOf(n dom.Node) dom.Node {
	if internaldom.IsUANode(n) {
		if host := internaldom.Outer(n); host != n {
			return host
		}
	}

	if p := n.Parent(); p != nil {
		return p
	}

	return nil
}

// isInclusiveDescendant reports whether n is root or lies inside it.
func isInclusiveDescendant(n, root dom.Node) bool {
	for cur := n; cur != nil; cur = parentOf(cur) {
		if cur == root {
			return true
		}
	}

	return false
}

// markStyleDirty queues a style pass for el, whose popover state changed.
func markStyleDirty(el dom.Element) {
	if de := internaldom.AsDirtyElement(el); de != nil {
		de.MarkStyleDirty()
	}
}

// focusedOutside returns the focused element when it is not inside el, so a
// hide can give focus back to it.
func focusedOutside(doc dom.Document, el dom.Element) dom.Element {
	active := doc.ActiveElement()
	if active == nil || isInclusiveDescendant(active, el) {
		return nil
	}

	return active
}

// isFocusInside reports whether focus currently rests in el.
func isFocusInside(el dom.Element) bool {
	active := el.OwnerDocument().ActiveElement()

	return active != nil && isInclusiveDescendant(active, el)
}

// restoreFocusTo focuses el when it can still take focus.
func restoreFocusTo(el dom.Element) {
	if el == nil || !el.IsConnected() || !el.IsFocusable() {
		return
	}

	el.Focus()
}
