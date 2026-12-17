package demo

import (
	"fmt"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

const (
	// DefaultWidth is the preview width in logical pixels when Spec.Width <= 0.
	DefaultWidth float32 = 520
	// DefaultHeight is the preview height in logical pixels when Spec.Height <= 0.
	DefaultHeight float32 = 300
)

// Spec describes a single interactive GFX demo registered with the demo registry.
type Spec struct {
	Name string
	// Width and Height give the initial content size in logical pixels.
	Width, Height float32
	// Fonts adds faces to the registry the demo renders with. Leave it nil for
	// demos that need only the host's default fonts.
	Fonts   func(*gfx.FontRegistry) error
	Element func() dom.Element // imperative element demos
	Node    func() kitex.Node  // declarative Kitex demos (auto CreateRoot)
	// Second optionally mounts a Kitex tree in another window of the same size.
	Second func() kitex.Node
}

type registry struct {
	mu    sync.RWMutex
	specs map[string]Spec
}

func newRegistry() *registry {
	return &registry{specs: make(map[string]Spec)}
}

func (r *registry) register(spec Spec) {
	if spec.Name == "" {
		panic("demo: Spec.Name must not be empty")
	}
	if (spec.Element == nil) == (spec.Node == nil) {
		panic(fmt.Sprintf("demo: %q must set exactly one of Element or Node", spec.Name))
	}
	if spec.Width <= 0 {
		spec.Width = DefaultWidth
	}
	if spec.Height <= 0 {
		spec.Height = DefaultHeight
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.specs[spec.Name]; exists {
		panic(fmt.Sprintf("demo: duplicate registration for %q", spec.Name))
	}
	r.specs[spec.Name] = spec
}

func (r *registry) lookup(name string) (Spec, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	spec, ok := r.specs[name]
	return spec, ok
}

func (r *registry) list() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.specs))
	for name := range r.specs {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

var defaultRegistry = newRegistry()

// Register registers a demo Spec. It panics on an empty Name, duplicate Name,
// or if neither Element nor Node (or both) are provided.
func Register(spec Spec) {
	defaultRegistry.register(spec)
}

// Lookup returns the registered Spec for name, if present.
func Lookup(name string) (Spec, bool) {
	return defaultRegistry.lookup(name)
}

// List returns all registered demo names in sorted order.
func List() []string {
	return defaultRegistry.list()
}

// Mount renders spec into the supplied window's body.
func Mount(spec Spec, win gfx.Window) {
	if spec.Element != nil {
		win.Body().AppendChild(spec.Element())
		return
	}

	root := ui.CreateRoot(win.Body())
	root.Render(spec.Node())
}
