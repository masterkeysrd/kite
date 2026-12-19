package dom

import (
	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/scheduler"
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

// Loop exposes document scheduling and teardown independently of DOM task scope.
type Loop interface {
	// Scheduler returns the document queue to callers on any goroutine.
	Scheduler() scheduler.Scheduler
	// IsClosed reports from any goroutine whether the loop rejects work.
	IsClosed() bool
	// OnStop registers fn from any goroutine for permanent shutdown.
	// The loop goroutine runs fn once in task scope so cleanup can mutate
	// the DOM. If already stopped, OnStop runs fn immediately on the
	// calling goroutine, without granting DOM access.
	OnStop(fn func())
}

// HostLoop binds the host's task queue to its event and layout services.
type HostLoop struct {
	Loop
	Dispatcher *Dispatcher
	Layout     dom.Layout
	Clipboard  clipboard.Clipboard
}

// StandaloneHost supplies services for documents without a port runtime.
type StandaloneHost struct {
	event.Target
	HostLoop
	doc dom.Document
}

var _ Loop = (*HostLoop)(nil)
var _ dom.Host = (*StandaloneHost)(nil)

// NewStandaloneHost binds an optional queue and listener scope to a document.
func NewStandaloneHost(doc dom.Document, loop Loop, scope callbackScope) *StandaloneHost {
	h := &StandaloneHost{doc: doc}
	h.HostLoop = HostLoop{Loop: loop, Dispatcher: &Dispatcher{Scope: scope, Host: h}}

	return h
}

// Document returns the standalone tree.
func (h *StandaloneHost) Document() dom.Document { return h.doc }

// Layout returns the fixture's geometry provider.
func (h *StandaloneHost) Layout() dom.Layout { return h.HostLoop.Layout }

// ResetHostForTest detaches the host and returns its services for rebinding.
// The test must have exclusive access to the document and its loop.
func ResetHostForTest(doc dom.Document) *HostLoop {
	d := doc.(*Document)
	d.assertMutable()
	services := d.services
	d.host, d.services = nil, nil

	return services
}

// LoopFor reads the host's immutable scheduling link without entering the DOM.
func LoopFor(doc dom.Document) Loop {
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

	return d.services
}

func dispatcherOf(doc dom.Document) *Dispatcher {
	if loop := servicesFor(doc); loop != nil {
		return loop.Dispatcher
	}

	return nil
}
