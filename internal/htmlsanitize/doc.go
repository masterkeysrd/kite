// Package htmlsanitize removes active content from HTML that crosses the
// clipboard.
//
// [Sanitize] tokenizes its input with the standard library only and
// rebuilds it from an allowlist of rich-text elements and attributes.
// Scripting and embedding elements are dropped together with their content,
// comments and processing instructions are dropped, every event handler and
// unknown attribute is dropped, URLs keep only safe schemes, and style
// attributes lose url(), expression() and similar constructs. The output
// never makes the host fetch anything.
package htmlsanitize
