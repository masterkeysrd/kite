// Package abi parses the installed Vulkan C headers and emits internal/gpu/vulkan's Go
// ABI mirrors (vk_abi.go), non-reflective purego.SyscallN entry-point wrappers (vk_api.go),
// and the clang introspection helpers used to pin struct layouts (vk_abi_layout.go).
//
// Keeping this logic in an importable package lets both the unified generator CLI
// (internal/tools/genvulkan) and the package's drift test run in memory with go/format,
// without shelling out to Python or gofmt.
package abi
