// Command gencom generates pure-Go (CGO_ENABLED=0) Windows COM interface
// structs, vtable layouts, IID GUIDs, IUnknown helpers, and Rule-4-safe
// syscall.SyscallN method wrappers from a declarative //go:build ignore Go
// interface spec (default: com_spec.go).
//
// Supported directives above an interface declaration:
//
//	//gencom:iid xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx   Emit iid<Name> GUID variable
//	//gencom:iid-name customVarName                     Override generated IID variable name
//	//gencom:slots N                                    Assert exact total vtable slot count
//	//gencom:vtable-only                                Emit only <Name>VTable (no wrapper struct)
//
// Supported directive above a method inside an interface:
//
//	//gencom:wrap goMethodName [opName]                 Emit typed syscall.SyscallN wrapper on *<Iface>
//
// Usage:
//
//	//go:generate go run ../../../internal/tools/gencom
//	go run ./internal/tools/gencom -pkg internal/win32/dwrite -check
package main
