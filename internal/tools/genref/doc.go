// Command genref patches generated Markdown reference blocks inside docs/**/*.md
// directly from Go source ASTs and doc comments so both GitHub and the website
// render up-to-date API tables without manual duplication.
//
// Directives use paired HTML comments outside fenced code blocks:
//
//	<!-- genref:start <kind> key=value key="quoted value" -->
//	... generated markdown ...
//	<!-- genref:end -->
//
// Built-in generators are registered in DefaultRegistry ("elements" and "props").
// Additional generators (such as method tables, style references, or SVG previews)
// can be added by implementing the Generator interface and registering them in a
// Registry without modifying the marker scanner or CLI.
//
// Usage:
//
//	go run ./internal/tools/genref              # patch docs in place
//	go run ./internal/tools/genref -check       # exit non-zero if any block is stale
package main
