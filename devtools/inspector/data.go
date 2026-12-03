package inspector

import (
	"encoding/json"
	"sync"

	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/engine"

	"github.com/masterkeysrd/kite/geom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/layout/text"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/style"
)

// Extension is implemented by all DevTools mini-plugins.
// Each extension provides its ID (Name), tab label (Title), snapshot payload (GetPayload),
// and frontend JavaScript module (UIScript, served at GET /extensions/{id}/plugin.js).
type Extension interface {
	Name() string
	Title() string
	GetPayload(eng *engine.Engine) any
	UIScript() []byte
}

// ActionExtension is an optional interface for extensions that handle interactive
// RPC actions dispatched from their mini-plugin UI (POST /extensions/{id}/action).
type ActionExtension interface {
	Extension
	HandleAction(eng *engine.Engine, action string, params json.RawMessage) (any, error)
}

type ExtensionSnapshot struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Payload any    `json:"payload,omitempty"`
}

type Inspector struct {
	serverAddr string
	eng        *engine.Engine
	mu         sync.RWMutex
	extensions []Extension
}

func New(eng *engine.Engine) *Inspector {
	return NewWithServerAddr(eng, "")
}

// NewWithServerAddr creates an Inspector associated with a bound server address.
func NewWithServerAddr(eng *engine.Engine, addr string) *Inspector {
	return &Inspector{
		eng:        eng,
		serverAddr: addr,
	}
}

// ServerAddr returns the bound DevTools HTTP address, or "" when no server is running.
func (i *Inspector) ServerAddr() string {
	return i.serverAddr
}

func (i *Inspector) RegisterExtension(ext Extension) {
	if ext == nil {
		return
	}
	i.mu.Lock()
	i.extensions = append(i.extensions, ext)
	i.mu.Unlock()
}

func (i *Inspector) GetExtension(id string) Extension {
	i.mu.RLock()
	defer i.mu.RUnlock()
	for _, ext := range i.extensions {
		if ext.Name() == id {
			return ext
		}
	}
	return nil
}

type InspectorPayload struct {
	DebugXRay    bool                `json:"debugXRay"`
	DOM          *NodeSnapshot       `json:"dom"`
	Overlays     []*NodeSnapshot     `json:"overlays,omitempty"`
	Fragments    *FragmentSnapshot   `json:"fragments"`
	OverlayFrags []*FragmentSnapshot `json:"overlayFragments,omitempty"`
	Extensions   []ExtensionSnapshot `json:"extensions,omitempty"`
}

type FragmentSnapshot struct {
	Name       string              `json:"name"`
	Offset     geom.Point          `json:"offset"`
	Size       geom.Size           `json:"size"`
	Clusters   []ClusterSnapshot   `json:"clusters,omitempty"`
	BreakToken *BreakTokenSnapshot `json:"breakToken,omitempty"`
	Children   []*FragmentSnapshot `json:"children,omitempty"`
}

type ClusterSnapshot struct {
	Text       string `json:"text"`
	Width      int    `json:"width"`
	BreakClass string `json:"breakClass"`
}

type BreakTokenSnapshot struct {
	ChildIndex int `json:"childIndex"`
}

type NodeSnapshot struct {
	Kind        string            `json:"kind"`
	Name        string            `json:"name"`
	ID          string            `json:"id,omitempty"`
	Class       string            `json:"class,omitempty"`
	IsUA        bool              `json:"isUA,omitempty"`
	Rect        geom.Rect         `json:"rect"`
	ScrollX     int               `json:"scrollX,omitempty"`
	ScrollY     int               `json:"scrollY,omitempty"`
	Disabled    bool              `json:"disabled,omitempty"`
	Text        string            `json:"text,omitempty"`
	TextContent string            `json:"textContent,omitempty"`
	Computed    *style.Computed   `json:"computed,omitempty"`
	Default     style.Style       `json:"default"`
	Raw         style.Style       `json:"raw"`
	Intrinsic   style.Style       `json:"intrinsic"`
	Fragment    *FragmentSnapshot `json:"fragment,omitempty"`
	Children    []*NodeSnapshot   `json:"children,omitempty"`
}

