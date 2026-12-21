---
title: Styling and units
description: Style GFX elements with sparse pixel styles, CSS shorthand spacing, borders, shadows, interaction states, paint-only animations, responsive @media queries, and color scheme presets.
platforms: [GFX]
---

> Building a Terminal app? Terminal styles use cell units. See [Terminal styling](../term/styling.md).

Start with `style.S()` from `github.com/masterkeysrd/kite/gfx/style` and chain one builder per property. Every builder returns a **new value**, leaving unset fields inherited or default, and `Merge` overlays only the fields explicitly set on its argument. Declare reusable styles at package level rather than rebuilding them on every render.

On the document loop, call `view.GetComputedStyle(n)` on a window, panel or popup.
If you only have a GFX node, use `gfx.HostOf(n).GetComputedStyle(n)`. The result is
a copy of `style.Computed` and a boolean that is false if the node has no resolved
style. The query may refresh pending style and layout.

<kite-example port="gfx" name="doc-styling" reactive="doc-styling-reactive" imperative="doc-styling-imperative" title="Save button" hint="Hover, press, Tab-focus, or disable Save to compare its interaction styles."></kite-example>

## Combine styles for application state

`Merge` overlays only the properties explicitly set on the second style onto the first. This badge keeps its display mode, padding, and bold typography in both states while swapping only its colors and border when a build fails:

<kite-example port="gfx" name="doc-styling-when" reactive="doc-styling-when-reactive" imperative="doc-styling-when-imperative" title="Conditional styles with Merge" hint="Toggle failure to overlay the warning style onto the base badge."></kite-example>

Keep interaction feedback (`Hover`, `FocusVisible`, `Active`, `Disabled`) in pseudo-state overrides rather than application state so the element responds without triggering a re-render.

## Borders, shadows, and transforms

GFX supports rounded borders (`BorderRounded`), drop shadows (`BoxShadow`), non-shifting rings (`Outline`), subtree opacity (`Opacity`), and paint-only translations (`Transform` with `Translate`, `TranslateX`, or `TranslateY`). `Outline` and `Transform` never participate in layout, so lifting a card or showing a focus ring cannot move neighboring elements:

<kite-example port="gfx" name="doc-styling-decoration" reactive="doc-styling-decoration-reactive" imperative="doc-styling-decoration-imperative" title="Decoration and transforms" hint="Compare rounded borders, shadows, non-shifting outlines, opacity, and paint-only lifts."></kite-example>

`BackgroundClip(v)` sets CSS `background-clip` for the box's own fill, not its children.
`style.BackgroundClipBorderBox` (default) paints under the border. Use
`style.BackgroundClipPaddingBox` to stop at its inner edge, or `style.BackgroundClipContentBox`
to exclude padding too. The fill follows the corresponding inner corner radii. The property
is not inherited: set it on individual cells even when borders collapse. As in CSS, the root
background spreads over the canvas.

## Interaction states

Pseudo-state overrides take a `*style.Style` pointer and apply in cascade order (weakest → strongest) on both `DefaultStyle()` and `RawStyle()`:

| State | When it applies |
| --- | --- |
| `Hover(&s)` | Pointer is over the element |
| `FocusWithin(&s)` | The element or any descendant holds focus |
| `Focus(&s)` | Element has focus from any source (click, keyboard, or `Focus()`) — best for text inputs |
| `FocusVisible(&s)` | Element received focus via keyboard navigation — best for buttons and toggles |
| `Active(&s)` | Pointer or activation key is pressed |
| `Checked(&s)` | Toggleable control is checked |
| `Indeterminate(&s)` | Toggleable control is in an indeterminate state |
| `Disabled(&s)` | Element is disabled |

Avoid changing border widths inside state overrides — use `Outline` or a border color change instead so the box never shifts layout. In `Merge`, a state override on the second style replaces the first style's override for that state as a whole.

## Animations

Attach a declarative `*style.Animation` for repeating or paint-only motion (`Transform`, `Opacity`, `Color`, `Background`, `Border` color/radius, `BoxShadow`, `Outline`). It runs without dirtying layout and pauses automatically whenever the element is clipped offscreen:

<kite-example port="gfx" name="doc-styling-animation" reactive="doc-styling-animation-reactive" imperative="doc-styling-animation-imperative" title="Declarative paint-only animation" hint="Pause or resume the alternating sweep animation."></kite-example>

For one-shot imperative transitions on layout or paint properties, call `el.Animate(keyframes, opts)` on a mounted element:

