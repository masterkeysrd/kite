package dom

import (
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

type testHost struct {
	Target
	doc        dom.Document
	geometry   Geometry
	selectable func(dom.Node) bool
	record     func(dom.Element)
	scratch    DispatchScratch
	now        time.Time
	timeouts   Timeouts
	captureOut []dom.Node
}

func (h *testHost) realm() Realm {
	return NewRealm(h.AssertInTask, h.DispatchState, func(d time.Duration, fn func()) {
		h.timeouts.Add(h.now.Add(d), fn)
	})
}

func (h *testHost) NewEventTarget() dom.EventTarget { return h.realm().NewEventTarget() }

type inertCloseWatcher struct{ dom.EventTarget }

func (inertCloseWatcher) RequestClose() {}
func (inertCloseWatcher) Close()        {}
func (inertCloseWatcher) Destroy()      {}

func (h *testHost) NewCloseWatcher(dom.CloseWatcherOptions) dom.CloseWatcher {
	return inertCloseWatcher{EventTarget: h.NewEventTarget()}
}

func (h *testHost) NewAbortController() dom.AbortController {
	return h.realm().NewAbortController()
}

func (h *testHost) AbortedSignal(reason ...error) dom.AbortSignal {
	return h.realm().AbortedSignal(reason...)
}

func (h *testHost) TimeoutSignal(d time.Duration) dom.AbortSignal {
	return h.realm().TimeoutSignal(d)
}

func (h *testHost) AnySignal(signals ...dom.AbortSignal) dom.AbortSignal {
	return h.realm().AnySignal(signals...)
}

func (h *testHost) NewMutationObserver(cb dom.MutationCallback) dom.MutationObserver {
	return NewMutationObserver(h.doc, cb)
}

type inertResizeObserver struct{}

func (inertResizeObserver) Observe(dom.Element, dom.ResizeObserverOptions) {}
func (inertResizeObserver) Unobserve(dom.Element)                          {}
func (inertResizeObserver) Disconnect()                                    {}

func (h *testHost) NewResizeObserver(dom.ResizeObserverCallback) dom.ResizeObserver {
	return inertResizeObserver{}
}

type inertIntersectionObserver struct{}

func (inertIntersectionObserver) Root() dom.Node {
	return nil
}

func (inertIntersectionObserver) RootMargin() geom.Edges {
	return geom.Edges{}
}

func (inertIntersectionObserver) Thresholds() []float32 {
	return []float32{0}
}

func (inertIntersectionObserver) Observe(dom.Element) {}

func (inertIntersectionObserver) Unobserve(dom.Element) {}

func (inertIntersectionObserver) Disconnect() {}

func (inertIntersectionObserver) TakeRecords() []dom.IntersectionObserverEntry {
	return nil
}

func (h *testHost) NewIntersectionObserver(
	dom.IntersectionObserverCallback,
	dom.IntersectionObserverInit,
) (dom.IntersectionObserver, error) {
	return inertIntersectionObserver{}, nil
}

func (h *testHost) advance(d time.Duration) {
	h.now = h.now.Add(d)
	h.timeouts.Drain(h.now, func(fn func()) { fn() })
}

var _ Runtime = (*testHost)(nil)
var _ dom.Host = (*testHost)(nil)

func (h *testHost) Host() dom.Host           { return h }
func (h *testHost) Document() dom.Document   { return h.doc }
func (h *testHost) CaretLayout() CaretLayout { return nil }

func (h *testHost) ViewportSize() geom.Size {
	if h.geometry == nil {
		return geom.Size{}
	}

	return h.geometry.ViewportSize()
}

func (h *testHost) Geometry() Geometry {
	if h.geometry == nil {
		return nil
	}

	return h.geometry
}

func (h *testHost) IsUserSelectable(n dom.Node) bool {
	return h.selectable == nil || h.selectable(n)
}
func (h *testHost) RequestFocus(el dom.Element)    { h.record(el) }
func (h *testHost) FocusLeaving(dom.Node)          { h.record(nil) }
func (*testHost) FocusNext() bool                  { return false }
func (*testHost) FocusPrev() bool                  { return false }
func (*testHost) NavigateFocus(dom.Direction) bool { return false }
func (*testHost) PushScope(*dom.FocusScope)        {}
func (*testHost) PopScope()                        {}
func (*testHost) ActiveScope() *dom.FocusScope     { return nil }
func (*testHost) Loop() Loop                       { return nil }

func (*testHost) SetPointerCapture(dom.Element, int32) error {
	return dom.NotFoundError
}

func (*testHost) ReleasePointerCapture(dom.Element, int32) error {
	return dom.NotFoundError
}

func (*testHost) HasPointerCapture(dom.Element, int32) bool { return false }

func (*testHost) ShowPopover(dom.Element, dom.PopoverOptions) error { return nil }
func (*testHost) HidePopover(dom.Element) error                     { return nil }
func (*testHost) TogglePopover(dom.Element, dom.TogglePopoverOptions) (bool, error) {
	return false, nil
}
func (*testHost) IsPopoverOpen(dom.Element) bool        { return false }
func (*testHost) PopoverSource(dom.Element) dom.Element { return nil }
func (*testHost) PopoverLeaving(dom.Node)               {}
func (h *testHost) PointerCaptureLeaving(n dom.Node) {
	h.captureOut = append(h.captureOut, n)
}

func (*testHost) AssertInTask()                                {}
func (*testHost) Scrolled(dom.Node, geom.Point, geom.Point)    {}
func (*testHost) SelectionChanged(dom.Document)                {}
func (*testHost) RequestAnimationFrame(func(time.Time)) func() { return func() {} }
func (*testHost) AriaNotify(string, dom.AriaNotifyOptions)     {}

func (h *testHost) DispatchState() DispatchState {
	return DispatchState{DispatchScratch: &h.scratch}
}
