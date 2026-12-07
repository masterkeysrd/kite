// Package puregogen builds on internal/tools/codegen to emit safe, zero-cgo
// (CGO_ENABLED=0) FFI bindings for Kite's platform packages (Vulkan, Direct3D 11,
// DirectWrite, Metal, AppKit, FreeType, CoreText, XKB).
//
// It centralizes three invariants that are easy to get wrong by hand:
//   - Go unsafe.Pointer Rule 4: pointer-free calls may pack arguments into a
//     reusable scratch array for zero-alloc SyscallN dispatch, whereas calls
//     taking Go pointers (*T or unsafe.Pointer) always pass
//     uintptr(unsafe.Pointer(p)) inline directly to SyscallN.
//   - Float ABI safety: signatures with float32/float64 arguments or return
//     values are rejected on raw SyscallN and routed to purego.RegisterFunc
//     trampolines so arm64 floating-point registers work on macOS and Windows.
//   - C ABI layout verification: EmitCProbe and ParseCProbeDump generate and
//     parse clang sizeof/_Alignof/offsetof checks against real SDK headers.
package puregogen
