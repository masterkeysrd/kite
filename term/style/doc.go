// Package style defines layout and appearance properties for Kite elements.
// Build a [Style] with [S] and its chainable methods. Optional values distinguish
// an unset property from an explicit zero; [Computed] holds resolved values
// after defaults, inheritance, and other style rules have been applied.
// On the document loop, term.TerminalFrom(doc).GetComputedStyle(n) returns
// a copy of the resolved value or false if absent. This query may refresh
// pending style and layout.
//
//	s := style.S().Padding(1, 2).Gap(1).Border(style.SingleBorder())
package style
