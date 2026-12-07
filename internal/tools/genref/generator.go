package main

import (
	"fmt"
	"sort"
)

// Request describes a single <!-- genref:start ... --> directive encountered in a doc file.
type Request struct {
	// RepoRoot is the absolute or workspace-relative path to the repository root.
	RepoRoot string
	// DocPath is the path to the Markdown document being processed.
	DocPath string
	// Kind is the generator name (the first token after "genref:start").
	Kind string
	// Args holds parsed key=value attributes from the directive header.
	Args map[string]string
	// Packages caches parsed Go package ASTs across directives in a single run.
	Packages *PackageLoader
}

// Generator renders Markdown content for a named directive kind.
// Implement this interface and call Registry.Register to extend genref with new
// reference types (e.g. method tables, style tokens, or static SVG previews).
type Generator interface {
	Name() string
	Render(req Request) (string, error)
}

// Registry maps directive kinds to their Generator implementations.
type Registry struct {
	generators map[string]Generator
}

// NewRegistry returns an empty generator registry.
func NewRegistry() *Registry {
	return &Registry{generators: make(map[string]Generator)}
}

// DefaultRegistry returns a registry pre-populated with all built-in generators.
func DefaultRegistry() *Registry {
	reg := NewRegistry()
	reg.Register(&ElementsGenerator{})
	reg.Register(&PropsGenerator{})
	return reg
}

// Register adds g to the registry, panicking if its name is empty or duplicated.
func (r *Registry) Register(g Generator) {
	if g == nil || g.Name() == "" {
		panic("genref: generator name must be non-empty")
	}
	if _, exists := r.generators[g.Name()]; exists {
		panic(fmt.Sprintf("genref: duplicate generator %q", g.Name()))
	}
	r.generators[g.Name()] = g
}

// Get returns the generator registered for kind.
func (r *Registry) Get(kind string) (Generator, bool) {
	g, ok := r.generators[kind]
	return g, ok
}

// Names returns all registered generator names in sorted order.
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.generators))
	for name := range r.generators {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
