// Package style describes the layout and appearance of desktop elements.
// Start with [S] and chain setters to build a [Style]. Each setter returns a
// new value, so a base style can be reused for several widgets:
//
//	card := style.S().Padding(style.EdgesAll(16)).Background(style.White)
//	selected := card.Border(style.BorderRounded(2, style.Hex("#116f73"), 8))
//
// A Style contains only the properties that were explicitly set. For example,
// card.OpacityOpt().IsSet() is false, but card.Opacity(0).OpacityOpt().IsSet()
// is true. [Style.Merge] overlays one set of declarations on another;
// [ComputedFor] looks up the resolved values for a node.
package style
