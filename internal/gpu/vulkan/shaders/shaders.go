// Package shaders holds the compiled SPIR-V for the Vulkan scene pipeline.
//
// sdf.vert and sdf.frag are the sources; the .spv files next to them are the committed
// build products the driver loads, refreshed with:
//
//	go generate ./internal/gpu/vulkan/shaders
//
// shaders_test.go recompiles the sources when a SPIR-V compiler is installed and fails if
// the committed binaries no longer match.
package shaders

import _ "embed"

// ToolchainFile records which compiler produced the committed binaries. Different glslang
// releases emit different (equally valid) SPIR-V for the same source, so the drift test only
// compares bytes when this matches the local toolchain.
const ToolchainFile = "TOOLCHAIN"

//go:generate go run ../../../tools/genvulkan shaders -dir .

// Vertex is a SPIR-V module with a "main" vertex entry point.
//
//go:embed sdf.vert.spv
var Vertex []byte

// Fragment is a SPIR-V module with a "main" fragment entry point.
//
//go:embed sdf.frag.spv
var Fragment []byte