func (i *Inspector) TakeSnapshot() *InspectorPayload {
	doc := i.eng.Document()
	rv := i.eng.RenderView()

	boundsMap := make(map[layout.Node]layout.Rect)
	i.computeAllBounds(rv.Fragment(), layout.Point{X: 0, Y: 0}, boundsMap)

	for _, overlay := range rv.Overlays() {
		offset := overlay.Offset()
		i.computeAllBounds(overlay.Fragment(), offset, boundsMap)
	}

	payload := &InspectorPayload{
		DebugXRay: i.eng.DebugXRay(),
		DOM:       i.snapshotNode(doc, boundsMap),
		Fragments: i.snapshotFragment(rv.Fragment(), layout.Point{X: 0, Y: 0}),
	}

	for overlayEl := range doc.Overlays() {
		payload.Overlays = append(payload.Overlays, i.snapshotNode(overlayEl, boundsMap))
	}

	for _, overlayRO := range rv.Overlays() {
		offset := overlayRO.Offset()
		payload.OverlayFrags = append(payload.OverlayFrags, i.snapshotFragment(overlayRO.Fragment(), offset))
	}

	i.mu.RLock()
	exts := make([]Extension, len(i.extensions))
	copy(exts, i.extensions)
	i.mu.RUnlock()

	for _, ext := range exts {
		payload.Extensions = append(payload.Extensions, ExtensionSnapshot{
			ID:      ext.Name(),
			Title:   ext.Title(),
			Payload: ext.GetPayload(i.eng),
		})
	}

	return payload
}

func (i *Inspector) snapshotFragment(f *layout.Fragment, offset layout.Point) *FragmentSnapshot {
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
	s := &FragmentSnapshot{Name: name, Offset: snapshotPoint(offset), Size: snapshotSize(f.Size)}
	if len(f.Text) > 0 {
		for _, c := range f.Text {
			s.Clusters = append(s.Clusters, ClusterSnapshot{
				Text:       string(c.Bytes),
				Width:      c.CellWidth,
				BreakClass: formatBreakClass(c.BreakClass),
			})
		}
	}
	if f.BreakToken != nil {
		s.BreakToken = &BreakTokenSnapshot{ChildIndex: f.BreakToken.ChildIndex}
	}
	for _, child := range f.Children {
		s.Children = append(s.Children, i.snapshotFragment(child.Fragment, child.Offset))
	}
	return s
}

func (i *Inspector) computeAllBounds(frag *layout.Fragment, origin layout.Point, m map[layout.Node]layout.Rect) {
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
		i.computeAllBounds(child.Fragment, childOrigin, m)
	}
}

func (i *Inspector) snapshotNode(n dom.Node, boundsMap map[layout.Node]layout.Rect) *NodeSnapshot {
	s := &NodeSnapshot{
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
	if ro := i.eng.RenderObject(n); ro != nil {
		s.Computed = ro.ComputedStyle()

		type styleProvider interface {
			RawStyle() style.Style
			DefaultStyle() style.Style
			IntrinsicStyle() style.Style
		}

		if sp, ok := n.(styleProvider); ok {
			s.Default = sp.DefaultStyle()
			s.Raw = sp.RawStyle()
			s.Intrinsic = sp.IntrinsicStyle()
		} else if un := n.Unwrap(); un != nil {
			if sp, ok := un.(styleProvider); ok {
				s.Default = sp.DefaultStyle()
				s.Raw = sp.RawStyle()
				s.Intrinsic = sp.IntrinsicStyle()
			}
		}
		if rect, ok := boundsMap[ro]; ok {
			s.Rect = geom.Rect{Origin: snapshotPoint(rect.Origin), Size: snapshotSize(rect.Size)}
		}
		if frag := ro.Fragment(); frag != nil {
			s.Fragment = i.snapshotFragment(frag, boundsMap[ro].Origin)
		}
	}
	for child := range dom.LayoutChildren(n) {
		s.Children = append(s.Children, i.snapshotNode(child, boundsMap))
	}
	return s
}

func formatBreakClass(c text.BreakClass) string {
	switch c {
	case text.BreakNone:
		return "None"
	case text.BreakSoft:
		return "Soft"
	case text.BreakMandatory:
		return "Mandatory"
	case text.BreakAnywhere:
		return "Anywhere"
	default:
		return "Unknown"
	}
}

func snapshotPoint(p layout.Point) geom.Point { return geom.Point{X: int(p.X), Y: int(p.Y)} }
func snapshotSize(s layout.Size) geom.Size {
	return geom.Size{Width: int(s.Width), Height: int(s.Height)}
}
