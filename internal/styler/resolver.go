package styler

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

type Spec[S, C any] struct {
	Defaults, Root              C
	Inherit                     func(parent *C) C
	ApplyElementDefaults        func(n dom.Node, base C, parent *C) C
	ResolveNode                 func(ro render.Object, n dom.Node, base C) C
	ProjectLayout               func(*C) layout.Style
	AffectsLayout, AffectsPaint func(old, next *C) bool
}

type cacheEntry[C any] struct{ parent, result *C }

type Resolver[S, C any] struct {
	spec         Spec[S, C]
	rootComputed *C
	cache        map[dom.Node]cacheEntry[C]
}

func NewResolver[S, C any](spec Spec[S, C]) *Resolver[S, C] {
	r := &Resolver[S, C]{spec: spec, cache: make(map[dom.Node]cacheEntry[C])}
	r.rootComputed = &r.spec.Root
	return r
}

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
	if entry, ok := r.cache[n]; ok && ro.Flags()&render.DirtyStyle == 0 && entry.parent == parent {
		return entry.result
	}
	base := r.spec.Defaults
	if parent != nil {
		base = r.spec.Inherit(parent)
	}
	if apply := r.spec.ApplyElementDefaults; apply != nil {
		base = apply(n, base, parent)
	}
	c := r.spec.ResolveNode(ro, n, base)
	r.cache[n] = cacheEntry[C]{parent, &c}
	return &c
}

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

func (r *Resolver[S, C]) Invalidate(n dom.Node) { delete(r.cache, n) }
