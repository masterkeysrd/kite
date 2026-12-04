# ADR 036: Text Selection as a Pseudo-State

## Status
Accepted

## Context
Selection highlight colors were styled inconsistently across ports:

- Terminal exposed two author-settable, inherited properties (`SelectionForeground`, `SelectionBackground`) on `style.Style`.
- Desktop had no property at all: `style.Computed.SelectionColors()` returned a process-global `SelectionBackground` variable that author code could not override per element.

Selection is conceptually a conditional style state like `:hover` or `:focus`, and CSS models it as one (`::selection`). The existing pseudo-state machinery (`PseudoState` bitmask, `PseudoRule`, `Pseudo()` sugar, ADR-035 cascade) was the natural home. However, selection differs from the other states in one critical way: hover/focus/active/disabled are **element-scoped booleans** evaluated by the main cascade, while selection is a **range-scoped state** owned by the `Document` (or a text control's local buffer) — a node can be partially selected, and selection changes must not force style re-resolution of the whole tree.

## Decision
Model selection highlight styling as the `PseudoSelection` pseudo-state and remove the author-settable selection properties (breaking change).

1. **Author API.**
   - Terminal: `style.S().Selection(style.S().Foreground(fg).Background(bg))` registers a `PseudoSelection` rule (sugar over `Pseudo`). `SelectionForeground`/`SelectionBackground` properties, their setters, `*Opt` accessors, merge/Equal/Map/interpolation entries are deleted from `style.Style`.
   - Desktop: `style.S().Selection(&rule)` mirrors the `Hover(&rule)` idiom. Only `Background` is honored (highlights are translucent quads that keep the element's text color).
2. **Evaluation.** `PseudoSelection` rules are excluded from `EvaluatePseudo` (which only ever sees element-scoped states). Each port's style spec resolves them during the regular cascade into the existing computed slot (`Computed.SelectionForeground`/`SelectionBackground` on terminal; `Computed.SelectionBackground` on desktop) after the intrinsic layer, and propagates the resolved values to descendants, mirroring CSS `::selection` inheritance. Paint reads the slot via the unchanged `SelectionColors()` contract consumed by `render.ResolveSelection`.
3. **Defaults.** Terminal keeps `nil` = invert (cells). Desktop defaults the slot to `style.DefaultSelectionBackground` (the previous translucent system blue).

## Consequences
### Positive
- One mechanism (`Pseudo*`) for all conditional styling on both ports; no port lacks the feature.
- Selection changes never trigger style re-resolution: the rule is baked into `Computed` at cascade time; selectionchange only invalidates paint, as before.
- Zero hot-path cost: the cascade does one `SelectionRuleOpt()` lookup per node resolution; unselected frames are untouched.
- Removes the process-global mutable desktop color and the duplicated engine fallback color.

### Negative / Trade-offs
- **Breaking change**: `style.S().SelectionForeground(...)` / `.SelectionBackground(...)` no longer compile. Migration: `.Selection(style.S().Foreground(...).Background(...))`.
- Range-scoped semantics are enforced by convention (spec code reads `SelectionRuleOpt`), not by the type system.
- Only `Foreground`/`Background` of a selection rule are honored; other declarations in the rule are silently ignored (matches CSS's restricted `::selection` property list).
