// Package element provides containers, text, form controls, and overlays for
// building a Kite document. Constructors such as [Box] and [Span] accept child
// nodes and convert strings to text nodes. Mounted widgets run listeners in
// the callback scope of the owning document. [Canvas] retains drawing units
// as full blocks, half blocks or Braille dots. Use [CanvasElement.Context]
// on the window loop to change cells without changing layout.
//
// Embed [Custom] to define an element. Parents, queries and events return
// the same element you created, even after adoption into another document.
//
// [TextAreaElement] defaults to one cell of right padding for the caret at
// the end of a full row. Author styles can override the padding.
//
//	ui := element.Box(element.Span("Hello"), element.Button("Continue"))
package element
