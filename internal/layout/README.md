# Kite Layout Engine

The `layout` package implements Kite's high-performance, LayoutNG-inspired layout engine. Its primary responsibility is to take a tree of style-resolved nodes and compute their exact physical dimensions and positions, outputting an **Immutable Fragment Tree**.

## Intent and Philosophy

Unlike traditional layout engines that mutate the state of logical DOM nodes or render objects during measurement, this engine adheres to strict separation of constraints and immutability:
1. **No Mutations During Layout:** Layout algorithms never modify the incoming `Node` or its styles.
2. **Immutable Outputs:** The result of a layout operation is a `Fragment`. Once created, a `Fragment` is strictly read-only.
3. **Stateless Positioning:** A `Fragment` does not know its absolute position on the screen, nor does it contain a pointer to its parent. Its position (offset) is stored in the parent's `FragmentLink`. This allows identical fragments to be cached and reused in entirely different positions.
4. **Cache-Driven:** If a node's constraints (available space) and styles have not changed, the engine instantly returns the cached `Fragment`, skipping the subtree walk.

## Core Data Structures

*   **`Node`**: An interface representing the input to the layout engine (implemented by `render.Box` and `render.Text`). It provides access to port-independent `layout.Style` values and an iterator over its children.
*   **`ConstraintSpace`**: The input parameters for a layout operation. It defines the available size (width/height) and specifies whether those dimensions are fixed or flexible (e.g., shrink-to-fit).
*   **`Fragment`**: The physical, read-only output. It contains a `geom.Size` and a slice of `FragmentLink`s (children fragments and their X/Y offsets).
*   **`BoxFragmentBuilder`**: A mutable builder used by algorithms to accumulate inline size, block size, and child fragments. Calling `builder.ToFragment()` seals it into an immutable `Fragment`.
*   **`FlexLineBuilder`**: A specialized builder for the flex algorithm that manages item collection, line breaking, space distribution, and alignment state.
*   **`MinMaxSizes`**: Represents the intrinsic minimum (shrink-wrapped) and maximum (fully expanded) sizes of a node before flex or percentage rules are applied.

## The Layout Flow

Every layout operation broadly follows these steps:
1.  **Cache Check:** A clean node can reuse a fragment when its layout inputs match. For a flex row with a fixed assigned height, the enclosing box can grow without changing the row or its children. The row can then reuse its fragment at a new offset. Percentage height limits that read the enclosing box’s height must still match; a changed assigned size is not a position-only change.
2.  **Measurement Pass (Intrinsic Sizing):** Flex layout may probe a subtree with unconstrained height before assigning its final size. Probe results are stored separately. On a probe-cache miss, measurement may read the clean final fragment if its constraints and layout metrics match. It never replaces final geometry with temporary probe geometry, so paint, scrolling, and hit testing still see the committed layout.
3.  **Constraint Resolution:** The algorithm resolves percentage sizes and auto margins against the `ConstraintSpace`.
4.  **Child Layout:** The algorithm loops over its children, creates a new `ConstraintSpace` for each, and calls `Layout()` on them.
5.  **Assembly:** Children fragments are placed at specific X/Y coordinates via `builder.AddChild()`.
6.  **Finalization:** The builder is sealed into a `Fragment`, cached on the `Node`, and returned.

---

## Layout Algorithms

The engine routes nodes to specific formatting context algorithms based on their `style.Display` property.

### Block Algorithm (`block.go`)

The Block Formatting Context (BFC) algorithm implements standard vertical stacking, the default behavior for `display: block` elements.

#### Detailed Flow
1. **Width Resolution**: The algorithm first resolves the block's inline size (width). If the width is `Auto` and the `ConstraintSpace` permits, the block stretches to fill the available inline space, minus any margins, borders, or padding.
2. **Child Traversal**: It iterates over its children in DOM sequence.
3. **Child Constraint Generation**: For each child, a new `ConstraintSpace` is built. The child's available width is locked to the parent's resolved content width.
4. **Layout & Positioning**: The child's `Layout()` method is invoked, yielding an immutable `Fragment`. The Block algorithm calculates the child's `X` offset (handling margins and text alignment) and `Y` offset (tracking the accumulated block height of all preceding siblings).
5. **Height Resolution**: After all children are laid out, the Block algorithm determines its own final block size (height). If the height is explicitly set, it uses that; otherwise, it shrink-wraps to the bottom edge of the last child (plus padding and borders).
6. **Margin Collapsing**: *(Note: Terminal UI margin collapsing rules are simpler than web CSS, often just resolving explicit cell gaps).*

