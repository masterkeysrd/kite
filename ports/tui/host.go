package tui

import (
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/engine"
	"github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/ports/tui/terminal"
)

type domHost struct {
	container     dom.Element
	standaloneDoc dom.Document
}

func (h domHost) Document() dom.Document {
	if h.container != nil {
		return h.container.OwnerDocument()
	}
	return h.standaloneDoc
}

var _ kitex.Host = domHost{}

func (domHost) AppendChild(p, n kitex.HostNode) { p.(dom.Node).AppendChild(n.(dom.Node)) }

func (domHost) InsertBefore(p, n, before kitex.HostNode) {
	anchor, _ := before.(dom.Node)
	p.(dom.Node).InsertBefore(n.(dom.Node), anchor)
}

func (domHost) RemoveChild(p, n kitex.HostNode) { p.(dom.Node).RemoveChild(n.(dom.Node)) }

func (domHost) ParentOf(n kitex.HostNode) kitex.HostNode { return n.(dom.Node).Parent() }

func (domHost) NextSiblingOf(n kitex.HostNode) kitex.HostNode { return n.(dom.Node).NextSibling() }

func (h domHost) Scheduler() promise.Scheduler {
	if doc := h.Document(); doc != nil && terminal.FromDocument(doc) != nil {
		return terminal.FromDocument(doc).Scheduler()
	}
	return nil
}

func (h domHost) Schedule(fn func()) {
	if s := h.Scheduler(); s != nil {
		s.QueueMacrotask(fn)
		return
	}
	fn()
}

func unwrapNode(n dom.Node) dom.Node {
	if n == nil {
		return nil
	}
	curr := n
	for {
		if u := curr.Unwrap(); u != nil && u != curr {
			curr = u
		} else {
			break
		}
	}
	return curr
}

func (domHost) SameNode(a, b kitex.HostNode) bool {
	x, _ := a.(dom.Node)
	y, _ := b.(dom.Node)
	return unwrapNode(x) == unwrapNode(y)
}
func (domHost) ReleaseNode(n kitex.HostNode)      { ClearAllSubscriptions(n.(dom.Node)) }
func (h domHost) NewText(s string) kitex.HostNode { return element.NewText(h.Document(), s) }
func (h domHost) IsClosed() bool {
	term := terminal.FromDocument(h.Document())
	return term != nil && term.IsClosed()
}
func (h domHost) PrepareRoot(onClose func()) {
	if term := terminal.FromDocument(h.Document()); term != nil {
		bindTerminalScheduler(term)
		if onClose != nil {
			term.OnClose(onClose)
		}
	}
}

type rootConfig struct {
	containerStyle style.Style
}

// RootOption configures the container mounted by CreateRoot.
type RootOption func(*rootConfig)

// WithContainerStyle replaces the container's default full-viewport style.
func WithContainerStyle(s style.Style) RootOption {
	return func(cfg *rootConfig) {
		cfg.containerStyle = s
	}
}

// CreateRoot mounts a full-viewport container and unmounts its tree when eng stops.
func CreateRoot(eng *engine.Engine, opts ...RootOption) *kitex.Root {
	if eng == nil {
		panic("tui.CreateRoot: nil engine")
	}

	cfg := rootConfig{containerStyle: style.S().Width(style.Percent(100)).Height(style.Percent(100))}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	container := element.Box().Style(cfg.containerStyle)
	eng.Mount(container)

	root := CreateRootIn(container)
	eng.OnStop(root.Unmount)

	return root
}

// CreateRootIn wraps an existing container without mounting or detaching it.
// The caller owns its lifetime. A nil container yields an inert root.
func CreateRootIn(container dom.Element) *kitex.Root {
	return kitex.CreateRoot(domHost{container: container}, container)
}

func Render(n kitex.Node, container dom.Element) {
	kitex.RenderWithHost(n, domHost{container: container}, container)
}
func Unmount(container dom.Element) { Render(nil, container) }

var (
	schedulerMu    sync.Mutex
	boundTerminals = make(map[terminal.Terminal]struct{})
)

func bindTerminalScheduler(term terminal.Terminal) {
	if term == nil || term.IsClosed() {
		return
	}

	sched := term.Scheduler()
	promise.SetScheduler(sched)

	schedulerMu.Lock()
	kitex.SetScheduler(sched)
	_, alreadyBound := boundTerminals[term]
	if !alreadyBound {
		boundTerminals[term] = struct{}{}
	}
	schedulerMu.Unlock()

	if !alreadyBound {
		term.OnClose(func() {
			unbindTerminalScheduler(term, sched)
		})
	}
}

func unbindTerminalScheduler(term terminal.Terminal, sched terminal.Scheduler) {
	schedulerMu.Lock()
	delete(boundTerminals, term)
	kitex.ClearScheduler(sched)
	schedulerMu.Unlock()
}

func Instantiate(n kitex.Node, doc dom.Document) []dom.Node {
	refs := kitex.Instantiate(domHost{standaloneDoc: doc}, n)
	out := make([]dom.Node, len(refs))
	for i, ref := range refs {
		out[i] = ref.(dom.Node)
	}
	return out
}
func Update(n kitex.Node, els []dom.Node, old kitex.Node) {
	refs := make([]kitex.HostNode, len(els))
	for i, el := range els {
		refs[i] = el
	}
	kitex.Update(n, refs, old)
}

func (domHost) PushFocusScope(node kitex.HostNode) func() {
	el, ok := node.(dom.Element)
	if !ok {
		return nil
	}
	doc := el.OwnerDocument()
	if doc == nil {
		return nil
	}
	var rawEl dom.Node = el
	for {
		if unwrapped := rawEl.Unwrap(); unwrapped != nil {
			rawEl = unwrapped
		} else {
			break
		}
	}

	domEl := rawEl.(dom.Element)
	scope := &focus.Scope{
		Root:      domEl,
		Autofocus: domEl,
	}
	doc.PushScope(scope)

	return func() {
		doc.PopScope()
	}
}

func (domHost) SetText(n kitex.HostNode, s string) { n.(*element.TextElement).SetData(s) }
