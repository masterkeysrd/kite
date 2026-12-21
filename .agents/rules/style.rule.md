---
apiVersion: warp/v1alpha1
kind: Rule
metadata:
  name: style
  description: Sparse style storage, the cascade and pseudo-states
spec:
  triggers:
    globs:
      - "term/style/**"
      - "gfx/style/**"
      - "internal/styler/**"
    useWhen: Changing style values, the resolver or pseudo-state handling
---
Background: `docs/architecture/dom-style-events.md`. Also load the `styling-engine` skill.
Style-resolution changes need a `testing.B` benchmark.

- `style.Style` is sparse: unset is distinct from an explicit zero/false/nil. Hot fields use
  per-feature inline bitmask groups (`box`, `flex`, `visual`, plus `text` on GFX); cold fields
  use copy-on-write pointer groups (`*gridStyle`, `*effectsStyle`, `*Scrollbar`,
  `*pseudoStyles`, `*Border`, `*Cursor`). Getters ending in `Opt()` return `Optional[T]`.
- Size budgets: `gfx/style.Style` ≤ 280 B, `term/style.Style` ≤ 368 B
  (`TestHotStructSizeBudgets`). Adding a hot field means moving something cold.
- `style.Computed` holds raw resolved values (no optionals) and is the only bridge to layout and
  paint. It stays comparable (checked by `computed_comparable_test.go`): use interned handles
  (`GridTracks`, `BackdropFilterRef`) instead of slices, maps or content pointers.
- The resolver interns computed values, so a `*Computed` is shared between nodes. Never write
  through one; copy, change, then let the resolver intern the result. Call the port host's
  `GetComputedStyle` on the document loop for a copy, never probe geometry queries for style.
- Element default and intrinsic styles are shared read-only pointers per element type. Replace
  the pointer with an element-owned copy; never mutate the shared value.
- The resolver applies four layers, weakest first: inherited, `DefaultStyle()`, `RawStyle()`,
  `IntrinsicStyle()`. UA-mandated properties belong in `IntrinsicStyle()`.
- Both ports support the same `PseudoState` (`uint16`) set — `:hover`, `:focus`,
  `:focus-visible`, `:focus-within`, `:active`, `:checked`, `:indeterminate`, `:disabled`,
  `:valid`, `:invalid`, `:user-invalid`, plus `::selection` — resolved on both `DefaultStyle()`
  and `RawStyle()`, and serialized under `"Pseudo"` by `Style.MarshalJSON()`. Keep the two ports in step.
