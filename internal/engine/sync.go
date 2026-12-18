package engine

import (
	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/render"
)

type treeState struct {
	wakePaint func()
	renderMap map[dom.Node]render.Object
	syncStack []syncTask
	diffMaps  []map[render.Object]struct{}
	diffDepth int
}

// SetPaintWakeup schedules a frame for retained content changes on the loop.
func (p *Pipeline[S, C, Surf]) SetPaintWakeup(wake func()) {
	p.wakePaint = wake
}

type syncTask struct {
	node dom.Node
	ro   render.Object
}

// syncRenderTree walks the logical DOM and ensures the render tree matches
// its structure.
func (p *Pipeline[S, C, Surf]) syncRenderTree(rootNode dom.Node, rootRO render.Object) {
	p.syncStack = append(p.syncStack[:0], syncTask{node: rootNode, ro: rootRO})

	for len(p.syncStack) > 0 {
		idx := len(p.syncStack) - 1
		task := p.syncStack[idx]
		p.syncStack[idx] = syncTask{}
		p.syncStack = p.syncStack[:idx]

		dn := internaldom.AsDirty(task.node)
		if dn.NeedsSync() {
			p.syncDirtyNode(task)
		} else {
			if dn.NeedsScrollSync() {
				task.ro.MarkDirty(render.DirtyScroll)
			}
			if dn.ChildNeedsSync() {
				p.queueSyncChildren(task)
			}
		}
		dn.ClearSyncFlags()
	}
}

func (p *Pipeline[S, C, Surf]) syncOverlays(d dom.Document) {
	if !hasOverlays(d) {
		p.View.SetOverlays(nil)
		return
	}
	var overlayROs []render.Object
	if ol, ok := d.(overlayList); ok {
		n := ol.NumOverlays()
		overlayROs = make([]render.Object, 0, n)
		for i := range n {
			overlayEl := ol.OverlayAt(i)
			childRO := p.RenderObject(overlayEl)
			if childRO == nil {
				childRO = p.CreateSubtree(overlayEl)
			}

			// If the child was already there, it might still need internal sync.
			dn := internaldom.AsDirty(overlayEl)
			if dn.NeedsSync() || dn.ChildNeedsSync() {
				p.syncRenderTree(overlayEl, childRO)
			}

			overlayROs = append(overlayROs, childRO)
		}
	} else {
		overlayROs = p.collectOverlaysSlow(d)
	}
	p.View.SetOverlays(overlayROs)
}

//go:noinline
func (p *Pipeline[S, C, Surf]) collectOverlaysSlow(d dom.Document) []render.Object {
	var overlayROs []render.Object
	for overlayEl := range d.Overlays() {
		childRO := p.RenderObject(overlayEl)
		if childRO == nil {
			childRO = p.CreateSubtree(overlayEl)
		}

		// If the child was already there, it might still need internal sync.
		dn := internaldom.AsDirty(overlayEl)
		if dn.NeedsSync() || dn.ChildNeedsSync() {
			p.syncRenderTree(overlayEl, childRO)
		}

		overlayROs = append(overlayROs, childRO)
	}
	return overlayROs
}

func (p *Pipeline[S, C, Surf]) diffChild(
	child dom.Node,
	parentRO render.Object,
	existing map[render.Object]struct{},
	lastRO render.Object,
) render.Object {
	if el, ok := child.(dom.Element); ok && internaldom.IsOverlay(el) {
		return lastRO
	}
	childRO := p.RenderObject(child)
	if childRO == nil {
		childRO = p.createSubtree(child)
	}

	delete(existing, childRO)

	// Ensure correct position in render tree.
	if childRO.Parent() != parentRO || childRO.PreviousSibling() != lastRO {
		render.Unlink(childRO)
		var before render.Object
		if lastRO == nil {
			before = parentRO.FirstChild()
		} else {
			before = lastRO.NextSibling()
		}
		parentRO.InsertChild(childRO, before)
	}

	// If the child was already there, it might still need internal sync.
	// If it was just created, CreateSubtree already synced its children.
	dn := internaldom.AsDirty(child)
	if dn.NeedsSync() || dn.ChildNeedsSync() {
		p.syncStack = append(p.syncStack, syncTask{node: child, ro: childRO})
	}

	return childRO
}