```go
card.Animate(
	animation.FromTo(style.S().Opacity(0), style.S().Opacity(1)),
	animation.KeyframeOptions{
		EffectTiming: animation.EffectTiming{Duration: 200 * time.Millisecond},
	},
)
```

## Responsive `@media` queries and viewport hooks

Attach conditional `@media` rules directly on any `style.Style` with `Media(q, ruleStyle)` or the callback form `MediaFunc(q, func(s style.Style) style.Style { ... })`. Build queries with `style.Q()` using logical pixel thresholds (`MinWidth`, `MaxWidth`, `MinHeight`, `MaxHeight`), orientation (`Portrait`, `Landscape`), host appearance (`Dark`, `Light`, `ColorScheme`), active native backdrop (`Backdrop(kinds...)`), OS reduce-transparency accessibility (`ReducedTransparency`), and boolean combinators (`And`, `Or`, `Not`):

```go
var (
	workspace = style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Gap(10).
		Padding(12).
		Background(style.Hex("#f6fafb")).
		MediaFunc(style.Q().MinWidth(760), func(s style.Style) style.Style {
			return s.
				FlexDirection(style.FlexRow).
				Gap(14).
				Padding(16)
		}).
		Media(style.Q().Dark(), style.S().
			Background(style.Hex("#16262d")).
			Color(style.Hex("#e2eef1")))

	sidebar = style.S().
		Display(style.DisplayNone).
		Width(style.Px(180)).
		Media(style.Q().MinWidth(760).And(style.Q().Portrait().Not()), style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn))
)
```

Matching rules merge in declaration order during style resolution (on both `DefaultStyle()` and `RawStyle()`), before pseudo-state overrides (`Hover`, `Focus`, `Active`, `Disabled`) so interaction states win over base/media declarations unless a matching `@media` rule replaces that pseudo-state override. A pseudo-state style can carry its own media rules, like `@media` around `:hover` in CSS: `style.S().Background(light).Media(style.Q().Dark(), style.S().Background(dark))` passed to `Hover` uses `dark` while hovered in dark mode. Whenever the window resizes or the OS color scheme changes, the engine automatically re-resolves only media-dependent nodes without re-rendering components.

`style.Q().Backdrop()` matches any host surface with a material behind it (`BackdropWindow`, `BackdropSidebar` or `BackdropPanel`), so content can let the material show through. It does not match `BackdropTransparent` (the app alone decides how see-through its content is there) or `BackdropOpaque`; list kinds to match exactly those, such as `style.Q().Backdrop(style.BackdropTransparent)`. `style.Q().ReducedTransparency()` matches the OS reduce-transparency accessibility signal (`Theme.ReducedTransparency`), so frosted translucent surfaces can declaratively swap for crisp opaque ones:

```go
card = style.S().
	Background(style.RGBA(255, 255, 255, 92)).
	Media(style.Q().Backdrop(style.BackdropWindow, style.BackdropPanel), style.S().
		Background(style.RGBA(255, 255, 255, 140)))
card = card.Media(style.Q().ReducedTransparency(), style.S().
		Background(style.Hex("#ffffff")))
```

Read the live values from component code with `ui.UseWindowState` (selecting `s.Backdrop` or `s.Opacity`) and `ui.UseTheme()` (whose snapshot includes `ReducedTransparency`).

When component logic or rendered text depends on the viewport dimensions, call `ui.UseViewport()`, which returns the current logical viewport `gfx.Size` (`Width`, `Height` in logical pixels) and re-renders on resize:

```go
var viewportBadge = kitex.FC("ViewportBadge", func(kitex.NoProps) kitex.Node {
	vp := ui.UseViewport()
	return ui.Box(ui.BoxProps{}, kitex.Textf("%.0f x %.0f px", vp.Width, vp.Height))
})
```

See the **Responsive** tab in `examples/gfx/layout` for a live playground combining `style.Media(...)` breakpoints, color-scheme rules, and `ui.UseViewport()`.

## Color scheme

Use `style.Q().Dark()` / `style.Q().Light()` inside `Style.Media(...)` or `Style.MediaFunc(...)` for declarative dark/light styling that updates without re-rendering. When component logic or a shared `Theme` context needs the active preference, read it with `ui.UseColorScheme()` (which returns `gfx.ColorSchemeLight`, `gfx.ColorSchemeDark`, or `gfx.ColorSchemeUnknown` and re-renders on OS theme changes):

<kite-example port="gfx" name="doc-styling-scheme" reactive="doc-styling-scheme-reactive" imperative="doc-styling-scheme-imperative" title="Color scheme presets" hint="Switch between Dark and Light to swap card style presets."></kite-example>

