---
title: Styling
description: Compose sparse terminal styles with interaction states, borders, typography, colors, media queries, and themes.
platforms: [Terminal]
---

> Building a GFX app? GFX styles are measured in pixels. See [GFX styling and units](../gfx/styling.md).

Start with `style.S()` from `github.com/masterkeysrd/kite/term/style`. Every builder returns a **new value**; assign the result or pass it directly to an element. Properties use `Optional[T]` internally, so missing and explicitly set zero values are different: setting `Bold(false)` overrides inherited boldness, while omitting `Bold` leaves it inherited.

On the document loop, call `engine.GetComputedStyle(n)` to read a copy of the
resolved `style.Computed` value. From a terminal document, use
`term.TerminalFrom(doc).GetComputedStyle(n)`. The query may refresh pending style
and layout. The second result is false if the node has no resolved style.

<kite-example name="doc-styling" reactive="doc-styling-reactive" imperative="doc-styling-imperative" title="Save button" hint="Hover or focus Save to compare its interaction styles."></kite-example>

The input previews use a tinted fill instead of an outline. With no top or bottom border and no vertical padding, focus changes the colors without changing the field's one-row height:

```go
inputFocus := style.S().
	Background(style.Hex("#25354f")).
	Foreground(style.Hex("#ffffff"))

inputStyle := style.S().
	Border(style.EmptyBorder()).
	Padding(0, 1).
	Background(style.Hex("#1e293b")).
	Foreground(style.Hex("#e2e8f0")).
	Focus(inputFocus)
```

## Cascade and interaction states

The four cascade origins resolve from weakest to strongest: inherited → element defaults → author → UA intrinsic. When debugging a value, first check whether that property inherits at all:

| Origin | What it supplies |
| --- | --- |
| Inherited | Parent foreground, bold, italic, underline, strikethrough, text alignment, and wrapping. Width, padding, background, reverse, and borders do not inherit. |
| Element defaults | The element's normal presentation (`DefaultStyle()`), such as inline display for a span. Parent text properties overlay the element baseline, so a parent foreground can replace a default foreground. |
| Author | Properties you set with `.Style(...)`, including matching media and interaction rules (`RawStyle()`). |
| UA intrinsic | Properties the control needs to work (`IntrinsicStyle()`). An input's required overflow clipping wins even over an explicit author setting. |

### Interaction states

Declare pseudo-state overrides directly on a style (evaluated on both `DefaultStyle()` and `RawStyle()`). Matching rules merge in declaration order, so declaring states in this cascade order gives weakest → strongest precedence:

| State | When it applies |
| --- | --- |
| `Hover(s)` | Pointer is over the element (requires a backend that reports mouse motion) |
| `FocusWithin(s)` | The element or any descendant holds focus |
| `Focus(s)` | Element has focus from any source (click, keyboard, or `Focus()`) — use on text inputs |
| `FocusVisible(s)` | Element received focus via keyboard navigation — use on buttons and toggles |
| `Active(s)` | Pointer or activation key is pressed |
| `Checked(s)` | Toggleable control (checkbox, radio, switch) is checked |
| `Indeterminate(s)` | Control is in an indeterminate state |
| `Disabled(s)` | Element is disabled |

Unlike GFX (`*style.Style`), terminal pseudo-state builders take `style.Style` by value. Use `Pseudo(state, s)` to require multiple flags at once (for example `style.PseudoHover | style.PseudoFocus`), and `Selection(s)` to style selected text ranges (`Foreground` and `Background` only, inherited by descendants).

## Combine styles for application state

`Merge` overlays just the properties the argument sets. `When` performs that merge only if its condition is true. This badge keeps its padding and bold text in both states; only a failed build gets the warning color:

<kite-example name="doc-styling-when" reactive="doc-styling-when-reactive" imperative="doc-styling-when-imperative" title="Conditional style" hint="Toggle the failure state to apply the warning style."></kite-example>

`When` tests the boolean when you build the style; reapply the style if the data changes. For interaction feedback, prefer pseudo-state rules above so the button updates without an event handler.

## Box edges, borders, and typography

For a section heading, leave space outside the box with `Margin`, inset its text with `Padding`, and draw only a bottom rule:

