// Package style defines layout and appearance properties for Kite elements.
// Build a [Style] with [S] and its chainable methods. Optional values distinguish
// an unset property from an explicit zero; [Computed] holds resolved values
// after defaults, inheritance, and other style rules have been applied.
// On the document loop, term.TerminalFrom(doc).GetComputedStyle(n) returns
// a copy of the resolved value or false if absent. This query may refresh
// pending style and layout.
// [Visibility] hidden keeps a box's layout but skips its painting, focus
// and hits, and a visible descendant reappears. [PointerEvents] none makes
// hits fall through without affecting keyboard focus. [UserSelect] none
// excludes text from Selection.String, text re-enables it and all selects
// the whole box on click.
//
//	s := style.S().Padding(1, 2).Gap(1).Border(style.SingleBorder())
package style
