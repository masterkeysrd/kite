// Command genvulkan refreshes internal/gpu/vulkan's generated build products:
//
//   - abi: parses the installed Vulkan headers and writes vk_abi.go and vk_api.go (plus
//     optional clang layout-introspection modes -c and -layout).
//   - shaders: compiles shaders/sdf.{vert,frag} to SPIR-V and refreshes TOOLCHAIN.
//   - all: runs both abi and shaders.
//
// It is the target of the //go:generate directives in internal/gpu/vulkan/doc.go and
// internal/gpu/vulkan/shaders/shaders.go. When the Vulkan headers or a SPIR-V compiler are
// absent it reports that and exits 0, so `go generate ./...` stays green on machines and CI
// images without the Vulkan SDK.
package main
