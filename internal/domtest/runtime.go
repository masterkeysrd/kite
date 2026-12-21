package domtest

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/scheduler"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/focus"
)

// Announcement is one recorded AriaNotify call.
type Announcement struct {
	// Text is the announced string.
	Text string
	// Options are the announcement options.
	Options dom.AriaNotifyOptions
}

// StandaloneHost provides a runtime binding with optional test dependencies.
// Its focus manager treats every element as rendered; replace Manager before
// BindFocus to supply a rendered check. Focus works only after BindFocus.
type StandaloneHost struct {
	internaldom.Target
	internaldom.Realm
	*focus.Manager
	now      time.Time
	timeouts internaldom.Timeouts
	doc      dom.Document
	owner    internaldom.Loop
	scratch  internaldom.DispatchScratch
	Scope    internaldom.CallbackScope
	// LayoutSource backs Geometry and ViewportSize.
	LayoutSource internaldom.Geometry
	TextGeometry internaldom.CaretLayout
	Selectable   func(dom.Node) bool
	Changes      internaldom.Changes
	Capture      internaldom.PointerCapture
	// Popovers backs the popover API. Without it popovers never show.
	Popovers    internaldom.Popovers
	Public      dom.Host
	Unavailable bool
	// ResizeObservers backs NewResizeObserver. Without it the observers are inert.
	ResizeObservers func(dom.ResizeObserverCallback) dom.ResizeObserver
	// announcements records AriaNotify calls for tests.
	announceMu    sync.Mutex
	announcements []Announcement
	// CloseWatchers backs NewCloseWatcher. Without it the watchers are inert.
	CloseWatchers func(dom.CloseWatcherOptions) dom.CloseWatcher
	// IntersectionObservers backs NewIntersectionObserver. Without it the
	// observers are inert.
	IntersectionObservers func(
		dom.IntersectionObserverCallback,
		dom.IntersectionObserverInit,
	) (dom.IntersectionObserver, error)
}

// inertCloseWatcher never closes; it stands in when a fixture has no host
// close requests.
type inertCloseWatcher struct{ dom.EventTarget }

var _ dom.CloseWatcher = inertCloseWatcher{}

func (inertCloseWatcher) RequestClose() {}
func (inertCloseWatcher) Close()        {}
func (inertCloseWatcher) Destroy()      {}

// NewCloseWatcher returns the CloseWatchers hook's watcher, or an inert one.
func (h *StandaloneHost) NewCloseWatcher(opts dom.CloseWatcherOptions) dom.CloseWatcher {
	if h.CloseWatchers != nil {
		return h.CloseWatchers(opts)
	}

	return inertCloseWatcher{EventTarget: h.NewEventTarget()}
}

// inertIntersectionObserver observes nothing; it stands in when a fixture has
// no pipeline.
type inertIntersectionObserver struct{}

var _ dom.IntersectionObserver = inertIntersectionObserver{}

func (inertIntersectionObserver) Root() dom.Node         { return nil }
func (inertIntersectionObserver) RootMargin() geom.Edges { return geom.Edges{} }
func (inertIntersectionObserver) Thresholds() []float32  { return []float32{0} }
func (inertIntersectionObserver) Observe(dom.Element)    {}
func (inertIntersectionObserver) Unobserve(dom.Element)  {}
func (inertIntersectionObserver) Disconnect()            {}
func (inertIntersectionObserver) TakeRecords() []dom.IntersectionObserverEntry {
	return nil
}

// inertResizeObserver observes nothing; it stands in when a fixture has no pipeline.
type inertResizeObserver struct{}

var _ dom.ResizeObserver = inertResizeObserver{}

func (inertResizeObserver) Observe(dom.Element, dom.ResizeObserverOptions) {}
func (inertResizeObserver) Unobserve(dom.Element)                          {}
func (inertResizeObserver) Disconnect()                                    {}

var _ dom.Host = (*StandaloneHost)(nil)
var _ internaldom.Runtime = (*StandaloneHost)(nil)

