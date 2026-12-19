package dom

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
)

// ScrollSteps queues scroll notifications for a rendering update.
type ScrollSteps interface {
	QueueScroll(func())
}

type callbackScope interface {
	// AssertInTask rejects calls from any goroutine during idle periods in kitestrict builds.
	AssertInTask()
	// InvokeListener runs a listener on the owning loop and checkpoints its microtasks.
	InvokeListener(event.Listener, event.Event)
}

// HostLoop binds the host's task queue to its event and layout services.
type HostLoop struct {
	dom.Loop
	Dispatcher *Dispatcher
	Layout     dom.Layout
}

// StandaloneHost supplies services for documents without a port engine.
type StandaloneHost struct {
	event.Target
	HostLoop
	doc dom.Document
}

var _ dom.Loop = (*HostLoop)(nil)
var _ dom.Host = (*StandaloneHost)(nil)

// NewStandaloneHost binds an optional queue and listener scope to a document.
func NewStandaloneHost(doc dom.Document, loop dom.Loop, scope callbackScope) *StandaloneHost {
	h := &StandaloneHost{doc: doc}
	h.HostLoop = HostLoop{Loop: loop, Dispatcher: &Dispatcher{Scope: scope, Host: h}}

	return h
}

// Document returns the standalone tree.
func (h *StandaloneHost) Document() dom.Document { return h.doc }

// Layout returns the fixture's geometry provider.
func (h *StandaloneHost) Layout() dom.Layout { return h.HostLoop.Layout }

// Loop returns the standalone host's services.
func (h *StandaloneHost) Loop() dom.Loop { return &h.HostLoop }

// ResetHostForTest clears the host link only for fixtures simulating host
// loss. The test must have exclusive access to the document and its loop.
func ResetHostForTest(doc dom.Document) {
	d := doc.(*Document)
	d.assertMutable()
	d.host = nil
}

// LoopFor reads the host's immutable scheduling link without entering the DOM.
func LoopFor(doc dom.Document) dom.Loop {
	if services := servicesFor(doc); services != nil {
		return services.Loop
	}

	return nil
}

func servicesFor(doc dom.Document) *HostLoop {
	d, ok := doc.(*Document)
	if !ok || d == nil {
		return nil
	}

	if host, ok := d.host.(interface{ Loop() dom.Loop }); ok {
		loop, _ := host.Loop().(*HostLoop)

		return loop
	}

	return nil
}

func dispatcherOf(doc dom.Document) *Dispatcher {
	if loop := servicesFor(doc); loop != nil {
		return loop.Dispatcher
	}

	return nil
}
