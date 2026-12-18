// Command genobjc generates pure-Go (CGO_ENABLED=0) macOS Objective-C selector
// registries, objc_msgSend / objc_msgSend_stret trampolines, and typed wrapper
// structs + methods from a declarative //go:build ignore spec (default: objc_spec.go).
//
// Place //genobjc:standalone directly above package to emit local wrappers
// using purego/objc alone. Use native signatures and explicit selectors for
// ownership; Foundation bridges and explicit trampolines are unavailable.
//
// Supported directives above a wrapper interface:
//
//	//genobjc:id          Emit ID() objc.ID
//	//genobjc:ptr         Emit Ptr() uintptr
//	//genobjc:from-id     Emit <Type>FromID(id objc.ID) <Type>
//	//genobjc:from-ptr    Emit <Type>FromPtr(ptr uintptr) <Type>
//	//genobjc:retain      Emit Retain() <Type>
//	//genobjc:release     Emit Release()
//	//genobjc:no-isnil    Omit default IsNil() bool
//
// Supported directives above a method in a wrapper interface:
//
//	//genobjc:sel foo:bar:   Bind method to Objective-C selector (colon count validated!)
//	//genobjc:stret          Use foundation.RegisterMsgSendStret for struct returns (>16B on amd64)
//	//genobjc:trampoline     Force foundation.RegisterMsgSend even for scalar signatures
//	//genobjc:id-arg name    Pass parameter via uintptr(name.ID()) (for cross-package ID() wrappers)
//
// Go string parameters and returns automatically bridge via foundation.NewString
// and foundation.StringFromID(...).GoString().
//
// Extra selectors for handwritten helpers can be listed in a `const (...)` block
// annotated with `//genobjc:selectors` (`selFoo = "foo:bar:"`). Class lookups can
// be listed in a `const (...)` block annotated with `//genobjc:classes`
// (`clsNSWindow = "NSWindow"`), which emits `var cls* objc.ID` and `loadClasses()`.
// for handwritten helpers can be declared on an interface annotated with
// `//genobjc:trampolines` (with optional `//genobjc:stret` per method).
//
// Usage:
//
//	//go:generate go run ../../../internal/tools/genobjc
//	go run ./internal/tools/genobjc -pkg internal/darwin/mtl -check
package main
