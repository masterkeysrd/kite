package runtime

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

var (
	_ inspector.Target        = (*Window)(nil)
	_ inspector.OverlayTarget = (*Window)(nil)
	_ inspector.PseudoTarget  = (*Window)(nil)
)

// DebugGrid returns the logical pixel spacing of the DevTools alignment grid, or 0 when disabled.
func (e *Window) DebugGrid() float32 {
	e.debugMu.RLock()
	step := e.debugGrid
	e.debugMu.RUnlock()
	return step
}

// SetDebugGrid sets the logical pixel spacing of the DevTools alignment grid (<= 0 disables).
func (e *Window) SetDebugGrid(stepPx float32) {
	if stepPx < 0 {
		stepPx = 0
	}
	e.debugMu.Lock()
	changed := e.debugGrid != stepPx
	e.debugGrid = stepPx
	e.debugMu.Unlock()
	if changed {
		e.tree.MarkDirty(render.DirtyPaint)
		e.RequestFrame()
	}
}

// HighlightedNode returns the DOM node currently highlighted by DevTools, or nil.
func (e *Window) HighlightedNode() dom.Node {
	e.debugMu.RLock()
	n := e.highlightedNode
	e.debugMu.RUnlock()
	return n
}

// SetHighlightedNode sets the DOM node highlighted by DevTools (nil clears the highlight).
func (e *Window) SetHighlightedNode(n dom.Node) {
	e.debugMu.Lock()
	changed := e.highlightedNode != n
	e.highlightedNode = n
	e.debugMu.Unlock()
	if changed {
		e.tree.MarkDirty(render.DirtyPaint)
		e.RequestFrame()
	}
}

// KeyForNode returns a stable session key for n, creating one on first sight.
func (e *Window) KeyForNode(n dom.Node) string {
	if n == nil {
		return ""
	}
	e.debugMu.Lock()
	defer e.debugMu.Unlock()
	if e.nodeKeys == nil {
		e.nodeKeys = make(map[dom.Node]string)
		e.nodesByKey = make(map[string]dom.Node)
	}
	if key, ok := e.nodeKeys[n]; ok {
		return key
	}
	e.nextNodeKey++
	key := fmt.Sprintf("n%d", e.nextNodeKey)
	e.nodeKeys[n] = key
	e.nodesByKey[key] = n
	return key
}

// NodeByKey resolves a session node key back to its live DOM node, or nil if absent/disconnected.
func (e *Window) NodeByKey(key string) dom.Node {
	if key == "" {
		return nil
	}
	e.debugMu.RLock()
	n := e.nodesByKey[key]
	e.debugMu.RUnlock()
	if n == nil {
		return nil
	}
	if n != e.doc && !n.IsConnected() && !internaldom.IsUANode(n) {
		return nil
	}
	return n
}

func (e *Window) pruneNodeKeys(live map[dom.Node]struct{}) {
	e.debugMu.Lock()
	for n, key := range e.nodeKeys {
		if _, ok := live[n]; !ok {
			delete(e.nodeKeys, n)
			delete(e.nodesByKey, key)
		}
	}
	for n := range e.forcedPseudo {
		if _, ok := live[n]; !ok {
			delete(e.forcedPseudo, n)
		}
	}
	if e.highlightedNode != nil {
		if _, ok := live[e.highlightedNode]; !ok {
			e.highlightedNode = nil
		}
	}
	e.debugMu.Unlock()
}

// ForcedPseudo returns the DevTools-forced pseudo-state bitmask for n.
func (e *Window) ForcedPseudo(n dom.Node) style.PseudoState {
	if n == nil {
		return style.PseudoNone
	}
	e.debugMu.RLock()
	ps := e.forcedPseudo[n]
	if ps == style.PseudoNone && !internaldom.IsUANode(n) {
		if outer := internaldom.Outer(n); outer != nil && outer != n {
			ps = e.forcedPseudo[outer]
		}
	}
	e.debugMu.RUnlock()
	return ps
}

// ForcedPseudoStates returns the canonical names of forced pseudo-states on n.
func (e *Window) ForcedPseudoStates(n dom.Node) []string {
	return e.ForcedPseudo(n).Names()
}

// SetForcedPseudoState toggles a DevTools-forced pseudo-state on n and schedules a frame.
func (e *Window) SetForcedPseudoState(n dom.Node, state string, enabled bool) {
	if n == nil {
		return
	}
	flag, ok := style.ParsePseudoState(state)
	if !ok {
		return
	}
	e.debugMu.Lock()
	cur := e.forcedPseudo[n]
	next := cur
	if enabled {
		next |= flag
	} else {
		next &^= flag
	}
	if next == cur {
		e.debugMu.Unlock()
		return
	}
	if next == style.PseudoNone {
		delete(e.forcedPseudo, n)
	} else {
		if e.forcedPseudo == nil {
			e.forcedPseudo = make(map[dom.Node]style.PseudoState)
		}
		e.forcedPseudo[n] = next
	}
	e.debugMu.Unlock()

	e.dirtyNodeAndSubtreeStyle(n)
	e.tree.MarkDirty(render.DirtyPaint)
	e.RequestFrame()
}

