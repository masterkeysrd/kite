package runtime

import (
	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/engine"
)

// AccessibilityTarget is the native window that exposes the document to
// assistive technology. It is the [backend.Window] commands of the same
// names.
type AccessibilityTarget interface {
	UpdateAccessibility(a11y.Tree)
	AnnounceAccessibility(a11y.Announcement)
}

// accessibility is the window's accessibility binding. The target is set
// before the window's loop starts and read only on that loop afterwards.
type accessibility struct {
	target    AccessibilityTarget
	projector *engine.AccessibilityProjector

	// publish is publishAccessibility bound once, so AfterFrame calls it
	// without allocating a method value per frame.
	publish func()

	// observer records document mutations so unchanged frames skip the
	// projection. It is created on the first frame with the capability.
	observer dom.MutationObserver
	focused  dom.Element
	viewport geom.Size
	stale    bool
}

// BindAccessibility publishes e's accessibility tree to target after each
// frame and forwards [dom.Document.AriaNotify] announcements to it. Nothing
// is projected while the window lacks [backend.CapAccessibility], which is
// checked on every frame. Binding again, as a reopened window does, replaces
// the target and publishes the whole tree to it on the next frame.
func BindAccessibility(e *Window, target AccessibilityTarget) {
	e.a11y.target = target

	if e.a11y.projector == nil {
		e.a11y.projector = engine.NewAccessibilityProjector()
	}

	e.a11y.projector.Invalidate()
	e.a11y.stale = true

	if e.a11y.publish == nil {
		e.a11y.publish = e.publishAccessibility
	}
}

// publishAccessibility sends the tree to the target when it changed. It runs
// on the document loop after a frame.
func (e *Window) publishAccessibility() {
	if !e.a11y.enabled() || !e.Caps().Has(backend.CapAccessibility) {
		return
	}

	if !e.accessibilityStale() {
		return
	}

	tree, changed := e.a11y.projector.Project(e.doc, e.layout)
	if changed {
		e.a11y.target.UpdateAccessibility(tree)
	}
}

// accessibilityStale reports whether the document may differ from the last
// projection: it mutated, focus moved or the viewport changed. It allocates
// nothing on an unchanged frame.
func (e *Window) accessibilityStale() bool {
	state := &e.a11y

	if state.observer == nil {
		state.observer = e.NewMutationObserver(func([]dom.MutationRecord, dom.MutationObserver) {
			state.stale = true
		})

		_ = state.observer.Observe(e.doc, dom.MutationObserverInit{
			ChildList:     true,
			Attributes:    true,
			CharacterData: true,
			Subtree:       true,
		})

		state.stale = true
	}

	stale := state.stale
	focused := e.doc.ActiveElement()
	viewport := e.ViewportSize()

	stale = stale || focused != state.focused || viewport != state.viewport
	state.stale = false
	state.focused = focused
	state.viewport = viewport

	return stale
}

// AriaNotify forwards the announcement to the accessibility target. Without
// a target or [backend.CapAccessibility] it is dropped.
func (e *Window) AriaNotify(announcement string, opts dom.AriaNotifyOptions) {
	if !e.a11y.enabled() || !e.Caps().Has(backend.CapAccessibility) {
		return
	}

	e.a11y.target.AnnounceAccessibility(a11y.Announcement{
		Text:         announcement,
		HighPriority: opts.Priority == dom.AriaNotifyHigh,
	})
}

// handleAccessibilityAction runs a request from assistive technology and
// requests a frame so its effects reach the screen and the tree.
func (e *Window) handleAccessibilityAction(req a11y.ActionRequest) {
	if !e.a11y.enabled() {
		return
	}

	e.a11y.projector.HandleAction(e.doc, req)
	e.RequestFrame()
}

// refreshAccessibility forces the next frame to publish the whole tree
// again, for a window whose native bridge appeared or was replaced.
func (e *Window) refreshAccessibility() {
	if e.a11y.enabled() {
		e.a11y.projector.Invalidate()
		e.a11y.stale = true
		e.RequestFrame()
	}
}

// enabled reports whether a target is bound.
func (a *accessibility) enabled() bool { return a.target != nil }