See the **5. Pseudo & Themes** tab in `examples/gfx/styling` for a live app using `ui.UseTheme()`, OS accent/accessibility flags, `SetColorSchemePreference`, and declarative `@media` dark/light rules, and the **4. Appearance** tab in `examples/gfx/capabilities` for live per-surface native backdrops (`SetBackdrop` on window & tray panel) and `style.Q().Backdrop(kinds...)`.

## Organizing styles with a `Theme` struct

As an app grows, keep color tokens in a `Palette`, derive reusable `style.Style` presets once in `newTheme(p Palette)`, and share the `Theme` through `kitex.CreateContext`:

```go
type Palette struct {
	Surface style.Color
	Border  style.Color
	Text    style.Color
	Accent  style.Color
	Hover   style.Color
}

type Theme struct {
	Card   style.Style
	Button style.Style
}

func newTheme(p Palette) Theme {
	hover := style.S().
		Background(p.Hover)

	ring := style.S().
		Outline(style.Outline{
			Width:  2,
			Offset: 1,
			Color:  p.Accent,
		})

	return Theme{
		Card: style.S().
			Padding(16).
			Background(p.Surface).
			Color(p.Text).
			Border(style.BorderRounded(1, p.Border, 10)),
		Button: style.S().
			Padding(6, 12).
			Background(p.Surface).
			Color(p.Text).
			Border(style.BorderRounded(1, p.Border, 6)).
			Cursor(style.CursorPointer).
			Hover(&hover).
			FocusVisible(&ring),
	}
}
```

Prebuild `lightTheme` and `darkTheme` once at package level, provide the active one with `themeCtx.Provider(theme, app)`, and read it in components via `kitex.UseContext(themeCtx)`.

## Units, layout, and typography reference

<details>
<summary>Units and scale factor</summary>

| Unit / value | Meaning |
| --- | --- |
| `style.Px(v)` | Fixed length in logical pixels |
| `style.Pct(v)` | Percentage of the reference size (`50` means half) |
| `style.Fr(v)` | Share of remaining space in a grid track |
| `style.Auto` | Let layout choose the size |
| `style.Content` | Size to the content |
| `style.MaxContent` | Intrinsic size without soft line breaks |

`Width`, `Height`, `Min*`/`Max*`, flex basis, grid tracks, and `Transform` translations take a `Dimension`. `Padding`, `Margin`, gaps, font sizes, borders, radii, outlines, and shadows take plain `float32` logical pixels, automatically scaled by the display's **scale factor** (`headless.Config.ScaleFactor` on offscreen engines).

</details>

<details>
<summary>Display, sizing, spacing, flex, and grid</summary>

| Area | Builders |
| --- | --- |
| Display | `DisplayBlock` (default), `DisplayFlex`, `DisplayInline`, `DisplayInlineBlock`, `DisplayInlineFlex`, `DisplayGrid`, `DisplayListItem`, `DisplayTable`, `DisplayTableRow`, `DisplayTableCell`, `DisplayNone` |
| Sizing | `Width`, `Height`, `MinWidth`, `MaxWidth`, `MinHeight`, `MaxHeight` |
| Padding & Margin | CSS shorthand `Padding(all)`, `Padding(vert, horiz)`, `Padding(top, horiz, bot)`, `Padding(top, right, bot, left)`; per-side `PaddingTop`/`Right`/`Bottom`/`Left`/`Horizontal`/`Vertical` (same for `Margin*`) |
| Flex | `FlexDirection`, `FlexWrap`, `JustifyContent`, `AlignItems`, `AlignContent`, `AlignSelf`, `Order`, `Gap(all)` / `Gap(row, col)`, `RowGap`, `ColumnGap`, variadic `Flex(grow)`, `Flex(grow, shrink)`, `Flex(grow, shrink, basis)` |
| Grid | Variadic `GridTemplateColumns` / `GridTemplateRows`, `style.Repeat(n, tracks...)...`, `GridColumn` / `GridRow` with `style.GridLine(n)`, `style.Span(n)`, `style.GridArea(start, end)`, `GridGap`, `GridRowGap`, `GridColumnGap` |

```go
dashboard := style.S().
	Display(style.DisplayGrid).
	GridTemplateColumns(style.Px(240), style.Fr(1)).
	GridGap(12)
```

</details>

<details>
<summary>Overflow and scrollbars</summary>