// ClearForcedPseudoStates removes all DevTools-forced pseudo-states and schedules a frame.
func (e *Window) ClearForcedPseudoStates() {
	e.debugMu.Lock()
	if len(e.forcedPseudo) == 0 {
		e.debugMu.Unlock()
		return
	}
	nodes := make([]dom.Node, 0, len(e.forcedPseudo))
	for n := range e.forcedPseudo {
		nodes = append(nodes, n)
	}
	clear(e.forcedPseudo)
	e.debugMu.Unlock()

	for _, n := range nodes {
		e.dirtyNodeAndSubtreeStyle(n)
	}
	e.tree.MarkDirty(render.DirtyPaint)
	e.RequestFrame()
}

func (e *Window) dirtyNodeAndSubtreeStyle(n dom.Node) {
	dirtyPath(n)
	var walk func(dom.Node)
	walk = func(cur dom.Node) {
		if d := internaldom.AsDirtyElement(cur); d != nil {
			d.MarkStyleDirty()
		}
		for child := range internaldom.LayoutChildren(cur) {
			walk(child)
		}
	}
	walk(n)
}

func (e *Window) WriteProfile(w io.Writer) error {
	if t := e.StopProfiling(); t != nil {
		return t.WriteJSON(w)
	}
	_, err := io.WriteString(w, "[]")
	return err
}

func inspectStyle(computed *style.Computed) map[string]string {
	if computed == nil {
		return nil
	}
	data, err := json.Marshal(computed)
	if err != nil {
		return nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil
	}
	result := make(map[string]string, len(fields))
	for key, value := range fields {
		if len(value) > 0 && value[0] == '"' {
			var text string
			if json.Unmarshal(value, &text) == nil {
				result[key] = text
				continue
			}
		}
		result[key] = string(value)
	}
	return result
}

func (e *Window) InspectionBounds() map[dom.Node]geom.Rect {
	bounds := e.inspectionLayoutBounds()
	result := make(map[dom.Node]geom.Rect, len(bounds))
	for n, r := range bounds {
		if ro, ok := n.(render.Object); ok {
			result[ro.LogicalNode()] = geom.Rect{
				Origin: snapshotPoint(r.Origin),
				Size:   snapshotSize(r.Size),
			}
		}
	}
	return result
}

func (e *Window) inspectionLayoutBounds() map[layout.Node]layout.Rect {
	rv := e.tree
	bounds := make(map[layout.Node]layout.Rect)
	e.computeAllBounds(rv.Fragment(), layout.Point{}, bounds)
	for _, overlay := range rv.Overlays() {
		e.computeAllBounds(overlay.Fragment(), overlay.Offset(), bounds)
	}
	return bounds
}

func (e *Window) InspectionSnapshot() *inspector.InspectorPayload {
	doc := e.Document()
	rv := e.tree

	boundsMap := e.inspectionLayoutBounds()
	liveNodes := make(map[dom.Node]struct{})

	payload := &inspector.InspectorPayload{
		DebugXRay: e.DebugXRay(),
		DOM:       e.snapshotNode(doc, boundsMap, liveNodes),
		Fragments: e.snapshotFragment(rv.Fragment(), layout.Point{X: 0, Y: 0}),
	}

	for overlayEl := range doc.Overlays() {
		payload.Overlays = append(payload.Overlays, e.snapshotNode(overlayEl, boundsMap, liveNodes))
	}

	for _, overlayRO := range rv.Overlays() {
		fragment := e.snapshotFragment(overlayRO.Fragment(), overlayRO.Offset())
		payload.OverlayFrags = append(payload.OverlayFrags, fragment)
	}

	e.pruneNodeKeys(liveNodes)
	return payload
}

func fragmentName(f *layout.Fragment) string {
	object, ok := f.Node.(render.Object)
	if !ok {
		return "Anonymous"
	}
	node, ok := object.EventTarget().(dom.Node)
	if !ok {
		return "Anonymous"
	}
	name := node.NodeName()
	if element, ok := node.(dom.Element); ok {
		if id := element.ID(); id != "" {
			name += "#" + id
		}
	}
	return name
}

func (e *Window) snapshotFragment(
	f *layout.Fragment,
	offset layout.Point,
) *inspector.FragmentSnapshot {
	if f == nil {
		return nil
	}
	s := &inspector.FragmentSnapshot{
		Name:   fragmentName(f),
		Offset: snapshotPoint(offset),
		Size:   snapshotSize(f.Size),
	}
	if len(f.Text) > 0 {
		for _, c := range f.Text {
			s.Clusters = append(s.Clusters, inspector.ClusterSnapshot{
				Text:       string(c.Bytes),
				Width:      int(c.Advance),
				BreakClass: formatBreakClass(c.BreakClass),
			})
		}
	}
	if f.BreakToken != nil {
		s.BreakToken = &inspector.BreakTokenSnapshot{ChildIndex: f.BreakToken.ChildIndex}
	}
	for _, child := range f.Children {
		s.Children = append(s.Children, e.snapshotFragment(child.Fragment, child.Offset))
	}
	return s
}

