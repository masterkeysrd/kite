// Package styler resolves and caches port-defined styles on the render tree.
// The port spec supplies inheritance, cascade rules, invalidation predicates,
// and the projection into layout geometry (ADR-010).
//
// Computed values are interned per resolver: nodes that resolve to equal
// values share one read-only pointer, and the intern table is compacted from
// the values still in use so animations can't grow it without bound.
package styler
