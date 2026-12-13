// Package element provides containers, text, form controls, and overlays for
// building a Kite document. Constructors such as [Box] and [Span] accept child
// nodes and convert strings to text nodes. Mounted widgets run listeners in
// the callback scope of the owning document.
//
//	ui := element.Box(element.Span("Hello"), element.Button("Continue"))
package element
