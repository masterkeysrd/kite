---
apiVersion: warp/v1alpha1
kind: Rule
metadata:
  name: layout
  description: LayoutNG invariants for inline, flex, list and table layout
spec:
  triggers:
    globs:
      - "internal/layout/**"
    useWhen: Changing layout algorithms, fragments or constraint spaces
---
Background: `docs/architecture/layout.md`. Also load the `layout-engine` skill. Every layout
change needs a `testing.B` benchmark.

**Geometry queries**
- `engine.DocumentLayout` implements `internaldom.Geometry`, the private provider behind the
  CSSOM View methods on `Element`, `Range` and `Document`. It converts fragment geometry from
  layout quanta to logical port units, applies paint-time transforms, and returns one rect per
  inline line. Keep the render root separate from this provider.
- `ResizeObserver` runs after Layout and before Paint, re-laying out in the same frame at
  strictly deeper depths so it terminates. `IntersectionObserver` runs after it, on final
  geometry, clipping through overflow ancestors.

**Inline**
- Inline formatting contexts use a flat list of `InlineItem`s, never a recursive tree walk
  during line breaking. Text is collapsed and shaped before layout.
- `inline-block` elements are atomic inlines that run their own block layout.

**Flex**
- `FlexAlgorithm` is two-pass: measure (flex base sizes) then layout (flexible lengths and
  alignment). All mutable state lives in `FlexLineBuilder` (`flex_builder.go`).
- Use logical geometry (`MainSize`, `CrossSize`) so the code is agnostic of `flex-direction`.
- Resolve flexible lengths with freeze-and-restart for items hitting min/max, keeping the loop
  O(N) or near-O(N).

**List**
- `ListAlgorithm` lays out `DisplayListItem` as a two-column row. The marker is a transient
  text fragment synthesized during layout from `ListStyleType` — never a render-tree node.
- Ordinals come from an O(N) sibling walk of the logical tree.

**Table**
- `TableAlgorithm` is two-pass: intrinsic column sizing (with `ColSpan` / `RowSpan`), then row
  layout and cell placement. All mutable state lives in `TableFragmentBuilder`
  (`table_builder.go`): sections, `tableGrid`, column min/max, `DistributeSpan`,
  `ResolveWidths`, `AdjustRowOffset`, `computeCellHorizontalGeometry`.
- Cells are independent block formatting contexts with widths dictated by the table.
- Routing is driven only by `DisplayTable`, `DisplayTableRow`, `DisplayTableCell`; there are no
  table-specific render nodes.
- Border collapse is the inherited `BorderCollapse` style (`BorderSeparate` = 0 default), not
  `LayoutMetrics`. When collapsed:
  - touching borders overlap by `min(widthA, widthB)` in `Unit`s (`ColJunctionOverlap`,
    `LeftEdgeOverlap`, `RightEdgeOverlap`, `AdjustRowOffset`, `interRowShifts`);
  - cells sit at `(0, 0)` in the row (`tableRowInsets` omits row borders), and
    `computeCellHorizontalGeometry` subtracts internal junction overlaps for `ColSpan > 1`;
  - table width and the column budget account only for junctions that actually overlap, and
    `sectionInsetX` / `childAvailWidthBase` adjust for the edge overlaps;
  - conflicts resolve as: wider border → higher `BorderPrecedence` → cell beats row/table →
    top/left cell wins ties. Losers go into `Fragment.SuppressedBorders` (`EdgeMask`).