// diffChildren synchronizes the children of n into the render object ro.
func (p *Pipeline[S, C, Surf]) diffChildren(n dom.Node, parentRO render.Object) {
	if _, replaced := parentRO.(*render.Replaced); replaced {
		return
	}
	// Get or create a map for the current depth
	if p.diffDepth >= len(p.diffMaps) {
		p.diffMaps = append(p.diffMaps, make(map[render.Object]struct{}))
	}
	existing := p.diffMaps[p.diffDepth]
	p.diffDepth++
	defer func() {
		clear(existing)
		p.diffDepth--
	}()

	for childRO := parentRO.FirstChild(); childRO != nil; childRO = childRO.NextSibling() {
		existing[childRO] = struct{}{}
	}

	var lastRO render.Object
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		lastRO = p.diffChild(child, parentRO, existing, lastRO)
	}
	if el, ok := n.(dom.Element); ok {
		if uaRoot := internaldom.UARoot(el); uaRoot != nil {
			for child := uaRoot.FirstChild(); child != nil; child = child.NextSibling() {
				lastRO = p.diffChild(child, parentRO, existing, lastRO)
			}
		}
	}

	// Remove orphaned render objects.
	for orphaned := range existing {
		p.ForgetSubtree(orphaned)
		render.Unlink(orphaned)
	}
}

// ForgetSubtree removes the subtree's node associations.
func (p *Pipeline[S, C, Surf]) ForgetSubtree(ro render.Object) {
	if ro == nil {
		return
	}
	for child := ro.FirstChild(); child != nil; child = child.NextSibling() {
		p.ForgetSubtree(child)
	}
	if r, ok := ro.(*render.Replaced); ok {
		r.Source.Bind(nil)
	}
	if ln := ro.LogicalNode(); ln != nil {
		p.SetRenderObject(ln, nil)
		p.Resolver.Invalidate(ln)
	}
}

// CreateSubtree creates a new render object for the given logical node.
// It also recursively creates render objects for any existing children.
func (p *Pipeline[S, C, Surf]) CreateSubtree(n dom.Node) render.Object {
	pending := len(p.syncStack)
	ro := p.createSubtree(n)
	clear(p.syncStack[pending:])
	p.syncStack = p.syncStack[:pending]
	return ro
}

func (p *Pipeline[S, C, Surf]) createSubtree(n dom.Node) render.Object {
	var ro render.Object

	if n.Kind() == dom.KindText {
		ro = render.NewText(n, n.EventTarget())
	} else if source, ok := internaldom.Unwrap(n).(*internaldom.Replaced); ok {
		ro = render.NewReplaced(n, source, p.wakePaint)
	} else if cp := unwrapProvider(n); cp != nil {
		ro = cp.CreateRenderObject()
	} else if overlay, ok := n.(dom.AnchoredOverlay); ok {
		ro = render.NewOverlay(overlay, p.layout.LayoutBounds)
	} else {
		// Fallback for nodes that don't implement CustomObjectProvider.
		ro = render.NewBox(n, n.EventTarget())
	}

	p.SetRenderObject(n, ro)

	// Mark elements style-dirty so they get resolved in the next phase.
	if de := internaldom.AsDirtyElement(n); de != nil {
		de.MarkStyleDirty()
	}

	// Notify logical node of creation.
	if h, ok := n.(render.RenderObjectHook); ok {
		h.OnRenderObjectCreated(ro)
	}

	// Recursively build render subtree for existing DOM children
	// (using LayoutChildren so UA subtrees are included).
	p.diffChildren(n, ro)

	return ro
}

func unwrapProvider(n dom.Node) render.CustomObjectProvider {
	if n == nil {
		return nil
	}
	if cp, ok := n.(render.CustomObjectProvider); ok {
		return cp
	}
	return unwrapProvider(internaldom.Unwrap(n))
}

// RenderObject looks up the render object associated with n.
func (p *Pipeline[S, C, Surf]) RenderObject(n dom.Node) render.Object {
	if n == nil {
		return nil
	}

	curr := n
	for {
		if u := internaldom.Unwrap(curr); u != nil && u != curr {
			curr = u
		} else {
			break
		}
	}
	return p.renderMap[curr]
}

// SetRenderObject associates n with ro or clears the association for nil ro.
func (p *Pipeline[S, C, Surf]) SetRenderObject(n dom.Node, ro render.Object) {
	if n == nil {
		return
	}

	curr := n
	for {
		if u := internaldom.Unwrap(curr); u != nil && u != curr {
			curr = u
		} else {
			break
		}
	}

	if ro == nil {
		delete(p.renderMap, curr)
	} else {
		if p.renderMap == nil {
			p.renderMap = make(map[dom.Node]render.Object)
		}
		p.renderMap[curr] = ro
	}
}