| Property | Values |
| --- | --- |
| `OverflowX`, `OverflowY` | `OverflowVisible` (default), `OverflowHidden`, `OverflowClip`, `OverflowScroll`, `OverflowAuto` |
| `ScrollbarX`, `ScrollbarY` | Non-inherited; `true` by default; toggle scrollbar drawing on `Scroll`/`Auto` containers |
| `ScrollbarMode` | Inherited; `ScrollbarClassic` (default, reserves layout gutter space) or `ScrollbarOverlay` (floats flush inside the border-box without reserving layout space) |
| `ScrollbarWidth(px)` | Inherited; scrollbar lane thickness in logical pixels (defaults to `10`) |
| `ScrollbarColor(thumb, track)` | Inherited; sets thumb and track colors and derives hover/active thumb tints when unset |
| `Scrollbar(style.Scrollbar{...})` | Full sparse scrollbar configuration (`X`, `Y`, `Mode`, `Width`, `Radius`, `Inset`, `TrackColor`, `TrackBorderColor`, `ThumbColor`, `ThumbHoverColor`, `ThumbActiveColor`) |

Scrollbar lanes sit inside the border, outside the padding. Tracks avoid rounded corners.
When content overflows, scrollbars support thumb dragging, track click-to-page, and
hover/active feedback. Any `Box` with a constrained height and `OverflowY(style.OverflowAuto)`
scrolls when needed; there is no separate scroll element.

On an enabled axis where the content fits, `OverflowAuto` draws no bar and reserves no gutter.
With `OverflowScroll`, classic scrollbars keep the gutter and draw the track and border at
half their configured opacity without a thumb. The gutter blocks presses without paging,
dragging, or hover feedback.

Overlay scrollbars never reserve space. With either `OverflowScroll` or `OverflowAuto`,
an overlay on a fitting axis is hidden and clicks reach the content beneath it.

</details>

<details>
<summary>Typography and decoration builders</summary>

| Property | Notes |
| --- | --- |
| `FontFamily`, `FontSize`, `LineHeight` | Inherited. Defaults to `sans-serif` at `14 px`; non-positive `LineHeight` uses font metrics. Families resolve via the [font registry](services.md#fonts). |
| `FontWeight`, `FontStyle`, `Color` | Inherited. Weight (`FontWeightNormal`, `FontWeightMedium`, `FontWeightBold`, `300..900`), italic, and text color. |
| `TextAlign`, `TextOverflow`, `WhiteSpace`, `OverflowWrap` | Alignment, ellipsis truncation, and line wrapping. |
| `BackgroundClip(v)` | Border box (default), padding box, or content box; not inherited |
| `Background(c)` | `style.Hex("#116f73")`, `style.RGB`, `style.RGBA`, `style.White`, `style.Black`, `style.Transparent`, or `c.WithAlpha(0.5)` |
| `Border(...)` | `style.BorderAll(w, c)`, `style.BorderRounded(w, c, r)`, or `style.Border{Widths, Color, Radius}` |
| `BorderCollapse(m)` | Inherited; `BorderSeparate` (default) or `BorderCollapse` (merges touching table, row, and cell borders into single seams) |
| `BoxShadow(...)` | `style.BoxShadow{OffsetX, OffsetY, Blur, Spread, Color}` |
| `Outline(...)` | `style.Outline{Width, Offset, Color}` — drawn outside the border without shifting layout |
| `Transform(...)` | `style.Translate(x, y)`, `TranslateX`, `TranslateY` (`style.Percent` resolves against the element's border box) |
| `Opacity(v)` | `0` to `1`, applied to the element and its descendants |
| `BackdropFilter(f)` | Non-inherited; filters pixels behind the element (clipped to `Border.Radius`) before painting its own background and borders. Chain `Blur(radiusPx)`, `Brightness`, `Contrast`, `Grayscale`, `Saturate`, `Invert`, `Sepia`, and `HueRotate`, or use `style.BackdropBlur(px)`, `style.BackdropBrightness(v)`, etc. |
| `MixBlendMode(m)` | Non-inherited; CSS separable blend mode compositing the element's own background, borders, and children onto its backdrop: `BlendNormal` (default), `BlendMultiply`, `BlendScreen`, `BlendOverlay`, `BlendDarken`, `BlendLighten`, `BlendColorDodge`, `BlendColorBurn`, `BlendHardLight`, `BlendSoftLight`, `BlendDifference`, `BlendExclusion` |
| `Cursor(c)` | `CursorDefault`, `CursorPointer`, `CursorText`, `CursorNotAllowed`, `CursorGrab`, `CursorResizeEW`, `CursorResizeNS` |

</details>
