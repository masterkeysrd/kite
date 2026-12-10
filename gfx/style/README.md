# style

Package `style` describes the layout and appearance of GFX elements in logical pixels. Start with `S()` and chain setters to build a `Style`. Each setter returns a new value, so a base style can be reused for several widgets. The terminal port has a sibling package, [`term/style`](../../term/style/), measured in cells.

```go
package main

import (
	"github.com/masterkeysrd/kite/gfx/style"
)

var (
	ink    = style.Hex("#0f172a")
	accent = style.Hex("#6366f1")
)

var dark = style.Q().Dark()

var cardHover = style.S().Background(style.Hex("#eef2ff"))

var card = style.S().
	Padding(16).
	Color(ink).
	Background(style.White).
	Border(style.BorderRounded(1, style.Hex("#e2e8f0"), 12)).
	Hover(&cardHover).
	Media(dark, style.S().
		Color(style.Hex("#e2e8f0")).
		Background(style.Hex("#1e293b")))

// selected reuses card and adds an outline.
var selected = card.Outline(style.Outline{Width: 2, Offset: 1, Color: accent})

// responsive switches to a wider padding on large viewports.
var responsive = card.Media(style.Q().MinWidth(900), style.S().Padding(32))

func main() {
	_, _, _ = card, selected, responsive
}
```

## Sparse styles

A `Style` contains only the properties that were explicitly set, so unset is distinct from an explicit zero. For example, `card.OpacityOpt().IsSet()` is false, but `card.Opacity(0).OpacityOpt().IsSet()` is true. `Style.Merge` overlays one set of declarations on another, and a component that accepts a `Style` prop merges it into its root slot so the caller's properties win. The resolver combines inherited values, element defaults, your style and the element's intrinsic rules into the computed values layout and paint read.

## Interaction and environment

- **Pseudo-states:** `Hover`, `FocusVisible`, `Active`, `Disabled` and the other states take a pointer to a style that applies while the state holds.
- **Media queries:** `Media(style.Q()..., style)` switches styles on viewport size, color scheme, backdrop and other environment values.
- **Units:** `style.Px`, `style.Pct` and the other dimension helpers; a plain `float32` is in logical pixels.
- **Effects:** rounded borders, shadows, outlines, opacity, transforms, backdrop filters and blend modes are all style properties.

## Learn more

- [GFX styling guide](../../docs/gfx/styling.md)
- [Writing Kite code](../../docs/getting-started/code-style.md) for how to organize style structs per component
- [Live demos](https://masterkeysrd.github.io/kite/) and the [styling and compositing example](../../examples/gfx/styling/)