```go
headingStyle := style.S().
	Margin(1, 0).
	Padding(0, 2).
	Border(style.EmptyBorder()).
	BorderBottom(true, style.BorderSingle)

heading := element.Box(headingStyle, "Build summary")
```

<kite-example name="doc-styling-borders" reactive="doc-styling-borders-reactive" imperative="doc-styling-borders-imperative" title="Border presets" hint="Compare the four outlines."></kite-example>

| Need | Builder or value |
| --- | --- |
| Space on all sides | `Padding(n)` or `Margin(n)` |
| Different vertical and horizontal space | `Padding(vertical, horizontal)`; `Margin` takes the same forms |
| Four independent sides | `Padding(top, right, bottom, left)` or the corresponding `Margin` call; there is no three-value shorthand |
| Adjust one side or axis | `PaddingLeft(2)`, `PaddingHorizontal(2)`, `MarginBottom(1)`, or `BorderTop(false)` after a shorthand |
| Draw an outline | `style.SingleBorder()`, `style.RoundedBorder()`, or `style.DoubleBorder()` with `Border(...)`; all occupy one cell per visible edge (`BorderThick` and `BorderASCII` are also available via `BorderStyle`) |
| Start without an outline | `style.EmptyBorder()` leaves every edge off; enable only the sides you need |

### Typography and text attributes