// NewStandaloneHost prepares a binding without installing it on doc.
func NewStandaloneHost(
	doc dom.Document,
	owner internaldom.Loop,
	scope internaldom.CallbackScope,
) *StandaloneHost {
	h := &StandaloneHost{
		Manager: focus.NewManager(doc, nil),
		doc:     doc,
		owner:   owner,
		Scope:   scope,
	}
	h.Realm = internaldom.NewRealm(h.AssertInTask, h.DispatchState, h.schedule)

	return h
}

func (h *StandaloneHost) schedule(d time.Duration, fn func()) {
	h.timeouts.Add(h.now.Add(max(0, d)), fn)
}

// Advance moves the fixture's clock and delivers due tasks on its owner.
// Without a scheduler the test goroutine serves as the host loop.
func (h *StandaloneHost) Advance(d time.Duration) {
	h.AssertInTask()
	h.now = h.now.Add(d)
	if h.owner == nil {
		h.timeouts.Drain(h.now, func(fn func()) { fn() })
	} else if !h.owner.IsClosed() {
		h.timeouts.Drain(h.now, h.owner.Scheduler().QueueMacrotask)
	}
}

func (h *StandaloneHost) Host() dom.Host {
	if h.Unavailable {
		return nil
	}
	if h.Public != nil {
		return h.Public
	}

	return h
}

func (h *StandaloneHost) Loop() internaldom.Loop {
	if h.Unavailable {
		return nil
	}

	return h.owner
}

// NewResizeObserver delegates to ResizeObservers, or returns an inert observer.
func (h *StandaloneHost) NewResizeObserver(cb dom.ResizeObserverCallback) dom.ResizeObserver {
	if h.ResizeObservers == nil {
		return inertResizeObserver{}
	}

	return h.ResizeObservers(cb)
}

// NewIntersectionObserver delegates to IntersectionObservers, or returns an
// inert observer.
func (h *StandaloneHost) NewIntersectionObserver(
	cb dom.IntersectionObserverCallback,
	options dom.IntersectionObserverInit,
) (dom.IntersectionObserver, error) {
	if h.IntersectionObservers == nil {
		return inertIntersectionObserver{}, nil
	}

	return h.IntersectionObservers(cb, options)
}

// NewMutationObserver creates an observer of the fixture's document.
func (h *StandaloneHost) NewMutationObserver(cb dom.MutationCallback) dom.MutationObserver {
	return internaldom.NewMutationObserver(h.doc, cb)
}

func (h *StandaloneHost) Document() dom.Document               { return h.doc }
func (h *StandaloneHost) CaretLayout() internaldom.CaretLayout { return h.TextGeometry }

// Geometry returns LayoutSource as CSSOM View geometry, or nil without one.
func (h *StandaloneHost) Geometry() internaldom.Geometry {
	if h.LayoutSource == nil {
		return nil
	}

	return h.LayoutSource
}

// ViewportSize returns the LayoutSource viewport, or the zero size.
func (h *StandaloneHost) ViewportSize() geom.Size {
	if h.LayoutSource == nil {
		return geom.Size{}
	}

	return h.LayoutSource.ViewportSize()
}

func (h *StandaloneHost) IsUserSelectable(n dom.Node) bool {
	return h.Selectable == nil || h.Selectable(n)
}

// SetPointerCapture reports no active pointer unless Capture is installed.
func (h *StandaloneHost) SetPointerCapture(el dom.Element, pointerID int32) error {
	if h.Capture == nil {
		return fmt.Errorf("pointer %d is not active: %w", pointerID, dom.NotFoundError)
	}

	return h.Capture.SetPointerCapture(el, pointerID)
}

// ReleasePointerCapture reports no active pointer unless Capture is installed.
func (h *StandaloneHost) ReleasePointerCapture(el dom.Element, pointerID int32) error {
	if h.Capture == nil {
		return fmt.Errorf("pointer %d is not active: %w", pointerID, dom.NotFoundError)
	}

	return h.Capture.ReleasePointerCapture(el, pointerID)
}

