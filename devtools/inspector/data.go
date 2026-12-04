package inspector

import (
	"encoding/json"
	"io"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

type Target interface {
	Document() dom.Document
	InspectionSnapshot() *InspectorPayload
	InspectionBounds() map[dom.Node]geom.Rect
	DebugXRay() bool
	SetDebugXRay(bool)
	OnStop(func())
	OnFrameRendered(func())
	PostMacro(func())
	RequestFrame()
	StartProfiling()
	WriteProfile(io.Writer) error
}

// Extension is implemented by all DevTools mini-plugins.
// Each extension provides its ID (Name), tab label (Title), snapshot payload (GetPayload),
// and frontend JavaScript module (UIScript, served at GET /extensions/{id}/plugin.js).
type Extension interface {
	Name() string
	Title() string
	GetPayload(target Target) any
	UIScript() []byte
}

// ActionExtension is an optional interface for extensions that handle interactive
// RPC actions dispatched from their mini-plugin UI (POST /extensions/{id}/action).
type ActionExtension interface {
	Extension
	HandleAction(target Target, action string, params json.RawMessage) (any, error)
}

type ExtensionSnapshot struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Payload any    `json:"payload,omitempty"`
}

type Inspector struct {
	serverAddr string
	target     Target
	mu         sync.RWMutex
	extensions []Extension
}

func New(target Target) *Inspector {
	return NewWithServerAddr(target, "")
}

// NewWithServerAddr creates an Inspector associated with a bound server address.
func NewWithServerAddr(target Target, addr string) *Inspector {
	return &Inspector{
		target:     target,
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
	ScrollX     float32           `json:"scrollX,omitempty"`
	ScrollY     float32           `json:"scrollY,omitempty"`
	Disabled    bool              `json:"disabled,omitempty"`
	Text        string            `json:"text,omitempty"`
	TextContent string            `json:"textContent,omitempty"`
	Computed    map[string]string `json:"computed,omitempty"`
	Default     json.RawMessage   `json:"default"`
	Raw         json.RawMessage   `json:"raw"`
	Intrinsic   json.RawMessage   `json:"intrinsic"`
	Fragment    *FragmentSnapshot `json:"fragment,omitempty"`
	Children    []*NodeSnapshot   `json:"children,omitempty"`
}

func (i *Inspector) TakeSnapshot() *InspectorPayload {
	payload := i.target.InspectionSnapshot()
	i.mu.RLock()
	exts := make([]Extension, len(i.extensions))
	copy(exts, i.extensions)
	i.mu.RUnlock()

	for _, ext := range exts {
		payload.Extensions = append(payload.Extensions, ExtensionSnapshot{
			ID:      ext.Name(),
			Title:   ext.Title(),
			Payload: ext.GetPayload(i.target),
		})
	}

	return payload
}
