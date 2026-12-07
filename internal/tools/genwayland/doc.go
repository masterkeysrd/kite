// Command genwayland parses standard Wayland XML protocol specifications and
// generates pure-Go (CGO_ENABLED=0) libwayland-client interface descriptors
// (wlInterface / wlMessage tables), request opcode constants, and listener
// array sizing for internal/gfx/platform/wayland.
//
// Input XML follows the upstream Wayland protocol schema (<protocols> wrapping
// one or more <protocol> elements, or a single <protocol> root). Signatures are
// computed identically to wayland-scanner (including optional-null '?' prefixes
// and 'since' version prefixes).
//
// Usage:
//
//	//go:generate go run ../../../internal/tools/genwayland
//	go run ./internal/tools/genwayland -pkg internal/gfx/platform/wayland -check
package main
