package demo

import (
	"fmt"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/ui"
)

const (
	// DefaultCols is the default terminal width in columns when Spec.Cols <= 0.
	DefaultCols = 52
	// DefaultRows is the default terminal height in rows when Spec.Rows <= 0.
	DefaultRows = 18
)

// Spec describes a single interactive demo registered with the demo registry.
type Spec struct {
	Name        string
	Cols        int
	Rows        int
	CursorBlink bool
	Element     func() dom.Element // imperative element demos
	Node        func() kitex.Node  // declarative Kitex demos (auto CreateRoot)
}

type registry struct {
	mu    sync.RWMutex
	specs map[string]Spec
}

func newRegistry() *registry {
	return &registry{
		specs: make(map[string]Spec),
	}
}

func (r *registry) register(spec Spec) {
	if spec.Name == "" {
		panic("demo: Spec.Name must not be empty")
	}
	if (spec.Element == nil) == (spec.Node == nil) {
		panic(fmt.Sprintf(
			"demo: %q must set exactly one of Element or Node",
			spec.Name,
		))
	}
	if spec.Cols <= 0 {
		spec.Cols = DefaultCols
	}
	if spec.Rows <= 0 {
		spec.Rows = DefaultRows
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

// Mount mounts spec onto eng using either spec.Element or ui.CreateRoot.
func Mount(spec Spec, eng *term.Engine) {
	if spec.Element != nil {
		eng.Mount(spec.Element())
		return
	}
	ui.CreateRoot(eng.Document().Body()).Render(spec.Node())
}
