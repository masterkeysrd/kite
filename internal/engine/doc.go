// Package engine runs a document's rendering pipeline. Sync projects the DOM
// into a render tree, Style resolves computed styles, and Layout builds fragments.
// Paint records the fragments into a port surface and Commit submits it. If the
// target has no surface available, the frame stays pending for the next turn.
// The pipeline's DocumentView provides geometry, text positions and hit testing
// against the document and its overlays, forcing layout when necessary.
package engine