func (e *Window) computeAllBounds(
	frag *layout.Fragment,
	origin layout.Point,
	m map[layout.Node]layout.Rect,
) {
	if frag == nil {
		return
	}
	rect := layout.Rect{Origin: origin, Size: frag.Size}
	if frag.Node != nil {
		if _, ok := m[frag.Node]; !ok {
			m[frag.Node] = rect
		} else {
			existing := m[frag.Node]
			left := min(existing.Origin.X, rect.Origin.X)
			top := min(existing.Origin.Y, rect.Origin.Y)
			right := max(existing.Origin.X+existing.Size.Width, rect.Origin.X+rect.Size.Width)
			bottom := max(existing.Origin.Y+existing.Size.Height, rect.Origin.Y+rect.Size.Height)
			m[frag.Node] = layout.Rect{
				Origin: layout.Point{X: left, Y: top},
				Size:   layout.Size{Width: right - left, Height: bottom - top},
			}
		}
	}
	for _, child := range frag.Children {
		offset := child.Offset
		childOrigin := layout.Point{X: origin.X + offset.X, Y: origin.Y + offset.Y}
		e.computeAllBounds(child.Fragment, childOrigin, m)
	}
}

func (e *Window) snapshotNode(
	n dom.Node,
	boundsMap map[layout.Node]layout.Rect,
	liveNodes map[dom.Node]struct{},
) *inspector.NodeSnapshot {
	if liveNodes != nil {
		liveNodes[n] = struct{}{}
	}
	s := &inspector.NodeSnapshot{
		Key:         e.KeyForNode(n),
		Kind:        n.Kind().String(),
		Name:        n.NodeName(),
		IsUA:        internaldom.IsUANode(n),
		TextContent: n.TextContent(),
	}
	if el, ok := n.(dom.Element); ok {
		s.ID = el.ID()
		s.Class = el.Class()
		s.ScrollX, s.ScrollY = el.Scroll()
		if d, ok := el.(dom.Disableable); ok {
			s.Disabled = d.IsDisabled()
		}
		s.States = port.ResolvePseudoState(n, e).Names()
		s.ForcedStates = e.ForcedPseudoStates(n)
	}
	if n.Kind() == dom.KindText {
		if tn, ok := n.(dom.TextNode); ok {
			s.Text = tn.Data()
		}
	}
	if ro := e.pipeline.RenderObject(n); ro != nil {
		c, _ := ro.Computed().(*style.Computed)
		s.Computed = inspectStyle(c)
		if sp, ok := n.(style.StyledElement); ok {
			s.Default, _ = sp.DefaultStyle().MarshalJSON()
			s.Raw, _ = sp.RawStyle().MarshalJSON()
			s.Intrinsic, _ = sp.IntrinsicStyle().MarshalJSON()
		} else if outer, ok := internaldom.Outer(n).(style.StyledElement); ok && !s.IsUA {
			s.Default, _ = outer.DefaultStyle().MarshalJSON()
			s.Raw, _ = outer.RawStyle().MarshalJSON()
			s.Intrinsic, _ = outer.IntrinsicStyle().MarshalJSON()
		}
		if rect, ok := boundsMap[ro]; ok {
			s.Rect = geom.Rect{Origin: snapshotPoint(rect.Origin), Size: snapshotSize(rect.Size)}
		}
		if frag := ro.Fragment(); frag != nil {
			s.Fragment = e.snapshotFragment(frag, boundsMap[ro].Origin)
		}
	}
	for child := range internaldom.LayoutChildren(n) {
		s.Children = append(s.Children, e.snapshotNode(child, boundsMap, liveNodes))
	}
	return s
}

func formatBreakClass(c layout.BreakClass) string {
	switch c {
	case layout.BreakNone:
		return "None"
	case layout.BreakSoft:
		return "Soft"
	case layout.BreakMandatory:
		return "Mandatory"
	case layout.BreakAnywhere:
		return "Anywhere"
	default:
		return "Unknown"
	}
}

func snapshotPoint(p layout.Point) geom.Point {
	return geom.Point{X: port.UnitToPx(p.X), Y: port.UnitToPx(p.Y)}
}

func snapshotSize(s layout.Size) geom.Size {
	return geom.Size{Width: port.UnitToPx(s.Width), Height: port.UnitToPx(s.Height)}
}

func (e *Window) InspectionLookup() func(any) (string, any) {
	bounds := e.InspectionBounds()
	return func(value any) (string, any) {
		n, ok := value.(dom.Node)
		if !ok {
			return "", nil
		}
		r, ok := bounds[n]
		if !ok {
			return "", nil
		}
		var id string
		if el, ok := n.(dom.Element); ok {
			id = el.ID()
		}
		key := fmt.Sprintf("%s:%s:%s:%g,%g",
			n.Kind().String(), n.NodeName(), id, r.Origin.X, r.Origin.Y,
		)
		return key, r
	}
}
