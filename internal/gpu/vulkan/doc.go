// Package vulkan renders ordered 2D GPU scenes with Vulkan.
//
// The package is split into a generated ABI layer and the driver that uses it. vk_abi.go
// and vk_api.go are produced by internal/tools/genvulkan from the installed Vulkan headers,
// so struct layouts, constant values and entry point signatures are never transcribed by
// hand, and vk_abi_test.go checks the Go mirrors against numbers clang measured in C. The
// generated entry point methods call purego.SyscallN directly (no reflect.MakeFunc):
// pointer-free calls reuse api.args for zero-allocation dispatch, while calls with Go
// pointers pass uintptr(unsafe.Pointer(p)) directly to satisfy Go's unsafe.Pointer Rule 4.
//
// Shaders are GLSL 450 sources under shaders/, committed alongside the SPIR-V binaries the
// driver embeds. shaders/shaders_test.go recompiles them when a compiler is installed, which
// keeps source and binary from drifting apart.
//
// The driver runs on 64-bit macOS and Linux, the platforms whose dlopen ABI the loader can
// drive without cgo. On any other platform or architecture, and in the browser build, the
// constructors in vulkan_other.go report ErrUnsupported.
package vulkan

//go:generate go run ../../tools/genvulkan abi -dir .

import (
	"errors"

	"github.com/masterkeysrd/kite/internal/gpu"
)

// ErrUnsupported is returned by every entry point on a platform or architecture Vulkan cannot
// be loaded on.
var ErrUnsupported = errors.New("vulkan: unsupported platform")

var (
	_ gpu.Driver  = (*Driver)(nil)
	_ gpu.Surface = (*Surface)(nil)
)
