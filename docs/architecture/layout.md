---
title: Layout Engine (LayoutNG)
description: Constraint spaces, immutable fragments, port-defined quanta, and Kite's six formatting contexts.
---

Kite's layout engine (`internal/layout`) is inspired by Blink's LayoutNG: algorithms consume immutable inputs, run in logical, unit-agnostic quanta, and emit an immutable `layout.Fragment` tree that Paint, hit-testing, selection, and spatial focus can query safely. If you are authoring layouts rather than working on engine internals, see the user-facing [Layout guide](../core/layout.md).

![LayoutNG formatting contexts and constraint flow](../assets/architecture/layout.svg)

## Constraint Spaces and the Border-Box Model

Kite enforces a strict border-box sizing model (ADR-017): an element's declared width and height include its border and padding, never adding them on top. Every layout call receives a `ConstraintSpace` carrying three distinct size fields (ADR-018):

- **`ContainingSpace`** holds the parent's resolved **border-box** dimensions, preserving the parent's outer geometry for algorithms that need it (such as intrinsic sizing and positioning).
- **`ContainerSpace`** holds the parent's **content-box** dimensions (`ContainingSpace` minus border, padding, and any reserved scrollbar gutters). Percentage widths, heights, and min/max constraints resolve against `ContainerSpace` so a `width: 100%` child fits inside its parent's border and padding instead of overflowing them.
- **`AvailableSize`** holds the child's own budget after subtracting child margins (or an explicit resolved length/percentage), paired with `IsFixedInlineSize` and `IsFixedBlockSize` flags plus an optional `BreakToken` for fragmentainers.

Rather than duplicating space construction in every algorithm, block-level parents delegate to the shared `BuildChildSpace(child, containerSpace, containingSpace, parentSpace)` helper (ADR-018), followed by `ClampWidth` and `ClampHeight` for min/max bounds.

## Port-Defined Quanta and Immutable Fragments

`internal/layout` never hard-codes terminal cells or pixels. Instead, each port injects a `LayoutMetrics` struct and a `TextShaper` into `layout.Context`:

- **Quanta & shaping:** Terminal measures in integer character cells with `internal/term/text` (`uniseg` grapheme clusters and cell widths); GFX measures in sub-pixel logical units shaped by OS-native or pure-Go font engines (`internal/gfx/text`). Because `TextShaper` participates in layout cache keys, changing fonts or scale factors invalidates cached geometry cleanly.
- **Chrome & collapse rules:** `LayoutMetrics` supplies `ScrollbarWidth`, `ScrollbarHeight`, `DefaultLineHeight`, `ListMarkerGap`, `CaretWidth`, and the table border-collapse knobs (`CollapseCellBorders` and `BorderOverlap`). `ResolveDecorations` combines border, padding, and active scrollbar gutters into a single `Insets` edge struct.

Every algorithm returns an immutable `*layout.Fragment` holding the node's physical `Size`, shaped text clusters (`[]ShapedCluster`), scrollbar flags (`HasScrollbarX`, `HasScrollbarY`), and positioned child links (`[]FragmentLink`). Because child coordinates live on `FragmentLink.Offset` rather than inside the child `Fragment` itself, an identical fragment can be cached by `(node, ConstraintSpace)` and reused across frames or shifted to a new offset without re-running layout. Paint, `dom.View.GetBoundingClientRect()`, selection rectangle resolution, and `focus.Manager` spatial queries all consume this same immutable tree.

## The Six Formatting Contexts

During Stage 5, each unified `render.Box` dispatches to a formatting context based strictly on `ComputedStyle.Display`. Mutable scratch state for complex passes lives in `sync.Pool`-backed builders to keep 60 FPS frames allocation-light.

### 1. Block Formatting Context (BFC)

`BlockAlgorithm` stacks block-level children vertically along the block axis, applying top/bottom margins and delegating child sizing to `BuildChildSpace`. Block children with `Width: Auto` stretch to fill available inline space (with `DisplayTable` opting out to shrink-wrap to intrinsic column widths), while `KindContent` and `KindMaxContent` probe `ComputeMinMaxSizes`. When a block contains inline or text children, it wraps contiguous runs into an anonymous inline formatting context before resuming block flow.

### 2. Flex Formatting Context (FFC)

`FlexAlgorithm` runs a two-pass layout orchestrated by a pooled `FlexLineBuilder` (`flex_builder.go`). All geometry is translated into logical `MainSize` and `CrossSize` coordinates so a single implementation handles `row`, `row-reverse`, `column`, and `column-reverse` without duplicating direction branches.

In the **measure pass**, the builder collects flex items, computes their flex base sizes, and chunks them into lines when wrapping is enabled. In the **layout pass**, each line resolves `flex-grow` and `flex-shrink` using a **freeze-and-restart** loop: any item that hits its min or max constraint is frozen at its clamped size and the remaining free space is redistributed among unfrozen items, keeping resolution at $O(N)$ or near-$O(N)$ complexity. Once final main and cross sizes settle, the builder positions items according to `justify-content`, `align-items`, `align-self`, and `align-content`.

### 3. Grid Formatting Context (GFC)

