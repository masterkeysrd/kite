// Command gencabi generates pure-Go (CGO_ENABLED=0) shared-library loaders,
// dlsym symbol bindings, Rule-4-safe purego.SyscallN wrappers, and global
// pointer dereferences from a declarative //go:build ignore spec (default: cabi_spec.go).
//
// Supported directives above a library interface:
//
//	//gencabi:build linux               Include only for this exact -build value
//
//	//gencabi:lib path1 [fallback2...]   Shared library / framework candidate paths for purego.Dlopen
//	//gencabi:flags RTLD_LAZY|RTLD_LOCAL Optional dlopen flags (default: RTLD_LAZY|RTLD_LOCAL)
//	//gencabi:struct myLib               Override generated struct type name (defaults to interface name)
//
// Supported directives above a method inside a library interface:
//
//	//gencabi:sym c_func_name            Bind via purego.RegisterFunc (typed func field on struct)
//	//gencabi:syscall c_func_name        Bind raw address + emit Rule-4 purego.SyscallN wrapper method
//	//gencabi:addr c_symbol_name         Bind raw dlsym uintptr field on struct
//	//gencabi:deref c_global_ptr_name    Bind and dereference *(**uintptr) global pointer symbol
//	//gencabi:wrap                       Emit one parameter per line for a long typed binding
//	//gencabi:optional                   Allow missing symbol (leaves field zero instead of failing load)
//
// Usage:
//
//	//go:generate go run ../../../internal/tools/gencabi -build linux -out cabi_gen_linux.go
//	go run ./internal/tools/gencabi -pkg internal/linux/xkb -build linux -out cabi_gen_linux.go -check
package main
