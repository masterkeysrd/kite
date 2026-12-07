// Command genprops generates flat VDOM *Props structs for any Kite port (such as
// term, gfx, or future web/native ports) directly from Go AST sources.
//
// Each port defines:
//   - ElementProps in its base file (default: tags.go)
//   - Custom per-element *Props structs (with only their custom fields and Go doc
//     comments) in a //go:build ignore spec file (default: props_spec.go)
//
// An optional comment directive above a spec struct renames the matching internal
// vdom struct when the two packages differ (e.g. `//genprops:vdom OptionProps`).
//
// Usage (via go:generate inside a port package):
//
//	//go:generate go run ../internal/tools/genprops -vdom ../internal/gfx/vdom
//
// Use -check in CI to verify generated files are up to date without writing.
package main