| Property | Values and notes |
| --- | --- |
| `Foreground(c)` | Text color; **inherited** by descendants |
| `Bold(b)`, `Italic(b)`, `Underline(b)`, `Strikethrough(b)` | Boolean text attributes; **inherited** (set `false` explicitly to clear an ancestor's attribute) |
| `BackgroundClip(v)` | Background painting area; **not inherited** |
| `Background(c)`, `Reverse(b)` | Cell background fill and foreground/background swap; **not inherited** |
| `Opacity(v)` | Subtree opacity multiplier in `[0, 1]` (default `1.0`); **not inherited**, multiplies down the paint tree across backgrounds, text, borders, and scrollbars (`0` hides the subtree while keeping layout space) |
| `MixBlendMode(m)` | CSS separable blend mode (`BlendNormal` through `BlendExclusion`); **not inherited**, composites the element's cells against existing backdrop colors |
| `BackdropFilter(f)` | Chain of CSS color-space filters (`Brightness`, `Contrast`, `Grayscale`, `Saturate`, `Invert`, `Sepia`, `HueRotate`); **not inherited**, transforms underlying cell colors while preserving glyphs and borders |
| `Transform(tr)` | Paint-only geometric translation (`Translate`, `TranslateX`, `TranslateY` in `Cells` or `Percent` of the element's border-box); **not inherited**, never triggers layout, isolates borders from underlying junctions, and shifts hit-testing to match the painted position |
| `Animation(a)` | Declarative visibility-gated paint-only style animation (`*style.Animation`); **not inherited**, ticks only while visible inside the active clip rect and resets cleanly when hidden or disconnected |
| `TextAlign(v)` | `TextAlignLeft`, `TextAlignCenter`, `TextAlignRight`; **inherited** |
| `TextWrap(v)`, `TextOverflow(v)` | Wrapping (`TextWrapWord`, `TextWrapChar`, `TextWrapNone`) and overflow (`TextOverflowClip`, `TextOverflowEllipsis`); **inherited** |
| `WhiteSpace(v)`, `WordBreak(v)`, `OverflowWrap(v)` | Whitespace preservation (`WhiteSpaceNormal`, `WhiteSpacePre`, `WhiteSpacePreWrap`, `WhiteSpaceNoWrap`) and break rules (`WordBreak*`, `OverflowWrap*`); **inherited** |

Because text attributes and wrapping inherit from parent boxes, set defaults once on a container and override only where needed.

A terminal border occupies a whole cell. The default `style.BackgroundClipBorderBox` fills
that cell behind the line. `BackgroundClip(style.BackgroundClipPaddingBox)` preserves the
underlying background in border cells. `style.BackgroundClipContentBox` also skips padding
cells. Set the clip on each header cell to keep its fill inside collapsed table lines.

## Colors and preferred color scheme

| Source | Use |
| --- | --- |
| Channel values | `style.RGB(r, g, b)` is opaque (`color.RGBA`); `style.RGBA(r, g, b, a)` returns straight-alpha `color.NRGBA` when `a < 255` (`color.RGBA` when `a == 255`). All channels are bytes. |
| Known hex literal | `style.Hex("#fc0")` accepts 3, 6, or 8 hex digits with an optional `#`; invalid input returns opaque black. |
| User-supplied hex string | `style.ParseHex(text)` returns a color and an error so you can reject a typo. |
| Numeric RGB literal | `style.HexInt(0xffcc00)` takes a 24-bit RGB value, not a palette index. |
| Host foreground or background | Pass `style.TerminalDefault` rather than guessing a contrasting RGB value. |

### Translucent compositing and `Opacity`

Because terminal emulators do not natively blend per-cell alpha channels, Kite composites translucent colors in the framebuffer before sending cells to the backend:

- **Translucent backgrounds (scrims):** Painting a box or overlay with `0 < alpha < 255` (via `style.RGBA`, 8-digit hex, or `Opacity`) preserves underlying glyphs, attributes, and box-drawing borders while alpha-blending both existing `Fg` and `Bg` toward the scrim color.
- **Translucent foregrounds:** Translucent `Foreground` colors (`0 < alpha < 255`, non-`TerminalDefault`) blend against the cell's resolved background.
- **Element `Opacity(v)`:** Multiplies down the paint tree like CSS `opacity`, scaling backgrounds, foreground text, borders, and scrollbars without affecting layout. When blending over empty or `style.TerminalDefault` cells, the framebuffer falls back to black/white on dark or unknown schemes and white/black on `style.ColorSchemeLight`.
- **`BackdropFilter(f)`:** Terminal cell grids have no spatial blur, so `style.BackdropFilter` supports the 7 CSS color-space filters (`Brightness`, `Contrast`, `Grayscale`, `Saturate`, `Invert`, `Sepia`, `HueRotate`). Build a chain with `style.BF().Brightness(0.7).Grayscale(0.5)` or single-filter constructors like `style.BackdropInvert(1)`. Filters run cell-by-cell over the element's clipped bounds before painting its own background, border, and children—transforming existing `Fg` and `Bg` while preserving glyphs, text attributes, and box-drawing borders.
- **`MixBlendMode(m)`:** Supports all 12 CSS Compositing Level 1 separable blend modes (`BlendNormal`, `BlendMultiply`, `BlendScreen`, `BlendOverlay`, `BlendDarken`, `BlendLighten`, `BlendColorDodge`, `BlendColorBurn`, `BlendHardLight`, `BlendSoftLight`, `BlendDifference`, `BlendExclusion`) to blend an element's backgrounds, borders, and text against existing cell colors in the framebuffer.

```go
modalBackdrop := style.S().
	BackdropFilter(style.BF().Brightness(0.6).Grayscale(0.8)).
	Background(style.RGBA(0, 0, 0, 128))

badge := style.S().
	Foreground(style.RGB(255, 255, 255)).
	MixBlendMode(style.BlendDifference)
```

For a theme setting, report an invalid color instead of silently turning the text black:

```go
func accentStyle(hex string) (style.Style, error) {
	accent, err := style.ParseHex(hex)
	if err != nil {
		return style.S(), err
	}
	return style.S().Foreground(accent), nil
}
```

### Preferred color scheme

`ColorScheme` is the host's background preference, not a palette. Supply a base style that works when the preference is unknown. A dark or light rule matches only that preference, and every constraint in a chained query must match. The buttons simulate a change in host preference:

<kite-example name="doc-styling-scheme" reactive="doc-styling-scheme-reactive" imperative="doc-styling-scheme-imperative" title="Color scheme" hint="Choose a simulated host preference."></kite-example>

The terminal backend reads `COLORFGBG` as an initial hint (`15;0` means dark; `0;15` means light). On interactive terminals it also queries the background with OSC 11 at startup and on resume; a reply can update the hint. In a browser, Kite uses `matchMedia("(prefers-color-scheme: dark)")` and listens for changes. If detection is unavailable, the scheme stays `style.ColorSchemeUnknown`; Kite does not guess a theme. `NO_COLOR` affects terminal color output independently of this preference.

Media styles update automatically. For component logic, `ui.UseColorScheme()` returns the current scheme and re-renders on changes. Imperative code can read `term.TerminalFrom(doc).ColorScheme()` and listen for `event.EventColorSchemeChange` on the terminal. In headless tests, use `env.SetColorScheme(...)` followed by `env.Flush()`.

Call `term.TerminalFrom(doc).SetColorSchemePreference(theme.PreferenceDark)` or
use `theme.PreferenceLight` to override detection during setup or on the terminal loop.
`theme.PreferenceSystem` follows the latest detected scheme, including changes received
while an override was active. `ColorScheme()` and media queries use the effective scheme.
The terminal emits `colorschemechange` only when that effective value changes.

## Respond to viewport size

Use media rules when the condition is terminal size or host appearance rather than application state. Chain `MinWidth`, `MaxWidth`, `MinHeight`, `MaxHeight`, `Portrait`, `Landscape`, `Dark`, `Light`, `ColorScheme`, and boolean combinators (`And`, `Or`, `Not`) on `style.Q()`, and attach overrides with `Media(q, ruleStyle)` or `MediaFunc(q, fn)`. This column becomes a row when at least 80 cells are available across the viewport:

```go
wide := style.Q().MinWidth(80)
layout := style.S().
	Display(style.DisplayFlex).
	FlexDirection(style.FlexColumn).
	Media(wide, style.S().FlexDirection(style.FlexRow))
```

A pseudo-state style can carry its own media rules, like `@media` around `:hover` in CSS. This hover background changes with the host appearance:

```go
hover := style.S().
	Background(style.Hex("#cbd5e1")).
	Media(style.Q().Dark(), style.S().Background(style.Hex("#334155")))
button := style.S().Hover(hover)
```

## Organizing styles with a `Theme` struct

As an app grows, keep color tokens in a `Palette`, derive reusable `style.Style` presets once in `newTheme(p Palette)`, and share the `Theme` through `kitex.CreateContext`. For styles used by only one component, group them in a small component-local struct instead of loose package globals.

```go
type Palette struct {
	Surface  color.Color
	Border   color.Color
	Text     color.Color
	Accent   color.Color
	AccentBg color.Color
}

type Theme struct {
	Card   style.Style
	Button style.Style
}

func newTheme(p Palette) Theme {
	hover := style.S().
		Background(p.AccentBg).
		Foreground(p.Accent).
		Bold(true)

	return Theme{
		Card: style.S().
			Border(style.SingleBorder().Color(p.Border)).
			Background(p.Surface).
			Foreground(p.Text).
			Padding(1, 2),
		Button: style.S().
			Border(style.EmptyBorder()).
			Padding(0, 1).
			Background(p.Surface).
			Foreground(p.Text).
			Hover(hover).
			Focus(hover),
	}
}

var themeCtx = kitex.CreateContext(newTheme(Palette{
	Surface:  style.Hex("#182235"),
	Border:   style.Hex("#334866"),
	Text:     style.Hex("#e2e8f0"),
	Accent:   style.Hex("#38bdf8"),
	AccentBg: style.Hex("#163a59"),
}))

var statusCard = kitex.FC("StatusCard", func(kitex.NoProps) kitex.Node {
	theme := kitex.UseContext(themeCtx)

	return ui.Box.Style(theme.Card,
		ui.Button.Style(theme.Button,
			kitex.Text("Refresh"),
		),
	)
})
```

Wrap the root in `themeCtx.Provider(lightTheme, app)` when switching themes at runtime; consumers reading `kitex.UseContext(themeCtx)` update automatically.

## Scrollbars

Terminal scrollbars use classic gutters only and are opt-in per axis
(`ScrollbarX(true)` / `ScrollbarY(true)`).
`OverflowScroll` reserves a one-cell gutter inside the border. When the content fits,
the track uses its configured glyph and color with the faint attribute and has no thumb.
It blocks presses without paging, dragging, or hover feedback. `OverflowAuto` draws no
bar and reserves no gutter on an axis where the content fits. GFX also supports
[overlay scrollbars](../gfx/styling.md), which stay hidden on fitting axes in both modes.

```go
root := style.S().
	ScrollbarColor(style.RGB(140, 180, 190), style.RGB(60, 75, 80)).
	ScrollbarThumbHover(style.RGB(180, 220, 230)).
	ScrollbarThumbActive(style.RGB(240, 200, 90))

list := style.S().
	Height(style.Cells(12)).
	OverflowY(style.OverflowAuto).
	ScrollbarY(true)
```

- **Inheritance:** Scrollbar colors (`TrackColor`, `ThumbColor`, `ThumbHoverColor`, `ThumbActiveColor`) and custom glyphs (`ScrollbarTrack` / `ScrollbarThumb`) inherit from ancestor containers; `ScrollbarX` / `ScrollbarY` visibility does not inherit.

## Tables and border collapse

With `style.BorderSeparate` (the default), each box keeps its own border glyphs. A junction
(`┼`, `┬`, `┴`, `├`, `┤`) requires both touching border cells to have computed
`style.BorderCollapse`, matching border styles and foreground colors, and the same transform
group. Background colors may differ.

`BorderCollapse` is inherited. Setting it on a container lets a child divider join its frame
without changing either box's geometry. Only table layout overlaps adjacent table, row, and
cell borders into shared one-cell seams. Set it on the table or an ancestor:

```go
tbl := style.S().
	Border(style.SingleBorder()).
	BorderCollapse(style.BorderCollapse)
```

When collapsed, touching edges resolve by width, then border-style precedence (`Double > Thick > Single/Rounded`), with cells beating table/row outer borders and top/left cells winning ties.
- **Interaction:** Scrollbars support thumb drag-to-scroll (with pointer capture), track click-to-page, and hover/active visual feedback (falling back to bold when explicit hover/active colors are unset).

## Paint-only `Transform` and declarative `Animation`

Terminal motion mirrors `gfx/style` so the same animation patterns work across both ports without causing layout thrashing:

- **`Translate(x, y)` / `TranslateX(x)` / `TranslateY(y)` / `Transform(tr)`:** Chain `style.S().Translate(x, y)`, `style.S().TranslateX(x)`, `style.S().TranslateY(y)` directly on `Style` (or pass `style.TransformNone` / a `Transform` value via `Transform(tr)`). Both `style.Cells(n)` and `style.Pct(p)` (resolved against the element's own border-box width/height and rounded to integer cells) are supported. Translations accumulate across nested transformed ancestors, never trigger layout (`AffectsLayout == false`), shift pointer hit-testing to the painted position via `engine.DocumentLayout.HitTestPoint`, and isolate their border cells from underlying non-translated `borderGrid` junctions so floating boxes do not falsely merge box-drawing lines with boxes behind them.
- **Declarative `Animation(a)`:** Attach a `*style.Animation` describing paint-only properties (`Transform`, `Opacity`, `Foreground`, `Background`, `Border` colors, text attributes, `MixBlendMode`, `BackdropFilter`) using either two-stop `From`/`To` or multi-stop `Keyframes`, with `Duration`, `Delay`, `Ease`, `Iterations`, `Infinite`, `Direction` (`AnimationNormal`, `AnimationReverse`, `AnimationAlternate`, `AnimationAlternateReverse`), and `FillMode` (`AnimationFillForwards`, `AnimationFillNone`, `AnimationFillBackwards`, `AnimationFillBoth`). Animations are **visibility-gated**: offscreen elements outside the active clip rect do not schedule animation frames, and hiding (`DisplayNone`) or unmounting an element clears its timeline automatically.

```go
shimmer := &style.Animation{
	From:      style.S().TranslateX(style.Pct(0)).Opacity(0.4),
	To:        style.S().TranslateX(style.Pct(150)).Opacity(1.0),
	Duration:  900 * time.Millisecond,
	Ease:      animation.EaseInOutCubic,
	Direction: style.AnimationAlternate,
	Infinite:  true,
}

bar := style.S().
	Width(style.Cells(16)).
	Background(style.Hex("#38bdf8")).
	Animation(shimmer)
```

`style.Interpolate` (and imperative `Element.Animate`) also interpolates `Transform` smoothly across `Cells`, `Pct`, and `TransformNone`.