### Flex Algorithm (`flex.go`, `flex_builder.go`)

The Flex Formatting Context handles 1D layouts with advanced alignment, wrapping, and distribution of space. It is designed to be agnostic of the `FlexDirection` (Row vs. Column) by operating on **Main** and **Cross** axes using a geometry abstraction (`flexGeometry`). All mutable state for the algorithm is encapsulated in the `FlexLineBuilder`.

#### Detailed Flow
The flex algorithm is heavily optimized to avoid exponential ($O(n^2)$) layout times by strictly caching intermediate results across its two-pass system.

##### Pass 1: Intrinsic Measurement & Line Generation
1. **Item Collection**: All flex children are gathered. If `display: inline` children are found alongside blocks, they are bundled into an `AnonymousBlock` to participate as a single flex item.
2. **Order Sorting**: Items are reordered based on their CSS `order` property.
3. **Base Size Calculation**: The intrinsic `MinMaxSizes` of each item are measured. The item's `BaseSize` and `HypotheticalMainSize` (its size before any growing or shrinking) are calculated based on the available main-axis space.
4. **Line Breaking**: Using `FlexLineBuilder.ComputeLines()`, the algorithm accumulates items into logical `FlexLine` groupings. When the sum of `HypotheticalMainSize`s exceeds the available main space, a new line is started (if `flex-wrap` is enabled).

