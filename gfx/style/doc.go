// Package style describes the layout and appearance of GFX elements.
// Start with [S] and chain setters to build a [Style]. Each setter returns a
// new value, so a base style can be reused for several widgets:
//
//	card := style.S().Padding(16).Background(style.White)
//	selected := card.Outline(style.Outline{Width: 2, Offset: 1, Color: style.Hex("#116f73")})
//
// A Style contains only the properties that were explicitly set. For example,
// card.OpacityOpt().IsSet() is false, but card.Opacity(0).OpacityOpt().IsSet()
// is true. [Style.Merge] overlays one set of declarations on another.
// [Visibility] hidden keeps a box's layout but skips its painting, focus
// and hits, and a visible descendant reappears. [PointerEvents] none makes
// hits fall through without affecting keyboard focus. [UserSelect] none
// excludes text from Selection.String, text re-enables it and all selects
// the whole box on click.
// On the document loop, gfx.HostOf(n).GetComputedStyle(n) returns a copy
// of the resolved [Computed] value or false if absent. This query may
// refresh pending style and layout.
package style