`GridAlgorithm` implements CSS Grid in three distinct phases using a pooled `GridBuilder` (`grid_builder.go`, ADR-023):

1. **Matrix placement:** `PlaceItems` assigns every child a `(colStart, colSpan, rowStart, rowSpan)` cell rectangle using a packed `[]uint64` occupancy bitset. Explicitly positioned items are placed first, followed by auto-placed items flowing into the next free slot that fits their span.
2. **Track sizing:** `resolveTracks` resolves column widths first (combining fixed lengths, percentages, intrinsic content measurements, `fr` flexible tracks, and `GridColumnGap`) so row heights can measure wrapped content accurately at their final column widths. If the container has a fixed block size (`IsFixedBlockSize`, explicit length, or resolved percentage), rows re-resolve once the final viewport height is known so `fr` row tracks distribute remaining vertical space.
3. **Item layout & placement:** Each item receives a fixed `ConstraintSpace` matching the sum of its spanned tracks plus internal gaps, lays out recursively via its own `Display` algorithm, and is appended to `BoxFragmentBuilder` at its cumulative track-plus-gap offset.

### 4. Inline Formatting Context (IFC)

`InlineAlgorithm` avoids recursive tree walks during line breaking by flattening all inline descendants into a linear `[]InlineItem` stream via `InlineItemsBuilder`. Text nodes are whitespace-collapsed and shaped up front through `TextShaper.ShapeRun`, producing `ShapedCluster` spans tagged with simplified UAX line-break classes (`BreakNone`, `BreakSoft`, `BreakMandatory`, and `BreakAnywhere` for CJK/emoji).

The line breaker walks this flat stream linearly, wrapping at break opportunities into line-box fragments while tracking ascent, descent, and line height. Elements styled `DisplayInlineBlock` enter the stream as atomic inline items: they run their own internal block layout to determine an indivisible box size, then flow alongside text runs on the same line.

### 5. Table Formatting Context & Terminal Border Collapse

`TableAlgorithm` routes purely on `DisplayTable`, `DisplayTableRow`, and `DisplayTableCell` — no specialized render object types exist — and holds all mutable state in a pooled `TableFragmentBuilder` (`table_builder.go`, ADR-002). In **Pass 1 (Measurement)**, the builder groups header, body, and footer sections (wrapping stray rows in anonymous bodies), populates `tableGrid` accounting for `ColSpan` and `RowSpan`, computes per-column min/max widths, distributes spanning cell demands via `DistributeSpan`, and solves final column widths via `ResolveWidths`. In **Pass 2 (Layout)**, every cell lays out as an independent block formatting context constrained rigidly to its resolved column span width.

Ports control whether touching borders collapse via `LayoutMetrics.CollapseCellBorders` and `BorderOverlap`. GFX leaves collapse disabled, whereas Terminal sets `CollapseCellBorders: true` and `BorderOverlap: 1` so adjacent cell and row borders share one terminal cell and merge cleanly during Paint's global `resolveBorders` pass. When collapse is active, five coordinate rules keep table math exact:

- **Shared row/cell top border:** Cells are placed at `(X=0, Y=0)` inside their row (resetting `BoxFragmentBuilder`'s automatic `border.Top` inset to `0`) so cell and row borders overlap on the exact same terminal row.
- **Horizontal cell shift:** `GetCellShift` returns `1` whenever a cell's left border and the preceding cell's right border both exist, pulling the cell left by one column so both borders share a single cell.
- **Spanning cell adjustment:** For cells with `ColSpan > 1`, each internal junction where `tableGrid.ColJunctionOverlap[j]` is `true` subtracts `1` from the spanning cell's width because that collapsed junction column does not exist inside the span.
- **Vertical row collapse:** `AdjustRowOffset` returns `-1` when consecutive rows have touching borders, collapsing them onto one shared terminal row.
- **Exact budget accounting:** Table width and distributable column budget subtract only *actual* overlapping junctions tracked in `ColJunctionOverlap`, `LeftEdgeHasOverlap`, and `RightEdgeHasOverlap` — never unconditionally. When `LeftEdgeHasOverlap` is true, sections start at `X = padding.Left` (eliminating the left-border gap) and `childAvailWidth` expands so column 0 shares the table's left border column.

### 6. List Formatting Context (Virtual Markers)

`ListAlgorithm` implements `DisplayListItem` as a specialized two-column row layout (ADR-001). Instead of injecting phantom DOM or render nodes for bullets and numbers, the algorithm synthesizes a virtual, transient text fragment for the marker directly during layout based on `ListStyleType` and separates it from the item body by `LayoutMetrics.ListMarkerGap`. Ordered list numbers are derived via a direct $O(N)$ sibling walk of the logical tree, keeping the render tree free of synthetic marker state.

### Anchored Overlays

Outside normal flow, `OverlayAlgorithm` (`overlay.go`) positions `dom.AnchoredOverlay` elements against their anchor's bounding rectangle in viewport coordinates, applying smart flipping and best-fit fallback as described in [DOM, Style & Events](./dom-style-events.md).

Continue to [Reactive Layer & Tooling](./kitex-and-tooling.md) to explore how `kitex`, DevTools, and headless test harnesses build on top of the engine.