func (p *Pipeline[S, C, Surf]) syncDocument() {
	if checkTasks {
		defer internaldom.EnterPhase(p.Document, internaldom.Sync)()
	}
	p.syncRenderTree(p.Document, p.View)
	p.syncOverlays(p.Document)
}

// EnsureFreshLayout updates geometry for a synchronous document query.
func (p *Pipeline[S, C, Surf]) EnsureFreshLayout() {
	if p.active {
		return
	}
	if doc, ok := p.Document.(*internaldom.Document); ok && doc.Mutating() {
		return
	}

	needsSync, needsStyle := p.pendingDOMWork()
	const styleFlags = render.DirtyStyle | render.ChildNeedsStyle
	const layoutFlags = styleFlags | render.DirtyLayout | render.ChildNeedsLayout
	if !needsSync && !needsStyle && !p.View.HasDirty(layoutFlags) {
		return
	}
	p.active = true
	defer func() { p.active = false }()
	if needsSync {
		p.syncDocument()
		_, needsStyle = p.pendingDOMWork()
	}
	if needsStyle || p.View.HasDirty(layoutFlags) {
		p.Style()
		p.Layout(p.Tracer.Load())
	}
}

type overlayCounter interface {
	NumOverlays() int
}

type overlayList interface {
	NumOverlays() int
	OverlayAt(i int) dom.Element
}

func hasOverlays(doc dom.Document) bool {
	if c, ok := doc.(overlayCounter); ok {
		return c.NumOverlays() > 0
	}
	return true
}

func (p *Pipeline[S, C, Surf]) pendingDOMWork() (needsSync, needsStyle bool) {
	root := internaldom.AsDirty(p.Document)
	needsSync = root.NeedsSync() || root.ChildNeedsSync()
	needsStyle = root.HasDirtyStyleChild()
	if ol, ok := p.Document.(overlayList); ok {
		n := ol.NumOverlays()
		for i := range n {
			overlay := internaldom.AsDirty(ol.OverlayAt(i))
			needsSync = needsSync || overlay.NeedsSync() || overlay.ChildNeedsSync()
			needsStyle = needsStyle || overlay.HasDirtyStyleChild()
		}
		return needsSync, needsStyle
	}
	if hasOverlays(p.Document) {
		ovSync, ovStyle := pendingOverlayWorkSlow(p.Document)
		needsSync = needsSync || ovSync
		needsStyle = needsStyle || ovStyle
	}
	return needsSync, needsStyle
}

//go:noinline
func pendingOverlayWorkSlow(doc dom.Document) (needsSync, needsStyle bool) {
	for el := range doc.Overlays() {
		overlay := internaldom.AsDirty(el)
		needsSync = needsSync || overlay.NeedsSync() || overlay.ChildNeedsSync()
		needsStyle = needsStyle || overlay.HasDirtyStyleChild()
	}
	return needsSync, needsStyle
}

//go:noinline
func (p *Pipeline[S, C, Surf]) syncDirtyOverlaysSlow(doc dom.Document) {
	for overlay := range doc.Overlays() {
		od := internaldom.AsDirty(overlay)
		if od.NeedsSync() || od.ChildNeedsSync() {
			p.syncOverlays(doc)
			return
		}
	}
}

//go:noinline
func clearOverlayStyleFlagsSlow(doc dom.Document) {
	for overlayEl := range doc.Overlays() {
		if de := internaldom.AsDirtyElement(overlayEl); de != nil {
			de.ClearDirtyStyle()
			de.ClearStyleFlags()
		}
	}
}

func (p *Pipeline[S, C, Surf]) queueChildren(parent dom.Node) {
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		if childRO := p.RenderObject(child); childRO != nil {
			p.syncStack = append(p.syncStack, syncTask{node: child, ro: childRO})
		}
	}
}

func (p *Pipeline[S, C, Surf]) queueSyncChildren(task syncTask) {
	p.queueChildren(task.node)
	if el, ok := task.node.(dom.Element); ok {
		if uaRoot := internaldom.UARoot(el); uaRoot != nil {
			p.queueChildren(uaRoot)
		}
	}
}

func (p *Pipeline[S, C, Surf]) syncDirtyNode(task syncTask) {
	if de := internaldom.AsDirtyElement(task.node); de != nil {
		de.MarkStyleDirty()
	}
	if _, ok := task.node.(dom.Document); ok {
		task.ro.MarkDirty(render.DirtyPaint)
	} else {
		task.ro.MarkDirty(render.DirtyLayout | render.DirtyPaint)
	}
	p.diffChildren(task.node, task.ro)
}