##### Pass 2: Flexible Length Resolution
For each logical line, the `FlexLineBuilder` distributes the remaining free space (or shrinks items if they overflow) using `ResolveFlexibleLengths()`:
1. **Determine Free Space**: `Available Space - Sum(HypotheticalMainSize)`.
2. **Freeze Inflexible Items**: Items with `flex-grow: 0` (when there's extra space) or `flex-shrink: 0` (when overflowing) are "frozen" at their hypothetical sizes.
3. **Distribute Space**: The remaining space is distributed proportionally among the unfrozen items based on their `flex-grow` or `flex-shrink` factors.
4. **Min/Max Clamping Loop (Freeze and Restart)**: If a stretched/shrunk item hits its `min-width` or `max-width`, it is clamped, marked as "frozen", and the algorithm loops again to redistribute the leftover space among the remaining unfrozen items.

##### Final Layout & Alignment
1. **Forced Child Layout**: Every child is laid out again. This time, the parent builds a `ConstraintSpace` with strict, fixed dimensions based on the resolved flexible sizes. The child *must* obey these constraints, returning its final immutable `Fragment`.
2. **Main-Axis Alignment**: Using `FlexLineBuilder.AlignLine()`, the algorithm calculates the exact `X` (or `Y` for columns) coordinate for each item on the line based on `justify-content`.
3. **Cross-Axis Alignment**: Using `FlexLineBuilder.AlignCrossAxis()`, the algorithm handles `align-content` (for multiple lines) and `align-items`/`align-self`, calculating the perpendicular coordinate for each item.

### Inline Algorithm (`inline.go`)

The Inline Formatting Context (IFC) is highly specialized for text handling, operating very differently from Block and Flex contexts. It uses a flat-list architecture to maximize memory locality and line-breaking performance.

#### Detailed Flow
1. **Anonymous Wrapping**: The engine enforces that inline elements cannot be direct children of Flex or standard Block contexts without an intermediary. The parent engine creates an `AnonymousBlock`, which then delegates entirely to the Inline algorithm.
2. **Pre-Layout Collection**: Instead of walking a deep tree recursively during layout, the algorithm flattens all inline children (`<span>`, `<text>`, `<icon>`) into an array of `InlineItem`s.
3. **Whitespace Collapsing**: Based on `white-space` rules, consecutive spaces, tabs, and newlines are collapsed or preserved.
4. **Shaping & Measurement**: The host supplies a `TextShaper` that returns cluster advances, break opportunities, and vertical run metrics in layout quanta. `TextHitTester` maps byte offsets to and from fragment coordinates using those advances and line heights. Terminal uses the clusters directly. GFX also retains an immutable positioned glyph run on the finalized text fragment: a whole line can reuse the measurement result, while a wrapped or truncated fragment gets a run for its final text. Paint consumes the reference without reshaping the string.
5. **Line Breaking**: The algorithm iterates through the `InlineItem`s, accumulating their advances.
   - When the accumulated width exceeds the `ConstraintSpace.AvailableSize`, the algorithm looks backwards for the nearest valid "soft break" opportunity (usually a space or hyphen).
   - The line is split at that index.
6. **Line Box Construction**: For each broken line, a `LineBox` fragment is generated. The text elements inside are aligned vertically (handling varying font heights or inline-block vertical alignment, like `baseline` or `middle`). 
7. **Bidi Reordering (UAX#9)**: If RTL (Right-to-Left) text is present, the physical order of the fragments inside the `LineBox` is reversed or shuffled according to the Unicode Bidirectional Algorithm before final fragment assembly.

### List Algorithm (`list.go`)

The List Formatting Context (LFC) implements the layout for `display: list-item` elements. It specializes in rendering markers (bullets, numbers) using a virtual, layout-driven strategy that avoids phantom render objects.

#### Detailed Flow
1. **Virtual Marker Synthesis**: Unlike web engines that inject anonymous boxes for list markers, the `ListAlgorithm` synthesizes the marker as a transient, physical text fragment directly during the layout phase. This adheres to the "Unified Render Box" principle and prevents architectural leaks.
2. **Two-Column Row Layout**: The algorithm formats the list item as a logical two-column row:
   - **Column 1**: Contains the synthesized marker fragment (e.g., "• " or "1. "), measured to its exact cell width using the text shaper.
   - **Column 2**: Contains the actual child content of the list item, laid out using standard Block layout rules.
3. **Ordinal Calculation**: For numbered lists (`ListStyleDecimal`), the algorithm computes the ordinal by walking the previous logical siblings of the node to count consecutive `display: list-item` elements.
4. **Content Wrapping**: Multi-line content in Column 2 is constrained to the remaining available inline space, ensuring that text wraps cleanly adjacent to the marker rather than underneath it.

### Table Algorithm (`table.go`, `table_builder.go`)

The Table Formatting Context (`DisplayTable`) implements a rigorous two-pass layout algorithm to resolve intrinsic grid column dimensions and handle complex cell spanning (`ColSpan`, `RowSpan`). All mutable state for the two-pass process is managed by a dedicated `TableFragmentBuilder`.

#### `TableFragmentBuilder` (`table_builder.go`)

The `TableFragmentBuilder` is the central state-management object for a single table layout run. It is created by `TableAlgorithm` and threaded through to `TableSectionAlgorithm` and `TableRowAlgorithm`. Its responsibilities are:

1. **Section Grouping**: Collects `thead`, `tbody`, and `tfoot` children via `AddHeaderChild`, `AddBodyChild`, and `AddFooterChild`. Direct row or non-row children are wrapped into anonymous section and row nodes automatically.
2. **Grid Construction** (`BuildGrid`): Builds a logical 2D grid (`tableGrid`) by walking all rows and cells. The grid records each cell's `ColStart`, `ColSpan`, and `RowSpan`, resolving overlapping cells due to `RowSpan`. It also pre-computes per-column-junction border-overlap flags (see below).
3. **Column Sizing** (`DistributeSpan`): Populates `colMinMax []MinMaxSizes` — one entry per column. Single-span cells are measured first, then multi-span cells distribute any excess width proportionally across the spanned columns.
4. **Width Resolution** (`ResolveWidths`): Resolves the final per-column pixel widths (`colWidths`) given the table's total resolved inline size. The distributable budget is widened by the sum of *actual* collapsed junction `Unit` overlaps (not all junctions unconditionally).
5. **Port-Agnostic Border-Collapse & Edge Suppression**: When `Style.BorderCollapse == BorderCollapse` (default is `BorderSeparate`), computes per-edge `Unit` overlaps (`min(widthA, widthB)`), applies `AdjustRowOffset` and per-row cell geometry shifts, and records `Fragment.SuppressedBorders` (`EdgeMask`) according to CSS conflict resolution (wider border wins -> higher `BorderPrecedence` wins -> cell beats table/row -> top/left cell wins ties).

#### Border-Collapse Coordinate Model

Kite implements port-agnostic CSS `border-collapse` driven by `Style.BorderCollapse` (`BorderSeparate` default, `BorderCollapse` opt-in, inherited across DOM descendants). When `BorderCollapse` is active:

**Horizontal (X-axis) — cell-to-cell:**
- Cells are placed at `X = 0, Y = 0` within the row (no row border inset) when collapsed.
- For each column boundary `j | j+1` where a cell ending at `j` has `Right > 0` and a cell starting at `j+1` has `Left > 0`, `ColJunctionOverlap[j]` records `max_r(min(leftCell.Right, rightCell.Left))` in layout `Unit`s.
- `computeCellHorizontalGeometry` shifts subsequent cells left by `ColJunctionOverlap[j]` (or by `min(wL, wR)` when a row uses narrower borders than `ColJunctionOverlap[j]`) and subtracts internal `ColJunctionOverlap[j]`s from `ColSpan > 1` cells.

**Vertical (Y-axis) — row-to-row:**
- Row block size equals `maxCellHeight + rowPadBottom` (no extra `border.Bottom`).
- Consecutive rows with touching borders shift by `-min(prevRow.BottomEdge.width, nextRow.TopEdge.width)` via `AdjustRowOffset` and `interRowShifts`.

**Table-edge overlaps & `SuppressedBorders`:**
- `LeftEdgeOverlap`, `RightEdgeOverlap`, `TopEdgeOverlap`, and `BottomEdgeOverlap` collapse the table's own outer borders against outer cells when table padding on that side is `0`.
- Losing sides on shared seams are marked in `Fragment.SuppressedBorders` (`EdgeMask`) so GFX and Term painters never double-draw translucent seams or overwrite winning borders with a losing cell's background.

#### Detailed Flow

##### Pass 1: Grid Sizing & Measurement
1. **Section Grouping**: `TableAlgorithm` walks its children and calls the appropriate `builder.Add*Child` method to populate the three section buckets (header, bodies, footer). Anonymous wrappers are created for stray rows or cells.
2. **Grid Construction** (`BuildGrid`): Flattens all rows from all sections and builds `tableGrid`, computing `ColJunctionOverlap`, `LeftEdgeOverlap`, `RightEdgeOverlap`, and horizontal cell-to-cell / table-edge `SuppressedBorders`.
3. **Column Sizing**: Single-span cells are measured first (`IntrinsicMinMaxSizes`), then multi-span cells run `DistributeSpan` (accounting for internal `ColJunctionOverlap`s) to push any excess width into the spanned columns.
4. **Table Width Resolution**: `tableMinMax` sums the per-column min/max values, then subtracts the `ColJunctionOverlap`s and outer edge overlaps. `parentDecorX` (table borders + padding) is added back.
5. **Column Width Distribution** (`ResolveWidths`): The distributable pixel budget is `resolvedInlineSize - parentDecorX + overlaps_added_back`. This is distributed proportionally to max-content sizes, then evenly for any remainder.

##### Pass 2 & 3: Row & Cell Layout
1. **Section Invocation**: For each section (in header → body → footer order), `TableAlgorithm` builds a `ConstraintSpace` whose width is `childAvailWidthBase` (accounting for edge overlaps) and passes it to `TableSectionAlgorithm`, along with the relevant slice of `tableGrid.Rows` and the resolved `colWidths`.
2. **Row Measurement & Shifting**: `TableSectionAlgorithm` measures cells, resolves `RowSpan > 1` vertical height distribution, and computes `interRowShifts` and `AdjustRowOffset`.
3. **Suppression & Assembly**: `resolveRowSuppression` finalizes vertical and row-vs-cell `SuppressedBorders` on rows, cells, and the table, and `TableSectionAlgorithm` attaches `RowSpan == 1` cells to rows and `RowSpan > 1` cells directly to the section fragment.
