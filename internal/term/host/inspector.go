package host

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/devtools/inspector"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/style"
)

var (
	_ inspector.Target          = (*Terminal)(nil)
	_ inspector.HighlightTarget = (*Terminal)(nil)
	_ inspector.MouseModeTarget = (*Terminal)(nil)
	_ inspector.PseudoTarget    = (*Terminal)(nil)
)

// HighlightedNode returns the DOM node currently highlighted by DevTools, or nil.
func (e *Terminal) HighlightedNode() dom.Node {
	e.debugMu.RLock()
	n := e.highlightedNode
	e.debugMu.RUnlock()
	return n
}

// SetHighlightedNode sets the DOM node highlighted by DevTools (nil clears the highlight).
func (e *Terminal) SetHighlightedNode(n dom.Node) {
	e.debugMu.Lock()
	changed := e.highlightedNode != n
	e.highlightedNode = n
	e.debugMu.Unlock()
	if changed {
		if e.renderView != nil {
			e.renderView.MarkDirty(render.DirtyPaint)
		}
		e.RequestFrame()
	}
}

// SetPickerMouseTracking temporarily forces MouseModeTrack while DevTools
// element picker mode is active, restoring the application's configured mouse
// mode when disabled.
func (e *Terminal) SetPickerMouseTracking(enabled bool) {
	e.debugMu.Lock()
	if e.pickerMouseTrack == enabled {
		e.debugMu.Unlock()
		return
	}
	e.pickerMouseTrack = enabled
	mode := e.mouseMode
	if enabled {
		mode = MouseModeTrack
	}
	e.debugMu.Unlock()
	if setter, ok := e.backend.(backend.MouseModeSetter); ok {
		setter.SetMouseMode(backend.MouseSupport(mode))
	}
}

// EffectiveMouseMode reports the active mouse reporting level, accounting for
// temporary DevTools picker motion tracking.
func (e *Terminal) EffectiveMouseMode() MouseMode {
	e.debugMu.RLock()
	tracking := e.pickerMouseTrack
	mode := e.mouseMode
	e.debugMu.RUnlock()
	if tracking {
		return MouseModeTrack
	}
	return mode
}

func (e *Terminal) styleSpecOptions() term.StyleSpecOptions {
	return term.StyleSpecOptions{
		ForcedPseudo:   e.ForcedPseudo,
		IsFocusVisible: e.isFocusVisible,
	}
}

func (e *Terminal) isFocusVisible(n dom.Node) bool {
	if e.focusManager == nil || n == nil || dom.IsUANode(n) {
		return false
	}
	cf := e.focusManager.Current()
	if cf == nil || e.focusManager.Reason() != focus.ReasonKeyboard {
		return false
	}
	et := n.EventTarget()
	return cf == n || (et != nil && (cf == et || cf.EventTarget() == et)) || cf == internaldom.Outer(n)
}

