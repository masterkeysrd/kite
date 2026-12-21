// Package a11y defines the port-neutral accessibility snapshot an engine
// hands to a native platform bridge.
//
// A [Tree] is a flat, immutable-by-convention value: it holds no DOM
// pointers, so it crosses goroutines safely. The engine projects the logical
// DOM into a Tree after each frame and publishes it only when it differs from
// the last one ([Tree.Equal]). Assistive technology answers come back as an
// [ActionRequest]; spoken messages travel as an [Announcement].
//
// The package imports only the standard library and core/geom so that the
// backend contract can depend on it.
package a11y
