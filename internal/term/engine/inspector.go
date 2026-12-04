package engine

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/devtools/inspector"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/term/style"
)

var _ inspector.Target = (*Engine)(nil)

func (e *Engine) WriteProfile(w io.Writer) error {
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

func (e *Engine) InspectionBounds() map[dom.Node]geom.Rect {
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
func (e *Engine) inspectionLayoutBounds() map[layout.Node]layout.Rect {
	rv := e.renderView
	bounds := make(map[layout.Node]layout.Rect)
	e.computeAllBounds(rv.Fragment(), layout.Point{}, bounds)
	for _, overlay := range rv.Overlays() {
		e.computeAllBounds(overlay.Fragment(), overlay.Offset(), bounds)
	}
	return bounds
}

func (e *Engine) InspectionSnapshot() *inspector.InspectorPayload {
	doc := e.Document()
	rv := e.RenderView()

	boundsMap := e.inspectionLayoutBounds()

	payload := &inspector.InspectorPayload{
		DebugXRay: e.DebugXRay(),
		DOM:       e.snapshotNode(doc, boundsMap),
		Fragments: e.snapshotFragment(rv.Fragment(), layout.Point{X: 0, Y: 0}),
	}

	for overlayEl := range doc.Overlays() {
		payload.Overlays = append(payload.Overlays, e.snapshotNode(overlayEl, boundsMap))
	}

	for _, overlayRO := range rv.Overlays() {
		offset := overlayRO.Offset()
		payload.OverlayFrags = append(payload.OverlayFrags, e.snapshotFragment(overlayRO.Fragment(), offset))
	}

	return payload
}

func (e *Engine) snapshotFragment(f *layout.Fragment, offset layout.Point) *inspector.FragmentSnapshot {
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

func (e *Engine) computeAllBounds(frag *layout.Fragment, origin layout.Point, m map[layout.Node]layout.Rect) {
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

func (e *Engine) snapshotNode(n dom.Node, boundsMap map[layout.Node]layout.Rect) *inspector.NodeSnapshot {
	s := &inspector.NodeSnapshot{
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
		s.Children = append(s.Children, e.snapshotNode(child, boundsMap))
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

func (e *Engine) InspectionLookup() func(any) (string, any) {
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