// KeyForNode returns a stable session key for n, creating one on first sight.
func (e *Terminal) KeyForNode(n dom.Node) string {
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
func (e *Terminal) NodeByKey(key string) dom.Node {
	if key == "" {
		return nil
	}
	e.debugMu.RLock()
	n := e.nodesByKey[key]
	e.debugMu.RUnlock()
	if n == nil {
		return nil
	}
	if n != e.document && !n.IsConnected() && !dom.IsUANode(n) {
		return nil
	}
	return n
}

func (e *Terminal) pruneNodeKeys(live map[dom.Node]struct{}) {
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
func (e *Terminal) ForcedPseudo(n dom.Node) style.PseudoState {
	if n == nil {
		return style.PseudoNone
	}
	e.debugMu.RLock()
	ps := e.forcedPseudo[n]
	if ps == style.PseudoNone && !dom.IsUANode(n) {
		if outer := internaldom.Outer(n); outer != nil && outer != n {
			ps = e.forcedPseudo[outer]
		}
	}
	e.debugMu.RUnlock()
	return ps
}

// ForcedPseudoStates returns the canonical names of forced pseudo-states on n.
func (e *Terminal) ForcedPseudoStates(n dom.Node) []string {
	return e.ForcedPseudo(n).Names()
}

// SetForcedPseudoState toggles a DevTools-forced pseudo-state on n and schedules a frame.
func (e *Terminal) SetForcedPseudoState(n dom.Node, state string, enabled bool) {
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
	if e.renderView != nil {
		e.renderView.MarkDirty(render.DirtyPaint)
	}
	e.RequestFrame()
}

// ClearForcedPseudoStates removes all DevTools-forced pseudo-states and schedules a frame.
func (e *Terminal) ClearForcedPseudoStates() {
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
	if e.renderView != nil {
		e.renderView.MarkDirty(render.DirtyPaint)
	}
	e.RequestFrame()
}

func (e *Terminal) dirtyNodeAndSubtreeStyle(n dom.Node) {
	for cur := n; cur != nil; cur = cur.Parent() {
		if d := internaldom.AsDirtyElement(cur); d != nil {
			d.MarkStyleDirty()
		}
	}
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

func (e *Terminal) WriteProfile(w io.Writer) error {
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

func (e *Terminal) InspectionBounds() map[dom.Node]geom.Rect {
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
func (e *Terminal) inspectionLayoutBounds() map[layout.Node]layout.Rect {
	rv := e.renderView
	bounds := make(map[layout.Node]layout.Rect)
	e.computeAllBounds(rv.Fragment(), layout.Point{}, bounds)
	for _, overlay := range rv.Overlays() {
		e.computeAllBounds(overlay.Fragment(), overlay.Offset(), bounds)
	}
	return bounds
}

// InspectWindow reports that terminals have no GFX surface on the loop.
func (e *Terminal) InspectWindow(done func(*inspector.Window)) { done(nil) }

// InspectionFrame reports presentation progress and immediate work on the loop.
func (e *Terminal) InspectionFrame() (uint64, bool) {
	return e.presentCount, e.loop.Idle()
}

// Repaint forces a full repaint from the document loop.
func (e *Terminal) Repaint() {
	e.renderView.MarkDirty(render.DirtyPaint)
	e.RequestFrame()
}

func (e *Terminal) InspectionSnapshot() *inspector.InspectorPayload {
	doc := e.Document()
	rv := e.RenderView()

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
		offset := overlayRO.Offset()
		payload.OverlayFrags = append(payload.OverlayFrags, e.snapshotFragment(overlayRO.Fragment(), offset))
	}

	e.pruneNodeKeys(liveNodes)
	return payload
}

func (e *Terminal) snapshotFragment(f *layout.Fragment, offset layout.Point) *inspector.FragmentSnapshot {
	if f == nil {
		return nil
	}
	name := "Anonymous"
	if f.Node != nil {
		if ro, ok := f.Node.(render.Object); ok {
			if et := ro.EventTarget(); et != nil {
				if n, ok := et.(dom.Node); ok {
					name = n.NodeName()
					if el, ok := n.(dom.Element); ok {
						if id := el.ID(); id != "" {
							name += "#" + id
						}
					}
				}
			}
		}
	}
	s := &inspector.FragmentSnapshot{Name: name, Offset: snapshotPoint(offset), Size: snapshotSize(f.Size)}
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

func (e *Terminal) computeAllBounds(frag *layout.Fragment, origin layout.Point, m map[layout.Node]layout.Rect) {
	if frag == nil {
		return
	}
	rect := layout.Rect{Origin: origin, Size: frag.Size}
	if frag.Node != nil {
		if _, ok := m[frag.Node]; !ok {
			m[frag.Node] = rect
		} else {
			existing := m[frag.Node]
			newRect := layout.Rect{
				Origin: layout.Point{
					X: min(existing.Origin.X, rect.Origin.X),
					Y: min(existing.Origin.Y, rect.Origin.Y),
				},
			}
			newRect.Size = layout.Size{
				Width:  max(existing.Origin.X+existing.Size.Width, rect.Origin.X+rect.Size.Width) - newRect.Origin.X,
				Height: max(existing.Origin.Y+existing.Size.Height, rect.Origin.Y+rect.Size.Height) - newRect.Origin.Y,
			}
			m[frag.Node] = newRect
		}
	}
	for _, child := range frag.Children {
		offset := child.Offset
		childOrigin := layout.Point{X: origin.X + offset.X, Y: origin.Y + offset.Y}
		e.computeAllBounds(child.Fragment, childOrigin, m)
	}
}

func (e *Terminal) snapshotNode(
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
		IsUA:        dom.IsUANode(n),
		TextContent: n.TextContent(),
	}
	if el, ok := n.(dom.Element); ok {
		s.ID = el.ID()
		s.Class = el.Class()
		s.ScrollX, s.ScrollY = el.Scroll()
		if d, ok := el.(dom.Disableable); ok {
			s.Disabled = d.IsDisabled()
		}
		s.States = term.ResolvePseudoState(n, e.styleSpecOptions()).Names()
		s.ForcedStates = e.ForcedPseudoStates(n)
	}
	if n.Kind() == dom.KindText {
		if tn, ok := n.(dom.TextNode); ok {
			s.Text = tn.Data()
		}
	}
	if ro := e.RenderObject(n); ro != nil {
		s.Computed = inspectStyle(term.ComputedStyle(ro))

		type styleProvider interface {
			RawStyle() style.Style
			DefaultStyle() style.Style
			IntrinsicStyle() style.Style
		}

		if sp, ok := n.(styleProvider); ok {
			s.Default, _ = sp.DefaultStyle().MarshalJSON()
			s.Raw, _ = sp.RawStyle().MarshalJSON()
			s.Intrinsic, _ = sp.IntrinsicStyle().MarshalJSON()
		} else if un := internaldom.Unwrap(n); un != nil {
			if sp, ok := un.(styleProvider); ok {
				s.Default, _ = sp.DefaultStyle().MarshalJSON()
				s.Raw, _ = sp.RawStyle().MarshalJSON()
				s.Intrinsic, _ = sp.IntrinsicStyle().MarshalJSON()
			}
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

func snapshotPoint(p layout.Point) geom.Point { return geom.Point{X: float32(p.X), Y: float32(p.Y)} }
func snapshotSize(s layout.Size) geom.Size {
	return geom.Size{Width: float32(s.Width), Height: float32(s.Height)}
}

func (e *Terminal) InspectionLookup() func(any) (string, any) {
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
		return fmt.Sprintf("%s:%s:%s:%g,%g", n.Kind().String(), n.NodeName(), id, r.Origin.X, r.Origin.Y), r
	}
}
