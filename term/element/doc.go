// Package element provides containers, text, form controls, and overlays for
// building a Kite document. Constructors such as [Box] and [Span] accept child
// nodes and convert strings to text nodes. Mount the resulting tree on the engine.
//
//	ui := element.Box(element.Span("Hello"), element.Button("Continue"))
package element
