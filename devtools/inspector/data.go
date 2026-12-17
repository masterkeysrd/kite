package inspector

import (
	"encoding/json"
	"io"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

// Window describes a GFX content surface in logical points.
type Window struct {
	Origin  *geom.Point `json:"origin"`
	Size    geom.Size   `json:"size"`
	Scale   float32     `json:"scale"`
	Focused bool        `json:"focused"`
	Caps    uint64      `json:"caps"`
}

// Target supplies loop-owned inspection data.
type Target interface {
	// Document returns the inspected document on its loop.
	Document() dom.Document
	// InspectWindow starts on the loop and answers there, with nil for terminals.
	InspectWindow(func(*Window))
	// InspectionFrame returns the presentation count and idle state on the loop.
	InspectionFrame() (uint64, bool)
	// Repaint forces a fresh paint from the document loop.
	Repaint()
	InspectionSnapshot() *InspectorPayload
	DebugXRay() bool
	SetDebugXRay(bool)
	OnStop(func())
	OnFrameRendered(func())
	PostMacro(func())
	RequestFrame()
	StartProfiling()
	WriteProfile(io.Writer) error
}

// HighlightTarget is an optional interface implemented by engines that support
// single-element DevTools highlighting and stable per-node lookup keys for
// click-to-inspect and DOM tree hover highlighting.
type HighlightTarget interface {
	HighlightedNode() dom.Node
	SetHighlightedNode(dom.Node)
	NodeByKey(key string) dom.Node
}

// GridTarget is an optional interface implemented by pixel/GUI engines that
// support a visual alignment grid overlay.
type GridTarget interface {
	DebugGrid() float32
	SetDebugGrid(stepPx float32)
}

// OverlayTarget is the combined optional interface implemented by pixel/GUI
// ports that support both single-element highlighting and an alignment grid.
type OverlayTarget interface {
	HighlightTarget
	GridTarget
}

// MouseModeTarget is an optional interface implemented by engines (such as
// terminal ports) that need to temporarily enable full pointer motion tracking
// while click-to-inspect element picker mode is active, restoring the prior
// mouse mode when picker mode exits.
type MouseModeTarget interface {
	SetPickerMouseTracking(enabled bool)
}

// PseudoTarget is an optional interface implemented by engines that support
// DevTools pseudo-state forcing (e.g. :hover, :focus-visible, :active, :disabled).
type PseudoTarget interface {
	NodeByKey(key string) dom.Node
	ForcedPseudoStates(n dom.Node) []string
	SetForcedPseudoState(n dom.Node, state string, enabled bool)
	ClearForcedPseudoStates()
}

type nodeKeyProvider interface {
	KeyForNode(dom.Node) string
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
	serverAddr   string
	target       Target
	mu           sync.RWMutex
	extensions   []Extension
	pickerActive bool
	selectedNode dom.Node
	selectedKey  string
	selectionSeq uint64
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

// PickerActive reports whether click-to-inspect element picker mode is active.
func (i *Inspector) PickerActive() bool {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.pickerActive
}

// SetPickerActive enables or disables click-to-inspect element picker mode.
func (i *Inspector) SetPickerActive(active bool) {
	i.mu.Lock()
	changed := i.pickerActive != active
	i.pickerActive = active
	i.mu.Unlock()
	if changed {
		if mt, ok := i.target.(MouseModeTarget); ok {
			mt.SetPickerMouseTracking(active)
		}
	}
}

// SelectedKey returns the stable session key of the last picked DOM node.
func (i *Inspector) SelectedKey() string {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.selectedKey
}

// SelectNode records n as the picked DOM node and increments the selection sequence.
func (i *Inspector) SelectNode(n dom.Node) {
	var key string
	if n != nil {
		if kp, ok := i.target.(nodeKeyProvider); ok {
			key = kp.KeyForNode(n)
		}
	}
	i.mu.Lock()
	i.selectedNode = n
	i.selectedKey = key
	if n != nil {
		i.selectionSeq++
	}
	i.mu.Unlock()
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
	DebugXRay      bool                `json:"debugXRay"`
	HasOverlay     bool                `json:"hasOverlay,omitempty"`
	HasHighlight   bool                `json:"hasHighlight,omitempty"`
	HasGrid        bool                `json:"hasGrid,omitempty"`
	HasPseudo      bool                `json:"hasPseudo,omitempty"`
	DebugGrid      float32             `json:"debugGrid,omitempty"`
	PickerActive   bool                `json:"pickerActive,omitempty"`
	HighlightedKey string              `json:"highlightedKey,omitempty"`
	SelectedKey    string              `json:"selectedKey,omitempty"`
	SelectionSeq   uint64              `json:"selectionSeq,omitempty"`
	DOM            *NodeSnapshot       `json:"dom"`
	Overlays       []*NodeSnapshot     `json:"overlays,omitempty"`
	Fragments      *FragmentSnapshot   `json:"fragments"`
	OverlayFrags   []*FragmentSnapshot `json:"overlayFragments,omitempty"`
	Extensions     []ExtensionSnapshot `json:"extensions,omitempty"`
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
	Key          string            `json:"key,omitempty"`
	Kind         string            `json:"kind"`
	Name         string            `json:"name"`
	ID           string            `json:"id,omitempty"`
	Class        string            `json:"class,omitempty"`
	IsUA         bool              `json:"isUA,omitempty"`
	Rect         geom.Rect         `json:"rect"`
	ScrollX      float32           `json:"scrollX,omitempty"`
	ScrollY      float32           `json:"scrollY,omitempty"`
	Disabled     bool              `json:"disabled,omitempty"`
	States       []string          `json:"states,omitempty"`
	ForcedStates []string          `json:"forcedStates,omitempty"`
	Text         string            `json:"text,omitempty"`
	TextContent  string            `json:"textContent,omitempty"`
	Computed     map[string]string `json:"computed,omitempty"`
	Default      json.RawMessage   `json:"default"`
	Raw          json.RawMessage   `json:"raw"`
	Intrinsic    json.RawMessage   `json:"intrinsic"`
	Fragment     *FragmentSnapshot `json:"fragment,omitempty"`
	Children     []*NodeSnapshot   `json:"children,omitempty"`
}

func (i *Inspector) TakeSnapshot() *InspectorPayload {
	payload := i.target.InspectionSnapshot()
	if payload == nil {
		payload = &InspectorPayload{}
	}

	i.mu.RLock()
	exts := make([]Extension, len(i.extensions))
	copy(exts, i.extensions)
	pickerActive := i.pickerActive
	selectedNode := i.selectedNode
	selectedKey := i.selectedKey
	selectionSeq := i.selectionSeq
	i.mu.RUnlock()

	payload.PickerActive = pickerActive
	payload.SelectionSeq = selectionSeq

	if _, ok := i.target.(PseudoTarget); ok {
		payload.HasPseudo = true
	}

	if hlTarget, ok := i.target.(HighlightTarget); ok {
		payload.HasHighlight = true

		if hl := hlTarget.HighlightedNode(); hl != nil && payload.HighlightedKey == "" {
			if kp, ok := i.target.(nodeKeyProvider); ok {
				payload.HighlightedKey = kp.KeyForNode(hl)
			} else {
				payload.HighlightedKey = findKeyInPayload(payload, hlTarget, hl)
			}
		}
		if selectedKey == "" && selectedNode != nil {
			if kp, ok := i.target.(nodeKeyProvider); ok {
				selectedKey = kp.KeyForNode(selectedNode)
			} else {
				selectedKey = findKeyInPayload(payload, hlTarget, selectedNode)
			}
		}
	}
	if gridTarget, ok := i.target.(GridTarget); ok {
		payload.HasGrid = true
		payload.DebugGrid = gridTarget.DebugGrid()
	}
	payload.HasOverlay = payload.HasHighlight && payload.HasGrid
	payload.SelectedKey = selectedKey

	for _, ext := range exts {
		payload.Extensions = append(payload.Extensions, ExtensionSnapshot{
			ID:      ext.Name(),
			Title:   ext.Title(),
			Payload: ext.GetPayload(i.target),
		})
	}

	return payload
}

func findKeyInPayload(payload *InspectorPayload, hl HighlightTarget, target dom.Node) string {
	if target == nil || payload == nil {
		return ""
	}
	if k := findKeyInNode(payload.DOM, hl, target); k != "" {
		return k
	}
	for _, ov := range payload.Overlays {
		if k := findKeyInNode(ov, hl, target); k != "" {
			return k
		}
	}
	return ""
}

func findKeyInNode(snap *NodeSnapshot, hl HighlightTarget, target dom.Node) string {
	if snap == nil {
		return ""
	}
	if snap.Key != "" && hl.NodeByKey(snap.Key) == target {
		return snap.Key
	}
	for _, child := range snap.Children {
		if k := findKeyInNode(child, hl, target); k != "" {
			return k
		}
	}
	return ""
}
