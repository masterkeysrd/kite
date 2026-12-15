---
apiVersion: warp/v1alpha1
kind: Rule
metadata:
  name: paint
  description: Paint invariants for overflow clipping, scroll translation and border junctions
spec:
  triggers:
    globs:
      - "internal/term/paint/**"
      - "internal/gfx/paint/**"
    useWhen: Changing how fragments are painted in either port
---
Background: `docs/architecture/dom-style-events.md`. Every paint change needs a `testing.B`
benchmark.

- `paintFragment` paints a fragment's own background and border onto the **unclipped** parent
  surface; overflow never clips a node's own border-box.
- After that, if `OverflowX` or `OverflowY` is non-`Visible`, call
  `surface.Clip(paddingBoxRect)` excluding reserved scrollbar gutters and recurse into
  children on the returned sub-surface. The clip spans the full surface on a `Visible` axis.
- GFX: rounded scroll containers clip both descendants and scrollbars at the inner border
  curve. Only descendants receive the nested square gutter clip. Preserve both clips when
  replaying deferred table borders.
- Scroll offsets are clamped on read to the content extent; only scroll containers translate.
  Paint clears `DirtyScroll`.
- Term: `PaintEngine.resolveBorders` runs exactly once, on the root `Surface`, after the whole
  tree is painted — never on a clipped sub-surface. Only join cells painted under computed
  `BorderCollapse` on both sides, regardless of display type. Require matching border styles,
  foreground colors and transform groups, but not backgrounds. Preserve "heaviest style wins"
  for conflicting edges. Only table layout overlaps borders. Canvas bitmap glyphs are
  non-border cells, even under `BorderCollapse`; overwrites erase prior border metadata.
- Both painters honour `Fragment.SuppressedBorders`: skip losing edges and inset quads/fills on
  suppressed cell sides so collapsed seams never double-blend or get covered by a losing
  cell's background. Term keeps `resolveBorders` junction merging.