// HasPointerCapture is false unless Capture is installed.
func (h *StandaloneHost) HasPointerCapture(el dom.Element, pointerID int32) bool {
	return h.Capture != nil && h.Capture.HasPointerCapture(el, pointerID)
}

// PointerCaptureLeaving forwards to Capture when installed.
func (h *StandaloneHost) PointerCaptureLeaving(subtree dom.Node) {
	if h.Capture != nil {
		h.Capture.PointerCaptureLeaving(subtree)
	}
}

// ShowPopover forwards to Popovers, or reports an unsupported host.
func (h *StandaloneHost) ShowPopover(el dom.Element, opts dom.PopoverOptions) error {
	if h.Popovers == nil {
		return fmt.Errorf("showPopover: host has no popovers: %w", dom.NotSupportedError)
	}

	return h.Popovers.ShowPopover(el, opts)
}

// HidePopover forwards to Popovers and does nothing without it.
func (h *StandaloneHost) HidePopover(el dom.Element) error {
	if h.Popovers == nil {
		return nil
	}

	return h.Popovers.HidePopover(el)
}

// TogglePopover forwards to Popovers, or reports an unsupported host.
func (h *StandaloneHost) TogglePopover(
	el dom.Element,
	opts dom.TogglePopoverOptions,
) (bool, error) {
	if h.Popovers == nil {
		return false, fmt.Errorf("togglePopover: host has no popovers: %w", dom.NotSupportedError)
	}

	return h.Popovers.TogglePopover(el, opts)
}

// IsPopoverOpen is false unless Popovers is installed.
func (h *StandaloneHost) IsPopoverOpen(el dom.Element) bool {
	return h.Popovers != nil && h.Popovers.IsPopoverOpen(el)
}

// PopoverSource is nil unless Popovers is installed.
func (h *StandaloneHost) PopoverSource(el dom.Element) dom.Element {
	if h.Popovers == nil {
		return nil
	}

	return h.Popovers.PopoverSource(el)
}

// PopoverLeaving forwards to Popovers when installed.
func (h *StandaloneHost) PopoverLeaving(subtree dom.Node) {
	if h.Popovers != nil {
		h.Popovers.PopoverLeaving(subtree)
	}
}

// BindFocus installs the host on its document through the focus manager.
func (h *StandaloneHost) BindFocus() *focus.Manager {
	h.Manager.BindHost(h)

	return h.Manager
}

func (h *StandaloneHost) RequestAnimationFrame(func(time.Time)) func() {
	return func() {}
}

// AriaNotify records the announcement for Announcements.
func (h *StandaloneHost) AriaNotify(announcement string, opts dom.AriaNotifyOptions) {
	h.announceMu.Lock()
	defer h.announceMu.Unlock()

	h.announcements = append(h.announcements, Announcement{Text: announcement, Options: opts})
}

// Announcements returns a snapshot of recorded announcements in order.
func (h *StandaloneHost) Announcements() []Announcement {
	h.announceMu.Lock()
	defer h.announceMu.Unlock()

	return append([]Announcement(nil), h.announcements...)
}

func (h *StandaloneHost) AssertInTask() {
	if h.Scope != nil {
		h.Scope.AssertInTask()
	}
}

func (h *StandaloneHost) DispatchState() internaldom.DispatchState {
	state := internaldom.DispatchState{DispatchScratch: &h.scratch, Scope: h.Scope}
	if h.owner != nil {
		state.Context = scheduler.WithTask(context.Background(), h.owner.Scheduler())
	}

	return state
}

func (h *StandaloneHost) DispatchEvent(ev event.Event) bool {
	return internaldom.DispatchLocal(h.DispatchState(), ev, h)
}

func (h *StandaloneHost) Scrolled(node dom.Node, from, to geom.Point) {
	if h.Changes != nil {
		h.Changes.Scrolled(node, from, to)
	}
}

func (h *StandaloneHost) SelectionChanged(doc dom.Document) {
	if h.Changes != nil {
		h.Changes.SelectionChanged(doc)
	}
}
