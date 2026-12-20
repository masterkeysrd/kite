package styler

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

// Spec is the port-supplied behaviour of a [Resolver]. The computed type C
// must be comparable: the resolver interns equal values so identical nodes
// share one *C, and pointer equality then implies value equality.
type Spec[S any, C comparable] struct {
	Defaults, Root       C
	Inherit              func(parent *C) C
	ApplyElementDefaults func(n dom.Node, base C, parent *C) C
	ResolveNode          func(ro render.Object, n dom.Node, base C) C
	ProjectLayout        func(*C) layout.Style
	// ProjectInteraction refreshes the interaction fields of a layout style
	// without invalidating layout. The resolver calls it for paint-only
	// changes, which skip ProjectLayout.
	ProjectInteraction          func(c *C, ls *layout.Style)
	AffectsLayout, AffectsPaint func(old, next *C) bool
}

type cacheEntry[C comparable] struct{ parent, result *C }

const (
	// internSlack is the number of dead entries tolerated before the intern
	// table is compacted, on top of twice the live count.
	internSlack = 64
)

// Resolver resolves and caches computed styles per element. Computed values
// are interned in a resolver-owned table, so callers must treat every *C it
// returns as immutable and copy before changing it.
type Resolver[S any, C comparable] struct {
	spec         Spec[S, C]
	rootComputed *C
	cache        map[dom.Node]cacheEntry[C]

	interned    map[C]*C
	last        *C
	compactAt   int
	compactions int
}

// NewResolver returns a Resolver for spec.
func NewResolver[S any, C comparable](spec Spec[S, C]) *Resolver[S, C] {
	r := &Resolver[S, C]{
		spec:      spec,
		cache:     make(map[dom.Node]cacheEntry[C]),
		interned:  make(map[C]*C),
		compactAt: internSlack,
	}
	r.rootComputed = &r.spec.Root
	return r
}

// intern returns the canonical pointer for c. The table is compacted once it
// outgrows twice its live content, so values that stop being referenced (an
// animated element produces a new one every frame) are eventually dropped.
func (r *Resolver[S, C]) intern(c C) *C {
	// Siblings overwhelmingly resolve to the value just interned; comparing
	// against it is much cheaper than hashing the whole struct.
	if last := r.last; last != nil && *last == c {
		return last
	}
	if p, ok := r.interned[c]; ok {
		r.last = p
		return p
	}
	if len(r.interned) >= r.compactAt {
		r.compact()
	}
	p := new(C)
	*p = c
	r.interned[c] = p
	r.last = p
	return p
}

// compact rebuilds the intern table from the results the cache still holds.
// Pointers dropped from the table remain valid for whoever holds them; they
// only stop being shared with newly resolved equal values.
func (r *Resolver[S, C]) compact() {
	fresh := make(map[C]*C, len(r.interned)/2)
	for _, e := range r.cache {
		if _, ok := fresh[*e.result]; !ok {
			fresh[*e.result] = e.result
		}
	}
	r.interned = fresh
	r.last = nil
	r.compactAt = 2*len(fresh) + internSlack
	r.compactions++
}

// InternedCount reports how many distinct computed values the resolver
// currently shares.
func (r *Resolver[S, C]) InternedCount() int { return len(r.interned) }

// Resolve returns the computed style of ro's node, reusing the cached value
// while the node is clean and its parent is unchanged. The result is shared
// and must not be modified.
func (r *Resolver[S, C]) Resolve(ro render.Object, parent *C) *C {
	n := ro.LogicalNode()
	if n == nil || n.Kind() == dom.KindDocument {
		return r.rootComputed
	}
	if n.Kind() != dom.KindElement {
		if parent != nil {
			return parent
		}
		return &r.spec.Defaults
	}
	prev, cached := r.cache[n]
	if cached && ro.Flags()&render.DirtyStyle == 0 && prev.parent == parent {
		return prev.result
	}
	base := r.spec.Defaults
	if parent != nil {
		base = r.spec.Inherit(parent)
	}
	if apply := r.spec.ApplyElementDefaults; apply != nil {
		base = apply(n, base, parent)
	}
	c := r.spec.ResolveNode(ro, n, base)
	var result *C
	if cached && *prev.result == c {
		result = prev.result
	} else {
		result = r.intern(c)
	}
	r.cache[n] = cacheEntry[C]{parent, result}
	return result
}

// ResolveTree resolves ro and its dirty descendants. Because equal values
// share one pointer, a node whose style did not change leaves its children
// untouched unless they are dirty themselves.
func (r *Resolver[S, C]) ResolveTree(ro render.Object, parent *C, force bool) {
	flags := ro.Flags()
	if !force && flags&(render.DirtyStyle|render.ChildNeedsStyle) == 0 {
		return
	}
	old, _ := ro.Computed().(*C)
	computed := old
	if force || old == nil || flags&render.DirtyStyle != 0 {
		computed = r.Resolve(ro, parent)
	}
	changed := computed != old
	if changed {
		ro.SetComputed(computed)
		if old == nil || r.spec.AffectsLayout(old, computed) {
			ro.SetLayoutStyle(r.spec.ProjectLayout(computed))
		} else if r.spec.AffectsPaint(old, computed) {
			if project := r.spec.ProjectInteraction; project != nil {
				project(computed, ro.LayoutStyle())
			}
			ro.MarkDirty(render.DirtyPaint)
		}
	}
	ro.ClearDirty(render.DirtyStyle)
	if force || changed || flags&render.ChildNeedsStyle != 0 {
		for child := ro.FirstChild(); child != nil; child = child.NextSibling() {
			r.ResolveTree(child, computed, force || changed)
		}
	}
	ro.ClearDirty(render.ChildNeedsStyle)
}

// Invalidate forgets the cached style of n.
func (r *Resolver[S, C]) Invalidate(n dom.Node) { delete(r.cache, n) }
